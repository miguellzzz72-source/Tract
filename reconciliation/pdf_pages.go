package reconciliation

// The pages of a PDF, and what is laid over them.

import "github.com/ledongthuc/pdf"

// pdfPageNode is a page with what it inherits from the nodes above it.
type pdfPageNode struct {
	dict, resources pdf.Value
	rotate          int64
	// box is what shows of the page.
	box pdfRect
}

// collect walks the tree of pages.
func (r *pdfTextReader) collect(node pdf.Value, inherited pdfPageNode, depth int) {
	if r.nodes++; depth > pdfMaxDepth || r.nodes > 10*pdfMaxPages {
		refusePDF(ErrPDFTooLarge)
	}
	if node.Kind() != pdf.Dict {
		refusePDF(ErrPDFInvalid)
	}
	inherited.dict = node
	if own := node.Key("Resources"); !own.IsNull() {
		inherited.resources = own
	}
	if own := node.Key("Rotate"); !own.IsNull() {
		inherited.rotate = own.Int64()
	}
	// The part cut from a page is inside the page.
	for _, name := range []string{"MediaBox", "CropBox"} {
		if own := node.Key(name); own.Len() == 4 {
			box := pdfNowhere
			box.around(own.Index(0).Float64(), own.Index(1).Float64())
			box.around(own.Index(2).Float64(), own.Index(3).Float64())
			if name == "MediaBox" {
				inherited.box = box
			} else {
				inherited.box = inherited.box.and(box)
			}
		}
	}
	kids := node.Key("Kids")
	if kids.Kind() != pdf.Array {
		if r.pages = append(r.pages, inherited); len(r.pages) > pdfMaxPages {
			refusePDF(ErrPDFTooLarge)
		}
		return
	}
	before := len(r.pages)
	if node.Key("Count").Int64() > pdfMaxPages {
		refusePDF(ErrPDFTooLarge)
	}
	for i := 0; i < kids.Len(); i++ {
		r.collect(kids.Index(i), inherited, depth+1)
	}
	if int64(len(r.pages)-before) != node.Key("Count").Int64() {
		refusePDF(ErrPDFInvalid)
	}
}

// checkAnnotations refuses what is shown over a page and is not of its content: a filled
// field, a stamp, a note. It would show a movement that is not read.
func (r *pdfTextReader) checkAnnotations(list pdf.Value) {
	for i := 0; i < list.Len(); i++ {
		r.mustGoOn()
		a := list.Index(i)
		kind, flags, rect := a.Key("Subtype").Name(), a.Key("F").Int64(), a.Key("Rect")
		const hidden, noView = 1 << 1, 1 << 5
		if kind == "Link" || kind == "Popup" || flags&(hidden|noView) != 0 ||
			rect.Len() == 4 && (rect.Index(0).Float64() == rect.Index(2).Float64() || rect.Index(1).Float64() == rect.Index(3).Float64()) {
			continue
		}
		// The value of a field may be on the one above it.
		filled := kind == "FreeText" || !a.Key("AP").Key("N").IsNull()
		for field, depth := a, 0; !filled && !field.IsNull(); field, depth = field.Key("Parent"), depth+1 {
			if filled = !field.Key("V").IsNull(); depth > pdfMaxDepth {
				refusePDF(ErrPDFInvalid)
			}
		}
		if filled {
			refusePDF(&pdfPageError{ErrPDFInvalid, len(r.done) + 1, "it has a form, a stamp or a note over the text"})
		}
	}
}
