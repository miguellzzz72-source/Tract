package reconciliation

// Automatic separator detection for the local CLI.
//
// The module itself never guesses a separator: a source declares plain, br or
// us so that "1.500" cannot silently mean fifteen hundred in one deployment and
// one and a half in another. The local command is the one place where there is
// nobody to ask, so it looks at the amount column first and picks the convention
// the file itself is written in. A caller who knows better can always pass
// --amount-format.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	// ErrAmountFormatAmbiguous is returned when the samples alone cannot decide
	// between a decimal mark and a thousands separator: at precisions that allow
	// three or more decimal places, "1.234" is both a valid plain decimal and a
	// valid BR thousand. Guessing would be the factor-of-a-thousand error the
	// rest of the module refuses to make, so the caller must declare the format.
	ErrAmountFormatAmbiguous = errors.New("amount format is ambiguous at this precision")
)

// maxFormatSamples bounds how many rows detection reads. The convention of a
// file is visible in the first handful of amounts; scanning a 200k-row statement
// to decide would be waste.
const maxFormatSamples = 500

// DetectAmountFormat inspects a statement payload and returns the best separator
// convention for its amount column, or its credit and debit pair: plain, br or us.
//
// It returns ErrAmountFormatAmbiguous when the samples admit two opposite
// readings (see ErrAmountFormatAmbiguous). OFX is exempt from that error: the
// specification fixes the dot as its decimal mark, so the plain reading is the
// specified one when a non-conforming export leaves the samples ambiguous.
func DetectAmountFormat(format string, data []byte, opts ParseOptions) (string, error) {
	precision := opts.Precision
	if precision <= 0 {
		precision = 100
	}

	kind := strings.ToLower(strings.TrimSpace(format))
	var samples []string
	switch kind {
	case "csv", "":
		samples = csvAmountSamples(data, opts.FieldMap)
	case "json":
		samples = jsonAmountSamples(data, opts.FieldMap, opts.RecordsPath)
	case "ofx":
		samples = ofxAmountSamples(data)
	}
	detected, err := inferAmountFormat(samples, precision)
	if errors.Is(err, ErrAmountFormatAmbiguous) && kind == "ofx" {
		return FormatPlain, nil
	}
	return detected, err
}

func csvAmountSamples(data []byte, fieldMap map[string]string) []string {
	raw := decodeStatementText(data)
	choice, err := findCSVHeader(raw, fieldMap)
	if err != nil {
		return nil
	}
	columns := amountColumns(choice.header, fieldMap)
	if len(columns) == 0 {
		return nil
	}

	reader := csv.NewReader(bytes.NewReader(raw[choice.offset:]))
	reader.Comma = choice.delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	if _, err := reader.Read(); err != nil {
		return nil
	}

	var samples []string
	for len(samples) < maxFormatSamples {
		line, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		for _, i := range columns {
			if i >= len(line) {
				continue
			}
			if value := strings.TrimSpace(line[i]); value != "" {
				samples = append(samples, value)
			}
		}
	}
	return samples
}

func jsonAmountSamples(data []byte, fieldMap map[string]string, recordsPath string) []string {
	// Exports that detection recognises as JSON through a BOM or UTF-16 must be
	// decoded the same way ParseJSON decodes them, or this decoder sees only
	// garbage and returns no samples.
	decoder := json.NewDecoder(bytes.NewReader(decodeStatementText(data)))
	decoder.UseNumber()
	var payload any
	if err := decoder.Decode(&payload); err != nil {
		return nil
	}
	items, err := locateRecords(payload, recordsPath)
	if err != nil {
		return nil
	}
	path := fieldPath(FieldAmount, fieldMap)

	var samples []string
	for _, item := range items {
		if len(samples) >= maxFormatSamples {
			break
		}
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if value, ok := lookupJSON(obj, path); ok && strings.TrimSpace(value) != "" {
			samples = append(samples, value)
		}
	}
	return samples
}

func ofxAmountSamples(data []byte) []string {
	tokens := tokenizeOFX(decodeOFXText(data))
	var samples []string
	for _, token := range tokens {
		if len(samples) >= maxFormatSamples {
			break
		}
		if token.name == "TRNAMT" && strings.TrimSpace(token.value) != "" {
			samples = append(samples, token.value)
		}
	}
	return samples
}

