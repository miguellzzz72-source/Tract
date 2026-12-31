package main

import (
	"fmt"
	"slices"
	"strings"
)

const pyHeader = `"""Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen"."""

from __future__ import annotations

from collections.abc import Iterator
from typing import Any, List, Literal, TypedDict, cast  # noqa: UP035

from ._core import Caller, Upload, pages, seg

`

func pyType(t typ) string {
	switch t.Kind {
	case kString, kTime:
		return "str"
	case kEnum:
		return `Literal["` + strings.Join(t.Enum, `", "`) + `"]`
	case kInt, kBig:
		return "int"
	case kNumber:
		return "float"
	case kBool:
		return "bool"
	case kArray:
		return "List[" + pyType(*t.Of) + "]" // A method called list hides the other one.
	case kRef:
		return t.Ref
	}
	return "dict[str, Any]"
}

// pyWord gets around the keywords, as Python itself does.
func pyWord(name string) string {
	if slices.Contains([]string{"from", "import", "class", "global", "is", "in", "as", "pass", "return"}, name) {
		return name + "_"
	}
	return name
}

func pyDoc(doc string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.Join(strings.Fields(doc), " "), `\`, `\\`), `"""`, `'''`)
}

func writePython(a *api) string {
	var b strings.Builder
	b.WriteString(pyHeader)
	b.WriteString("__all__ = [\n")
	for _, s := range a.Schemas {
		fmt.Fprintf(&b, "    %q,\n", s.Name)
	}
	b.WriteString("]\n\n")
	for _, s := range a.Schemas {
		if slices.ContainsFunc(s.Fields, func(f field) bool { return pyWord(f.Name) != f.Name }) {
			// A field with the name of a keyword does not fit in a class.
			fmt.Fprintf(&b, "\n%s = TypedDict(\n    %q,\n    {\n", s.Name, s.Name)
			for _, f := range s.Fields {
				fmt.Fprintf(&b, "        %q: %q,\n", f.Name, strings.ReplaceAll(pyType(f.Type), `"`, "'"))
			}
			b.WriteString("    },\n    total=False,\n)\n\n")
			continue
		}
		fmt.Fprintf(&b, "\nclass %s(TypedDict, total=False):\n", s.Name)
		for _, f := range s.Fields {
			null := ""
			if f.Nullable {
				null = " | None"
			}
			fmt.Fprintf(&b, "    %s: %s%s\n", f.Name, pyType(f.Type), null)
			if f.Doc != "" {
				fmt.Fprintf(&b, "    \"\"\"%s\"\"\"\n", pyDoc(f.Doc))
			}
		}
		if len(s.Fields) == 0 {
			b.WriteString("    pass\n")
		}
		b.WriteString("\n")
	}
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "\nclass %s:\n    def __init__(self, api: Caller) -> None:\n        self._api = api\n", title(g.Name))
		for _, o := range g.Ops {
			pyMethod(&b, o)
		}
		b.WriteString("\n")
	}
	b.WriteString("\nclass Groups:\n    \"\"\"Every group of operations.\"\"\"\n\n    def __init__(self, api: Caller) -> None:\n")
	for _, g := range a.Groups {
		fmt.Fprintf(&b, "        self.%s = %s(api)\n", snake(g.Name), title(g.Name))
	}
	return b.String()
}

func pyMethod(b *strings.Builder, o operation) {
	params, ids, call := []string{"self"}, []string{}, []string{}
	path := o.Path
	for _, p := range o.PathParams {
		params, ids = append(params, snake(p)+": str"), append(ids, snake(p))
		path = strings.ReplaceAll(path, "{"+p+"}", "{seg("+snake(p)+")}")
	}
	literal := `"` + path + `"`
	if len(o.PathParams) > 0 {
		literal = "f" + literal
	}
	if o.Body != nil {
		params, call = append(params, "body: "+pyType(*o.Body)), append(call, "body=body")
	}
	if o.File {
		params, call = append(params, "file: Upload"), append(call, "file=file")
	}
	var named, sent, again []string
	add := func(fields []field) {
		for _, f := range fields {
			if f.Required {
				named = append(named, pyWord(f.Name)+": "+pyType(f.Type))
			} else {
				named = append(named, pyWord(f.Name)+": "+pyType(f.Type)+" | None = None")
			}
			sent, again = append(sent, fmt.Sprintf("%q: %s", f.Name, pyWord(f.Name))), append(again, pyWord(f.Name))
		}
	}
	if len(o.Form) > 0 {
		add(o.Form)
		call = append(call, "form={"+strings.Join(sent, ", ")+"}")
	} else if len(o.Query) > 0 {
		add(o.Query)
		if o.Filters {
			sent = append(sent, "**filters")
		}
		call = append(call, "query={"+strings.Join(sent, ", ")+"}")
	}
	if len(named) > 0 {
		params = append(append(params, "*"), named...)
	}
	if o.Filters {
		params = append(params, "**filters: Any")
	}
	out := "None"
	if o.Out != nil {
		out = pyType(*o.Out)
	}
	name := snake(o.Method)
	fmt.Fprintf(b, "\n    def %s(%s) -> %s:\n        \"\"\"%s\"\"\"\n", name, strings.Join(params, ", "), out, pyDoc(o.Doc))
	fmt.Fprintf(b, "        return cast(%q, self._api.call(%s))\n", strings.ReplaceAll(out, `"`, `'`), strings.Join(append([]string{`"` + o.Verb + `"`, literal}, call...), ", "))
	if !o.Paged() {
		return
	}
	var kept []string
	for _, p := range params {
		if !strings.HasPrefix(p, "offset:") {
			kept = append(kept, p)
		}
	}
	give := append([]string{}, ids...)
	for _, n := range again {
		if n != "limit" && n != "offset" {
			give = append(give, n+"="+n)
		}
	}
	if o.Filters {
		give = append(give, "**filters")
	}
	of := pyType(*o.Out.Of)
	fmt.Fprintf(b, "\n    def %s_all(%s) -> Iterator[%s]:\n        \"\"\"The same as %s, one after the other, page after page.\"\"\"\n", name, strings.Join(kept, ", "), of, name)
	fmt.Fprintf(b, "        return pages(lambda size, start: self.%s(%s), limit)\n", name, strings.Join(append(give, "limit=size", "offset=start"), ", "))
}
