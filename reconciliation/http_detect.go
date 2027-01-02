package reconciliation

// Reading an API nobody described.
//
// Everything here is a suggestion for a person to confirm, drawn from names and from values.
// It never decides the two things a wrong guess would ruin in silence: whether 12990 is 129.90,
// and which kinds of movement take money out. Those are asked.

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// FieldFound is one value of the records of an API, by its path.
type FieldFound struct {
	Path string `json:"path"`
	// Sample is the first value that is not empty, and Values all of them when they are few.
	Sample string   `json:"sample"`
	Values []string `json:"values,omitempty"`
	// Repeats says that two records have the same value, so it cannot be their identifier.
	Repeats bool `json:"repeats"`

	all []string
}

// ListFound is a list of objects in an answer.
type ListFound struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

const (
	detectDepth  = 4
	detectRows   = 200
	detectValues = 12
	sampleLength = 120
)

// apiNames are what payment APIs call each field, the best first. The day the money moved
// comes before the day the charge was created.
var apiNames = map[string][]string{
	FieldDate: {
		"paid_at", "settled_at", "credited_at", "payment_date", "credit_date", "settlement_date", "data_pagamento",
		"data_credito", "data_liquidacao", "posted_at", "booking_date", "completed_at", "date_approved", "approved_at",
		"confirmed_date", "effective_date", "available_on", "occurred_at", "transaction_date", "date", "data", "created_at", "date_created",
		"created", "data_criacao", "timestamp", "updated_at",
	},
	FieldAmount: {
		"amount", "valor", "value", "gross_amount", "amount_cents", "amount_in_cents", "valor_centavos", "valor_em_centavos",
		"transaction_amount", "total_amount", "valor_bruto", "valor_total", "total", "price", "net_amount", "valor_liquido", "net",
	},
	FieldExternalID: {"id", "transaction_id", "payment_id", "uuid", "external_id", "txid", "end_to_end_id", "e2e_id", "nsu", "codigo", "code", "key"},
	FieldReference: {
		"external_reference", "reference", "referencia", "reference_id", "order_id", "order_number", "merchant_order_id", "pedido",
		"numero_pedido", "id_pedido", "invoice_id", "invoice_number", "charge_id", "document_number", "numero_documento", "order", "invoice", "code", "codigo", "txid", "end_to_end_id",
	},
	FieldDescription: {"description", "descricao", "memo", "title", "historico", "statement_descriptor", "details", "observacao", "note", "payer_name", "customer_name", "name", "nome"},
	FieldDirection:   {"direction", "credit_debit", "debit_credit", "natureza", "operation_type", "transaction_type", "movement_type", "tipo", "type", "operation", "kind", "category"},
	FieldCurrency:    {"currency", "currency_id", "currency_code", "moeda"},
}

// snake writes createdAt and Created-At as created_at.
func snake(name string) string {
	var b strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])) {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return normalizeHeader(b.String())
}

// listsIn finds the lists of objects of an answer, the longest first.
func listsIn(payload any) []ListFound {
	var found []ListFound
	var walk func(value any, path string, depth int)
	walk = func(value any, path string, depth int) {
		switch v := value.(type) {
		case []any:
			if len(v) > 0 {
				if _, ok := v[0].(map[string]any); !ok {
					return
				}
			}
			found = append(found, ListFound{path, len(v)})
		case map[string]any:
			if depth == 0 {
				return
			}
			for name, inner := range v {
				if !strings.Contains(name, ".") {
					walk(inner, strings.TrimPrefix(path+"."+name, "."), depth-1)
				}
			}
		}
	}
	walk(payload, "", detectDepth)
	slices.SortFunc(found, func(a, b ListFound) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Path, b.Path)
	})
	return found
}

// fieldsIn lists the values of the first records, in the order of their names.
func fieldsIn(items []any) []FieldFound {
	byPath := map[string]*FieldFound{}
	var walk func(obj map[string]any, prefix string, depth int)
	walk = func(obj map[string]any, prefix string, depth int) {
		for name, value := range obj {
			if strings.Contains(name, ".") {
				continue // A path could not say where it is.
			}
			path := prefix + name
			if inner, ok := value.(map[string]any); ok {
				if depth > 1 {
					walk(inner, path+".", depth-1)
				}
				continue
			}
			text, ok := lookupJSON(obj, name)
			if !ok {
				continue
			}
			f := byPath[path]
			if f == nil {
				f = &FieldFound{Path: path}
				byPath[path] = f
			}
			if text = strings.TrimSpace(text); text != "" {
				f.all = append(f.all, text)
			}
		}
	}
	for _, item := range items[:min(len(items), detectRows)] {
		if obj, ok := item.(map[string]any); ok {
			walk(obj, "", detectDepth)
		}
	}
	out := make([]FieldFound, 0, len(byPath))
	for _, f := range byPath {
		if len(f.all) == 0 {
			continue
		}
		f.Sample = shorten(f.all[0])
		distinct := slices.Compact(slices.Sorted(slices.Values(f.all)))
		f.Repeats = len(distinct) < len(f.all)
		if len(distinct) <= detectValues {
			for _, v := range distinct {
				f.Values = append(f.Values, shorten(v))
			}
		}
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b FieldFound) int { return strings.Compare(a.Path, b.Path) })
	return out
}

