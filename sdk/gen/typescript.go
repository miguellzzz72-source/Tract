package main

import (
	"fmt"
	"strings"
)

const tsHeader = `// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

import { type Caller, type Options, type Upload, pages, seg } from './core.js'

/** An amount in minor units, as cents are. It is a bigint when it does not fit in a number. */
export type Minor = number | bigint
/** An object whose fields depend on you or on the provider. */
export type Fields = Record<string, unknown>

`

func tsType(t typ) string {
	switch t.Kind {
	case kString, kTime:
		return "string"
	case kEnum:
		return "'" + strings.Join(t.Enum, "' | '") + "'"
	case kInt, kNumber:
		return "number"
	case kBig:
		return "Minor"
	case kBool:
		return "boolean"
	case kArray:
		of := tsType(*t.Of)
		if strings.Contains(of, "|") {
			of = "(" + of + ")"
		}
		return of + "[]"
	case kRef:
		return t.Ref
	}
	return "Fields"
}

func tsDoc(b *strings.Builder, indent, doc string) {
	if doc != "" {
		fmt.Fprintf(b, "%s/** %s */\n", indent, strings.ReplaceAll(strings.Join(strings.Fields(doc), " "), "*/", "* /"))
	}
}

func tsFields(b *strings.Builder, fields []field) {
	for _, f := range fields {
		tsDoc(b, "  ", f.Doc)
		optional, null := "?", ""
		if f.Required {
			optional = ""
		}
		if f.Nullable {
			null = " | null"
		}
		fmt.Fprintf(b, "  %s%s: %s%s\n", f.Name, optional, tsType(f.Type), null)
	}
}

func writeTS(a *api) string {
	var b strings.Builder
	b.WriteString(tsHeader)
	for _, s := range a.Schemas {
		fmt.Fprintf(&b, "export interface %s {\n", s.Name)
		tsFields(&b, s.Fields)
		b.WriteString("}\n\n")
	}
	for _, g := range a.Groups {
		for _, o := range g.Ops {
			if len(o.Query) > 0 {
				fmt.Fprintf(&b, "export interface %sQuery {\n", title(g.Name)+title(o.Method))
				tsFields(&b, o.Query)
				if o.Filters {
					b.WriteString("  /** Filters are field_operator, as in status_eq or created_at_gte. */\n  [filter: `${string}_${string}`]: unknown\n")
				}
				b.WriteString("}\n\n")
			}
			if len(o.Form) > 0 {
				fmt.Fprintf(&b, "export interface %sForm {\n", title(g.Name)+title(o.Method))
				tsFields(&b, o.Form)
				b.WriteString("}\n\n")
			}
		}
		fmt.Fprintf(&b, "export class %s {\n  constructor(protected readonly api: Caller) {}\n", title(g.Name))
		for _, o := range g.Ops {
			tsMethod(&b, g.Name, o)
		}
		b.WriteString("}\n\n")
	}
	b.WriteString("/** Every group of operations. */\nexport class Groups {\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "  readonly %s: %s\n", g.Name, title(g.Name))
	}
	b.WriteString("\n  constructor(api: Caller) {\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "    this.%s = new %s(api)\n", g.Name, title(g.Name))
	}
	b.WriteString("  }\n}\n")
	return b.String()
}

func tsMethod(b *strings.Builder, group string, o operation) {
	var params, call []string
	path := o.Path
	for _, p := range o.PathParams {
		params = append(params, camel(p)+": string")
		path = strings.ReplaceAll(path, "{"+p+"}", "${seg("+camel(p)+")}")
	}
	quote := "'"
	if len(o.PathParams) > 0 {
		quote = "`"
	}
	if o.Body != nil {
		params, call = append(params, "body: "+tsType(*o.Body)), append(call, "body")
	}
	if o.File {
		params, call = append(params, "file: Upload"), append(call, "file")
		if len(o.Form) > 0 {
			params, call = append(params, "form: "+title(group)+title(o.Method)+"Form"), append(call, "form")
		}
	}
	name := title(group) + title(o.Method)
	if len(o.Query) > 0 {
		needed := " = {}"
		for _, f := range o.Query {
			if f.Required {
				needed = ""
			}
		}
		params, call = append(params, "query: "+name+"Query"+needed), append(call, "query")
	}
	out := "void"
	if o.Out != nil {
		out = tsType(*o.Out)
	}
	given := "{}"
	if len(call) > 0 {
		given = "{ " + strings.Join(call, ", ") + " }"
	}
	b.WriteString("\n")
	tsDoc(b, "  ", o.Doc)
	fmt.Fprintf(b, "  %s(%s): Promise<%s> {\n    return this.api.call('%s', %s%s%s, %s, options)\n  }\n",
		o.Method, strings.Join(append(params, "options?: Options"), ", "), out, o.Verb, quote, path, quote, given)
	if !o.Paged() {
		return
	}
	var ids []string
	for _, p := range o.PathParams {
		ids = append(ids, camel(p))
	}
	of := tsType(*o.Out.Of)
	fmt.Fprintf(b, "\n  /** The same as %s, one after the other, page after page. */\n  %sAll(%s): AsyncGenerator<%s> {\n    return pages((page) => this.%s(%s), query)\n  }\n",
		o.Method, o.Method, strings.Join(append(params, "options?: Options"), ", "), of, o.Method, strings.Join(append(ids, "page", "options"), ", "))
}
