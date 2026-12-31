package reconciliation

import (
	"sort"
	"strings"
)

// partyFeatures caches the normalized reference and description tokens of a
// row so scoring it against many counterparts does not re-parse the same text
// for every pair.
type partyFeatures struct {
	ref string
	// scheme is the leading alphabetic prefix of ref ("ped" for "PED-001"),
	// precomputed here because the reference conflict gate runs per pair.
	scheme string
	words  map[string]bool
	// docRefs holds identifier-like numbers found in the description (order
	// numbers, invoice ids) that can be matched against the other side's
	// reference when the reference fields use different namespaces.
	docRefs []string
}

// featuresFor precomputes the comparable text of one row.
func featuresFor(reference, description string) partyFeatures {
	ref := normalizeToken(reference)
	return partyFeatures{
		ref:     ref,
		scheme:  referenceScheme(ref),
		words:   tokens(description),
		docRefs: descriptionRefTokens(description),
	}
}

// conflicts reports two references of the same document kind ("ped") with
// different numbers. Schemes differ (an E2E id against an order id), which is
// not a conflict.
func (p partyFeatures) conflicts(q partyFeatures) bool {
	return p.scheme != "" && p.scheme == q.scheme
}

// maxSiblingLines bounds how many statement rows may share a reference before
// inheritance stops. A document such as a sale and its fee has a handful of
// rows (even an installment plan stays well under two dozen); a placeholder
// repeated across the whole file is a label, not a document.
const maxSiblingLines = 24

// shareableDocumentRef rejects references that are too short, carry no digit
// or repeat a single character: "PIX", "N/A", "0000" and the like are labels
// or placeholders, and grouping them would lend one row's identifiers to
// unrelated rows.
func shareableDocumentRef(ref string) bool {
	if len(ref) < 3 {
		return false
	}
	hasDigit := false
	allSame := true
	for i := 0; i < len(ref); i++ {
		if ref[i] >= '0' && ref[i] <= '9' {
			hasDigit = true
		}
		if i > 0 && ref[i] != ref[0] {
			allSame = false
		}
	}
	return hasDigit && !allSame
}

// statementFeatures computes the features of the statement side, sharing
// identifier-like numbers between sibling rows that carry the same document
// reference. A fee line often repeats the sale's E2E/transaction id and says
// only "Taxa Pix", while the order number appears on the sale line; the ledger
// books both under the order reference. Without the sibling's identifier the
// fee can only match by amount and date and gets lost among same-priced fees.
// Empty and generic references are never grouped, and every inherited token
// still has to pass the normal reference/amount/window gates.
func statementFeatures(records []*Record) []partyFeatures {
	feats := make([]partyFeatures, len(records))
	type document struct {
		scope matchScope
		ref   string
	}
	byRef := make(map[document][]int)
	for i, rec := range records {
		feats[i] = featuresFor(rec.Reference, rec.Description)
		if !shareableDocumentRef(feats[i].ref) {
			continue
		}
		key := document{scopeFor(rec.LedgerID, rec.Currency), feats[i].ref}
		byRef[key] = append(byRef[key], i)
	}
	for _, idxs := range byRef {
		if len(idxs) < 2 || len(idxs) > maxSiblingLines {
			continue
		}
		union := make(map[string]bool)
		for _, i := range idxs {
			for _, tok := range feats[i].docRefs {
				union[tok] = true
			}
		}
		if len(union) == 0 {
			continue
		}
		merged := make([]string, 0, len(union))
		for tok := range union {
			merged = append(merged, tok)
		}
		sort.Strings(merged)
		for _, i := range idxs {
			feats[i].docRefs = merged
		}
	}
	return feats
}

// normalizeToken lowercases and strips everything that is not alphanumeric, so
// "DOC-1", "doc 1" and "DOC.1" are the same reference.
func normalizeToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// tokens splits a description into comparable words.
func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range splitWords(s) {
		if len(raw) < 3 || stopWords[raw] {
			continue
		}
		out[raw] = true
	}
	return out
}

// splitWords splits on everything that is not an ASCII letter or digit, after
// lowercasing. Non-ASCII letters stay inside a word so "cartão" is one token.
func splitWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r <= 127
	})
}

// descriptionRefTokens returns identifier-like numbers from a description:
// at least five characters and at least one digit. Five because a four-digit
// year ("2026") would otherwise link every row of the month to any reference
// containing that year. A shorter number counts when the text itself calls it an
// order ("Pedido 57"), and then it only matches that whole number.
func descriptionRefTokens(desc string) []string {
	var out []string
	seen := map[string]bool{}
	named := false
	for _, raw := range splitWords(desc) {
		order := named && isNumber(raw)
		named = orderWords[raw] || named && numberWords[raw]
		if len(raw) < minFreeNumber && !order || seen[raw] || stopWords[raw] {
			continue
		}
		if !strings.ContainsAny(raw, "0123456789") {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	sort.Strings(out)
	return out
}

// minFreeNumber is the length from which a number in a text counts on its own.
const minFreeNumber = 5

// orderWords announce an order number, and numberWords may stand between the two, as in
// "Pedido nº 57".
var (
	orderWords  = map[string]bool{"pedido": true, "ped": true, "order": true}
	numberWords = map[string]bool{"n": true, "nº": true, "n°": true, "no": true, "num": true, "numero": true, "número": true}
)

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// endsInNumber says whether a reference is this number, with at most a prefix and padding
// before it: "57", "ped57" and "ped0057" are 57, and "157" is not.
func endsInNumber(ref, number string) bool {
	prefix, ok := strings.CutSuffix(ref, number)
	if !ok {
		return false
	}
	prefix = strings.TrimRight(prefix, "0")
	return prefix == "" || !isNumber(prefix[len(prefix)-1:])
}

// trailingNumber is the number a reference ends in, without padding.
func trailingNumber(ref string) string {
	prefix := strings.TrimRight(ref, "0123456789")
	return strings.TrimLeft(ref[len(prefix):], "0")
}

// stopWords are the words that appear in almost every financial description and
// therefore prove nothing. Both languages and both accented and unaccented
// spellings are here because a Brazilian ledger routinely mixes them; "pedido"
// and "taxa" in particular used to hand free points to unrelated rows of the
// same price.
var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"pix": true, "ted": true, "doc": true, "transfer": true, "transfers": true,
	"pagamento": true, "recebido": true, "enviada": true, "enviado": true,
	"credito": true, "debito": true, "tarifa": true, "lancamento": true,
	"conta": true, "corrente": true, "bank": true, "payment": true,
	"pedido": true, "pedidos": true, "venda": true, "vendas": true,
	"taxa": true, "taxas": true, "estorno": true, "estornos": true,
	"cartao": true, "cartão": true, "crédito": true, "débito": true,
	"liquida": true, "líquida": true, "liquido": true, "líquido": true,
	"compra": true, "compras": true, "boleto": true, "boletos": true,
	"transacao": true, "transação": true, "transacoes": true, "transações": true,
	"referente": true, "valor": true, "valores": true,
	"parcela": true, "parcelas": true, "fatura": true,
}
