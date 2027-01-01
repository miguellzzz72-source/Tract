package main

import (
	"fmt"
	"slices"
	"strings"
)

const csHeader = `// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".
#nullable enable

`

// csType is never null itself: every property of an answer may be, and says so with a mark.
func csType(t typ) string {
	switch t.Kind {
	case kString, kEnum:
		return "string"
	case kTime:
		return "DateTimeOffset"
	case kInt:
		return "long"
	case kBig:
		return "BigInteger"
	case kNumber:
		return "decimal"
	case kBool:
		return "bool"
	case kArray:
		return "List<" + csType(*t.Of) + ">"
	case kRef:
		return t.Ref
	}
	return "Dictionary<string, object?>"
}

func csDoc(b *strings.Builder, indent, doc string) {
	if doc != "" {
		doc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(strings.Join(strings.Fields(doc), " "))
		fmt.Fprintf(b, "%s/// <summary>%s</summary>\n", indent, doc)
	}
}

func csClass(b *strings.Builder, name string, fields []field, filters, answer bool) {
	fmt.Fprintf(b, "public sealed class %s\n{\n", name)
	for i, f := range fields {
		if i > 0 {
			b.WriteString("\n")
		}
		doc := f.Doc
		if f.Type.Kind == kEnum {
			doc = strings.TrimPrefix(strings.TrimSpace(strings.TrimSuffix(doc, ".")+". One of "+strings.Join(f.Type.Enum, ", ")+"."), ". ")
		}
		csDoc(b, "    ", doc)
		property := title(f.Name)
		if property == name {
			property += "Value" // C# does not let a member have the name of its class.
		}
		fmt.Fprintf(b, "    [JsonPropertyName(%q)]\n    public %s? %s { get; set; }\n", f.Name, csType(f.Type), property)
	}
	if filters {
		b.WriteString("\n    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>\n    [JsonIgnore]\n    public Dictionary<string, object> Filters { get; } = [];\n")
	}
	if answer {
		b.WriteString("\n    /// <summary>What the server sent and this version does not know.</summary>\n    [JsonExtensionData]\n    public Dictionary<string, JsonElement>? More { get; set; }\n")
	}
	b.WriteString("}\n\n")
}

func writeCSharpModel(a *api) string {
	var b strings.Builder
	b.WriteString(csHeader + "using System.Numerics;\nusing System.Text.Json;\nusing System.Text.Json.Serialization;\n\nnamespace TractLedger;\n\n")
	for _, s := range a.Schemas {
		csClass(&b, s.Name, s.Fields, false, true)
	}
	for _, g := range a.Groups {
		for _, o := range g.Ops {
			if len(o.Query) > 0 {
				csClass(&b, title(g.Name)+title(o.Method)+"Query", o.Query, o.Filters, false)
			}
			if len(o.Form) > 0 {
				csClass(&b, title(g.Name)+title(o.Method)+"Form", o.Form, false, false)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func writeCSharpGroups(a *api) string {
	var b strings.Builder
	b.WriteString(csHeader + "namespace TractLedger;\n\n/// <summary>Every group of operations.</summary>\npublic class Groups\n{\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "    public %s %s { get; }\n", title(g.Name), title(g.Name))
	}
	b.WriteString("\n    internal Groups(Caller api)\n    {\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "        %s = new %s(api);\n", title(g.Name), title(g.Name))
	}
	b.WriteString("    }\n}\n\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "/// <summary>The %s group of operations.</summary>\npublic class %s\n{\n    private protected readonly Caller Api;\n\n    internal %s(Caller api) => Api = api;\n", g.Name, title(g.Name), title(g.Name))
		for _, o := range g.Ops {
			csMethod(&b, title(g.Name), o)
		}
		b.WriteString("}\n\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func csMethod(b *strings.Builder, group string, o operation) {
	var params, names, given []string
	path := o.Path
	for _, p := range o.PathParams {
		n := camel(p)
		params, names = append(params, "string "+n), append(names, n)
		path = strings.ReplaceAll(path, "{"+p+"}", "{Caller.Seg("+n+")}")
	}
	literal := `"` + path + `"`
	if len(o.PathParams) > 0 {
		literal = "$" + literal
	}
	if o.Body != nil {
		kind := csType(*o.Body)
		if o.Body.Kind == kObject {
			kind += "? body = null"
		} else {
			kind += " body"
		}
		params, names, given = append(params, kind), append(names, "body"), append(given, "body: body")
	}
	if o.File {
		params, names, given = append(params, "Upload file"), append(names, "file"), append(given, "file: file")
		if len(o.Form) > 0 {
			params, names, given = append(params, group+title(o.Method)+"Form form"), append(names, "form"), append(given, "form: form")
		}
	}
	if len(o.Query) > 0 {
		kind := group + title(o.Method) + "Query"
		if slices.ContainsFunc(o.Query, func(f field) bool { return f.Required }) {
			params = append(params, kind+" query")
		} else {
			params = append(params, kind+"? query = null")
		}
		names, given = append(names, "query"), append(given, "query: query")
	}
	given = append(given, "cancel: cancel")
	method := title(o.Method)
	b.WriteString("\n")
	csDoc(b, "    ", o.Doc)
	all := strings.Join(append(append([]string{}, params...), "CancellationToken cancel = default"), ", ")
	out, call := "Task", "CallAsync"
	if o.Out != nil {
		kind := csType(*o.Out)
		out, call = "Task<"+kind+">", "CallAsync<"+kind+">"
	}
	virtual := ""
	if group == "Transactions" && o.Method == "create" {
		virtual = "virtual "
	}
	fmt.Fprintf(b, "    public %s%s %sAsync(%s) =>\n        Api.%s(%q, %s, %s);\n", virtual, out, method, all, call, o.Verb, literal, strings.Join(given, ", "))
	if !o.Paged() {
		return
	}
	query := group + method + "Query"
	fmt.Fprintf(b, "\n    /// <summary>The same as %sAsync, one after the other, page after page.</summary>\n    public IAsyncEnumerable<%s> %sAllAsync(%s) =>\n        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.%s(%q, %s, query: query ?? new %s(), page: (limit, offset), cancel: cancel), cancel);\n",
		method, csType(*o.Out.Of), method, all, call, o.Verb, literal, query)
}
