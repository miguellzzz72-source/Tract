package dsl

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

type paymentMethodSpec struct {
	Type                string `json:"type"`
	InstrumentReference string `json:"instrument_reference,omitempty"`
}

type paymentDestination struct {
	Network string `json:"network"`
	Type    string `json:"type"`
	Value   string `json:"value"`
}

// paymentConfig mirrors the keys payment_input.go reads at runtime. The author
// writes a human decimal amount; the compiler emits amount_minor as a base-10
// string, which is what the activity requires.
type paymentConfig struct {
	AmountMinor      string              `json:"amount_minor"`
	Currency         string              `json:"currency"`
	Precision        int                 `json:"precision"`
	Method           any                 `json:"method,omitempty"`
	Description      string              `json:"description,omitempty"`
	ExpiresInSeconds int64               `json:"expires_in_seconds,omitempty"`
	Provider         string              `json:"provider,omitempty"`
	PaymentID        string              `json:"payment_id,omitempty"`
	AuthorizationID  string              `json:"authorization_id,omitempty"`
	Destination      *paymentDestination `json:"destination,omitempty"`
}

// compilePayment validates one payment activity config offline, so a document
// that compiles is one the activity can parse: required fields per activity,
// currency shape, power-of-ten precision, whole-second expiry.
func compilePayment(activity string, v value) json.RawMessage {
	if v.node == nil {
		v.error("REQUIRED_FIELD", "%s requires a config", activity)
		return nil
	}

	allowed := []string{"amount", "currency", "precision", "description", "provider"}
	needsMethod := false
	needsDestination := false
	switch activity {
	case "payment.initiate", "payment.authorize":
		allowed = append(allowed, "method", "expires_in")
		needsMethod = true
	case "payment.capture":
		allowed = append(allowed, "authorization_id")
	case "payment.refund":
		allowed = append(allowed, "payment_id")
	case "payment.payout", "payment.transfer":
		allowed = append(allowed, "destination")
		needsDestination = true
	}
	o := v.object(allowed...)
	cfg := paymentConfig{}

	cfg.Currency = o.get("currency").requiredText()
	if cfg.Currency != "" && !currencyCode.MatchString(cfg.Currency) {
		o.get("currency").error("INVALID_CURRENCY", "use a three-letter uppercase ISO code")
	}

	precision := o.get("precision")
	if precision.node == nil {
		precision.error("REQUIRED_FIELD", "%s must pin the precision multiplier", activity)
	} else if p, ok := precision.integer(); ok {
		if p <= 0 || int64(p) > maxRuntimeMinor || !powerOfTen(p) {
			precision.error("INVALID_PRECISION", "precision must be a positive power of ten in the exact runtime range")
		} else {
			cfg.Precision = p
		}
	}

	// compileAmount needs the precision to produce minor units; with a missing or
	// invalid precision the diagnostic above already explains the problem.
	if cfg.Precision > 0 {
		_, minor := compileAmount(o.get("amount"), cfg.Precision)
		if minor != nil {
			cfg.AmountMinor = minor.String()
		}
	} else if o.get("amount").node == nil {
		o.get("amount").error("REQUIRED_FIELD", "%s needs a fixed decimal amount", activity)
	}

	cfg.Description = o.get("description").text()
	cfg.Provider = compileProvider(o.get("provider"))

	if needsMethod {
		method := o.get("method")
		if method.node == nil {
			method.error("REQUIRED_FIELD", "%s needs a method", activity)
		} else {
			cfg.Method = compilePaymentMethod(method)
		}
	}
	if expires := o.get("expires_in"); expires.node != nil {
		if d := duration(expires); d > 0 {
			if d%time.Second != 0 {
				expires.error("INVALID_DURATION", "expires_in must be a whole number of seconds")
			} else {
				cfg.ExpiresInSeconds = int64(d / time.Second)
			}
		}
	}

	switch activity {
	case "payment.capture":
		cfg.AuthorizationID = o.get("authorization_id").requiredNoSpaceText()
	case "payment.refund":
		cfg.PaymentID = o.get("payment_id").requiredNoSpaceText()
	}
	if needsDestination {
		destination := o.get("destination")
		if destination.node == nil {
			destination.error("REQUIRED_FIELD", "%s needs a destination", activity)
		} else {
			d := destination.object("network", "type", "value")
			cfg.Destination = &paymentDestination{
				Network: d.get("network").requiredNoSpaceText(),
				Type:    d.get("type").requiredNoSpaceText(),
				Value:   d.get("value").requiredNoSpaceText(),
			}
		}
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		v.error("INVALID_PAYMENT_CONFIG", "encode payment config: %v", err)
		return nil
	}
	return raw
}

// compileProvider keeps a provider name as written, refusing the whitespace
// that would make a registry lookup fail at run time instead of here.
func compileProvider(v value) string {
	if v.node == nil {
		return ""
	}
	text := v.text()
	if text == "" || strings.TrimSpace(text) != text {
		v.error("INVALID_PROVIDER", "expected a provider name without surrounding whitespace")
		return ""
	}
	return text
}

// compilePaymentMethod accepts the runtime's two shapes: a bare method type or
// an object carrying the instrument reference (Stripe pm_...).
func compilePaymentMethod(v value) any {
	if v.node.Kind == yaml.ScalarNode && v.node.Tag == "!!str" {
		text := v.requiredNoSpaceText()
		if text == "" {
			return nil
		}
		return text
	}
	o := v.object("type", "instrument_reference")
	spec := paymentMethodSpec{Type: o.get("type").requiredNoSpaceText()}
	if ref := o.get("instrument_reference"); ref.node != nil {
		spec.InstrumentReference = ref.text()
		if spec.InstrumentReference == "" {
			ref.error("REQUIRED_FIELD", "instrument_reference must be a non-empty string")
		}
	}
	return spec
}

// requiredNoSpaceText mirrors the runtime's requiredString: nonempty, and no
// surrounding whitespace. Without it a document could compile here and fail
// terminally inside the activity, which is exactly what offline compilation is
// supposed to prevent.
func (v value) requiredNoSpaceText() string {
	text := v.requiredText()
	if text != "" && strings.TrimSpace(text) != text {
		v.error("INVALID_VALUE", "must not have surrounding whitespace")
		return ""
	}
	return text
}

func powerOfTen(n int) bool {
	if n <= 0 {
		return false
	}
	for n%10 == 0 {
		n /= 10
	}
	return n == 1
}
