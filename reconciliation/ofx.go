package reconciliation

// OFX is the format banks actually export.
//
// It is not CSV with different punctuation. An OFX file is a tree of
// aggregates, it comes in two incompatible serializations (the SGML of version
// 1.x, where tags are not closed, and the XML of version 2.x), it carries the
// sign of a movement in the amount, and its dates are a compact
// YYYYMMDDHHMMSS[.sss][+/-hhh.zzz:Zone] form that no standard library layout
// parses. A reconciler that asks a client to convert their bank statement to
// CSV first has already lost the client who wanted to try it in two minutes.
//
// The parser below is deliberately tolerant about serialization and strict
// about money. Tags are tokenized the same way in both versions, so a file that
// mixes conventions still reads; an amount that cannot be represented exactly
// is a rejected row, never a rounded one.

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// ofxToken is one tag/value pair from either serialization.
//
// A closing tag has an empty value and a leading slash in its name. An
// aggregate opening tag has an empty value too; the parser walks into it.
type ofxToken struct {
	name  string
	value string
}

// ParseOFX reads an OFX 1.x (SGML) or OFX 2.x (XML) statement into records.
//
// It returns every transaction it could build plus one error per transaction
// it could not, for the same reason ParseCSV does: a month with three broken
// rows is a normal month, and the operator needs the other three thousand.
func ParseOFX(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, []error{fmt.Errorf("read ofx: %w", err)}
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	data = decodeOFXText(data)

	tokens := tokenizeOFX(data)
	if !hasOFXRoot(tokens) {
		return nil, []error{fmt.Errorf("not an OFX document: no <OFX> element found")}
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = 100
	}

	currency := strings.ToUpper(strings.TrimSpace(opts.Currency))
	for _, token := range tokens {
		if token.name == "CURDEF" && strings.TrimSpace(token.value) != "" {
			currency = strings.ToUpper(strings.TrimSpace(token.value))
			break
		}
	}

	var (
		records []*Record
		errs    []error
	)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].name != "STMTTRN" {
			continue
		}

		fields := make(map[string]string, 12)
		j := i + 1
		for ; j < len(tokens); j++ {
			name := tokens[j].name
			if name == "/STMTTRN" || name == "STMTTRN" {
				break
			}
			if strings.HasPrefix(name, "/") {
				continue
			}
			// The first occurrence wins. A nested PAYEE/NAME is useful; a
			// repeated leaf is malformed, and keeping the first is the only
			// deterministic reading.
			if _, seen := fields[name]; !seen {
				fields[name] = tokens[j].value
			}
		}
		// An SGML export may leave the aggregate unclosed: the inner loop then
		// stopped on the *next* <STMTTRN>. Step back one token so the outer
		// loop's i++ lands on it and parses that transaction instead of
		// silently skipping every other one.
		if j < len(tokens) && tokens[j].name == "STMTTRN" {
			i = j - 1
		} else {
			i = j
		}

		// Some exports surface an opening/closing balance as a STMTTRN row.
		description := ofxDescription(fields)
		if isBalanceSummary(description) || isEmptyBalance(description, fields["TRNAMT"]) {
			continue
		}

		rec, err := buildOFXRecord(fields, opts, currency, precision)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		records = append(records, rec)
	}

	numberRepeats(records)
	return records, errs
}

// buildOFXRecord turns one STMTTRN aggregate into a normalized record.
func buildOFXRecord(fields map[string]string, opts ParseOptions, currency string, precision int) (*Record, error) {
	rawAmount := strings.TrimSpace(fields["TRNAMT"])
	if rawAmount == "" {
		return nil, fmt.Errorf("transaction %s: %w: TRNAMT is required", ofxIdentity(fields), ErrEmptyValue)
	}

	amount, amountErr := parseOFXAmount(rawAmount, precision, opts.AmountFormat)
	var mismatch *AmountFormatError
	if errors.As(amountErr, &mismatch) {
		// Ahead of a bad date, for the reason buildRecord gives.
		return nil, fmt.Errorf("transaction %s: %w", ofxIdentity(fields), amountErr)
	}

	rawDate := strings.TrimSpace(fields["DTPOSTED"])
	if rawDate == "" {
		rawDate = strings.TrimSpace(fields["DTUSER"])
	}
	if rawDate == "" {
		rawDate = strings.TrimSpace(fields["DTAVAIL"])
	}
	if rawDate == "" {
		return nil, fmt.Errorf("transaction %s: %w: DTPOSTED is required", ofxIdentity(fields), ErrEmptyValue)
	}
	occurredAt, err := parseOFXDate(rawDate)
	if err != nil {
		return nil, fmt.Errorf("transaction %s: %w", ofxIdentity(fields), err)
	}

	if amountErr != nil {
		return nil, fmt.Errorf("transaction %s: %w", ofxIdentity(fields), amountErr)
	}

	// OFX requires a signed TRNAMT, but real bank exports often send a positive
	// magnitude and put the direction in TRNTYPE. Applying the type only to a
	// non-negative amount is what keeps a file that already signed the value
	// from being negated twice.
	if amount.Sign() >= 0 {
		switch ofxDirection(fields["TRNTYPE"]) {
		case -1:
			amount = new(big.Int).Neg(new(big.Int).Abs(amount))
		}
	}

	reference := strings.TrimSpace(fields["REFNUM"])
	if reference == "" {
		reference = strings.TrimSpace(fields["CHECKNUM"])
	}

	description := ofxDescription(fields)
	externalID := strings.TrimSpace(fields["FITID"])
	derived := externalID == ""
	if derived {
		externalID = DeriveExternalID(reference, amount, occurredAt, description)
	}

	return &Record{
		IngestID:    opts.IngestID,
		SourceID:    opts.SourceID,
		ExternalID:  externalID,
		Reference:   reference,
		Amount:      amount,
		Precision:   precision,
		Currency:    currency,
		Description: description,
		OccurredAt:  occurredAt.UTC(),
		derivedID:   derived,
	}, nil
}

