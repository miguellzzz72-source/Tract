package main

import (
	"fmt"
	"strings"
)

const goHeader = `// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

package tract

import (
	"context"
	"iter"
	"math/big"
	"net/http"
	"time"
)

`

func goType(t typ) string {
	switch t.Kind {
	case kString, kEnum:
		return "string"
	case kTime:
		return "*time.Time"
	case kInt:
		return "int64"
	case kBig:
		return "*big.Int"
	case kNumber:
		return "float64"
	case kBool:
		return "bool"
	case kArray:
		return "[]" + goType(*t.Of)
	case kRef:
		return t.Ref
	}
	return "map[string]any"
}

// goName writes a name the way Go does, with its initials in capitals.
func goName(name string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == '-' }) {
		switch strings.ToLower(w) {
		case "id", "url", "api", "ip", "qr", "ui", "txid":
			w = strings.ToUpper(w)
		default:
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		b.WriteString(w)
	}
	return b.String()
}

func goDoc(b *strings.Builder, indent, doc string) {
	if doc != "" {
		fmt.Fprintf(b, "%s// %s\n", indent, strings.Join(strings.Fields(doc), " "))
	}
}

func goField(b *strings.Builder, f field) {
	doc := f.Doc
	if f.Type.Kind == kEnum {
		doc = strings.TrimSpace(strings.TrimSuffix(doc, ".") + ". One of " + strings.Join(f.Type.Enum, ", ") + ".")
		doc = strings.TrimPrefix(doc, ". ")
	}
	goDoc(b, "\t", doc)
	kind := goType(f.Type)
	if f.Type.Kind == kRef {
		kind = "*" + kind
	}
	omit := ",omitempty"
	if f.Required {
		omit = ""
	}
	fmt.Fprintf(b, "\t%s %s `json:\"%s%s\"`\n", goName(f.Name), kind, f.Name, omit)
}

func writeGo(a *api) string {
	var b strings.Builder
	b.WriteString(goHeader)
	for _, s := range a.Schemas {
		fmt.Fprintf(&b, "type %s struct {\n", s.Name)
		for _, f := range s.Fields {
			goField(&b, f)
		}
		b.WriteString("}\n\n")
	}
	for _, g := range a.Groups {
		name := title(g.Name)
		service := name + "Service"
		fmt.Fprintf(&b, "// %s is the %s group of operations.\ntype %s struct{ api *Client }\n\n", service, g.Name, service)
		for _, o := range g.Ops {
			goMethod(&b, name, service, o)
		}
	}
	b.WriteString("// Groups has every group of operations.\ntype Groups struct {\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "\t%s *%sService\n", title(g.Name), title(g.Name))
	}
	b.WriteString("}\n\nfunc newGroups(c *Client) Groups {\n\treturn Groups{\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "\t\t%s: &%sService{c},\n", title(g.Name), title(g.Name))
	}
	b.WriteString("\t}\n}\n")
	return b.String()
}

func goMethod(b *strings.Builder, group, service string, o operation) {
	method := title(o.Method)
	params, ids := []string{"ctx context.Context"}, []string{}
	path := `"` + o.Path + `"`
	for _, p := range o.PathParams {
		name := camel(p)
		params, ids = append(params, name+" string"), append(ids, name)
		path = strings.ReplaceAll(path, "{"+p+"}", `" + seg(`+name+`) + "`)
	}
	path = strings.TrimSuffix(path, ` + ""`)
	given := []string{}
	if o.Body != nil {
		kind := goType(*o.Body)
		params, given = append(params, "body "+kind), append(given, "body: body")
	}
	if o.File {
		params, given = append(params, "file File"), append(given, "file: &file")
	}
	extra := func(suffix string, fields []field, filters bool) {
		name := group + method + suffix
		fmt.Fprintf(b, "// %s has what %s takes besides its first arguments. Zero values are left out.\ntype %s struct {\n", name, method, name)
		for _, f := range fields {
			goField(b, f)
		}
		if filters {
			b.WriteString("\t// Filters are field_operator, as in status_eq or created_at_gte.\n\tFilters map[string]string `json:\"-\"`\n")
		}
		b.WriteString("}\n\n")
		params = append(params, strings.ToLower(suffix)+" "+name)
	}
	if len(o.Form) > 0 {
		extra("Form", o.Form, false)
		given = append(given, "form: form")
	}
	if len(o.Query) > 0 {
		extra("Query", o.Query, o.Filters)
		given = append(given, "query: query")
		if o.Filters {
			given = append(given, "filters: query.Filters")
		}
	}
	verb := map[string]string{"GET": "http.MethodGet", "POST": "http.MethodPost", "PUT": "http.MethodPut", "DELETE": "http.MethodDelete"}[o.Verb]
	ask := "request{" + strings.Join(given, ", ") + "}"
	fmt.Fprintf(b, "// %s: %s\n", method, strings.Join(strings.Fields(o.Doc), " "))
	if o.Out == nil {
		fmt.Fprintf(b, "func (s *%s) %s(%s) error {\n\treturn s.api.call(ctx, %s, %s, %s, nil)\n}\n\n", service, method, strings.Join(params, ", "), verb, path, ask)
		return
	}
	out, zero := goType(*o.Out), "out"
	if o.Out.Kind == kRef {
		zero = "&out"
		fmt.Fprintf(b, "func (s *%s) %s(%s) (*%s, error) {\n", service, method, strings.Join(params, ", "), out)
	} else {
		fmt.Fprintf(b, "func (s *%s) %s(%s) (%s, error) {\n", service, method, strings.Join(params, ", "), out)
	}
	fmt.Fprintf(b, "\tvar out %s\n\tif err := s.api.call(ctx, %s, %s, %s, &out); err != nil {\n\t\treturn nil, err\n\t}\n\treturn %s, nil\n}\n\n", out, verb, path, ask, zero)
	if !o.Paged() {
		return
	}
	of := goType(*o.Out.Of)
	fmt.Fprintf(b, "// %sAll is the same as %s, one after the other, page after page.\nfunc (s *%s) %sAll(%s) iter.Seq2[%s, error] {\n\treturn pages(query.Limit, func(limit, offset int64) ([]%s, error) {\n\t\tquery.Limit, query.Offset = limit, offset\n\t\treturn s.%s(%s)\n\t})\n}\n\n",
		method, method, service, method, strings.Join(params, ", "), of, of, method, strings.Join(append(append([]string{"ctx"}, ids...), "query"), ", "))
}
