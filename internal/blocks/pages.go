package blocks

import (
	"sort"

	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// MaxPageLabel bounds the length of a page label (Loc.PageLabel): a
// longer one is no label a reader cites a page by, and one cut would
// name another page, so it is not used, and counted.
const MaxPageLabel = 256

// pageStart is where a page of the print edition begins in the page
// being walked: the offset of the element that says so, and the page's
// label ("" for a page the file does not label).
type pageStart struct {
	at    int
	label string
}

// pageBreak records the page that begins at n, where n says one does:
// an element that declares itself a page-break marker (epub:type
// "pagebreak", role "doc-pagebreak"), or one at which the publication's
// page list says a page begins (Config.PageTargets). A marker's label is
// its title, else its aria-label, else its text, else the page list's
// for it; any other element's is the page list's. It returns the label
// of a marker, which is then not given again as a note of the attribute
// it was taken from, and reports whether the marker's text is that label,
// which is then not read as text: the label is the blocks' Loc.PageLabel.
// Inside an iframe srcdoc document, which is a document of its own, and
// for an element the parser reopened, it records nothing.
func (w *walker) pageBreak(n *dom.Node) (label string, mute bool) {
	if w.frame != nil || n.Reopened || n.Type != dom.ElementNode {
		return "", false
	}
	marker := false
	if t, ok := n.Attr("epub:type"); ok && hasField(t, "pagebreak") {
		marker = true
	} else if r, ok := n.Attr("role"); ok && hasField(r, "doc-pagebreak") {
		marker = true
	}
	listed, inList := "", false
	if w.cfg.PageTargets != nil {
		if id := w.anchorOf(n); id != "" {
			listed, inList = w.cfg.PageTargets[id]
		}
	}
	if !marker && !inList {
		return "", false
	}
	text, textOK, long := "", false, false
	if marker {
		for _, name := range [...]string{"title", "aria-label"} {
			if v, ok := n.Attr(name); ok {
				if label, _ = cleanProse(v, true); label != "" {
					break
				}
			}
		}
		text, textOK = elementText(n, MaxPageLabel)
		if label == "" {
			// A text too long to be read whole is too long to be a label.
			label, long = text, !textOK
		}
	}
	if label == "" && !long {
		label = listed
	}
	if long || len(label) > MaxPageLabel {
		w.res.PageLabelsLeftOut++
		label = ""
	}
	w.addPage(n.Start, label)
	if !marker {
		return "", false
	}
	return label, label != "" && textOK && text == label
}

// addPage records that the page labelled label begins at offset at,
// keeping the pages in the order of their offsets: the parser may move
// an element before one met earlier (content placed in front of a
// table). Of pages that begin at the same offset, the one met last
// holds after it.
func (w *walker) addPage(at int, label string) {
	n := len(w.pages)
	if n == 0 || at >= w.pages[n-1].at {
		w.pages = append(w.pages, pageStart{at, label})
		return
	}
	i := sort.Search(n, func(i int) bool { return w.pages[i].at > at })
	w.pages = append(w.pages, pageStart{})
	copy(w.pages[i+1:], w.pages[i:])
	w.pages[i] = pageStart{at, label}
}

// pageAt returns the label of the page that what begins at offset at is
// on: that of the last page begun at or before it, or, before the first,
// Config.PageStart. Without an offset, the page last begun.
func (w *walker) pageAt(at int) string {
	n := len(w.pages)
	if at < 0 {
		if n > 0 {
			return w.pages[n-1].label
		}
		return w.cfg.PageStart
	}
	i := sort.Search(n, func(i int) bool { return w.pages[i].at > at })
	if i == 0 {
		return w.cfg.PageStart
	}
	return w.pages[i-1].label
}
