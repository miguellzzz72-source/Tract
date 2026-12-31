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

// New builds the shared activity registry around the ledger engine and the
// payment provider registry. A workflow node may name a provider in its config;
// nodes that do not name one resolve the registry default.
func New(engine *tract.Tract, paymentProviders *providers.Registry) map[string]workflow.Activity {
	return map[string]workflow.Activity{
		"ledger.transfer":   ledgerTransfer(engine),
		"ledger.refund":     ledgerRefund(engine),
		"payment.initiate":  paymentInitiate(paymentProviders),
		"payment.authorize": paymentAuthorize(paymentProviders),
		"payment.capture":   paymentCapture(paymentProviders),
		"payment.refund":    paymentRefund(paymentProviders),
		"payment.payout":    paymentPayout(paymentProviders),
		"payment.transfer":  paymentTransfer(paymentProviders),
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
	AtomicSplit    bool              `json:"atomic_split"`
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
	if strings.HasPrefix(ref, "bln_") && engine == nil {
		return ref, nil
	}
	if engine == nil {
		return "", workflow.Permanent(fmt.Errorf("ledger engine is not configured"))
	}
	// Workflows are the operator's, and a customer's money is not theirs to move.
	if model.IndicatorOwner(ref) != "" {
		return "", workflow.Permanent(fmt.Errorf("account %q not found in %s", ref, currency))
	}
	if strings.HasPrefix(ref, "bln_") {
		// An id that does not exist goes on, and the transaction says so.
		owners, err := engine.OwnersOfBalances(ctx, []string{ref})
		if err != nil {
			return "", fmt.Errorf("could not tell whose account %q is: %w", ref, err)
		}
		if model.IsAccountOwner(owners[ref]) {
			return "", workflow.Permanent(fmt.Errorf("account %q not found in %s", ref, currency))
		}
		return ref, nil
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

		if cfg.AtomicSplit {
			legs, replayed, err := engine.RecordAtomicWorkflowSplit(ctx, txn)
			if err != nil {
				if isInsufficientFunds(err) {
					return nil, workflow.Permanent(err)
				}
				return nil, err
			}
			ids := make([]any, 0, len(legs))
			for _, leg := range legs {
				ids = append(ids, leg.TransactionID)
			}
			return map[string]any{
				"transaction_id": legs[0].ParentTransaction, "transaction_ids": ids,
				"status": tract.StatusApplied, "replayed": replayed,
			}, nil
		}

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

// ledgerRefund reverses the original step's persisted transactions. A split's
// group ID is not itself a transaction; its journaled leg IDs are the targets.
func ledgerRefund(engine *tract.Tract) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		txnID, _ := in.PriorOutput["transaction_id"].(string)
		rawIDs, split := in.PriorOutput["transaction_ids"]
		if txnID == "" && !split {
			return map[string]any{"refunded": false, "reason": "no transaction to reverse"}, nil
		}
		if engine == nil {
			return nil, fmt.Errorf("ledger engine is not configured")
		}
		if !split {
			id, replayed, err := refundOnce(ctx, engine, txnID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"refunded": true, "transaction_id": id, "replayed": replayed}, nil
		}

		ids, ok := rawIDs.([]any)
		if !ok || len(ids) == 0 {
			return nil, fmt.Errorf("missing posted workflow split legs")
		}
		refundTargets := make([]string, 0, len(ids))
		for _, value := range ids {
			id, ok := value.(string)
			if !ok || id == "" {
				return nil, fmt.Errorf("invalid posted workflow split leg ID")
			}
			refundTargets = append(refundTargets, id)
		}
		refunds := make([]any, 0, len(ids))
		allReplayed := true
		for i := len(refundTargets) - 1; i >= 0; i-- {
			id, replayed, err := refundOnce(ctx, engine, refundTargets[i])
			if err != nil {
				return nil, err
			}
			refunds = append(refunds, id)
			allReplayed = allReplayed && replayed
		}
		return map[string]any{"refunded": true, "transaction_ids": refunds, "replayed": allReplayed}, nil
	}
}

func refundOnce(ctx context.Context, engine *tract.Tract, txnID string) (string, bool, error) {
	res, err := engine.RefundTransaction(ctx, txnID, true)
	if err == nil {
		return res.TransactionID, false, nil
	}
	// RefundTransaction can report an already-refunded transaction before
	// hitting the unique reference constraint. Recover only a settled refund,
	// not a queued reversal or an unrelated transaction.
	prior, lookupErr := engine.GetTransactionByRef(ctx, model.RefundReference(txnID))
	if lookupErr == nil && prior.Status == tract.StatusApplied && prior.ParentTransaction == txnID {
		return prior.TransactionID, true, nil
	}
	return "", false, err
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
