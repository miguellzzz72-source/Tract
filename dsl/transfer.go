package dsl

import (
	"encoding/json"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Runtime config is deliberately limited to fields consumed by ledger.transfer.
// Assertions such as require_funds and per-leg currency are compiler-only.
type transferConfig struct {
	Source         string            `json:"source"`
	Destination    string            `json:"destination,omitempty"`
	Destinations   []destinationSpec `json:"destinations,omitempty"`
	Currency       string            `json:"currency"`
	Precision      int               `json:"precision"`
	Amount         json.Number       `json:"amount"`
	Description    string            `json:"description,omitempty"`
	AllowOverdraft bool              `json:"allow_overdraft,omitempty"`
	AtomicSplit    bool              `json:"atomic_split,omitempty"`
}

type destinationSpec struct {
	Identifier   string `json:"identifier"`
	Distribution string `json:"distribution"`
}

type transfer struct {
	config       transferConfig
	source       value
	requireFunds value
	fundsNeeded  bool
	minor        *big.Int
	legs         []transferLeg
}

type transferLeg struct {
	ref   string
	field value
	minor *big.Int
}

func compileTransfer(v value) (*transfer, json.RawMessage) {
	if v.node == nil {
		v.error("REQUIRED_FIELD", "ledger.transfer requires a config")
		return nil, nil
	}
	before := len(v.c.diagnostics)
	o := v.object("source", "destination", "destinations", "currency", "precision", "amount", "description", "require_funds", "allow_overdraft")
	t := &transfer{source: o.get("source"), requireFunds: o.get("require_funds")}
	t.fundsNeeded = t.requireFunds.boolean()
	t.config = transferConfig{
		Source:         t.source.requiredText(),
		Currency:       o.get("currency").requiredText(),
		Description:    o.get("description").text(),
		AllowOverdraft: o.get("allow_overdraft").boolean(),
	}
	if t.fundsNeeded && t.config.AllowOverdraft {
		t.requireFunds.error("FUNDS_OVERDRAFT_CONFLICT", "require_funds cannot be combined with allow_overdraft")
	}

	precision := o.get("precision")
	if precision.node == nil {
		precision.error("REQUIRED_FIELD", "the transfer must pin the precision multiplier")
	} else if p, ok := precision.integer(); ok {
		if p <= 0 || int64(p) > maxRuntimeMinor {
			precision.error("INVALID_PRECISION", "precision must be a positive integer in the exact runtime range")
		} else {
			t.config.Precision = p
		}
	}
	t.config.Amount, t.minor = compileAmount(o.get("amount"), t.config.Precision)

	destination, destinations := o.get("destination"), o.get("destinations")
	switch {
	case destination.node == nil && destinations.node == nil:
		destination.error("REQUIRED_FIELD", "provide a destination or a percentage split")
	case destination.node != nil && destinations.node != nil:
		destinations.error("DESTINATION_CONFLICT", "provide either destination or destinations, not both")
	}
	if destination.node != nil {
		t.config.Destination = destination.requiredText()
		if t.config.Destination != "" && t.config.Destination == t.config.Source {
			destination.error("REPEATED_ACCOUNT", "source and destination refer to the same account")
		}
		t.legs = append(t.legs, transferLeg{t.config.Destination, destination, t.minor})
	}
	if destinations.node != nil {
		// The ledger's legacy synchronous split posts legs independently. A
		// workflow step must commit the whole split before it can be journaled.
		t.config.AtomicSplit = true
		t.compileShares(destinations)
	}
	if len(v.c.diagnostics) != before {
		return t, nil
	}
	raw, err := json.Marshal(t.config)
	if err != nil {
		v.error("INVALID_TRANSFER_CONFIG", "encode transfer config: %v", err)
		return t, nil
	}
	return t, raw
}

func (t *transfer) compileShares(v value) {
	entries := v.list(128)
	if len(entries) == 0 {
		if v.node.Kind == yaml.SequenceNode && len(v.node.Content) == 0 {
			v.error("REQUIRED_FIELD", "a percentage split needs at least one destination")
		}
		return
	}
	seen := map[string]bool{t.config.Source: true}
	totalRate := new(big.Rat)
	hundred := big.NewRat(100, 1)
	validRates := true
	for _, entry := range entries {
		leg := entry.object("identifier", "distribution", "currency", "precision")
		identifier := leg.get("identifier")
		ref := identifier.requiredText()
		if ref != "" {
			if seen[ref] {
				identifier.error("REPEATED_ACCOUNT", "account %q already appears in this transfer", ref)
			}
			seen[ref] = true
		}
		if currency := leg.get("currency"); currency.node != nil {
			if code := currency.requiredText(); code != "" && t.config.Currency != "" && code != t.config.Currency {
				currency.error("CURRENCY_MISMATCH", "leg currency %q does not match transfer currency %q", code, t.config.Currency)
			}
		}
		if precision := leg.get("precision"); precision.node != nil {
			if p, ok := precision.integer(); ok && t.config.Precision != 0 && p != t.config.Precision {
				precision.error("PRECISION_MISMATCH", "leg precision %d does not match transfer precision %d", p, t.config.Precision)
			}
		}

		distribution := leg.get("distribution")
		text := distribution.requiredText()
		rateText, percent := strings.CutSuffix(text, "%")
		rate, _ := exactRuntimeDecimal(rateText)
		var minor *big.Int
		if !percent || rate == nil || rate.Sign() <= 0 || rate.Cmp(hundred) > 0 {
			validRates = false
			if text != "" {
				distribution.error("INVALID_PERCENTAGE", "use an exact decimal percentage greater than 0%% and at most 100%%")
			}
		} else {
			totalRate.Add(totalRate, rate)
			if t.minor != nil {
				share := new(big.Rat).SetInt(t.minor)
				share.Mul(share, rate).Quo(share, hundred)
				if !share.IsInt() {
					distribution.error("FRACTIONAL_MINOR_UNITS", "%s of this amount is not a whole number of minor units", text)
				} else {
					minor = share.Num()
				}
			}
		}
		t.legs = append(t.legs, transferLeg{ref, identifier, minor})
		t.config.Destinations = append(t.config.Destinations, destinationSpec{ref, text})
	}
	if validRates && totalRate.Cmp(hundred) != 0 {
		v.error("PERCENTAGE_TOTAL", "percentage distributions must sum to exactly 100%%")
	}
}

const maxRuntimeMinor int64 = 1 << 53

// compileAmount is shared by transfers and payments, so its diagnostics name
// neither: a message saying "the transfer needs..." would be wrong the moment a
// payment author reads it.
func compileAmount(v value, precision int) (json.Number, *big.Int) {
	if v.node == nil {
		v.error("REQUIRED_FIELD", "a fixed decimal amount is required here")
		return "", nil
	}
	text := v.node.Value
	amount, f := exactRuntimeDecimal(text)
	if v.node.Kind != yaml.ScalarNode || (v.node.Tag != "!!int" && v.node.Tag != "!!float") || amount == nil || amount.Sign() <= 0 {
		v.error("INVALID_AMOUNT", "use a positive decimal amount representable by the runtime")
		return "", nil
	}
	if precision == 0 {
		return json.Number(text), nil
	}
	minor := amount.Mul(amount, big.NewRat(int64(precision), 1))
	if !minor.IsInt() {
		v.error("FRACTIONAL_MINOR_UNITS", "the amount is not a whole number of minor units at precision %d", precision)
		return "", nil
	}
	if minor.Num().Cmp(big.NewInt(maxRuntimeMinor)) > 0 || f*float64(precision) > float64(maxRuntimeMinor) {
		v.error("INVALID_AMOUNT", "the amount exceeds the runtime's exact minor-unit range")
		return "", nil
	}
	return json.Number(text), minor.Num()
}

var decimalLiteral = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func exactRuntimeDecimal(text string) (*big.Rat, float64) {
	// The existing activity decodes float64; check that converting through it
	// produces the same decimal the ledger will use. The arithmetic above
	// this boundary stays rational, so a fractional cent cannot round away.
	if len(text) > 64 || !decimalLiteral.MatchString(text) {
		return nil, 0
	}
	exact, _ := new(big.Rat).SetString(text)
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, 0
	}
	runtimeDecimal, _ := new(big.Rat).SetString(strconv.FormatFloat(f, 'f', -1, 64))
	if exact.Cmp(runtimeDecimal) != 0 {
		return nil, 0
	}
	return exact, f
}
