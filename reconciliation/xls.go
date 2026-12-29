package reconciliation

// Legacy .xls (Excel 97-2004 / BIFF) reading for the offline reconcile and the
// server importers. BIFF is an OLE2 container with binary cell records, so the
// parsing is delegated to the pure-Go github.com/extrame/xls reader; this file
// adapts its rendered cells to the same CSV -> ParseCSV pipeline used by .xlsx.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	legacyxls "github.com/extrame/xls"
)

// ParseXLS reads the first worksheet of an .xls upload into records with the
// same conventions as ParseCSV.
func ParseXLS(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, []error{fmt.Errorf("read xls: %w", err)}
	}
	csvData, chosen, xerr := xlsLocalCSV(data, opts, opts.AmountFormat)
	if xerr != nil {
		return nil, []error{xerr}
	}
	opts.AmountFormat = chosen
	return ParseCSV(bytes.NewReader(csvData), opts)
}

// xlsLocalCSV turns the first worksheet into CSV bytes and decides the amount
// format like the CSV path. Rendered numeric cells are adapted to a comma
// decimal mark only when the caller explicitly declares br.
func xlsLocalCSV(data []byte, opts ParseOptions, amountFormat string) ([]byte, string, error) {
	grid, err := readXLSGrid(data)
	if err != nil {
		return nil, "", err
	}
	initial, err := xlsGridCSV(grid, -1, "")
	if err != nil {
		return nil, "", err
	}
	format := strings.ToLower(strings.TrimSpace(amountFormat))
	if format == "" || format == "auto" {
		detected, derr := DetectAmountFormat("csv", initial, opts)
		if derr != nil {
			return nil, "", derr
		}
		format = detected
	}
	amountCol := -1
	if format == FormatBR {
		if choice, herr := findCSVHeader(initial, opts.FieldMap); herr == nil {
			if idx, ok := mapCSVHeader(choice.header, opts.FieldMap)[FieldAmount]; ok {
				amountCol = idx
			}
		}
	}
	final, err := xlsGridCSV(grid, amountCol, format)
	if err != nil {
		return nil, "", err
	}
	return final, format, nil
}

