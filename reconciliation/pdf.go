package reconciliation

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/pdftext"
)

// Reading a bank statement in PDF.
//
// A PDF is a drawing: nothing in it says what is an amount and what is a balance. So what is
// read counts only when the balances printed in the file prove it. Starting from the first
// one, every movement must lead to every other. A file where they do not, or that prints none,
// is refused whole, because an amount read wrong is worse than a file refused.
//
// The proof catches a line that was missed, an amount that was misread and a sign that was
// turned. It does not catch a wrong description, nor a wrong date when the file has no balance
// for each day.

// PDFReason is why a PDF was refused.
type PDFReason string

const (
	PDFInvalid   PDFReason = "invalid"
	PDFPassword  PDFReason = "password"
	PDFPictures  PDFReason = "pictures"
	PDFTooLarge  PDFReason = "too_large"
	PDFNoTable   PDFReason = "no_movements"
	PDFNoYear    PDFReason = "no_year"
	PDFNoBalance PDFReason = "no_balance"
	PDFMismatch  PDFReason = "balance_mismatch"
	PDFLedger    PDFReason = "ledger"
	// PDFPages is a file with a page missing, by the numbers printed on the others or because
	// one is only a picture.
	PDFPages PDFReason = "missing_page"
	// PDFAccounts is a file with more than one account.
	PDFAccounts PDFReason = "two_accounts"
	// PDFCovered is a file with notes, stamps or filled fields over its pages.
	PDFCovered PDFReason = "covered"
	// PDFUnclear is a line with two amounts where there should be one, or with no date.
	PDFUnclear PDFReason = "unclear_line"
)

// PDFError is a PDF that was refused.
type PDFError struct {
	Reason PDFReason
	// Page, Date and Cents say where the balances stop agreeing, and by how much.
	Page  int
	Date  time.Time
	Cents int64
}

// MaxPDFBytes is more than years of statements with text take.
const MaxPDFBytes = 20 << 20

// pdfReaders is how many are read at once. Each may hold tens of megabytes for a moment.
var pdfReaders = make(chan struct{}, 2)

var pdfReasons = map[PDFReason]string{
	PDFInvalid:   "the file is broken or is not a PDF",
	PDFPassword:  "the file asks for a password; save a copy without one",
	PDFPictures:  "the file has pictures of text and no text, like a scan",
	PDFTooLarge:  "the file is too large or too complex",
	PDFNoTable:   "no dated movements were found",
	PDFNoYear:    "the dates have no year and the file does not say the period",
	PDFNoBalance: "the file has no opening and closing balances to check the movements against",
	PDFAccounts:  "the file has more than one account; send one at a time",
	PDFCovered:   "the file has notes, stamps or filled fields over its pages",
	PDFLedger:    "a ledger in PDF cannot be checked; send it as CSV or Excel",
}

func (e *PDFError) Error() string {
	if e.Reason == PDFMismatch {
		return fmt.Sprintf("pdf %s: page %d, %s: off by %s; the file was refused whole", e.Reason, e.Page, e.Date.Format(time.DateOnly), plainCents(e.Cents))
	}
	if e.Reason == PDFUnclear {
		return fmt.Sprintf("pdf %s: page %d: a line has an amount that cannot be told apart, or no date; the file was refused whole", e.Reason, e.Page)
	}
	if e.Reason == PDFPages {
		return fmt.Sprintf("pdf %s: page %d is missing or is only a picture; send the whole statement", e.Reason, e.Page)
	}
	return fmt.Sprintf("pdf %s: %s", e.Reason, pdfReasons[e.Reason])
}

