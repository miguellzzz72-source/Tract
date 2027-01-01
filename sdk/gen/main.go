// Command gen writes the client libraries from openapi/tract.yaml. Run it from the root of
// the repository: go run ./sdk/gen
package main

import (
	"errors"
	"fmt"
	"go/format"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run() error {
	api, err := load("openapi/tract.yaml", "sdk/gen/operations.txt")
	if err != nil {
		return err
	}
	golang, err := format.Source([]byte(writeGo(api)))
	if err != nil {
		return fmt.Errorf("the Go library: %w", err)
	}
	for path, text := range map[string]string{
		"sdk/typescript/src/generated.ts":                          writeTS(api),
		"sdk/python/src/tract/_generated.py":                       writePython(api),
		"sdk/go/generated.go":                                      string(golang),
		"sdk/dotnet/src/Model.cs":                                  writeCSharpModel(api),
		"sdk/dotnet/src/Groups.cs":                                 writeCSharpGroups(api),
		"sdk/php/src/Generated.php":                                writePHP(api),
		"sdk/java/src/main/java/dev/pages/tractledger/Model.java":  writeJavaModel(api),
		"sdk/java/src/main/java/dev/pages/tractledger/Groups.java": writeJavaGroups(api),
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Kinds of a type.
const (
	kString = "string"
	kEnum   = "enum"
	kTime   = "time"
	kInt    = "int"
	kBig    = "big" // An amount in minor units, which has no largest value.
	kNumber = "number"
	kBool   = "bool"
	kArray  = "array"
	kRef    = "ref"
	kObject = "object" // With whatever fields it has.
	kFile   = "file"
)

type typ struct {
	Kind string
	Of   *typ
	Ref  string
	Enum []string
}

type field struct {
	Name     string
	Type     typ
	Required bool
	Nullable bool
	Doc      string
}

type schema struct {
	Name   string
	Fields []field
	// Answer says that the server sends it, so some fields are always there.
	Answer bool
}

type operation struct {
	Group, Method, Verb, Path, Doc string
	// PathParams are in the order of the path.
	PathParams []string
	Query      []field
	// Filters says that it takes field_operator=value too.
	Filters bool
	Body    *typ
	// File says that the body is a form with a file, and Form has its other fields.
	File bool
	Form []field
	Out  *typ
}

// Paged says that the answer is a page of a list.
func (o operation) Paged() bool {
	return o.Out != nil && o.Out.Kind == kArray &&
		slices.ContainsFunc(o.Query, func(f field) bool { return f.Name == "limit" }) &&
		slices.ContainsFunc(o.Query, func(f field) bool { return f.Name == "offset" })
}

type group struct {
	Name string
	Ops  []operation
}

type api struct {
	Schemas []schema
	Groups  []group
}

// node is a part of the document that keeps its order.
type node struct{ *yaml.Node }

func (n node) get(keys ...string) node {
	for _, key := range keys {
		found := node{}
		if n.Node != nil && n.Kind == yaml.MappingNode {
			for i := 0; i < len(n.Content); i += 2 {
				if n.Content[i].Value == key {
					found = node{n.Content[i+1]}
				}
			}
		}
		n = found
	}
	return n
}

func (n node) text() string {
	if n.Node == nil {
		return ""
	}
	return strings.TrimSpace(n.Value)
}

func (n node) each(do func(key string, value node)) {
	if n.Node == nil {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		do(n.Content[i].Value, node{n.Content[i+1]})
	}
}

func (n node) items() []node {
	if n.Node == nil {
		return nil
	}
	out := make([]node, len(n.Content))
	for i, c := range n.Content {
		out[i] = node{c}
	}
	return out
}

func (n node) strings() []string {
	var out []string
	for _, i := range n.items() {
		out = append(out, i.Value)
	}
	return out
}

func refName(ref string) string { return ref[strings.LastIndex(ref, "/")+1:] }

// renamed are the schemas whose name already means something in one of the languages, or says
// little outside the server.
var renamed = map[string]string{"Record": "StatementLine", "Exception": "Finding", "ReconRun": "Run",
	"ResolveExceptionRequest": "ResolveFindingRequest", "ResolveExceptionsRequest": "ResolveFindingsRequest",
	"ResolveExceptionsResult": "ResolveFindingsResult", "ExceptionSummary": "FindingSummary", "ReconciliationSource": "Source"}

func called(schema string) string {
	if name := renamed[schema]; name != "" {
		return name
	}
	return schema
}

func typeOf(name string, s node) typ {
	if ref := s.get("$ref").text(); ref != "" {
		if refName(ref) == "GenericObject" {
			return typ{Kind: kObject}
		}
		return typ{Kind: kRef, Ref: called(refName(ref))}
	}
	if values := s.get("enum").strings(); len(values) > 0 && s.get("type").text() == "string" {
		return typ{Kind: kEnum, Enum: values}
	}
	switch s.get("type").text() {
	case "string":
		switch s.get("format").text() {
		case "date-time":
			return typ{Kind: kTime}
		case "binary":
			return typ{Kind: kFile}
		}
		return typ{Kind: kString}
	case "integer":
		if strings.Contains(s.get("description").text(), "inor units") || name == "balance" || strings.HasSuffix(name, "_balance") {
			return typ{Kind: kBig}
		}
		return typ{Kind: kInt}
	case "number":
		return typ{Kind: kNumber}
	case "boolean":
		return typ{Kind: kBool}
	case "array":
		of := typeOf(name, s.get("items"))
		return typ{Kind: kArray, Of: &of}
	}
	return typ{Kind: kObject}
}

// cut are the descriptions that YAML reads as something else.
var cut []error

// parts finds the schemas that others are made of.
var parts = map[string]node{}

func fieldsOf(s node) []field {
	if ref := s.get("$ref").text(); ref != "" {
		s = parts[refName(ref)]
	}
	var out []field
	for _, part := range s.get("allOf").items() {
		out = append(out, fieldsOf(part)...)
	}
	required := s.get("required").strings()
	s.get("properties").each(func(name string, p node) {
		p.each(func(key string, value node) {
			if value.text() == "" && len(value.Content) == 0 && value.Tag == "!!null" {
				cut = append(cut, fmt.Errorf("%s: a comma without quotes cuts the description at %q", name, key))
			}
		})
		out = append(out, field{Name: name, Type: typeOf(name, p), Required: slices.Contains(required, name),
			Nullable: p.get("nullable").text() == "true", Doc: p.get("description").text()})
	})
	return out
}

// always are the fields that every answer that has them fills in.
var always = []string{"status", "created_at", "currency", "amount", "precision", "balance", "name", "kind"}

type place struct{ group, method string }

// readNames reads where each operation goes, and which ones are left out.
func readNames(path string) (names map[string]place, order []string, left map[string]bool, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	names, left = map[string]place{}, map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '-' {
			_, ids, _ := strings.Cut(line, ":")
			for _, id := range strings.Fields(ids) {
				left[id] = true
			}
			continue
		}
		w := strings.Fields(line)
		if len(w) != 3 {
			return nil, nil, nil, fmt.Errorf("%s: %q", path, line)
		}
		names[w[2]] = place{w[0], w[1]}
		order = append(order, w[2])
	}
	return names, order, left, nil
}

func load(spec, namesFile string) (*api, error) {
	raw, err := os.ReadFile(spec)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	root := node{doc.Content[0]}
	root.get("components", "schemas").each(func(name string, s node) { parts[name] = s })
	names, order, left, err := readNames(namesFile)
	if err != nil {
		return nil, err
	}

	found := map[string]operation{}
	var problems []error
	root.get("paths").each(func(path string, methods node) {
		methods.each(func(verb string, o node) {
			id := o.get("operationId").text()
			if id == "" || left[id] || strings.HasPrefix(path, "/console/") {
				return
			}
			at, ok := names[id]
			if !ok {
				problems = append(problems, fmt.Errorf("%s says nothing about %s", namesFile, id))
				return
			}
			found[id] = readOperation(root, at, verb, path, o)
		})
	})
	out := &api{}
	for _, id := range order {
		o, ok := found[id]
		if !ok {
			problems = append(problems, fmt.Errorf("%s is not in the document", id))
			continue
		}
		if len(out.Groups) == 0 || out.Groups[len(out.Groups)-1].Name != o.Group {
			out.Groups = append(out.Groups, group{Name: o.Group})
		}
		g := &out.Groups[len(out.Groups)-1]
		g.Ops = append(g.Ops, o)
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	out.Schemas = usedSchemas(root, out.Groups)
	if len(cut) > 0 {
		return nil, errors.Join(cut...)
	}
	return out, nil
}

func readOperation(root node, at place, verb, path string, o node) operation {
	op := operation{Group: at.group, Method: at.method, Verb: strings.ToUpper(verb), Path: path, Doc: sentence(o)}
	for _, p := range o.get("parameters").items() {
		if ref := p.get("$ref").text(); ref != "" {
			p = root.get("components", "parameters", refName(ref))
		}
		name := p.get("name").text()
		switch p.get("in").text() {
		case "path":
			op.PathParams = append(op.PathParams, name)
		case "query":
			op.Query = append(op.Query, field{Name: name, Type: typeOf(name, p.get("schema")), Required: p.get("required").text() == "true", Doc: p.get("description").text()})
			op.Filters = op.Filters || name == "logical_operator"
		}
	}
	slices.SortStableFunc(op.PathParams, func(a, b string) int {
		return strings.Index(path, "{"+a+"}") - strings.Index(path, "{"+b+"}")
	})
	content := o.get("requestBody", "content")
	if form := content.get("multipart/form-data", "schema"); form.Node != nil {
		op.File = true
		for _, f := range fieldsOf(form) {
			if f.Type.Kind != kFile {
				op.Form = append(op.Form, f)
			}
		}
	} else if body := content.get("application/json", "schema"); body.Node != nil {
		t := typeOf("", body)
		op.Body = &t
	}
	for _, status := range []string{"200", "201", "202"} {
		if answer := o.get("responses", status, "content", "application/json", "schema"); answer.Node != nil {
			t := typeOf("", answer)
			op.Out = &t
			break
		}
	}
	return op
}

func sentence(o node) string {
	text := o.get("summary").text()
	if more := o.get("description").text(); more != "" {
		text += ". " + strings.Join(strings.Fields(more), " ")
	}
	return strings.TrimSuffix(text, ".") + "."
}

// usedSchemas keeps the schemas that an operation reaches, in the order of the document.
func usedSchemas(root node, groups []group) []schema {
	all := map[string]node{}
	root.get("components", "schemas").each(func(name string, s node) { all[called(name)] = s })
	sent, answered := map[string]bool{}, map[string]bool{}
	var walk func(t *typ, seen map[string]bool)
	walk = func(t *typ, seen map[string]bool) {
		if t == nil {
			return
		}
		walk(t.Of, seen)
		if t.Kind != kRef || seen[t.Ref] {
			return
		}
		seen[t.Ref] = true
		for _, f := range fieldsOf(all[t.Ref]) {
			walk(&f.Type, seen)
		}
	}
	for _, g := range groups {
		for _, o := range g.Ops {
			walk(o.Body, sent)
			walk(o.Out, answered)
		}
	}
	var out []schema
	root.get("components", "schemas").each(func(name string, s node) {
		name = called(name)
		if !sent[name] && !answered[name] {
			return
		}
		made := schema{Name: name, Fields: fieldsOf(s), Answer: answered[name] && !sent[name]}
		for i := range made.Fields {
			f := &made.Fields[i]
			if made.Answer && (i == 0 && strings.HasSuffix(f.Name, "_id") || slices.Contains(always, f.Name)) {
				f.Required = true
			}
		}
		out = append(out, made)
	})
	return out
}

// Names in the style of each language.

func title(name string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' }) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

func camel(name string) string {
	t := title(name)
	return strings.ToLower(t[:1]) + t[1:]
}

func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' && i > 0 && (name[i-1] < 'A' || name[i-1] > 'Z') {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ReplaceAll(strings.ToLower(b.String()), "-", "_")
}
