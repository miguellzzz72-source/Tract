package main

import (
	"fmt"
	"slices"
	"strings"
)

const javaHeader = `// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

package dev.pages.tractledger;

`

// javaType is what a getter gives. Every one may be null, because the server leaves out what is empty.
func javaType(t typ) string {
	switch t.Kind {
	case kString, kEnum:
		return "String"
	case kTime:
		return "OffsetDateTime"
	case kInt:
		return "Long"
	case kBig:
		return "BigInteger"
	case kNumber:
		return "BigDecimal"
	case kBool:
		return "Boolean"
	case kArray:
		return "List<" + javaType(*t.Of) + ">"
	case kRef:
		return t.Ref
	}
	return "Map<String, Object>"
}

// javaRead is the expression that reads a value of a type from what JSON gave.
func javaRead(t typ, from string) string {
	switch t.Kind {
	case kString, kEnum:
		return "textOf(" + from + ")"
	case kTime:
		return "time(" + from + ")"
	case kInt:
		return "whole(" + from + ")"
	case kBig:
		return "big(" + from + ")"
	case kNumber:
		return "number(" + from + ")"
	case kBool:
		return "(Boolean) " + from
	case kArray:
		return "listed(" + from + ", x -> " + javaRead(*t.Of, "x") + ")"
	case kRef:
		return "made(" + from + ", " + t.Ref + "::new)"
	}
	return "objectOf(" + from + ")"
}

// javaName writes a name as Java does. The words of the language get a mark at the end.
func javaName(name string) string {
	n := camel(name)
	if slices.Contains([]string{"case", "class", "default", "import", "new", "package", "return", "switch", "void", "wait", "notify"}, n) {
		return n + "_"
	}
	return n
}

func javaDoc(b *strings.Builder, indent, doc string) {
	if doc != "" {
		doc = strings.NewReplacer("*/", "* /", "&", "&amp;", "<", "&lt;", ">", "&gt;", "@", "{@literal @}").Replace(strings.Join(strings.Fields(doc), " "))
		fmt.Fprintf(b, "%s/** %s */\n", indent, doc)
	}
}

func javaClass(b *strings.Builder, name string, fields []field, filters bool) {
	fmt.Fprintf(b, "    public static final class %s extends Item {\n        public %s() {}\n\n        %s(Map<String, Object> fields) {\n            super(fields);\n        }\n", name, name, name)
	for _, f := range fields {
		doc := f.Doc
		if f.Type.Kind == kEnum {
			doc = strings.TrimPrefix(strings.TrimSpace(strings.TrimSuffix(doc, ".")+". One of "+strings.Join(f.Type.Enum, ", ")+"."), ". ")
		}
		b.WriteString("\n")
		javaDoc(b, "        ", doc)
		fmt.Fprintf(b, "        public %s %s() {\n            return %s;\n        }\n\n", javaType(f.Type), javaName(f.Name), javaRead(f.Type, fmt.Sprintf("get(%q)", f.Name)))
		fmt.Fprintf(b, "        public %s %s(%s value) {\n            set(%q, value);\n            return this;\n        }\n", name, javaName(f.Name), javaType(f.Type), f.Name)
	}
	if filters {
		fmt.Fprintf(b, "\n        /** Filters by field_operator, as in status_eq or created_at_gte. */\n        public %s filter(String name, Object value) {\n            set(name, value);\n            return this;\n        }\n", name)
	}
	b.WriteString("    }\n\n")
}

