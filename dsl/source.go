package dsl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// MaxSourceBytes bounds the work of parsing one DSL document.
const MaxSourceBytes = 1 << 20

// Diagnostic identifies an actionable problem in the YAML source. Path uses
// zero-based list indices; Line and Column are one-based.
type Diagnostic struct {
	Code    string
	Path    string
	Line    int
	Column  int
	Message string
}

type location struct{ line, column int }

type compiler struct {
	locations   map[string]location
	diagnostics []Diagnostic
}

func (c *compiler) add(code, path, message string) {
	for p := path; p != ""; {
		if loc, ok := c.locations[p]; ok {
			c.diagnose(code, path, loc, message)
			return
		}
		i := strings.LastIndexAny(p, ".[")
		if i == -1 {
			break
		}
		p = p[:i]
	}
	loc, ok := c.locations["$"]
	if !ok {
		loc = location{1, 1}
	}
	c.diagnose(code, path, loc, message)
}

func (c *compiler) diagnose(code, path string, loc location, message string) {
	c.diagnostics = append(c.diagnostics, Diagnostic{code, path, loc.line, loc.column, message})
}

var yamlErrorLine = regexp.MustCompile(`^yaml: line (\d+):`)

func (c *compiler) yamlError(err error) {
	line := 1
	if match := yamlErrorLine.FindStringSubmatch(err.Error()); len(match) != 0 {
		line, _ = strconv.Atoi(match[1])
	}
	c.diagnose("INVALID_YAML", "$", location{line, 1}, err.Error())
}

func (c *compiler) parse(source []byte) value {
	if len(source) > MaxSourceBytes {
		c.add("DOCUMENT_TOO_LARGE", "$", "YAML document exceeds 1 MiB")
		return value{}
	}
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	var doc, next yaml.Node
	if err := decoder.Decode(&doc); errors.Is(err, io.EOF) {
		c.add("EMPTY_DOCUMENT", "$", "expected one YAML document")
		return value{}
	} else if err != nil {
		c.yamlError(err)
		return value{}
	}
	if err := decoder.Decode(&next); err == nil {
		c.diagnose("MULTIPLE_DOCUMENTS", "$", location{next.Line, next.Column}, "expected only one YAML document")
	} else if !errors.Is(err, io.EOF) {
		c.yamlError(err)
	}
	return c.value("$", doc.Content[0])
}

// value is a cursor into the YAML AST, not a decoded Go map. Keeping the nodes
// retains decimal spelling, source positions, and duplicate keys for checking.
type value struct {
	c    *compiler
	path string
	node *yaml.Node
}

func (c *compiler) value(path string, node *yaml.Node) value {
	if node != nil {
		c.locations[path] = location{node.Line, node.Column}
	}
	return value{c, path, node}
}

func (v value) error(code, format string, args ...any) {
	v.c.add(code, v.path, fmt.Sprintf(format, args...))
}

func fieldPath(parent, key string) string {
	if parent == "$" {
		return key
	}
	return parent + "." + key
}

type object struct {
	parent value
	fields map[string]*yaml.Node
}

func (o object) get(key string) value {
	return o.parent.c.value(fieldPath(o.parent.path, key), o.fields[key])
}

func (v value) object(allowed ...string) object {
	o := object{parent: v}
	if v.node == nil {
		return o
	}
	if v.node.Kind != yaml.MappingNode || v.node.Tag != "!!map" {
		v.error("WRONG_TYPE", "expected a YAML mapping")
		return o
	}
	o.fields = make(map[string]*yaml.Node, len(allowed))
	for i := 0; i < len(v.node.Content); i += 2 {
		key := v.node.Content[i]
		loc := location{key.Line, key.Column}
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			v.c.diagnose("WRONG_TYPE", v.path, loc, "expected a string key (merge keys are not supported)")
			continue
		}
		path := fieldPath(v.path, key.Value)
		if !slices.Contains(allowed, key.Value) {
			v.c.diagnose("UNKNOWN_FIELD", path, loc, fmt.Sprintf("unknown field %q", key.Value))
			continue
		}
		if _, exists := o.fields[key.Value]; exists {
			v.c.diagnose("DUPLICATE_FIELD", path, loc, fmt.Sprintf("duplicate field %q", key.Value))
			continue
		}
		o.fields[key.Value] = v.node.Content[i+1]
	}
	return o
}

func (v value) list(maxItems int) []value {
	if v.node == nil {
		return nil
	}
	if v.node.Kind != yaml.SequenceNode || v.node.Tag != "!!seq" {
		v.error("WRONG_TYPE", "expected a YAML sequence")
		return nil
	}
	if len(v.node.Content) > maxItems {
		v.error("TOO_MANY_ITEMS", "expected at most %d entries", maxItems)
		return nil
	}
	out := make([]value, 0, len(v.node.Content))
	for i, node := range v.node.Content {
		out = append(out, v.c.value(fmt.Sprintf("%s[%d]", v.path, i), node))
	}
	return out
}

func (v value) text() string {
	if v.node == nil {
		return ""
	}
	if v.node.Kind != yaml.ScalarNode || v.node.Tag != "!!str" {
		v.error("WRONG_TYPE", "expected a string")
		return ""
	}
	return v.node.Value
}

func (v value) requiredText() string {
	text := v.text()
	if v.node == nil || (v.node.Tag == "!!str" && strings.TrimSpace(text) == "") {
		v.error("REQUIRED_FIELD", "expected a non-empty string")
		return ""
	}
	return text
}

func (v value) integer() (int, bool) {
	if v.node == nil {
		return 0, false
	}
	n, err := strconv.Atoi(v.node.Value)
	if v.node.Kind != yaml.ScalarNode || v.node.Tag != "!!int" || err != nil || strconv.Itoa(n) != v.node.Value {
		v.error("WRONG_TYPE", "expected a base-10 integer")
		return 0, false
	}
	return n, true
}

func (v value) boolean() bool {
	if v.node == nil {
		return false
	}
	b, err := strconv.ParseBool(v.node.Value)
	if v.node.Kind != yaml.ScalarNode || v.node.Tag != "!!bool" || err != nil {
		v.error("WRONG_TYPE", "expected a boolean")
		return false
	}
	return b
}