// ofxIdentity names a transaction in a row error even when FITID is missing.
func ofxIdentity(fields map[string]string) string {
	if id := strings.TrimSpace(fields["FITID"]); id != "" {
		return id
	}
	if ref := strings.TrimSpace(fields["REFNUM"]); ref != "" {
		return "ref " + ref
	}
	return "(no FITID)"
}

// parseOFXAmount reads a signed decimal. The OFX specification declares a dot
// decimal mark, but some Brazilian exports write a comma or thousands grouping.
// The specification's plain form is always tried first: a source configured for
// br CSV exports must not turn an OFX value of 10.00 into ten thousand. A
// declared format and the comma fallback only run when the plain reading is not
// representable at the requested precision, so they cannot override an
// unambiguous OFX value. A value that fits neither the specification nor a
// declared br or us is refused under the declared name.
func parseOFXAmount(raw string, precision int, format string) (*big.Int, error) {
	amount, err := ParseAmount(raw, precision, FormatPlain)
	if err == nil {
		return amount, nil
	}
	if declared := strings.ToLower(strings.TrimSpace(format)); declared == FormatBR || declared == FormatUS {
		declaredAmount, derr := ParseAmount(raw, precision, declared)
		if derr == nil {
			return declaredAmount, nil
		}
		var mismatch *AmountFormatError
		if errors.As(err, &mismatch) {
			return nil, derr
		}
		return nil, err
	}
	if strings.Contains(raw, ",") {
		if fallback, berr := ParseAmount(raw, precision, FormatBR); berr == nil {
			return fallback, nil
		}
	}
	return nil, err
}

// ofxDirection maps TRNTYPE to a sign. Unknown and transfer types return 0:
// a transfer can move in either direction, and guessing it is how a debit
// becomes a credit.
func ofxDirection(raw string) int {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBIT", "FEE", "SRVCHG", "ATM", "POS", "CHECK", "PAYMENT", "CASH",
		"DIRECTDEBIT", "REPEATPMT":
		return -1
	case "CREDIT", "INT", "DIV", "DEP", "DIRECTDEP":
		return 1
	default:
		return 0
	}
}

// ofxDescription joins the pieces a bank uses to describe a movement, without
// repeating the same string twice.
func ofxDescription(fields map[string]string) string {
	parts := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, name := range []string{"MEMO", "NAME", "PAYEE", "EXTDNAME"} {
		value := strings.TrimSpace(fields[name])
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		parts = append(parts, value)
	}
	if len(parts) == 0 {
		return "OFX"
	}
	return strings.Join(parts, " · ")
}

// parseOFXDate reads the OFX date form, including its optional time zone.
//
// The zone is part of the value, not the deployment: a statement exported in
// São Paulo and parsed on a server in UTC must keep the day the bank wrote.
func parseOFXDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: date is empty", ErrEmptyValue)
	}

	location := time.UTC
	if open := strings.IndexByte(s, '['); open >= 0 {
		if close := strings.IndexByte(s[open:], ']'); close >= 0 {
			location = ofxLocation(s[open+1 : open+close])
			s = s[:open]
		}
	}

	// Milliseconds are not part of the identity of a statement day.
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		s = s[:dot]
	}

	digits := make([]byte, 0, 14)
	for i := 0; i < len(s) && len(digits) < 14; i++ {
		if s[i] >= '0' && s[i] <= '9' {
			digits = append(digits, s[i])
		}
	}

	switch len(digits) {
	case 8:
		return time.ParseInLocation("20060102", string(digits), location)
	case 14:
		return time.ParseInLocation("20060102150405", string(digits), location)
	default:
		return time.Time{}, fmt.Errorf("%w: %q is not an OFX date", ErrEmptyValue, raw)
	}
}

