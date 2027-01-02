// Package takeout writes everything an account has into one file it can take away: a ZIP of
// spreadsheets that open in Excel, with a page that says what each one is.
package takeout

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// Writer reads the accounts from PostgreSQL.
type Writer struct{ db *sql.DB }

func New(db *sql.DB) *Writer { return &Writer{db: db} }

// Options says whose file it is, and how far back the plan shows the activity of the account.
type Options struct {
	OwnerID       string
	ActivitySince time.Time
	Now           time.Time
}

// Write puts the whole account in w. Every sheet is of the same instant, whatever is written to
// the account meanwhile.
func (t *Writer) Write(ctx context.Context, w io.Writer, o Options) error {
	if o.OwnerID == "" {
		return fmt.Errorf("takeout: whose data is missing")
	}
	tx, err := t.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("takeout: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return fmt.Errorf("takeout: time zone: %w", err)
	}

	file := zip.NewWriter(w)
	counts := make([]int, len(sheets))
	for i, s := range sheets {
		entry, err := file.CreateHeader(&zip.FileHeader{Name: s.file, Method: zip.Deflate, Modified: o.Now})
		if err != nil {
			return fmt.Errorf("takeout: %s: %w", s.file, err)
		}
		args := []any{o.OwnerID}
		if s.sinceActivity {
			args = append(args, o.ActivitySince)
		}
		if counts[i], err = writeSheet(ctx, tx, entry, s.query, args); err != nil {
			return fmt.Errorf("takeout: %s: %w", s.file, err)
		}
	}
	entry, err := file.CreateHeader(&zip.FileHeader{Name: "LEIA-ME.txt", Method: zip.Deflate, Modified: o.Now})
	if err != nil {
		return fmt.Errorf("takeout: cover: %w", err)
	}
	if _, err := io.WriteString(entry, cover(o.Now, counts)); err != nil {
		return fmt.Errorf("takeout: cover: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("takeout: close: %w", err)
	}
	return nil
}

// writeSheet streams a query into a spreadsheet and counts its rows. Excel in Portuguese splits
// on semicolons, and misreads every accent without the mark at the start.
func writeSheet(ctx context.Context, tx *sql.Tx, w io.Writer, query string, args []any) (count int, err error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	names, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return 0, err
	}
	out := csv.NewWriter(w)
	out.Comma = ';'
	if err := out.Write(names); err != nil {
		return 0, err
	}
	values, into, line := make([]sql.NullString, len(names)), make([]any, len(names)), make([]string, len(names))
	for i := range values {
		into[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(into...); err != nil {
			return count, err
		}
		for i, v := range values {
			line[i] = safeCell(v.String)
		}
		if err := out.Write(line); err != nil {
			return count, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return count, err
	}
	out.Flush()
	return count, out.Error()
}

var number = regexp.MustCompile(`^[-+]?\d+([.,]\d+)?$`)

// safeCell keeps a text somebody else wrote, like the description of a Pix, from running as a
// formula in whoever opens the file. A negative amount is a number and stays one.
func safeCell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) && !number.MatchString(text) {
		return "'" + text
	}
	return text
}

func cover(now time.Time, counts []int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Os dados da sua conta no Tract, como estavam em %s UTC.\r\n\r\n", now.UTC().Format("02/01/2006 15:04"))
	b.WriteString("As planilhas abrem no Excel, no Google Planilhas e no LibreOffice. Para outro programa: UTF-8,\r\n" +
		"colunas separadas por ponto e vírgula, centavos com vírgula, horários em UTC.\r\n\r\n")
	for i, s := range sheets {
		fmt.Fprintf(&b, "%s (%d)\r\n    %s\r\n", s.file, counts[i], s.what)
	}
	b.WriteString("\r\nFicam de fora senhas, segundo fator, chaves de API e as credenciais dos meios de pagamento:\r\n" +
		"o Tract não mostra segredos a ninguém. Este arquivo tem dados da sua empresa e dos seus clientes.\r\nGuarde em lugar seguro.\r\n")
	return b.String()
}
