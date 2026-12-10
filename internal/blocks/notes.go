package blocks

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// Footnotes the page declares: an element whose epub:type is footnote,
// endnote or rearnote (EPUB 3), or whose role is doc-footnote or
// doc-endnote (DPUB-ARIA; Markdown's footnotes are rendered so), is a
// footnote block, its paragraphs one per line. A link to it that the page
// declares a note reference (epub:type noteref, role doc-noteref) gives
// the footnote its Marker, the reference's text, and the footnote follows
// the block the reference stands in (core's rule 9). A footnote no
// reference in the page points to stays where it stands, with no Marker.

// isFootnote reports whether n declares itself a footnote or endnote.
func isFootnote(n *dom.Node) bool {
	// One pass over the attributes, for the two that can say so.
	for _, a := range n.Attrs {
		switch a.Name {
		case "epub:type":
			for _, f := range strings.Fields(strings.ToLower(a.Value)) {
				switch f {
				case "footnote", "endnote", "rearnote":
					return true
				}
			}
		case "role":
			for _, f := range strings.Fields(strings.ToLower(a.Value)) {
				switch f {
				case "doc-footnote", "doc-endnote":
					return true
				}
			}
		}
	}
	return false
}

// isNoteRef reports whether n declares itself a note reference: an a
// element whose epub:type is noteref, or whose role is doc-noteref.
func isNoteRef(n *dom.Node) bool {
	if t, ok := n.Attr("epub:type"); ok && hasField(t, "noteref") {
		return true
	}
	r, ok := n.Attr("role")
	return ok && hasField(r, "doc-noteref")
}

// NoteRef is a declared note reference to a note in another member of the
// container: its target, as Config.Link writes it ("member#id"), and its
// text, the note's mark ("" when it is no mark).
type NoteRef struct {
	Target, Text string
}

// linkRef is a link's address as the output has it: cleaned, and inside a
// container written with the member it names (Config.Link). The address
// last made is made again from the same address without a copy: an a
// element the parser reopens in each paragraph, or the links a Markdown
// reference stands for, share one, however long it is.
func (w *walker) linkRef(href string) string {
	if href != "" && href == w.lastHref {
		return w.lastRef
	}
	ref := cleanRef(href)
	if w.cfg.Link != nil && ref != "" {
		ref = w.containerLink(ref)
	}
	w.lastHref, w.lastRef = href, ref
	return ref
}

func hasField(s, f string) bool {
	for _, x := range strings.Fields(strings.ToLower(s)) {
		if x == f {
			return true
		}
	}
	return false
}

// noteRefAt is a note reference: the id it points to, its text, and the
// block it stands in (-1 until that block is made).
type noteRefAt struct {
	id, text string
	at       int
}

// footnote reads the footnote n into one block, its paragraphs a line
// each, where it stands; placeNotes moves it after the block that refers
// to it.
func (w *walker) footnote(n *dom.Node) {
	w.hardFlush()
	saved := w.buf
	w.buf = w.newBuf()
	w.cell++
	w.children(n)
	w.cell--
	text, display, spans := w.buf.finish()
	w.buf = saved
	w.buf.reset()
	if text == "" {
		w.emitPending()
		return
	}
	id := w.anchorOf(n)
	if w.footnoteIDs == nil {
		w.footnoteIDs = map[int]string{}
	}
	if id != "" {
		w.footnoteIDs[len(w.res.Blocks)] = id
	}
	w.emit(gofastcore.Block{Kind: gofastcore.KindFootnote, Text: text, Display: display, Spans: spans,
		Loc: w.loc(n.Start, n.End, id)})
	w.emitPending()
}

// placeNotes gives each footnote a reference points to the reference's
// text as its Marker, and moves it after the block the reference stands
// in, after the notes that follow that block, in the order of the
// references (core's rule 9).
func (w *walker) placeNotes() {
	if len(w.footnoteIDs) == 0 || len(w.noteRefs) == 0 {
		return
	}
	first := map[string]noteRefAt{} // the first reference to each id
	for _, r := range w.noteRefs {
		if _, ok := first[r.id]; !ok && r.at >= 0 {
			first[r.id] = r
		}
	}
	blocks := w.res.Blocks
	moved := map[int]bool{}
	after := map[int][]int{} // block index: the footnotes to put after it
	for _, r := range w.noteRefs {
		if first[r.id] != r {
			continue
		}
		for i, id := range w.footnoteIDs {
			if id != r.id || moved[i] || i == r.at || i >= len(blocks) || r.at >= len(blocks) {
				continue
			}
			moved[i] = true
			blocks[i].Marker = r.text
			after[r.at] = append(after[r.at], i)
		}
	}
	if len(moved) == 0 {
		return
	}
	out := make([]gofastcore.Block, 0, len(blocks))
	pending := []int(nil)
	flush := func() {
		for _, i := range pending {
			out = append(out, blocks[i])
		}
		pending = nil
	}
	for i := range blocks {
		if moved[i] {
			continue
		}
		if k := blocks[i].Kind; k != gofastcore.KindNote && k != gofastcore.KindFootnote {
			// A block that is not a note following the one before: the
			// footnotes waiting go before it.
			flush()
		}
		out = append(out, blocks[i])
		pending = append(pending, after[i]...)
	}
	flush()
	w.res.Blocks = out
}