func writeJavaModel(a *api) string {
	var b strings.Builder
	b.WriteString(javaHeader + `import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;

/** What is sent and what comes back. Anything may be null: the server leaves out what is empty. */
public final class Model {
    private Model() {}

`)
	for _, s := range a.Schemas {
		javaClass(&b, s.Name, s.Fields, false)
	}
	for _, g := range a.Groups {
		for _, o := range g.Ops {
			if len(o.Query) > 0 {
				javaClass(&b, title(g.Name)+title(o.Method)+"Query", o.Query, o.Filters)
			}
			if len(o.Form) > 0 {
				javaClass(&b, title(g.Name)+title(o.Method)+"Form", o.Form, false)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n}\n"
}

func writeJavaGroups(a *api) string {
	var b strings.Builder
	b.WriteString(javaHeader + `import static dev.pages.tractledger.Item.listed;
import static dev.pages.tractledger.Item.made;
import static dev.pages.tractledger.Item.objectOf;
import static dev.pages.tractledger.Item.textOf;

import dev.pages.tractledger.Model.*;
import java.util.List;
import java.util.Map;

/** Every group of operations. */
public class Groups {
`)
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "    public final %s %s;\n", title(g.Name), g.Name)
	}
	b.WriteString("\n    Groups(Caller api) {\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "        %s = new %s(api);\n", g.Name, title(g.Name))
	}
	b.WriteString("    }\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "\n    public static class %s {\n        final Caller api;\n\n        %s(Caller api) {\n            this.api = api;\n        }\n", title(g.Name), title(g.Name))
		for _, o := range g.Ops {
			javaMethod(&b, title(g.Name), o)
		}
		b.WriteString("    }\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func javaMethod(b *strings.Builder, group string, o operation) {
	var params, names []string
	path := `"` + o.Path + `"`
	for _, p := range o.PathParams {
		n := javaName(p)
		params, names = append(params, "String "+n), append(names, n)
		path = strings.ReplaceAll(path, "{"+p+"}", `" + Caller.seg(`+n+`) + "`)
	}
	path = strings.TrimSuffix(path, ` + ""`)
	body, file, form, query := "null", "null", "null", "null"
	if o.Body != nil {
		params, names, body = append(params, javaType(*o.Body)+" body"), append(names, "body"), "body"
	}
	if o.File {
		params, names, file = append(params, "Upload file"), append(names, "file"), "file"
		if len(o.Form) > 0 {
			params, names, form = append(params, group+title(o.Method)+"Form form"), append(names, "form"), "form"
		}
	}
	queryClass := group + title(o.Method) + "Query"
	given := append([]string{}, names...)
	bare := append([]string{}, params...)
	if len(o.Query) > 0 {
		params, names, query = append(params, queryClass+" query"), append(names, "query"), "query"
	}
	call := fmt.Sprintf("api.call(%q, %s, %s, %s, %s, %s)", o.Verb, path, query, body, file, form)
	out, back := "void", call+";"
	if o.Out != nil {
		out, back = javaType(*o.Out), "return "+javaRead(*o.Out, call)+";"
	}
	method := javaName(o.Method)
	b.WriteString("\n")
	javaDoc(b, "        ", o.Doc)
	fmt.Fprintf(b, "        public %s %s(%s) {\n            %s\n        }\n", out, method, strings.Join(params, ", "), back)
	if len(o.Query) > 0 && !slices.ContainsFunc(o.Query, func(f field) bool { return f.Required }) {
		turn := "return "
		if out == "void" {
			turn = ""
		}
		fmt.Fprintf(b, "\n        /** The same, with nothing more to say. */\n        public %s %s(%s) {\n            %s%s(%s);\n        }\n",
			out, method, strings.Join(bare, ", "), turn, method, strings.Join(append(given, "new "+queryClass+"()"), ", "))
	}
	if o.Paged() {
		of := javaType(*o.Out.Of)
		ask := strings.Join(append(append([]string{}, names[:len(names)-1]...), "page(query, limit, offset)"), ", ")
		fmt.Fprintf(b, "\n        /** The same as %s, one after the other, page after page. */\n        public Iterable<%s> %sAll(%s) {\n            return Caller.pages(query.limit(), (limit, offset) -> %s(%s));\n        }\n",
			method, of, o.Method, strings.Join(params, ", "), method,
			strings.Replace(ask, "page(query, limit, offset)", "new "+queryClass+"(Caller.page(query, limit, offset))", 1))
	}
}
