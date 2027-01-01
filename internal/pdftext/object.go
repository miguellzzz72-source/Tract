// Package pdftext reads the text of a PDF and where each word is on the page. It is made for
// files that strangers send: it depends on nothing outside the standard library, ignores what
// is not text, and everything it does is counted against a limit, so that a hostile file is
// refused instead of taking the server with it.
package pdftext

import (
	"bytes"
	"strconv"
)

type (
	name string
	ref  struct{ num, gen int }
	dict map[name]any
	// stream keeps its bytes as they are in the file.
	stream struct {
		dict
		raw []byte
		id  ref
	}
	// operator is a word that is not a value: an instruction of a page, or a keyword.
	operator string
)

// maxNesting is how deep arrays and dictionaries can be inside each other.
const maxNesting = 40

// scanner reads the values of PDF's syntax one after the other.
type scanner struct {
	data []byte
	at   int
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelimiter(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (s *scanner) skip() {
	for s.at < len(s.data) {
		c := s.data[s.at]
		if c == '%' {
			for s.at < len(s.data) && s.data[s.at] != '\n' && s.data[s.at] != '\r' {
				s.at++
			}
			continue
		}
		if !isSpace(c) {
			return
		}
		s.at++
	}
}

// end closes an array or a dictionary.
type end byte

// next reads a value. ok is false when there is nothing left.
func (s *scanner) next(depth int) (value any, ok bool) {
	s.skip()
	if s.at >= len(s.data) || depth > maxNesting {
		s.at = len(s.data)
		return nil, false
	}
	switch c := s.data[s.at]; c {
	case '/':
		s.at++
		return s.name(), true
	case '(':
		return s.literal(), true
	case '[':
		s.at++
		out := []any{}
		for {
			v, ok := s.next(depth + 1)
			if !ok || v == end(']') {
				return out, true
			}
			if _, closes := v.(end); !closes {
				out = append(reduceRef(out, v), lastUnlessRef(out, v)...)
			}
		}
	case '<':
		if s.at+1 < len(s.data) && s.data[s.at+1] == '<' {
			s.at += 2
			return s.dict(depth), true
		}
		return s.hex(), true
	case '>':
		s.at++
		if s.at < len(s.data) && s.data[s.at] == '>' {
			s.at++
		}
		return end('>'), true
	case ']':
		s.at++
		return end(']'), true
	case ')', '{', '}':
		s.at++
		return operator(c), true
	}
	from := s.at
	for s.at < len(s.data) && !isSpace(s.data[s.at]) && !isDelimiter(s.data[s.at]) {
		s.at++
	}
	return word(s.data[from:s.at]), true
}

// reduceRef and lastUnlessRef turn the "12 0 R" at the end of a list into a reference.
func reduceRef(list []any, v any) []any {
	if _, ok := refAtEnd(list, v); ok {
		return list[:len(list)-2]
	}
	return list
}

func lastUnlessRef(list []any, v any) []any {
	if r, ok := refAtEnd(list, v); ok {
		return []any{r}
	}
	return []any{v}
}

func refAtEnd(list []any, v any) (ref, bool) {
	if v != operator("R") || len(list) < 2 {
		return ref{}, false
	}
	num, ok1 := list[len(list)-2].(float64)
	gen, ok2 := list[len(list)-1].(float64)
	return ref{int(num), int(gen)}, ok1 && ok2
}

func word(w []byte) any {
	switch string(w) {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	if c := w[0]; c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9') {
		// Some writers double the sign, and every reader takes it as one.
		if n, err := strconv.ParseFloat(string(bytes.Replace(w, []byte("--"), []byte("-"), 1)), 64); err == nil && n == n && n < 1e15 && n > -1e15 {
			return n
		}
	}
	return operator(w)
}

func (s *scanner) dict(depth int) dict {
	out, pending := dict{}, []any{}
	for {
		v, ok := s.next(depth + 1)
		if _, closes := v.(end); !ok || closes {
			break
		}
		pending = append(reduceRef(pending, v), lastUnlessRef(pending, v)...)
	}
	for i := 0; i+1 < len(pending); i += 2 {
		key, ok := pending[i].(name)
		if !ok {
			i-- // A value is missing or there is one too many. Look for the next name.
			continue
		}
		out[key] = pending[i+1]
	}
	return out
}

func (s *scanner) name() name {
	out := []byte{}
	for s.at < len(s.data) && !isSpace(s.data[s.at]) && !isDelimiter(s.data[s.at]) {
		c := s.data[s.at]
		if c == '#' && s.at+2 < len(s.data) {
			if n, err := strconv.ParseUint(string(s.data[s.at+1:s.at+3]), 16, 8); err == nil {
				out = append(out, byte(n))
				s.at += 3
				continue
			}
		}
		out = append(out, c)
		s.at++
	}
	return name(out)
}

func (s *scanner) literal() string {
	out, open := []byte{}, 0
	for s.at < len(s.data) {
		c := s.data[s.at]
		s.at++
		switch c {
		case '(':
			if open++; open == 1 {
				continue
			}
		case ')':
			if open--; open == 0 {
				return string(out)
			}
		case '\\':
			if s.at >= len(s.data) {
				return string(out)
			}
			c = s.data[s.at]
			s.at++
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if s.at < len(s.data) && s.data[s.at] == '\n' {
					s.at++
				}
				continue
			case '\n':
				continue
			case '0', '1', '2', '3', '4', '5', '6', '7':
				n := int(c - '0')
				for i := 0; i < 2 && s.at < len(s.data) && s.data[s.at] >= '0' && s.data[s.at] <= '7'; i++ {
					n = n*8 + int(s.data[s.at]-'0')
					s.at++
				}
				c = byte(n)
			}
		}
		out = append(out, c)
	}
	return string(out)
}

func (s *scanner) hex() string {
	s.at++
	out, half, has := []byte{}, byte(0), false
	for s.at < len(s.data) {
		c := s.data[s.at]
		s.at++
		var n byte
		switch {
		case c == '>':
			if has {
				out = append(out, half<<4)
			}
			return string(out)
		case c >= '0' && c <= '9':
			n = c - '0'
		case c >= 'a' && c <= 'f':
			n = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			n = c - 'A' + 10
		default:
			continue
		}
		if has {
			out = append(out, half<<4|n)
		}
		half, has = n, !has
	}
	return string(out)
}
