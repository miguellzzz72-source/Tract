package reconciliation

// Reading .xlsx workbooks for the offline reconcile.
//
// Brazilian banks and PSPs often export a spreadsheet rather than a plain CSV.
// Reading the Open XML workbook with the standard library keeps the CLI and
// the browser build dependency-free: cells are converted to a CSV table and
// handed to ParseCSV, so header aliases, field maps, sign rules, dates and
// precision all keep living in one place.

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

const (
	xlsxMaxXMLBytes = 64 << 20
	// xlsxMaxRows is the last row a worksheet can have.
	xlsxMaxRows = 1 << 20
)

type xlsxCell struct {
	text string
	// numeric marks a raw numeric cell whose decimal mark may need adapting
	// when the workbook's amount convention is pt-BR.
	numeric bool
}

// xlsxLocalCSV turns the first worksheet into CSV bytes and decides the amount
// format exactly like the CSV path would. It reports ErrAmountFormatAmbiguous
// when the samples cannot decide between conventions.
func xlsxLocalCSV(data []byte, opts ParseOptions, amountFormat string) ([]byte, string, error) {
	grid, err := readXLSXGrid(data)
	if err != nil {
		return nil, "", err
	}
	initial, err := xlsxGridCSV(grid, nil, "")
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
	var amountCols []int
	if format == FormatBR {
		if choice, herr := findCSVHeader(initial, opts.FieldMap); herr == nil {
			amountCols = amountColumns(choice.header, opts.FieldMap)
		}
	}
	final, err := xlsxGridCSV(grid, amountCols, format)
	if err != nil {
		return nil, "", err
	}
	return final, format, nil
}

// ParseXLSX reads the first worksheet of an .xlsx upload into records with
// the same conventions as ParseCSV. Numeric cells follow opts.AmountFormat
// (plain when empty), matching the server's explicit separator contract.
func ParseXLSX(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, []error{fmt.Errorf("read xlsx: %w", err)}
	}
	format := strings.ToLower(strings.TrimSpace(opts.AmountFormat))
	if format == "" || format == "auto" {
		format = FormatPlain
	}
	csvData, chosen, xerr := xlsxLocalCSV(data, opts, format)
	if xerr != nil {
		return nil, []error{xerr}
	}
	opts.AmountFormat = chosen
	return ParseCSV(bytes.NewReader(csvData), opts)
}

