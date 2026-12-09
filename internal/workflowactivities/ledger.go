// Package workflowactivities is the bridge between the durable workflow engine
// and the ledger.
//
// It lives outside both cmd and api on purpose: the CLI and the HTTP API must
// register exactly the same activities, or a definition that works from the
// command line would fail from the API with "activity not registered". One
// registry, two entry points.
package workflowactivities

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/workflow"
)

// activityNames is the single list of registered activity names. Names() hands
// out a copy so callers cannot mutate the registry.
var activityNames = []string{
	"ledger.refund",
	"ledger.transfer",
	"payment.initiate",
	"payment.authorize",
	"payment.capture",
	"payment.refund",
	"payment.payout",
	"payment.transfer",
}

// Names lists every activity this package registers. The validator uses it to
// reject a graph that names an activity nobody implements.
func Names() []string {
	out := make([]string, len(activityNames))
	copy(out, activityNames)
	return out
}

// New builds the shared activity registry around the ledger engine and payment provider.
func New(engine *tract.Tract, paymentProvider providers.Provider) map[string]workflow.Activity {
	return map[string]workflow.Activity{
		"ledger.transfer":   ledgerTransfer(engine),
		"ledger.refund":     ledgerRefund(engine),
		"payment.initiate":  paymentInitiate(paymentProvider),
		"payment.authorize": paymentAuthorize(paymentProvider),
		"payment.capture":   paymentCapture(paymentProvider),
		"payment.refund":    paymentRefund(paymentProvider),
		"payment.payout":    paymentPayout(paymentProvider),
		"payment.transfer":  paymentTransfer(paymentProvider),
	}
}

type destinationSpec struct {
	Identifier   string `json:"identifier"`
	Distribution string `json:"distribution"`
}

type transferConfig struct {
	Source         string            `json:"source"`
	Destination    string            `json:"destination"`
	Destinations   []destinationSpec `json:"destinations"`
	Description    string            `json:"description"`
	Currency       string            `json:"currency"`
	Amount         float64           `json:"amount"`
	Precision      float64           `json:"precision"`
	AllowOverdraft bool              `json:"allow_overdraft"`
}

// resolveAccount turns an account reference into a balance id.
//
// It accepts a concrete balance id (bln_...) or an indicator. Indicators are the
// portable form: a workflow says "seller" and "platform", and each environment
// binds those names to its own balances. Hardcoding ids in a definition would
// make the same flow unreusable across environments.
func resolveAccount(ctx context.Context, engine *tract.Tract, ref, currency string) (string, error) {
	if ref == "" {
		return "", workflow.Permanent(fmt.Errorf("empty account reference"))
	}
	if strings.HasPrefix(ref, "bln_") {
		return ref, nil
	}
	if engine == nil {
		return "", workflow.Permanent(fmt.Errorf("ledger engine is not configured"))
	}
	bal, err := engine.GetBalanceByIndicator(ctx, ref, currency)
	if err != nil {
		return "", workflow.Permanent(fmt.Errorf("account %q not found in %s: %w", ref, currency, err))
	}
	return bal.BalanceID, nil
}

