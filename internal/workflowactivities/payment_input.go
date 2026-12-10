package workflowactivities

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/workflow"
)

type paymentInput struct {
	amount      providers.Money
	method      providers.PaymentMethod
	description string
	expiresIn   time.Duration
	destination providers.Destination
}

type paymentInputResolver struct {
	config  map[string]json.RawMessage
	context map[string]any
}

// resolvePaymentProvider picks the provider for one activity invocation.
//
// The name comes from the node config and falls back to the run context,
// matching how amount and currency resolve: config wins over context. It runs
// before resolvePaymentInput so a malformed amount can still be classified by
// the provider the node actually names.
//
// An unreadable config cannot name a provider, so it falls back to the default
// and lets resolvePaymentInput report the real problem; the malformed-input path
// keeps classifying through Provider.Classify exactly as it did before provider
// selection existed.
func resolvePaymentProvider(registry *providers.Registry, in workflow.ActivityInput) (providers.Provider, string, error) {
	resolver, err := newPaymentInputResolver(in)
	if err != nil {
		provider, defaultErr := registry.Default()
		if defaultErr != nil {
			return nil, "", workflow.Permanent(defaultErr)
		}
		return provider, registry.DefaultName(), nil
	}

	name, err := resolver.optionalString("provider")
	if err != nil {
		return nil, "", workflow.Permanent(err)
	}
	if strings.TrimSpace(name) != name {
		return nil, "", workflow.Permanent(invalidPaymentInput("provider", "must not have surrounding whitespace"))
	}
	name = strings.ToLower(strings.TrimSpace(name))

	provider, err := registry.Resolve(name)
	if err != nil {
		return nil, "", workflow.Permanent(err)
	}
	canonical := name
	if canonical == "" {
		canonical = registry.DefaultName()
	}
	return provider, canonical, nil
}

func resolvePaymentInput(in workflow.ActivityInput) (paymentInput, error) {
	resolver, err := newPaymentInputResolver(in)
	if err != nil {
		return paymentInput{}, err
	}

	amountText, err := resolver.requiredString("amount_minor")
	if err != nil {
		return paymentInput{}, err
	}
	if !decimalInteger(amountText) {
		return paymentInput{}, invalidPaymentInput("amount_minor", "must be a base-10 integer string")
	}
	minorUnits, ok := new(big.Int).SetString(amountText, 10)
	if !ok {
		return paymentInput{}, invalidPaymentInput("amount_minor", "must be a base-10 integer string")
	}

	currency, err := resolver.requiredString("currency")
	if err != nil {
		return paymentInput{}, err
	}
	if !currencyCode(currency) {
		return paymentInput{}, invalidPaymentInput("currency", "must be a three-letter uppercase code")
	}

	precisionValue, ok, err := resolver.value("precision")
	if err != nil {
		return paymentInput{}, err
	}
	if !ok {
		return paymentInput{}, invalidPaymentInput("precision", "is required")
	}
	precision, err := parsePrecision(precisionValue)
	if err != nil {
		return paymentInput{}, invalidPaymentInput("precision", "must be a positive integer")
	}
	amount := providers.Money{MinorUnits: minorUnits, Currency: currency, Precision: precision}
	if err := amount.ValidatePositive(); err != nil {
		return paymentInput{}, err
	}

	description, err := resolver.optionalString("description")
	if err != nil {
		return paymentInput{}, err
	}
	method, err := resolver.optionalMethod()
	if err != nil {
		return paymentInput{}, err
	}
	expiresIn, err := resolver.optionalDuration("expires_in_seconds")
	if err != nil {
		return paymentInput{}, err
	}
	return paymentInput{amount: amount, method: method, description: description, expiresIn: expiresIn}, nil
}

func newPaymentInputResolver(in workflow.ActivityInput) (paymentInputResolver, error) {
	values := make(map[string]json.RawMessage)
	if len(in.Config) != 0 {
		if err := json.Unmarshal(in.Config, &values); err != nil || values == nil {
			return paymentInputResolver{}, invalidPaymentInput("config", "must be a JSON object")
		}
	}
	return paymentInputResolver{config: values, context: in.Context}, nil
}

func (r paymentInputResolver) value(key string) (any, bool, error) {
	if raw, ok := r.config[key]; ok {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, true, invalidPaymentInput(key, "has invalid JSON value")
		}
		return value, true, nil
	}
	value, ok := r.context[key]
	return value, ok, nil
}

func (r paymentInputResolver) requiredString(key string) (string, error) {
	value, ok, err := r.value(key)
	if err != nil {
		return "", err
	}
	text, isString := value.(string)
	if !ok || !isString || strings.TrimSpace(text) == "" || strings.TrimSpace(text) != text {
		return "", invalidPaymentInput(key, "must be a nonempty string without surrounding whitespace")
	}
	return text, nil
}

