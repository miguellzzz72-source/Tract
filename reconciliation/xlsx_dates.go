package reconciliation

// Date and style parsing for .xlsx workbooks: number formats decide whether a
// numeric cell is a date, and Excel serial dates need the 1900/1904 epochs.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// parseXLSXStyles returns, for each cellXfs index, whether its number format
// is a date or time. Built-in ids follow ECMA-376; custom formats are
// recognised after removing quoted literals, escapes and bracket sections.
func parseXLSXStyles(data []byte) ([]bool, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	custom := make(map[int]bool)
	var xfFmts []int
	inCellXfs := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmt":
				id, aerr := strconv.Atoi(xmlAttr(t.Attr, "numFmtId"))
				if aerr == nil {
					custom[id] = isDateFormatCode(xmlAttr(t.Attr, "formatCode"))
				}
			case "cellXfs":
				inCellXfs = true
			case "xf":
				if inCellXfs {
					id, _ := strconv.Atoi(xmlAttr(t.Attr, "numFmtId"))
					xfFmts = append(xfFmts, id)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "cellXfs" {
				inCellXfs = false
			}
		}
	}
	styles := make([]bool, len(xfFmts))
	for i, id := range xfFmts {
		if isDate, ok := custom[id]; ok {
			styles[i] = isDate
		} else {
			styles[i] = isBuiltinDateFmt(id)
		}
	}
	return styles, nil
}

func isBuiltinDateFmt(id int) bool {
	return (id >= 14 && id <= 22) || (id >= 27 && id <= 36) ||
		(id >= 45 && id <= 47) || (id >= 50 && id <= 58)
}

func isDateFormatCode(code string) bool {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case inQuote:
			continue
		case c == '\\' || c == '_' || c == '*':
			i++
		case c == '[':
			end := strings.IndexByte(code[i:], ']')
			if end < 0 {
				i = len(code)
				continue
			}
			inner := strings.ToLower(code[i+1 : i+end])
			if strings.Trim(inner, "hms") == "" {
				b.WriteString(inner)
			}
			i += end
		default:
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c >= 'a' && c <= 'z' {
				b.WriteByte(c)
			}
		}
	}
	return strings.ContainsAny(b.String(), "ymdhs")
}

// xlsxSerialTime converts an Excel serial date to a UTC instant. The 1900
// system reserves serial 60 for the nonexistent 1900-02-29; modern dates are
// above it and share the 1899-12-30 epoch.
func xlsxSerialTime(raw string, date1904 bool) (time.Time, error) {
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 2958465 {
		return time.Time{}, fmt.Errorf("data inválida: %q", raw)
	}
	days := math.Floor(f)
	secs := int64(math.Round((f - days) * 86400))
	var base time.Time
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if days < 61 {
		base = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
	} else {
		base = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	}
	return base.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second), nil
}

func formatXLSXTime(t time.Time) string {
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04:05")
}
