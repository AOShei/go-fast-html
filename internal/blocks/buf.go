package blocks

import (
	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/blocktext"
	"github.com/AOShei/go-fast-core/clean"
	"github.com/AOShei/go-fast-html/internal/dom"
)

// buf collects the text of one block, with core's blocktext.Builder: it
// collapses white space as CSS asks, keeps the spans of inline elements
// true through line breaks, cleans the text and places display reasons.
type buf struct {
	t blocktext.Builder
	// start and end are the block's range in the decoded input; start is
	// -1 while nothing has been added.
	start, end int
	anchor     string
	href       string // the first link, for a table cell
	// controls, when set, counts the control characters add drops:
	// those with no meaning as text, not white space, line ends or tabs.
	controls *int
}

func newBuf() *buf { return &buf{start: -1} }

// reset readies the buffer for the next block, after finish. Inline
// elements still open stay open in the builder.
func (b *buf) reset() {
	b.start, b.end = -1, 0
	b.anchor, b.href = "", ""
}

// cover widens the block's source range to [start, end).
func (b *buf) cover(start, end int) {
	if b.start < 0 || start < b.start {
		b.start = start
	}
	if end > b.end {
		b.end = end
	}
}

// empty reports whether no text has been written to the block: only
// white space, or nothing.
func (b *buf) empty() bool { return b.t.Empty() }

// space adds collapsed white space between what came before and what
// follows.
func (b *buf) space() { b.t.Space() }

// lineBreak ends the line: white space before it is dropped.
// lineBreak adds a line break; one the page declares not displayed (a
// <br> in a hidden element) is in a span with those reasons, so that
// taking it out leaves the white space shown before it.
func (b *buf) lineBreak(h gofastcore.Display) {
	if h == 0 {
		b.t.LineBreak()
		return
	}
	s := b.t.Open(gofastcore.Span{Display: h})
	b.t.LineBreak()
	b.t.Close(s)
}

// softBreak separates what follows from what came before, as a block
// boundary does inside a list item or table cell.
func (b *buf) softBreak() { b.t.LineEnd() }

// add appends text in the given white-space mode with its declared
// display reasons. Verbatim text (declared code) keeps every character but
// controls; other text has its white space collapsed per mode and its
// ligatures written as letters.
func (b *buf) add(t string, ws dom.WS, h gofastcore.Display, verbatim bool) {
	mode := blocktext.Collapse
	switch ws {
	case dom.Pre:
		mode = blocktext.Keep
	case dom.PreLine:
		mode = blocktext.KeepLineEnds
	}
	b.t.Flags = clean.Ligatures
	if verbatim {
		mode, b.t.Flags = blocktext.Keep, clean.Verbatim
		b.t.KeepIndent, b.t.KeepTrailing = true, true
	}
	removed := b.t.Removed
	if h != 0 {
		s := b.t.Open(gofastcore.Span{Display: h})
		b.t.AppendString(t, mode)
		b.t.Close(s)
	} else {
		b.t.AppendString(t, mode)
	}
	if b.controls != nil {
		*b.controls += b.t.Removed - removed
	}
}

// finish returns the block's text, trimmed, with its display reasons and
// spans.
func (b *buf) finish() (text string, display gofastcore.Display, spans []gofastcore.Span) {
	text, spans, display = b.t.Finish()
	return text, display, spans
}

func isBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != ' ' && c != '\n' && c != '\t' {
			return false
		}
	}
	return true
}