func xlsGridCSV(grid [][]string, amountCol int, format string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	for _, cells := range grid {
		row := make([]string, len(cells))
		for i, text := range cells {
			if i == amountCol && format == FormatBR {
				if adapted, ok := brRenderedNumber(text); ok {
					text = adapted
				}
			}
			row[i] = text
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// brRenderedNumber converts the decimal output of a formula/format engine
// ("149.9", "1,234.56") to the comma decimal convention when the caller
// declared br. Dot groups with three digits are left alone because "1.234" is
// a valid pt-BR thousand.
func brRenderedNumber(text string) (string, bool) {
	s := strings.TrimSpace(text)
	if s == "" {
		return text, false
	}
	sign := ""
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		if s[0] == '-' {
			sign = "-"
		}
		s = s[1:]
	}
	if dot := strings.IndexByte(s, '.'); dot >= 0 && !strings.Contains(s, ",") {
		frac := s[dot+1:]
		whole := s[:dot]
		if whole != "" && (len(frac) == 1 || len(frac) == 2) &&
			allDigits(whole) && allDigits(frac) {
			return sign + whole + "," + frac, true
		}
	}
	if comma := strings.IndexByte(s, ','); comma >= 0 {
		dot := strings.LastIndexByte(s, '.')
		if dot > comma {
			parts := strings.Split(s[:dot], ",")
			whole := strings.Join(parts, "")
			valid := len(parts[0]) >= 1 && len(parts[0]) <= 3
			for _, part := range parts[1:] {
				if len(part) != 3 {
					valid = false
				}
			}
			frac := s[dot+1:]
			if valid && allDigits(whole) && allDigits(frac) {
				return sign + whole + "," + frac, true
			}
		} else if dot < 0 {
			parts := strings.Split(s, ",")
			if len(parts) >= 2 && len(parts[0]) >= 1 && len(parts[0]) <= 3 {
				valid := true
				for _, part := range parts[1:] {
					if len(part) != 3 || !allDigits(part) {
						valid = false
					}
				}
				if valid && allDigits(parts[0]) {
					return sign + strings.Join(parts, ""), true
				}
			}
		}
	}
	return text, false
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func readXLSGrid(data []byte) ([][]string, error) {
	wb, err := legacyxls.OpenReader(bytes.NewReader(data), "utf-8")
	if err != nil {
		return nil, fmt.Errorf("arquivo .xls inválido: %w", err)
	}
	if wb == nil {
		return nil, fmt.Errorf("arquivo .xls inválido: workbook vazio")
	}
	sheet := wb.GetSheet(0)
	if sheet == nil {
		return nil, fmt.Errorf("a primeira planilha está vazia")
	}
	var grid [][]string
	for r := 0; r <= int(sheet.MaxRow); r++ {
		row := sheet.Row(r)
		if row == nil || row.IsEmpty() {
			continue
		}
		last := row.LastCol()
		if last < 0 {
			continue
		}
		if last > 1023 {
			last = 1023
		}
		cells := make([]string, 0, last+1)
		for c := 0; c <= last; c++ {
			text := row.Col(c)
			if text != "" {
				if style, ok := row.Style(c); ok && isDateFormatCode(style.Format) {
					if iso, ok := normalizeXLSDate(text, style.Format); ok {
						text = iso
					}
				}
			}
			cells = append(cells, text)
		}
		for len(cells) > 0 && strings.TrimSpace(cells[len(cells)-1]) == "" {
			cells = cells[:len(cells)-1]
		}
		if len(cells) > 0 {
			// Blank rows are kept, so a rejected row has the number it has on screen.
			for len(grid) < r {
				grid = append(grid, nil)
			}
			grid = append(grid, cells)
		}
	}
	if len(grid) == 0 {
		return nil, fmt.Errorf("a primeira planilha está vazia")
	}
	return grid, nil
}

// normalizeXLSDate parses the text rendered by the xls format engine using the
// cell's Excel format pattern, returning an ISO date/time ParseTime accepts.
func normalizeXLSDate(text, format string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	if layout := excelDateLayout(format); layout != "" {
		if t, err := time.Parse(layout, text); err == nil {
			return formatXLSXTime(t), true
		}
	}
	if t, err := ParseTime(text); err == nil {
		return formatXLSXTime(t), true
	}
	return text, false
}

// excelDateLayout translates the common Excel date/time format tokens into a
// Go time layout. Quoted literals, bracket sections and escapes are skipped;
// month-vs-minute is resolved by whether an hour token was already seen.
func excelDateLayout(code string) string {
	if i := strings.IndexByte(code, ';'); i >= 0 {
		code = code[:i]
	}
	lower := strings.ToLower(code)
	ampm := strings.Contains(lower, "am/pm") || strings.Contains(lower, "a/p")
	var b strings.Builder
	sawHour := false
	for i := 0; i < len(lower); {
		c := lower[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(lower) && lower[j] != '"' {
				j++
			}
			i = j + 1
		case c == '\\' || c == '_' || c == '*':
			i += 2
		case c == '[':
			end := strings.IndexByte(lower[i:], ']')
			if end < 0 {
				return ""
			}
			inner := lower[i+1 : i+end]
			switch {
			case strings.Trim(inner, "h") == "" && inner != "":
				b.WriteString("15")
				sawHour = true
			case strings.Trim(inner, "m") == "" && inner != "":
				b.WriteString("04")
			case strings.Trim(inner, "s") == "" && inner != "":
				b.WriteString("05")
			}
			i += end + 1
		case c == 'y' || c == 'm' || c == 'd' || c == 'h' || c == 's':
			j := i
			for j < len(lower) && lower[j] == c {
				j++
			}
			run := j - i
			switch c {
			case 'y':
				if run >= 4 {
					b.WriteString("2006")
				} else {
					b.WriteString("06")
				}
			case 'd':
				if run >= 2 {
					b.WriteString("02")
				} else {
					b.WriteString("2")
				}
			case 'h':
				if ampm {
					if run >= 2 {
						b.WriteString("03")
					} else {
						b.WriteString("3")
					}
				} else {
					b.WriteString("15")
				}
				sawHour = true
			case 'm':
				if sawHour {
					if run >= 2 {
						b.WriteString("04")
					} else {
						b.WriteString("4")
					}
				} else if run >= 2 {
					b.WriteString("01")
				} else {
					b.WriteString("1")
				}
			case 's':
				if run >= 2 {
					b.WriteString("05")
				} else {
					b.WriteString("5")
				}
			}
			i = j
		case (c == 'a' || c == 'p') && (strings.HasPrefix(lower[i:], "am/pm") || strings.HasPrefix(lower[i:], "a/p")):
			b.WriteString("PM")
			if strings.HasPrefix(lower[i:], "am/pm") {
				i += 5
			} else {
				i += 3
			}
		default:
			b.WriteByte(code[i])
			i++
		}
	}
	return b.String()
}