func shorten(text string) string {
	if runes := []rune(text); len(runes) > sampleLength {
		return string(runes[:sampleLength])
	}
	return text
}

// suggestFields matches the fields of an API to ours by name, and only where every value fits.
func suggestFields(fields []FieldFound) map[string]string {
	out, used := map[string]string{}, map[string]bool{}
	fits := map[string]func(FieldFound) bool{
		FieldDate: func(f FieldFound) bool {
			return allOf(f.all, func(v string) bool { _, err := ParseTime(v); return err == nil })
		},
		FieldAmount:     func(f FieldFound) bool { return allOf(f.all, func(v string) bool { return amountFormatOf(v) != "" }) },
		FieldExternalID: func(f FieldFound) bool { return !f.Repeats },
		FieldDirection: func(f FieldFound) bool {
			return len(f.Values) > 0 && len(f.Values) < len(f.all) || allOf(f.Values, isDebitCredit)
		},
		FieldCurrency: func(f FieldFound) bool { return allOf(f.all, func(v string) bool { return len(v) == 3 }) },
	}
	for _, field := range []string{FieldDate, FieldAmount, FieldExternalID, FieldReference, FieldDescription, FieldDirection, FieldCurrency} {
		best, score := "", 0
		names := slices.Concat(apiNames[field], fieldAliases[field])
		for _, f := range fields {
			if used[f.Path] || (fits[field] != nil && !fits[field](f)) {
				continue
			}
			parts := strings.Split(f.Path, ".")
			rank := slices.Index(names, snake(parts[len(parts)-1]))
			if whole := slices.Index(names, snake(strings.Join(parts, "_"))); whole >= 0 && (rank < 0 || whole < rank) {
				rank = whole
			}
			if rank < 0 {
				continue
			}
			// The top level describes the record. Deeper, an id is the customer's.
			if s := 1000 - rank - 100*(len(parts)-1); s > score {
				best, score = f.Path, s
			}
		}
		if field == FieldExternalID && strings.Contains(best, ".") {
			best = ""
		}
		if best != "" {
			out[field], used[best] = best, true
		}
	}
	return out
}

func allOf(values []string, ok func(string) bool) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(v string) bool { return !ok(v) })
}

var (
	wholeAmount = regexp.MustCompile(`^[-+]?\d+$`)
	plainAmount = regexp.MustCompile(`^[-+]?\d+\.\d+$`)
	brAmount    = regexp.MustCompile(`^[-+]?(\d{1,3}(\.\d{3})+|\d+),\d{1,2}$`)
	usAmount    = regexp.MustCompile(`^[-+]?\d{1,3}(,\d{3})+(\.\d{1,2})?$`)
)

// amountFormatOf is the format one value shows by itself, and whole when it shows none.
func amountFormatOf(value string) string {
	switch s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "R$")); {
	case wholeAmount.MatchString(s):
		return "whole"
	case plainAmount.MatchString(s):
		return FormatPlain
	case brAmount.MatchString(s):
		return FormatBR
	case usAmount.MatchString(s):
		return FormatUS
	}
	return ""
}

// suggestAmount says how the amounts are written. Without a single decimal it cannot be known
// whether they are cents, and unsure asks.
func suggestAmount(f FieldFound) (format string, unsure bool) {
	for _, v := range f.all {
		if found := amountFormatOf(v); found != "whole" && found != "" {
			return found, false
		}
	}
	name := snake(f.Path)
	return FormatMinor, !strings.Contains(name, "cent")
}

var outgoingWords = regexp.MustCompile(`(refund|revers|chargeback|dispute|fee|debit|withdraw|payout|transfer_out|expense|outflow|estorn|devol|reembols|tarifa|taxa|saque|saida|debito|pagamento_efetuado)`)

// suggestOutgoing picks the kinds that sound like money out. None when the values already say
// it in words buildRecord knows, or when the amounts carry a sign.
func suggestOutgoing(direction, amount FieldFound) []string {
	known := func(v string) bool { v = strings.ToLower(v); return debitMarkers[v] || creditMarkers[v] }
	if allOf(direction.all, known) || slices.ContainsFunc(amount.all, func(v string) bool { return strings.HasPrefix(v, "-") }) {
		return nil
	}
	var out []string
	for _, v := range direction.Values {
		if outgoingWords.MatchString(foldText(v)) {
			out = append(out, v)
		}
	}
	return out
}

var (
	cursorNames = []string{"next_cursor", "nextcursor", "next_page_token", "nextpagetoken", "next_token", "cursor_next", "end_cursor", "next"}
	linkNames   = []string{"next", "next_url", "next_page_url", "next_page", "href"}
	// What an answer calls the place it is at is usually what it wants to be asked with.
	pageNames   = []string{"page", "pagina", "page_number", "current_page", "pagina_atual", "numero_pagina"}
	offsetNames = []string{"offset", "skip", "start_at", "startat"}
	totalNames  = []string{"total", "total_count", "total_records", "total_items", "total_results", "total_elements", "total_registros", "total_de_registros", "quantidade_total"}
	periodFrom  = regexp.MustCompile(`(^|_)(from|start|since|after|begin|inicio|inicial|de|ge|gte|min)(_|$)`)
)

