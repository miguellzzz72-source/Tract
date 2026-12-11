package asaas

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Asaas takes `value` as a decimal number ("1230.12"), not as minor units. Every
// conversion in this file goes through big.Int and strings; a float64 would
// round 1230.12 to something that is not 1230.12, and this is money.

// digitsFor returns log10(precision) for a validated power-of-ten precision.
func digitsFor(precision uint32) (int, error) {
	if precision == 0 {
		return 0, fmt.Errorf("%w: precision must be positive", providers.ErrInvalidMoney)
	}
	digits := 0
	for p := precision; p > 1; p /= 10 {
		if p%10 != 0 {
			return 0, fmt.Errorf("%w: precision must be a power of ten", providers.ErrInvalidMoney)
		}
		digits++
	}
	return digits, nil
}

// decimalString renders Money as the exact decimal literal Asaas expects.
// It never goes through float: 123012 at precision 100 renders as "1230.12".
func decimalString(money providers.Money) (string, error) {
	if err := money.Validate(); err != nil {
		return "", err
	}
	digits, err := digitsFor(money.Precision)
	if err != nil {
		return "", err
	}

	units := new(big.Int).Set(money.MinorUnits)
	negative := units.Sign() < 0
	if negative {
		units.Abs(units)
	}
	raw := units.String()
	if digits == 0 {
		if negative {
			return "-" + raw, nil
		}
		return raw, nil
	}
	for len(raw) <= digits {
		raw = "0" + raw
	}
	whole := raw[:len(raw)-digits]
	fraction := raw[len(raw)-digits:]
	out := whole + "." + fraction
	if negative {
		out = "-" + out
	}
	return out, nil
}

// decimalLiteral returns a JSON number literal, so the encoded body carries
// 1230.12 and not the string "1230.12".
func decimalLiteral(money providers.Money) (json.RawMessage, error) {
	text, err := decimalString(money)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(text), nil
}

// parseDecimal converts a decimal literal coming back from Asaas into minor
// units at the given precision. "100.5" at precision 100 becomes 10050.
func parseDecimal(number json.Number, precision uint32) (*big.Int, error) {
	text := strings.TrimSpace(number.String())
	if text == "" {
		return nil, errors.New("asaas: empty amount")
	}
	digits, err := digitsFor(precision)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(text, "-") {
		return nil, fmt.Errorf("asaas: negative amount %q", text)
	}

	whole, fraction, hasFraction := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if len(fraction) > digits {
		// More precision than the currency has: refuse rather than truncate,
		// because silently dropping a digit is how cents disappear.
		return nil, fmt.Errorf("asaas: amount %q has more than %d decimal places", text, digits)
	}
	for len(fraction) < digits {
		fraction += "0"
	}
	if !hasFraction {
		fraction = strings.Repeat("0", digits)
	}

	combined := whole + fraction
	units, ok := new(big.Int).SetString(combined, 10)
	if !ok {
		return nil, fmt.Errorf("asaas: amount %q is not a decimal number", text)
	}
	return units, nil
}

// moneyFromNumber rebuilds providers.Money from a JSON number in the payload.
func moneyFromNumber(number json.Number, currency string, precision uint32) (providers.Money, error) {
	units, err := parseDecimal(number, precision)
	if err != nil {
		return providers.Money{}, err
	}
	money := providers.Money{MinorUnits: units, Currency: currency, Precision: precision}
	if err := money.Validate(); err != nil {
		return providers.Money{}, err
	}
	return money, nil
}

// bigFromInt is a test helper kept next to the conversions it exercises.
func bigFromInt(v int64) *big.Int { return big.NewInt(v) }