// explain says the same to whoever chose the file.
func (e *PDFError) explain(l Language) string {
	switch e.Reason {
	case PDFPassword:
		return l.T("o PDF pede senha; abra com a senha, salve uma cópia sem ela e use a cópia")
	case PDFPictures:
		return l.T("o PDF é uma foto ou digitalização, sem texto para ler; baixe o extrato pelo site do banco")
	case PDFTooLarge:
		return l.T("o PDF é grande demais; divida o período")
	case PDFNoTable:
		return l.T("não encontrei lançamentos com data e valor neste PDF")
	case PDFNoYear:
		return l.T("as datas do PDF não têm ano, e o arquivo não diz o período")
	case PDFNoBalance:
		return l.T("o PDF não mostra o saldo inicial e o final, e sem eles não dá para conferir se tudo foi lido certo; use OFX, CSV ou Excel")
	case PDFMismatch:
		return fmt.Sprintf(l.T("os lançamentos lidos não fecham com o saldo impresso na página %d, em %s (diferença de %s); "+
			"o arquivo foi recusado por inteiro; use OFX, CSV ou Excel"), e.Page, l.day(e.Date), l.number(plainCents(e.Cents)))
	case PDFUnclear:
		return fmt.Sprintf(l.T("uma linha da página %d tem um valor ou uma data que não dá para entender, e o arquivo foi recusado por inteiro; use OFX, CSV ou Excel"), e.Page)
	case PDFPages:
		return fmt.Sprintf(l.T("falta a página %d, ou ela é só uma imagem; envie o extrato inteiro"), e.Page)
	case PDFAccounts:
		return l.T("o PDF tem mais de uma conta; baixe o extrato de uma conta por vez")
	case PDFCovered:
		return l.T("o PDF tem anotação, carimbo ou campo preenchido por cima das páginas; baixe de novo o original no site do banco")
	case PDFLedger:
		return l.T("o livro não pode vir em PDF, porque não há saldo do banco para conferir; use CSV ou Excel")
	}
	return l.T("o arquivo está danificado ou não é um PDF")
}

func plainCents(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

func brCents(c int64) string { return strings.Replace(plainCents(c), ".", ",", 1) }

// ParsePDF reads a statement in PDF into records with the same conventions as ParseCSV.
func ParsePDF(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxPDFBytes+1))
	if err != nil {
		return nil, []error{fmt.Errorf("read pdf: %w", err)}
	}
	table, err := pdfCSV(data, opts.ledger)
	if err != nil {
		return nil, []error{err}
	}
	opts.AmountFormat = FormatBR
	opts.FieldMap = nil // The names are the ones pdfCSV gives.
	records, errs := ParseCSV(bytes.NewReader(table), opts)
	if moves := bytes.Count(table, []byte("\n")) - 1; len(errs) == 0 && len(records) != moves {
		return nil, []error{&PDFError{Reason: PDFNoTable}} // All that was proved goes in, or nothing does.
	}
	return records, errs
}

// pdfCSV turns a statement in PDF into a table with its movements.
func pdfCSV(data []byte, ledger bool) ([]byte, error) {
	if ledger {
		return nil, &PDFError{Reason: PDFLedger}
	}
	if len(data) > MaxPDFBytes {
		return nil, &PDFError{Reason: PDFTooLarge}
	}
	pdfReaders <- struct{}{}
	lines, pages, err := pdftext.Read(data)
	<-pdfReaders
	if err != nil {
		reason := PDFInvalid
		switch {
		case errors.Is(err, pdftext.ErrPassword):
			reason = PDFPassword
		case errors.Is(err, pdftext.ErrNoText):
			reason = PDFPictures
		case errors.Is(err, pdftext.ErrTooLarge):
			reason = PDFTooLarge
		case errors.Is(err, pdftext.ErrCovered):
			reason = PDFCovered
		}
		return nil, &PDFError{Reason: reason}
	}
	moves, err := readPDFStatement(lines, pages)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	w.Comma = ';'
	_ = w.Write([]string{"data", "historico", "documento", "valor"})
	for _, m := range moves {
		_ = w.Write([]string{m.date.Format("02/01/2006"), m.text, m.doc, brCents(m.cents)})
	}
	w.Flush()
	return out.Bytes(), w.Error()
}

// readPDFStatement tries the ways a statement is laid out, from the one that says more about
// itself, and keeps the first that the balances prove.
func readPDFStatement(lines []pdftext.Line, pages []pdftext.Page) ([]pdfMove, error) {
	return readPDFLines(pdfWords(lines), pages)
}

func readPDFLines(words []pdfLine, pages []pdftext.Page) ([]pdfMove, error) {
	if page := missingPage(words, len(pages)); page > 0 {
		return nil, &PDFError{Reason: PDFPages, Page: page}
	}
	period := pdfPeriod(words)
	var first error
	for _, way := range []pdfReader{{named: true}, {}} {
		r := way
		r.period, r.pages = period, pages
		for _, l := range words {
			r.read(l)
		}
		moves, err := r.prove()
		if err == nil {
			return moves, nil
		}
		// The more the first way understood, the more its reason says.
		if first == nil || isPDFReason(first, PDFNoTable) {
			first = err
		}
		// The columns were there and the balances said no. A way that knows less about the
		// file, and so checks less, does not get to say yes.
		if way.named && !isPDFReason(first, PDFNoTable) && !isPDFReason(first, PDFNoBalance) {
			return nil, first
		}
	}
	return nil, first
}

func isPDFReason(err error, reason PDFReason) bool {
	var refused *PDFError
	return errors.As(err, &refused) && refused.Reason == reason
}