// ofxLocation turns "[+/-hhh.zzz:Name]" into a fixed zone.
//
// A fixed zone is deliberate: the offset is a property of the file, and
// looking it up in tzdata would make the parse depend on a database that a
// container may not have.
func ofxLocation(spec string) *time.Location {
	spec = strings.TrimSpace(spec)
	name := "OFX"
	if colon := strings.IndexByte(spec, ':'); colon >= 0 {
		if zone := strings.TrimSpace(spec[colon+1:]); zone != "" {
			name = zone
		}
		spec = spec[:colon]
	}
	spec = strings.TrimSpace(spec)

	sign := 1
	switch {
	case strings.HasPrefix(spec, "-"):
		sign = -1
		spec = spec[1:]
	case strings.HasPrefix(spec, "+"):
		spec = spec[1:]
	}

	seconds := 0
	if strings.Contains(spec, ".") {
		hours, err := strconv.ParseFloat(spec, 64)
		if err == nil {
			seconds = int(hours * 3600)
		}
	} else if len(spec) > 2 {
		// Some exporters write HHMM ("0300") instead of hours ("3").
		if value, err := strconv.Atoi(spec); err == nil {
			seconds = (value/100)*3600 + (value%100)*60
		}
	} else if value, err := strconv.Atoi(spec); err == nil {
		seconds = value * 3600
	}

	return time.FixedZone(name, sign*seconds)
}

// tokenizeOFX turns both serializations into one token stream.
//
// The SGML form writes <TRNAMT>-10.00 and no closing tag; the XML form writes
// <TRNAMT>-10.00</TRNAMT>. Reading the value between the end of a tag and the
// next '<' works for both. Declarations and comments are skipped.
func tokenizeOFX(data []byte) []ofxToken {
	var tokens []ofxToken
	for i := 0; i < len(data); {
		open := bytes.IndexByte(data[i:], '<')
		if open < 0 {
			break
		}
		i += open

		// Processing instructions and comments are not elements.
		if i+1 < len(data) && (data[i+1] == '?' || data[i+1] == '!') {
			end := bytes.IndexByte(data[i:], '>')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}

		nameEnd := i + 1
		for nameEnd < len(data) && data[nameEnd] != '>' && !isOFXSpace(data[nameEnd]) {
			nameEnd++
		}
		name := normalizeOFXTag(string(data[i+1 : nameEnd]))

		// Skip attributes, if any.
		tagEnd := bytes.IndexByte(data[nameEnd:], '>')
		if tagEnd < 0 {
			break
		}
		tagEnd += nameEnd
		selfClosing := tagEnd > i && data[tagEnd-1] == '/'

		if strings.HasPrefix(name, "/") {
			tokens = append(tokens, ofxToken{name: name})
			i = tagEnd + 1
			continue
		}
		if selfClosing {
			tokens = append(tokens, ofxToken{name: name})
			i = tagEnd + 1
			continue
		}

		next := bytes.IndexByte(data[tagEnd+1:], '<')
		var value string
		if next < 0 {
			value = string(data[tagEnd+1:])
			i = len(data)
		} else {
			value = string(data[tagEnd+1 : tagEnd+1+next])
			i = tagEnd + 1 + next
		}
		tokens = append(tokens, ofxToken{
			name:  name,
			value: html.UnescapeString(strings.TrimSpace(value)),
		})
	}
	return tokens
}

// normalizeOFXTag uppercases a tag and drops an XML namespace prefix. OFX 2.x
// does not require a namespace, but some exporters add one anyway.
func normalizeOFXTag(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	closing := strings.HasPrefix(name, "/")
	name = strings.TrimPrefix(name, "/")
	if colon := strings.IndexByte(name, ':'); colon >= 0 {
		name = name[colon+1:]
	}
	if closing {
		return "/" + name
	}
	return name
}

func hasOFXRoot(tokens []ofxToken) bool {
	for _, token := range tokens {
		if token.name == "OFX" {
			return true
		}
	}
	return false
}

func isOFXSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// decodeOFXText repairs the encoding of a file that is not UTF-8.
//
// OFX 1.x is routinely exported as Windows-1252 with a CHARSET:1252 header.
// Go strings can carry those bytes, but every later step — JSON, HTML, a
// finding's explanation — would render them as replacement characters. The
// decode happens here, once, through the same helper CSV uses.
func decodeOFXText(data []byte) []byte {
	return decodeStatementText(data)
}