// suggestPages reads in the answer how the next page is asked for. What it says is checked by
// asking for it before anybody is told.
func suggestPages(payload any, link string, query url.Values) []PageConfig {
	if link != "" {
		return []PageConfig{{By: PageByLink}}
	}
	var out []PageConfig
	for _, name := range []string{"page", "pagina", "page_number", "pageNumber"} {
		if query.Has(name) {
			out = append(out, PageConfig{By: PageByNumber, Param: name})
		}
	}
	if query.Has("offset") {
		out = append(out, PageConfig{By: PageByOffset, Param: "offset"})
	}
	if body, ok := payload.(map[string]any); ok {
		var walk func(obj map[string]any, prefix string, depth int)
		walk = func(obj map[string]any, prefix string, depth int) {
			for _, name := range slices.Sorted(maps.Keys(obj)) {
				value := obj[name]
				if inner, ok := value.(map[string]any); ok && depth > 1 {
					walk(inner, prefix+name+".", depth-1)
					continue
				}
				key := snake(name)
				if _, ok := value.(json.Number); ok && slices.Contains(pageNames, key) {
					out = append(out, PageConfig{By: PageByNumber, Param: askedAs(name)})
				} else if ok && slices.Contains(offsetNames, key) {
					out = append(out, PageConfig{By: PageByOffset, Param: name})
				}
				text, _ := value.(string)
				if text == "" {
					continue
				}
				if strings.HasPrefix(text, "http") || strings.HasPrefix(text, "/") || strings.HasPrefix(text, "?") {
					if slices.Contains(linkNames, key) && (key != "href" || strings.Contains(snake(prefix), "next")) {
						out = append([]PageConfig{{By: PageByLink, Next: prefix + name}}, out...)
					}
				} else if slices.Contains(cursorNames, key) {
					for _, param := range []string{"cursor", "starting_after", "page_token", name} {
						out = append(out, PageConfig{By: PageByCursor, Param: param, Next: prefix + name})
					}
				}
			}
		}
		walk(body, "", 3)
	}
	out = append(out, PageConfig{By: PageByNumber, Param: "page"}, PageConfig{By: PageByOffset, Param: "offset"})
	var distinct []PageConfig
	for _, p := range out {
		if !slices.Contains(distinct, p) {
			distinct = append(distinct, p)
		}
	}
	return distinct[:min(len(distinct), 4)]
}

// askedAs is the parameter behind a name of the answer: currentPage is asked for as page.
func askedAs(name string) string {
	switch snake(name) {
	case "current_page":
		return "page"
	case "pagina_atual", "numero_pagina":
		return "pagina"
	}
	return name
}

// totalIn is how many records the answer says there are, and 0 when it does not say.
func totalIn(payload any) int {
	total := 0
	var walk func(value any, depth int)
	walk = func(value any, depth int) {
		obj, _ := value.(map[string]any)
		for name, inner := range obj {
			if n, ok := inner.(json.Number); ok && slices.Contains(totalNames, snake(name)) {
				if v, err := n.Int64(); err == nil && v > int64(total) && v < 1<<31 {
					total = int(v)
				}
			} else if depth > 1 {
				walk(inner, depth-1)
			}
		}
	}
	walk(payload, 3)
	return total
}

// suggestPeriod finds the dates somebody left in the address when copying it from the
// documentation: they are the days of a pull.
func suggestPeriod(query url.Values) *PeriodConfig {
	type dated struct {
		name, format string
		at           time.Time
	}
	var found []dated
	for name := range query {
		value := query.Get(name)
		format := ""
		switch {
		case regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(value):
			format = "date"
		case regexp.MustCompile(`^\d{2}/\d{2}/\d{4}$`).MatchString(value):
			format = "br"
		case regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T`).MatchString(value):
			format = "datetime"
		case regexp.MustCompile(`^1\d{9}$`).MatchString(value):
			format = "unix"
		case regexp.MustCompile(`^1\d{12}$`).MatchString(value):
			format = "unix_ms"
		default:
			continue
		}
		if at, err := ParseTime(value); err == nil {
			found = append(found, dated{name, format, at})
		}
	}
	slices.SortFunc(found, func(a, b dated) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		if from := periodFrom.MatchString(snake(a.name)); from != periodFrom.MatchString(snake(b.name)) {
			if from {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	switch {
	case len(found) == 2 && found[0].format == found[1].format:
		return &PeriodConfig{From: found[0].name, To: found[1].name, Format: found[0].format}
	case len(found) == 1 && periodFrom.MatchString(snake(found[0].name)):
		return &PeriodConfig{From: found[0].name, Format: found[0].format}
	}
	return nil
}
