// Package tract is the client for the Tract API.
//
//	client, err := tract.New(tract.Config{APIKey: os.Getenv("TRACT_API_KEY")})
//	sale, err := client.Transactions.Create(ctx, tract.RecordTransaction{
//		PreciseAmount: tract.Cents(15000), Precision: 100, Currency: "BRL",
//		Source: "@clientes", Destination: "@caixa", Reference: "pedido-1", Description: "Venda"})
package tract

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"math/big"
	"math/rand/v2"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Hosted is where Tract runs for whoever does not run their own.
const Hosted = "https://tractledger.onrender.com"

// Config says how to reach Tract.
type Config struct {
	// APIKey is created at "Chaves de API" in the app. TRACT_API_KEY when empty.
	APIKey string
	// URL is TRACT_URL, or Hosted, when empty.
	URL string
	// MaxRetries is how many times a request is made again when the server could not take it.
	// Zero is 2, and a negative number is none.
	MaxRetries int
	// HTTPClient is one with a time limit of 60 seconds when nil.
	HTTPClient *http.Client
	// AllowInsecure lets the key travel without HTTPS to a server that is not this computer.
	AllowInsecure bool
}

// Client makes the requests of one key. It can be used by many goroutines at once.
type Client struct {
	Groups
	// Transactions can be sent again without moving the money twice.
	Transactions *SafeTransactions

	key, url string
	retries  int
	http     *http.Client
	sleep    func(ctx context.Context, d time.Duration) error
}

// Error is what the server answered when it did not do what was asked.
type Error struct {
	// Status is 0 when no answer came.
	Status int
	// Code does not change between versions, as in TXN_INSUFFICIENT_FUNDS. NETWORK is this
	// library's.
	Code    string
	Message string
	// Body is the whole answer.
	Body json.RawMessage

	cause error
	after time.Duration
}

func (e *Error) Error() string { return "tract: " + e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.cause }

// IsCode says whether an error is one of the server's, with this code.
func IsCode(err error, code string) bool {
	var known *Error
	return errors.As(err, &known) && known.Code == code
}

// New makes a client.
func New(c Config) (*Client, error) {
	key := cmp.Or(c.APIKey, os.Getenv("TRACT_API_KEY"))
	if key == "" {
		return nil, errors.New("tract: an API key is needed, in Config.APIKey or TRACT_API_KEY")
	}
	address := strings.TrimRight(cmp.Or(c.URL, os.Getenv("TRACT_URL"), Hosted), "/")
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("tract: %q is not an address", address)
	}
	host := u.Hostname()
	local := host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host).IsLoopback()
	if u.Scheme != "https" && !local && !c.AllowInsecure {
		return nil, fmt.Errorf("tract: %s is not HTTPS, and the key would be readable on the way; set AllowInsecure if that is meant", address)
	}
	client := &Client{key: key, url: address, retries: c.MaxRetries, http: c.HTTPClient, sleep: sleep}
	if client.retries == 0 {
		client.retries = 2
	}
	if client.http == nil {
		client.http = &http.Client{Timeout: time.Minute}
	}
	// The key goes to the address it was given for and to no other.
	straight := *client.http
	straight.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.http = &straight
	client.Groups = newGroups(client)
	client.Transactions = &SafeTransactions{client.Groups.Transactions}
	return client, nil
}

// File is a file to send.
type File struct {
	Name string
	Data []byte
}

type request struct {
	body, query, form any
	filters           map[string]string
	file              *File
}

func seg(id string) string { return url.PathEscape(id) }

func (c *Client) call(ctx context.Context, method, path string, r request, out any) error {
	return c.repeat(ctx, method != http.MethodPost, func() error { return c.once(ctx, method, path, r, out) })
}