func xlsxGridCSV(grid [][]xlsxCell, amountCols []int, format string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	row := make([]string, 0, 16)
	for _, cells := range grid {
		row = row[:0]
		for i, cell := range cells {
			text := cell.text
			if cell.numeric && slices.Contains(amountCols, i) && format == FormatBR && plainDecimalText(text) {
				text = strings.Replace(text, ".", ",", 1)
			}
			row = append(row, text)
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

func plainDecimalText(s string) bool {
	s = strings.TrimPrefix(s, "-")
	if s == "" {
		return false
	}
	dot := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '.':
			if dot {
				return false
			}
			dot = true
		case s[i] < '0' || s[i] > '9':
			return false
		}
	}
	return true
}

func readXLSXGrid(data []byte) ([][]xlsxCell, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("arquivo .xlsx inválido: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	readOptional := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, nil
		}
		if f.UncompressedSize64 > xlsxMaxXMLBytes {
			return nil, fmt.Errorf("%s grande demais no arquivo .xlsx", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		return io.ReadAll(io.LimitReader(rc, xlsxMaxXMLBytes+1))
	}
	workbook, err := readOptional("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	if len(workbook) == 0 {
		return nil, fmt.Errorf("xl/workbook.xml não encontrado no arquivo .xlsx")
	}
	rels, err := readOptional("xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	sheetPath, date1904, err := xlsxWorkbookInfo(workbook, rels)
	if err != nil {
		return nil, err
	}
	if files[sheetPath] == nil {
		return nil, fmt.Errorf("planilha %s não encontrada no arquivo .xlsx", sheetPath)
	}

	var shared []string
	if raw, err := readOptional("xl/sharedStrings.xml"); err != nil {
		return nil, err
	} else if len(raw) > 0 {
		if shared, err = parseXLSXSharedStrings(raw); err != nil {
			return nil, fmt.Errorf("sharedStrings: %w", err)
		}
	}
	var dateStyles []bool
	if raw, err := readOptional("xl/styles.xml"); err != nil {
		return nil, err
	} else if len(raw) > 0 {
		if dateStyles, err = parseXLSXStyles(raw); err != nil {
			return nil, fmt.Errorf("styles: %w", err)
		}
	}
	sheetXML, err := readOptional(sheetPath)
	if err != nil {
		return nil, err
	}
	rows, err := parseXLSXSheet(sheetXML, shared, dateStyles, date1904)
	if err != nil {
		return nil, fmt.Errorf("planilha: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("a primeira planilha está vazia")
	}
	return rows, nil
}

func xmlAttr(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// xlsxWorkbookInfo resolves the first sheet path through the workbook
// relationships and reports whether the workbook uses the 1904 date system.
func xlsxWorkbookInfo(workbook, rels []byte) (sheetPath string, date1904 bool, err error) {
	dec := xml.NewDecoder(bytes.NewReader(workbook))
	var relID string
	for {
		tok, terr := dec.Token()
		if terr == io.EOF {
			break
		}
		if terr != nil {
			return "", false, fmt.Errorf("workbook.xml: %w", terr)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "workbookPr":
			v := strings.ToLower(xmlAttr(se.Attr, "date1904"))
			date1904 = v == "1" || v == "true"
		case "sheet":
			if relID == "" {
				relID = xmlAttr(se.Attr, "id")
			}
		}
	}
	if relID != "" && len(rels) > 0 {
		target, terr := parseXLSXRels(rels, relID)
		if terr != nil {
			return "", false, fmt.Errorf("workbook rels: %w", terr)
		}
		if target != "" {
			if strings.HasPrefix(target, "/") {
				sheetPath = strings.TrimPrefix(path.Clean(target), "/")
			} else {
				sheetPath = path.Clean(path.Join("xl", target))
			}
		}
	}
	if sheetPath == "" {
		sheetPath = "xl/worksheets/sheet1.xml"
	}
	return sheetPath, date1904, nil
}

func parseXLSXRels(data []byte, relID string) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		if xmlAttr(se.Attr, "Id") == relID {
			return xmlAttr(se.Attr, "Target"), nil
		}
	}
}

func parseXLSXSharedStrings(data []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var b strings.Builder
	inSI, inT := false, false
	phonetic := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				b.Reset()
			case "rPh":
				if inSI {
					phonetic++
				}
			case "t":
				if inSI && phonetic == 0 {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "rPh":
				if phonetic > 0 {
					phonetic--
				}
			case "si":
				if inSI {
					out = append(out, b.String())
					inSI = false
				}
			}
		case xml.CharData:
			if inSI && inT && phonetic == 0 {
				b.Write(t)
			}
		}
	}
}

func parseXLSXSheet(data []byte, shared []string, dateStyles []bool, date1904 bool) ([][]xlsxCell, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]xlsxCell
	var row []xlsxCell
	nextCol, rowNumber := 0, 0
	inCell := false
	var cellType, cellRef string
	styleIdx := -1
	var val, inline strings.Builder
	inV, inIS, inT := false, false, false
	phonetic := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row = nil
				nextCol = 0
				rowNumber, _ = strconv.Atoi(xmlAttr(t.Attr, "r"))
			case "c":
				inCell = true
				cellType = xmlAttr(t.Attr, "t")
				cellRef = xmlAttr(t.Attr, "r")
				styleIdx = -1
				if s := xmlAttr(t.Attr, "s"); s != "" {
					if n, aerr := strconv.Atoi(s); aerr == nil {
						styleIdx = n
					}
				}
				val.Reset()
				inline.Reset()
				inV, inIS, inT = false, false, false
				phonetic = 0
			case "v":
				if inCell {
					inV = true
				}
			case "is":
				if inCell {
					inIS = true
				}
			case "rPh":
				if inIS {
					phonetic++
				}
			case "t":
				if inIS && phonetic == 0 {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inT = false
			case "rPh":
				if phonetic > 0 {
					phonetic--
				}
			case "is":
				inIS, inT = false, false
			case "c":
				if inCell {
					col := nextCol
					if cellRef != "" {
						if idx, ok := xlsxColumnIndex(cellRef); ok {
							col = idx
						}
					}
					if col < 0 {
						col = 0
					}
					for len(row) <= col {
						row = append(row, xlsxCell{})
					}
					row[col] = xlsxCellValue(cellType, val.String(), inline.String(), shared, styleIdx, dateStyles, date1904)
					nextCol = col + 1
				}
				inCell, inV, inIS, inT = false, false, false, false
			case "row":
				if trimmed := trimXLSXRow(row); len(trimmed) > 0 {
					// Blank rows are kept, so a rejected row has the number it has on screen.
					for rowNumber <= xlsxMaxRows && len(rows) < rowNumber-1 {
						rows = append(rows, nil)
					}
					rows = append(rows, trimmed)
				}
				row = nil
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
			if inIS && inT && phonetic == 0 {
				inline.Write(t)
			}
		}
	}
}

func xlsxCellValue(cellType, raw, inline string, shared []string, styleIdx int, dateStyles []bool, date1904 bool) xlsxCell {
	raw = strings.TrimSpace(raw)
	switch cellType {
	case "s":
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n < len(shared) {
			return xlsxCell{text: shared[n]}
		}
		return xlsxCell{}
	case "inlineStr":
		return xlsxCell{text: inline}
	case "str", "e", "d":
		return xlsxCell{text: raw}
	case "b":
		if raw == "1" {
			return xlsxCell{text: "TRUE"}
		}
		if raw == "0" {
			return xlsxCell{text: "FALSE"}
		}
		return xlsxCell{text: raw}
	}
	if raw == "" {
		return xlsxCell{}
	}
	if styleIdx >= 0 && styleIdx < len(dateStyles) && dateStyles[styleIdx] {
		if t, err := xlsxSerialTime(raw, date1904); err == nil {
			return xlsxCell{text: formatXLSXTime(t)}
		}
		return xlsxCell{text: raw}
	}
	return xlsxCell{text: shownNumber(raw), numeric: true}
}

// shownNumber writes a number with the 15 digits a spreadsheet shows. What is stored is a
// float, and 79.9 is often kept as 79.90000000000001.
func shownNumber(raw string) string {
	if len(raw) < 16 {
		return raw
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw
	}
	short, err := strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64)
	if err != nil {
		return raw
	}
	return strconv.FormatFloat(short, 'f', -1, 64)
}

func xlsxColumnIndex(ref string) (int, bool) {
	col := 0
	letters := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			break
		}
		col = col*26 + int(c-'A') + 1
		letters++
	}
	if letters == 0 {
		return 0, false
	}
	return col - 1, true
}

func trimXLSXRow(row []xlsxCell) []xlsxCell {
	end := len(row)
	for end > 0 && row[end-1].text == "" && !row[end-1].numeric {
		end--
	}
	return row[:end]
}
