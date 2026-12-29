package reconciliation

// A bank statement in PDF, read as a table and handed to the parser of the other
// formats. Either every movement of the file is taken, and the printed balances prove
// it, or none is.

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

// ParsePDF waits for its turn and reads a statement in PDF into records, with the
// conventions of ParseCSV. It returns records or one error, never both.
func ParsePDF(ctx context.Context, r io.Reader, opts ParseOptions) ([]*Record, []error) {
	if opts.ledger {
		return nil, []error{ErrLedgerPDF}
	}
	done, err := pdfQueue.take(ctx, opts.owner)
	if err != nil {
		return nil, []error{err}
	}
	defer done()
	return parsePDF(ctx, r, opts)
}

// parsePDF is ParsePDF for who already has the turn, which is held until the balances
// are proven.
func parsePDF(ctx context.Context, r io.Reader, opts ParseOptions) (records []*Record, errs []error) {
	// Whatever a file nobody foresaw breaks here, it costs that file and not the server.
	defer func() {
		if recover() != nil {
			records, errs = nil, []error{ErrPDFInvalid}
		}
	}()
	clock := startPDFClock(ctx)
	data, err := io.ReadAll(io.LimitReader(r, MaxPDFBytes+1))
	if err != nil {
		return nil, []error{fmt.Errorf("read pdf: %w", err)}
	}
	if len(data) > MaxPDFBytes {
		return nil, []error{ErrPDFTooLarge}
	}
	table, format, err := pdfLocalCSV(clock, data, opts)
	if err != nil {
		return nil, []error{err}
	}
	// The table has the names of this package, whatever those of the file were.
	opts.AmountFormat, opts.FieldMap = format, nil
	records, errs = ParseCSV(bytes.NewReader(table), opts)
	if len(errs) > 0 {
		return nil, []error{fmt.Errorf("reconciliation: a movement of the PDF cannot be stored, so none was: %w", errs[0])}
	}
	if len(records) != bytes.Count(table, []byte("\n"))-1 {
		return nil, []error{ErrPDFInvalid}
	}
	return records, nil
}

// pdfLocalCSV turns the movements of a statement into CSV bytes. The amount format a
// source declares settles a doubt that is not there: only amounts with two decimals are
// read, and the balances prove them. The one returned is that of the CSV.
func pdfLocalCSV(clock pdfClock, data []byte, opts ParseOptions) ([]byte, string, error) {
	pages, err := readPDFText(clock, data)
	if err != nil {
		return nil, "", err
	}
	statement, err := readPDFTable(clock, pages, opts.FieldMap)
	if err != nil {
		return nil, "", err
	}
	if err := statement.check(); err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{"data", "descrição", "documento", "valor", "saldo"})
	for _, e := range statement.entries {
		if e.kind != pdfMovement {
			continue
		}
		balance := ""
		if e.balance != nil {
			balance = plainCents(*e.balance)
		}
		_ = w.Write([]string{e.date.Format("2006-01-02"), printable(e.description), printable(e.document), plainCents(e.amount), balance})
	}
	w.Flush()
	return buf.Bytes(), FormatPlain, w.Error()
}

// printable drops the control characters a font may map its glyphs to.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// pdfPageError says on which page a file was refused.
type pdfPageError struct {
	err  error
	page int
	why  string
}

func (e *pdfPageError) Error() string { return fmt.Sprintf("%v (page %d: %s)", e.err, e.page, e.why) }
func (e *pdfPageError) Unwrap() error { return e.err }

// pdfMessage is a refusal in the language of the command line and of the browser page.
func pdfMessage(err error) string {
	page := ""
	var at *pdfPageError
	if errors.As(err, &at) {
		page = fmt.Sprintf(" na página %d", at.page)
	}
	var sum *PDFBalanceError
	switch {
	case errors.As(err, &sum):
		what := map[string]string{"balance": "saldo", "opening balance": "saldo anterior", "total of credits": "total de créditos", "total of debits": "total de débitos"}[sum.What]
		br := func(amount string) string { return FormatLocalMoney(amount, "") }
		return fmt.Sprintf("o extrato em PDF não fecha: na página %d, em %s, o %s impresso é %s, mas os lançamentos lidos dão %s, uma diferença de %s; "+
			"o arquivo foi recusado por inteiro, porque algum lançamento pode ter sido lido errado",
			sum.Page, sum.Date.Format("02/01/2006"), what, br(sum.Printed), br(sum.Computed), br(sum.Difference))
	case errors.Is(err, ErrPDFEncrypted):
		return "o PDF está protegido por senha; salve uma cópia sem senha e tente de novo"
	case errors.Is(err, ErrPDFNoText):
		return "o PDF não tem texto para ler" + page + ", como acontece com página digitalizada; peça ao banco um PDF com texto, OFX ou CSV"
	case errors.Is(err, ErrPDFTooLarge):
		return fmt.Sprintf("o PDF é grande ou demorado demais para ler (no máximo %d páginas e %d MB)", pdfMaxPages, MaxPDFBytes>>20)
	case errors.Is(err, ErrPDFBusy):
		return "há outros PDFs sendo lidos agora; tente de novo em alguns segundos"
	case errors.Is(err, ErrPDFInvalid) && at != nil:
		return "o PDF tem" + page + " valores ou datas que não aparecem para quem lê, ou um campo, carimbo ou anotação por cima do texto; " +
			"não dá para saber o que vale, então peça ao banco o extrato em OFX ou CSV"
	case errors.Is(err, ErrPDFInvalid):
		return "o PDF está danificado ou foi montado de um jeito que não dá para ler com segurança; peça ao banco o extrato em OFX ou CSV"
	case errors.Is(err, ErrPDFNoTable):
		return "a tabela de lançamentos do PDF não foi reconhecida" + page + "; peça ao banco o extrato em OFX ou CSV"
	case errors.Is(err, ErrPDFNoBalance):
		return "o PDF não mostra o saldo anterior e um saldo depois do último lançamento, então não há como conferir o que foi lido"
	case errors.Is(err, ErrLedgerPDF):
		return "o livro não pode ser um PDF, porque não há saldo impresso que confira a leitura; use CSV, OFX, XLSX, XLS ou JSON"
	}
	return err.Error()
}
