package tract

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Money reads a decimal text into minor units: Money("150.00", 100) is 15000. It takes a text
// because 0.1 + 0.2 is not 0.3 in a float64.
func Money(decimal string, precision int64) (*big.Int, error) {
	places := len(strconv.FormatInt(precision, 10)) - 1
	whole, fraction, _ := strings.Cut(decimal, ".")
	digits := func(s string) bool { return strings.Trim(s, "0123456789") == "" }
	if whole == "" || !digits(whole) || !digits(fraction) || strings.HasSuffix(decimal, ".") {
		return nil, fmt.Errorf("tract: %q is not an amount; write it as 1234.56", decimal)
	}
	if fraction = strings.TrimRight(fraction, "0"); len(fraction) > places {
		return nil, fmt.Errorf("tract: %q has more than %d decimal places", decimal, places)
	}
	minor, _ := new(big.Int).SetString(whole+fraction+strings.Repeat("0", places-len(fraction)), 10)
	return minor, nil
}

// VerifyWebhook says whether a notice of a server you run is from it and at most tolerance old, or five minutes
// when it is zero. payload is the body exactly as it came, and signature and timestamp are the
// headers X-Tract-Signature and X-Tract-Timestamp. An empty secret verifies nothing.
func VerifyWebhook(payload []byte, signature, timestamp, secret string, tolerance time.Duration) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || secret == "" || time.Since(time.Unix(seconds, 0)).Abs() > cmp.Or(tolerance, 5*time.Minute) {
		return false
	}
	given, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return hmac.Equal(given, mac.Sum(nil))
}

// VerifyEvent says whether an event sent to an address of your account is from Tract and at most
// tolerance old, or five minutes when it is zero. payload is the body exactly as it came, id,
// timestamp and signature are the headers webhook-id, webhook-timestamp and webhook-signature,
// and secret is what the address got when it was created.
func VerifyEvent(payload []byte, id, timestamp, signature, secret string, tolerance time.Duration) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || id == "" || time.Since(time.Unix(seconds, 0)).Abs() > cmp.Or(tolerance, 5*time.Minute) {
		return false
	}
	encoded, ok := strings.CutPrefix(secret, "whsec_")
	key, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil || len(key) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(payload)
	expected := []byte("v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	// There may be more than one, as when a secret is being replaced.
	believed := false
	for _, one := range strings.Split(signature, " ") {
		believed = hmac.Equal(expected, []byte(one)) || believed
	}
	return believed
}

// CheckInput is what Check compares.
type CheckInput struct {
	// Statement is what the bank says, and Sales what you sold.
	Statement, Sales File
	// Account is where the statement is from. It is created when there is none with this name.
	Account string
	// Currency is BRL and Precision 100 when empty.
	Currency  string
	Precision int64
	// AmountFormat is plain for 1234.56, br for 1.234,56 and us for 1,234.56.
	AmountFormat string
}

// Checked is what Check found.
type Checked struct {
	Run *Run
	// Findings are what does not match, the worst first.
	Findings []Finding
}

// Balanced says that everything matched.
func (c *Checked) Balanced() bool { return len(c.Findings) == 0 }

// Check compares a bank statement with your sales, and says what does not match. The same
// files twice change nothing.
func (c *Client) Check(ctx context.Context, in CheckInput) (*Checked, error) {
	in.Currency, in.Precision = cmp.Or(in.Currency, "BRL"), cmp.Or(in.Precision, 100)
	id := ""
	for s, err := range c.Sources.ListAll(ctx, SourcesListQuery{Active: "true"}) {
		if err != nil {
			return nil, err
		}
		if s.Name == in.Account && s.Kind == "file" {
			id = s.SourceID
			break
		}
	}
	if id == "" {
		made, err := c.Sources.Create(ctx, SourceRequest{Name: in.Account, Kind: "file", Currency: in.Currency, Precision: in.Precision,
			Active: true, Config: &SourceConfig{AmountFormat: in.AmountFormat}})
		if err != nil {
			return nil, err
		}
		id = made.SourceID
	}
	ingest, err := c.Sources.Upload(ctx, id, in.Statement)
	if err != nil {
		return nil, err
	}
	if _, err := c.Book.Upload(ctx, in.Sales, BookUploadForm{Currency: in.Currency, Precision: in.Precision, Label: in.Sales.Name, AmountFormat: in.AmountFormat}); err != nil {
		return nil, err
	}
	ask := RunRequest{}
	if ingest.RecordCount > 0 {
		ask.IngestID = ingest.IngestID
	}
	run, err := c.Sources.Match(ctx, id, ask)
	if err != nil {
		return nil, err
	}
	out := &Checked{Run: run}
	for f, err := range c.Runs.FindingsAll(ctx, run.RunID, RunsFindingsQuery{Status: "open"}) {
		if err != nil {
			return nil, err
		}
		out.Findings = append(out.Findings, f)
	}
	weight := map[string]int{"high": 0, "medium": 1, "low": 2}
	slices.SortStableFunc(out.Findings, func(a, b Finding) int { return weight[a.Severity] - weight[b.Severity] })
	return out, nil
}