func (r paymentInputResolver) optionalString(key string) (string, error) {
	value, ok, err := r.value(key)
	if err != nil || !ok {
		return "", err
	}
	text, isString := value.(string)
	if !isString {
		return "", invalidPaymentInput(key, "must be a string")
	}
	return text, nil
}

func (r paymentInputResolver) optionalMethod() (providers.PaymentMethod, error) {
	value, ok, err := r.value("method")
	if err != nil || !ok {
		return providers.PaymentMethod{}, err
	}
	switch method := value.(type) {
	case string:
		if strings.TrimSpace(method) == "" || strings.TrimSpace(method) != method {
			return providers.PaymentMethod{}, invalidPaymentInput("method", "must be a nonempty string")
		}
		return providers.PaymentMethod{Type: method}, nil
	case map[string]any:
		typ, typeOK := method["type"].(string)
		if !typeOK || strings.TrimSpace(typ) == "" || strings.TrimSpace(typ) != typ {
			return providers.PaymentMethod{}, invalidPaymentInput("method.type", "must be a nonempty string")
		}
		instrument, instrumentOK := method["instrument_reference"]
		if !instrumentOK {
			return providers.PaymentMethod{Type: typ}, nil
		}
		ref, refOK := instrument.(string)
		if !refOK {
			return providers.PaymentMethod{}, invalidPaymentInput("method.instrument_reference", "must be a string")
		}
		return providers.PaymentMethod{Type: typ, InstrumentReference: ref}, nil
	default:
		return providers.PaymentMethod{}, invalidPaymentInput("method", "must be a string or object")
	}
}

func (r paymentInputResolver) requiredID(key string) (providers.ExternalID, error) {
	value, err := r.requiredString(key)
	if err != nil {
		return "", err
	}
	return providers.ExternalID(value), nil
}

func (r paymentInputResolver) requiredDestination() (providers.Destination, error) {
	value, ok, err := r.value("destination")
	if err != nil {
		return providers.Destination{}, err
	}
	if !ok {
		return providers.Destination{}, invalidPaymentInput("destination", "is required")
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return providers.Destination{}, invalidPaymentInput("destination", "must be an object")
	}
	read := func(key string) (string, error) {
		value, ok := fields[key].(string)
		if !ok || strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value {
			return "", invalidPaymentInput("destination."+key, "must be a nonempty string")
		}
		return value, nil
	}
	network, err := read("network")
	if err != nil {
		return providers.Destination{}, err
	}
	typ, err := read("type")
	if err != nil {
		return providers.Destination{}, err
	}
	valueText, err := read("value")
	if err != nil {
		return providers.Destination{}, err
	}
	return providers.Destination{Network: network, Type: typ, Value: valueText}, nil
}

func resolvePaymentDestination(in workflow.ActivityInput) (providers.Destination, error) {
	resolver, err := newPaymentInputResolver(in)
	if err != nil {
		return providers.Destination{}, err
	}
	return resolver.requiredDestination()
}

func (r paymentInputResolver) optionalDuration(key string) (time.Duration, error) {
	value, ok, err := r.value(key)
	if err != nil || !ok {
		return 0, err
	}
	seconds, err := integerValue(value)
	if err != nil || seconds < 0 || seconds > math.MaxInt64/int64(time.Second) {
		return 0, invalidPaymentInput(key, "must be a nonnegative integer number of seconds")
	}
	return time.Duration(seconds) * time.Second, nil
}

func parsePrecision(value any) (uint32, error) {
	parsed, err := integerValue(value)
	if err != nil || parsed <= 0 || parsed > math.MaxUint32 {
		return 0, fmt.Errorf("invalid precision")
	}
	return uint32(parsed), nil
}

func integerValue(value any) (int64, error) {
	switch number := value.(type) {
	case json.Number:
		return strconv.ParseInt(number.String(), 10, 64)
	case int:
		return int64(number), nil
	case int32:
		return int64(number), nil
	case int64:
		return number, nil
	case uint:
		if uint64(number) > math.MaxInt64 {
			return 0, fmt.Errorf("integer overflows int64")
		}
		return int64(number), nil
	case uint32:
		return int64(number), nil
	case uint64:
		if number > math.MaxInt64 {
			return 0, fmt.Errorf("integer overflows int64")
		}
		return int64(number), nil
	case float64:
		if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number || number < math.MinInt64 || number > math.MaxInt64 {
			return 0, fmt.Errorf("value is not an exact integer")
		}
		return int64(number), nil
	default:
		return 0, fmt.Errorf("value is not an integer")
	}
}

func decimalInteger(value string) bool {
	if value == "" {
		return false
	}
	start := 0
	if value[0] == '-' {
		start = 1
	}
	if start == len(value) {
		return false
	}
	for i := start; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func currencyCode(value string) bool {
	if len(value) != 3 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 'A' || value[i] > 'Z' {
			return false
		}
	}
	return true
}

func invalidPaymentInput(field, reason string) error {
	return &providers.InvalidRequestError{Field: field, Reason: reason}
}