// ledgerTransfer posts a double-entry transaction.
//
// The workflow's idempotency key becomes the ledger reference. That is the whole
// safety story: if this activity runs twice, the second attempt hits the unique
// constraint and we return the original transaction instead of moving money
// again.
func ledgerTransfer(engine *tract.Tract) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		var cfg transferConfig
		if len(in.Config) > 0 {
			if err := json.Unmarshal(in.Config, &cfg); err != nil {
				return nil, workflow.Permanent(fmt.Errorf("invalid transfer config: %w", err))
			}
		}

		// Amount and currency describe the run, not the flow, so they come from
		// the context when the config does not pin them.
		amount := cfg.Amount
		if amount == 0 {
			amount = toFloat(in.Context["amount"])
		}
		precision := cfg.Precision
		if precision == 0 {
			precision = toFloat(in.Context["precision"])
		}
		if precision == 0 {
			precision = 100
		}
		currency := cfg.Currency
		if currency == "" {
			currency, _ = in.Context["currency"].(string)
		}
		source := cfg.Source
		if source == "" {
			source, _ = in.Context["source"].(string)
		}

		if amount <= 0 {
			return nil, workflow.Permanent(fmt.Errorf("transfer needs a positive amount, got %v", amount))
		}
		if math.IsInf(amount, 0) || math.IsNaN(amount) {
			return nil, workflow.Permanent(fmt.Errorf("transfer amount is not a finite number"))
		}
		if precision <= 0 {
			return nil, workflow.Permanent(fmt.Errorf("transfer precision must be positive, got %v", precision))
		}
		// The ledger multiplies by precision to reach minor units. Beyond 2^53
		// that multiplication stops being exact in float64, so a run that would
		// lose a cent is refused here instead of posting a wrong amount.
		if amount*precision > 1<<53 {
			return nil, workflow.Permanent(fmt.Errorf(
				"transfer amount %v with precision %v exceeds exact float64 range; use smaller units",
				amount, precision))
		}
		if currency == "" {
			return nil, workflow.Permanent(fmt.Errorf("transfer needs a currency"))
		}
		if source == "" {
			return nil, workflow.Permanent(fmt.Errorf("transfer needs a source balance"))
		}

		txn := &model.Transaction{
			Amount:         amount,
			Precision:      precision,
			Currency:       currency,
			Reference:      in.IdempotencyKey,
			Description:    cfg.Description,
			SkipQueue:      true,
			AllowOverdraft: cfg.AllowOverdraft,
		}

		switch {
		case len(cfg.Destinations) > 0:
			txn.Destinations = make([]model.Distribution, 0, len(cfg.Destinations))
			for _, d := range cfg.Destinations {
				id, rerr := resolveAccount(ctx, engine, d.Identifier, currency)
				if rerr != nil {
					return nil, rerr
				}
				txn.Destinations = append(txn.Destinations, model.Distribution{
					Identifier:   id,
					Distribution: d.Distribution,
				})
			}
		case cfg.Destination != "":
			id, rerr := resolveAccount(ctx, engine, cfg.Destination, currency)
			if rerr != nil {
				return nil, rerr
			}
			txn.Destination = id
		default:
			dest, _ := in.Context["destination"].(string)
			if dest == "" {
				return nil, workflow.Permanent(fmt.Errorf("transfer needs a destination"))
			}
			id, rerr := resolveAccount(ctx, engine, dest, currency)
			if rerr != nil {
				return nil, rerr
			}
			txn.Destination = id
		}

		// The source is resolved the same way, so a flow can name accounts
		// instead of hardcoding balance ids that differ per environment.
		resolvedSource, rerr := resolveAccount(ctx, engine, source, currency)
		if rerr != nil {
			return nil, rerr
		}
		txn.Source = resolvedSource

		res, err := engine.QueueTransaction(ctx, txn)
		if err != nil {
			// A replay after a crash must not post twice. The ledger already
			// rejected the duplicate; fetch what it kept and report success.
			if tract.IsDuplicateReferenceError(err) {
				existing, gerr := engine.GetTransactionByRef(ctx, in.IdempotencyKey)
				if gerr == nil {
					return map[string]any{
						"transaction_id": existing.TransactionID,
						"status":         existing.Status,
						"replayed":       true,
					}, nil
				}
				return nil, fmt.Errorf("duplicate reference but lookup failed: %w", gerr)
			}

			// Insufficient funds is a business refusal: retrying cannot help.
			if isInsufficientFunds(err) {
				return nil, workflow.Permanent(err)
			}
			return nil, err
		}

		return map[string]any{
			"transaction_id": res.TransactionID,
			"status":         res.Status,
		}, nil
	}
}

// ledgerRefund reverses a previously posted transaction. It is the compensation
// counterpart of ledger.transfer and reads the original step's output.
func ledgerRefund(engine *tract.Tract) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		txnID, _ := in.PriorOutput["transaction_id"].(string)
		if txnID == "" {
			// Nothing was posted, so there is nothing to reverse. Succeeding
			// here is correct: the saga only needs the money to be where it
			// should be, and it already is.
			return map[string]any{"refunded": false, "reason": "no transaction to reverse"}, nil
		}
		if engine == nil {
			return nil, fmt.Errorf("ledger engine is not configured")
		}

		res, err := engine.RefundTransaction(ctx, txnID, true)
		if err != nil {
			if tract.IsDuplicateReferenceError(err) {
				return map[string]any{"refunded": true, "replayed": true}, nil
			}
			return nil, err
		}
		return map[string]any{
			"refunded":       true,
			"transaction_id": res.TransactionID,
		}, nil
	}
}

func isInsufficientFunds(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "insufficient funds")
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}