// inferAmountFormat votes on each sample's separator style and verifies the
// winner actually parses at the requested precision. If it does not, the
// candidate with the fewest rejected amounts wins.
func inferAmountFormat(samples []string, precision int) (string, error) {
	cleaned := make([]string, 0, len(samples))
	for _, sample := range samples {
		s := strings.TrimSpace(sanitizeNumeric(sample))
		s = strings.Trim(s, "()")
		for len(s) > 0 && (s[0] == '-' || s[0] == '+') {
			s = s[1:]
		}
		if s == "" {
			continue
		}
		cleaned = append(cleaned, s)
	}
	if len(cleaned) == 0 {
		return FormatPlain, nil
	}

	heuristic, ambiguous := inferFormatFromSeparators(cleaned, precision)
	if ambiguous {
		return "", fmt.Errorf("%w: at precision %d a value like 1.234 can be 1.234 or 1234; declare amount_format as plain, br or us",
			ErrAmountFormatAmbiguous, precision)
	}
	if countAmountErrors(cleaned, precision, heuristic) == 0 {
		return heuristic, nil
	}

	best := heuristic
	bestErrors := countAmountErrors(cleaned, precision, best)
	for _, candidate := range []string{FormatPlain, FormatUS, FormatBR} {
		if candidate == heuristic {
			continue
		}
		if errs := countAmountErrors(cleaned, precision, candidate); errs < bestErrors {
			best, bestErrors = candidate, errs
		}
	}
	return best, nil
}

// inferFormatFromSeparators returns the format the samples' separator shapes
// point to, or ambiguous=true when the only evidence is a single separator
// followed by three digits at a precision that allows three decimal places:
// "1,234" and "1.234" are then valid under two opposite conventions at once.
// Samples with both separators, multiple thousands groups, or a different
// number of trailing digits remain decisive.
func inferFormatFromSeparators(samples []string, precision int) (string, bool) {
	decimals := decimalPlaces(precision)
	var brVotes, usVotes, plainVotes, ambiguous int
	for _, sample := range samples {
		hasComma := strings.Contains(sample, ",")
		hasDot := strings.Contains(sample, ".")
		switch {
		case hasComma && hasDot:
			if strings.LastIndex(sample, ",") > strings.LastIndex(sample, ".") {
				brVotes++
			} else {
				usVotes++
			}
		case hasComma:
			if commaIsThousands(sample) {
				if decimals >= 3 && strings.Count(sample, ",") == 1 {
					ambiguous++
				} else {
					usVotes++
				}
			} else {
				brVotes++
			}
		case hasDot:
			if dotIsThousands(sample) {
				if decimals >= 3 && strings.Count(sample, ".") == 1 {
					ambiguous++
				} else {
					brVotes++
				}
			} else {
				plainVotes++
			}
		default:
			plainVotes++
		}
	}
	if ambiguous > 0 && brVotes == 0 && usVotes == 0 {
		return "", true
	}
	switch {
	case brVotes > usVotes && brVotes > plainVotes:
		return FormatBR, false
	case usVotes > plainVotes && usVotes >= brVotes:
		return FormatUS, false
	default:
		return FormatPlain, false
	}
}

// decimalPlaces is how many decimal digits a power-of-ten precision allows.
func decimalPlaces(precision int) int {
	places := 0
	for p := precision; p > 1 && p%10 == 0; p /= 10 {
		places++
	}
	return places
}

// commaIsThousands reports whether the comma only groups three-digit thousands
// groups, as in "1,234" or "1,234,567".
func commaIsThousands(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) < 2 || len(parts[0]) < 1 || len(parts[0]) > 3 {
		return false
	}
	for _, part := range parts[1:] {
		if len(part) != 3 {
			return false
		}
	}
	return true
}

// dotIsThousands reports whether the dot groups three-digit thousands groups,
// as in "1.500" or "1.234.567".
func dotIsThousands(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts[0]) < 1 || len(parts[0]) > 3 {
		return false
	}
	for _, part := range parts[1:] {
		if len(part) != 3 {
			return false
		}
	}
	return true
}

func countAmountErrors(samples []string, precision int, format string) int {
	errs := 0
	for _, sample := range samples {
		if _, err := ParseAmount(sample, precision, format); err != nil {
			errs++
		}
	}
	return errs
}
