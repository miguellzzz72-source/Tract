package main

import (
	"fmt"
	"slices"
	"strings"
)

const phpHeader = `<?php

// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

declare(strict_types=1);

namespace Tract;

`

// phpType is a type of PHPStan, which editors read too. At run time everything is an array.
func phpType(t typ) string {
	switch t.Kind {
	case kString, kTime:
		return "string"
	case kEnum:
		return "'" + strings.Join(t.Enum, "'|'") + "'"
	case kInt:
		return "int"
	case kBig:
		return "int|numeric-string" // A text when it does not fit in an int.
	case kNumber:
		return "int|float"
	case kBool:
		return "bool"
	case kArray:
		return "list<" + phpType(*t.Of) + ">"
	case kRef:
		return t.Ref
	}
	return "array<string, mixed>"
}

func phpDoc(doc string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(doc), " "), "*/", "* /")
}

func phpShape(fields []field, indent string) string {
	if len(fields) == 0 {
		return "array<string, mixed>"
	}
	var b strings.Builder
	b.WriteString("array{\n")
	for _, f := range fields {
		mark, null := "?", ""
		if f.Required {
			mark = ""
		}
		if f.Nullable {
			null = "|null"
		}
		fmt.Fprintf(&b, "%s    %s%s: %s%s,\n", indent, f.Name, mark, phpType(f.Type), null)
	}
	b.WriteString(indent + "}")
	return b.String()
}

// phpRefs lists the named types that a type is made of.
func phpRefs(t *typ) []string {
	if t == nil {
		return nil
	}
	if t.Kind == kRef {
		return []string{t.Ref}
	}
	return phpRefs(t.Of)
}

func writePHP(a *api) string {
	var b strings.Builder
	b.WriteString(phpHeader)
	b.WriteString("/**\n * What is sent and what comes back, for editors and for PHPStan. The server leaves out what is empty.\n *\n")
	for _, s := range a.Schemas {
		fmt.Fprintf(&b, " * @phpstan-type %s %s\n", s.Name, phpShape(s.Fields, " * "))
	}
	b.WriteString(" */\ninterface Types\n{\n}\n")
	for _, g := range a.Groups {
		var refs []string
		for _, o := range g.Ops {
			refs = append(append(refs, phpRefs(o.Body)...), phpRefs(o.Out)...)
		}
		slices.Sort(refs)
		b.WriteString("\n/**\n * The " + g.Name + " group of operations.\n")
		for _, r := range slices.Compact(refs) {
			fmt.Fprintf(&b, " *\n * @phpstan-import-type %s from Types\n", r)
		}
		fmt.Fprintf(&b, " */\nclass %s\n{\n    public function __construct(protected readonly Caller $api)\n    {\n    }\n", title(g.Name))
		for _, o := range g.Ops {
			phpMethod(&b, o)
		}
		b.WriteString("}\n")
	}
	b.WriteString("\n/** Every group of operations. */\nclass Groups\n{\n")
	for _, g := range a.Groups {
		if g.Name != "transactions" {
			fmt.Fprintf(&b, "    public readonly %s $%s;\n", title(g.Name), g.Name)
		}
	}
	b.WriteString("\n    public function __construct(Caller $api)\n    {\n")
	for _, g := range a.Groups {
		if g.Name != "transactions" {
			fmt.Fprintf(&b, "        $this->%s = new %s($api);\n", g.Name, title(g.Name))
		}
	}
	b.WriteString("    }\n}\n")
	return b.String()
}

func phpMethod(b *strings.Builder, o operation) {
	var docs, params, names, given []string
	path := "'" + o.Path + "'"
	for _, p := range o.PathParams {
		n := camel(p)
		params, names = append(params, "string $"+n), append(names, "$"+n)
		path = strings.ReplaceAll(path, "{"+p+"}", "' . Caller::seg($"+n+") . '")
	}
	path = strings.TrimSuffix(path, " . ''")
	if o.Body != nil {
		loose := ""
		if o.Body.Kind == kObject {
			loose = " = []"
		}
		docs, params, names, given = append(docs, "@param "+phpType(*o.Body)+" $body"), append(params, "array $body"+loose), append(names, "$body"), append(given, "body: $body")
	}
	if o.File {
		params, names, given = append(params, "Upload $file"), append(names, "$file"), append(given, "file: $file")
		if len(o.Form) > 0 {
			docs, params, names, given = append(docs, "@param "+phpShape(o.Form, "     * ")+" $form"), append(params, "array $form"), append(names, "$form"), append(given, "form: $form")
		}
	}
	if len(o.Query) > 0 {
		shape := phpShape(o.Query, "     * ")
		if o.Filters {
			shape = "array<string, mixed>"
			docs = append(docs, "@param "+shape+" $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte")
		} else {
			docs = append(docs, "@param "+shape+" $query")
		}
		optional := " = []"
		if slices.ContainsFunc(o.Query, func(f field) bool { return f.Required }) {
			optional = ""
		}
		params, names, given = append(params, "array $query"+optional), append(names, "$query"), append(given, "query: $query")
	}
	out := "void"
	if o.Out != nil {
		out = "array"
		docs = append(docs, "@return "+phpType(*o.Out))
	}
	block := func(first string, more []string) {
		fmt.Fprintf(b, "\n    /**\n     * %s\n", first)
		if len(more) > 0 {
			b.WriteString("     *\n")
		}
		for _, d := range more {
			fmt.Fprintf(b, "     * %s\n", d)
		}
		b.WriteString("     */\n")
	}
	block(phpDoc(o.Doc), docs)
	call := fmt.Sprintf("$this->api->call(%s)", strings.Join(append([]string{"'" + o.Verb + "'", path}, given...), ", "))
	if out == "array" {
		call = "return " + call + " ?? []"
	}
	fmt.Fprintf(b, "    public function %s(%s): %s\n    {\n        %s;\n    }\n", o.Method, strings.Join(params, ", "), out, call)
	if !o.Paged() {
		return
	}
	docs[len(docs)-1] = "@return \\Generator<int, " + phpType(*o.Out.Of) + ">"
	block("The same as "+o.Method+", one after the other, page after page.", docs)
	ask := strings.Join(append(append([]string{}, names[:len(names)-1]...), "$page + $query"), ", ")
	fmt.Fprintf(b, `    public function %sAll(%s): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->%s(%s);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }
`,
		o.Method, strings.Join(params, ", "), o.Method, ask)
}