// repeat tries again what failed, when that is safe.
func (c *Client) repeat(ctx context.Context, repeatable bool, once func() error) error {
	for attempt := 0; ; attempt++ {
		err := once()
		var failed *Error
		if err == nil || ctx.Err() != nil || attempt >= c.retries || !errors.As(err, &failed) || !failed.worthRepeating(repeatable) {
			return err
		}
		wait := failed.after
		if wait == 0 {
			wait = time.Duration(float64(500*time.Millisecond) * float64(int(1)<<attempt) * (0.5 + rand.Float64()/2))
		}
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// 429 and 503 say that nothing was done. After any other failure nobody knows, so only what
// can be done twice is done again.
func (e *Error) worthRepeating(repeatable bool) bool {
	return e.Status == 429 || e.Status == 503 || repeatable && e.unsure()
}

func (e *Error) unsure() bool { return slices.Contains([]int{0, 500, 502, 504}, e.Status) }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) once(ctx context.Context, method, path string, r request, out any) error {
	if slices.ContainsFunc(strings.Split(path, "/")[1:], func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return errors.New("tract: an id is empty or is not one")
	}
	var body io.Reader
	kind := ""
	switch {
	case r.file != nil:
		data, form, err := multipartOf(*r.file, r.form)
		if err != nil {
			return err
		}
		body, kind = data, form
	case r.body != nil:
		data, err := json.Marshal(r.body)
		if err != nil {
			return fmt.Errorf("tract: %w", err)
		}
		body, kind = bytes.NewReader(data), "application/json"
	}
	query := values(r.query)
	for name, value := range r.filters {
		query.Set(name, value)
	}
	address := c.url + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return fmt.Errorf("tract: %w", err)
	}
	req.Header.Set("X-Tract-Key", c.key)
	req.Header.Set("Accept", "application/json")
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return &Error{Code: "NETWORK", Message: "Tract could not be reached", cause: err}
	}
	defer func() { _ = res.Body.Close() }()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		return &Error{Code: "NETWORK", Message: "the answer stopped halfway", cause: err}
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if out == nil || len(text) == 0 {
			return nil
		}
		if err := json.Unmarshal(text, out); err != nil {
			return &Error{Status: res.StatusCode, Code: "NETWORK", Message: "the answer is not what Tract sends", Body: text, cause: err}
		}
		return nil
	}
	return failure(res, text)
}

func failure(res *http.Response, text []byte) *Error {
	var body struct {
		Error  any `json:"error"`
		Detail struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error_detail"`
	}
	_ = json.Unmarshal(text, &body) // Something in the middle may have answered.
	message, _ := body.Error.(string)
	e := &Error{Status: res.StatusCode, Body: text, Code: cmp.Or(body.Detail.Code, "HTTP_"+strconv.Itoa(res.StatusCode)),
		Message: cmp.Or(body.Detail.Message, message, http.StatusText(res.StatusCode))}
	if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds > 0 {
		e.after = time.Duration(min(seconds, 30)) * time.Second
	}
	return e
}

// values reads the fields of a query or a form that are not empty.
func values(from any) url.Values {
	out := url.Values{}
	v := reflect.ValueOf(from)
	if !v.IsValid() {
		return out
	}
	for i := range v.NumField() {
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		if f := v.Field(i); name != "-" && !f.IsZero() {
			switch value := f.Interface().(type) {
			case *time.Time:
				out.Set(name, value.Format(time.RFC3339Nano))
			case []string:
				out[name] = value
			default:
				out.Set(name, fmt.Sprint(value))
			}
		}
	}
	return out
}

func multipartOf(file File, fields any) (*bytes.Buffer, string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for name, all := range values(fields) {
		if err := w.WriteField(name, all[0]); err != nil {
			return nil, "", err
		}
	}
	part, err := w.CreateFormFile("file", file.Name)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(file.Data); err != nil {
		return nil, "", err
	}
	return &b, w.FormDataContentType(), w.Close()
}

// pages asks for one page after the other until one comes short.
func pages[T any](limit int64, ask func(limit, offset int64) ([]T, error)) iter.Seq2[T, error] {
	if limit <= 0 {
		limit = 100
	}
	return func(yield func(T, error) bool) {
		for offset := int64(0); ; offset += limit {
			page, err := ask(limit, offset)
			if err != nil {
				var none T
				yield(none, err)
				return
			}
			for _, one := range page {
				if !yield(one, nil) {
					return
				}
			}
			if int64(len(page)) < limit {
				return
			}
		}
	}
}

// SafeTransactions are transactions that can be sent again without moving the money twice.
type SafeTransactions struct{ *TransactionsService }

// Create records a transaction. The reference is yours and is taken once, so when the network
// fails on the way this sends it again, and answers with the first one if that had arrived.
func (s *SafeTransactions) Create(ctx context.Context, body RecordTransaction) (*Transaction, error) {
	var out Transaction
	unsure := false
	err := s.api.repeat(ctx, true, func() error {
		err := s.api.once(ctx, http.MethodPost, "/transactions", request{body: body}, &out)
		var failed *Error
		if !errors.As(err, &failed) {
			return err
		}
		if unsure && failed.Code == "TXN_DUPLICATE_REFERENCE" && !body.DryRun {
			first, err := s.ByReference(ctx, body.Reference)
			if err == nil {
				out = *first
			}
			return err
		}
		unsure = unsure || failed.unsure()
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Cents is an amount in minor units, for the fields that take one.
func Cents(n int64) *big.Int { return big.NewInt(n) }
