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
	"io"
	"strings"
)

// maxFormatSamples bounds how many rows detection reads. The convention of a
// file is visible in the first handful of amounts; scanning a 200k-row statement
// to decide would be waste.
const maxFormatSamples = 500

// DetectAmountFormat inspects a statement payload and returns the best separator
// convention for its amount column: plain, br or us.
func DetectAmountFormat(format string, data []byte, opts ParseOptions) string {
	precision := opts.Precision
	if precision <= 0 {
		precision = 100
	}

	var samples []string
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv", "":
		samples = csvAmountSamples(data, opts.FieldMap)
	case "json":
		samples = jsonAmountSamples(data, opts.FieldMap, opts.RecordsPath)
	case "ofx":
		samples = ofxAmountSamples(data)
	}
	return inferAmountFormat(samples, precision)
}

func csvAmountSamples(data []byte, fieldMap map[string]string) []string {
	raw := decodeStatementText(data)
	choice, err := findCSVHeader(raw, fieldMap)
	if err != nil {
		return nil
	}
	index := mapCSVHeader(choice.header, fieldMap)
	amountIdx, ok := index[FieldAmount]
	if !ok {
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
		if allCellsEmpty(line) || amountIdx >= len(line) {
			continue
		}
		if value := strings.TrimSpace(line[amountIdx]); value != "" {
			samples = append(samples, value)
		}
	}
	return samples
}

func jsonAmountSamples(data []byte, fieldMap map[string]string, recordsPath string) []string {
	decoder := json.NewDecoder(bytes.NewReader(data))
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
func inferAmountFormat(samples []string, precision int) string {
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
		return FormatPlain
	}

	heuristic := inferFormatFromSeparators(cleaned)
	if countAmountErrors(cleaned, precision, heuristic) == 0 {
		return heuristic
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
	return best
}

func inferFormatFromSeparators(samples []string) string {
	var brVotes, usVotes, plainVotes int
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
				usVotes++
			} else {
				brVotes++
			}
		case hasDot:
			if dotIsThousands(sample) {
				brVotes++
			} else {
				plainVotes++
			}
		default:
			plainVotes++
		}
	}
	switch {
	case brVotes > usVotes && brVotes > plainVotes:
		return FormatBR
	case usVotes > plainVotes && usVotes >= brVotes:
		return FormatUS
	default:
		return FormatPlain
	}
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
