package md

import (
	"sort"
	"strconv"
	"strings"
)

// seg maps a stretch [h, hEnd) of the HTML to the Markdown. A linear
// stretch is Markdown copied as it is (raw HTML); any other maps to m,
// and its end to mEnd.
type seg struct {
	h, hEnd, m, mEnd int
	linear           bool
}

// HTML is a document rendered to HTML.
type HTML struct {
	B    []byte
	segs []seg
	// Cut reports that rendering stopped at the size limit.
	Cut bool
	// Replaced counts the character references to no character (&#0;, a
	// surrogate, a number past U+10FFFF) read as U+FFFD.
	Replaced int
}

// Source returns the offset in the Markdown of offset h in the HTML.
func (o *HTML) Source(h int) int {
	i := sort.Search(len(o.segs), func(i int) bool { return o.segs[i].h > h }) - 1
	if i < 0 {
		return 0
	}
	s := o.segs[i]
	if h < s.hEnd {
		if s.linear {
			return s.m + h - s.h
		}
		return s.m
	}
	return s.mEnd
}

type renderer struct {
	o     *HTML
	refs  map[string]Ref
	limit int
	spec  bool
	gfm   bool
	// The footnotes: the definitions, the labels defined, and the number
	// of each label referred to, in the order of the first references.
	notes     []*block
	noteLabel map[string]bool
	noteNum   map[string]int
	noteOrder []string
}

// Render writes the document as HTML, stopping before limit bytes. Link
// and image addresses are written as the source has them.
func (d *Doc) Render(limit int) *HTML { return d.render(limit, false, d.GFM) }

// RenderSpec writes the document as the CommonMark reference renderer
// does, with addresses percent-encoded and the inline extensions of GFM
// off, for comparison with the CommonMark spec.
func (d *Doc) RenderSpec() *HTML { return d.render(1<<30, true, false) }

// RenderSpecGFM is Render with addresses percent-encoded, as the GFM
// reference renderer (cmark-gfm) writes them, for comparison with the
// GFM spec.
func (d *Doc) RenderSpecGFM() *HTML { return d.render(1<<30, true, d.GFM) }

func (d *Doc) render(limit int, spec, gfm bool) *HTML {
	r := &renderer{o: &HTML{Replaced: d.replaced}, refs: d.refs, limit: limit, spec: spec, gfm: gfm}
	if gfm {
		r.notes = d.notes
		if len(d.notes) > 0 {
			r.noteLabel, r.noteNum = map[string]bool{}, map[string]int{}
			for _, n := range d.notes {
				r.noteLabel[n.label] = true
			}
		}
	}
	r.block(d.root, false)
	r.footnotes()
	return r.o
}

// encodeURI is the reference renderer's normalizeURI (mdurl.encode):
// characters outside the URL-safe set are percent-encoded as UTF-8, and
// a % that starts a valid escape is kept.
func encodeURI(s string) string {
	const safe = ";/?:@&=+$,-_.!~*'()#"
	hex := func(c byte) bool { return strings.IndexByte("0123456789abcdefABCDEF", c) >= 0 }
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && hex(s[i+1]) && hex(s[i+2]):
			b.WriteByte(c)
		case c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(safe, c) >= 0):
			b.WriteByte(c)
		default:
			b.WriteString("%" + strings.ToUpper(strconv.FormatUint(uint64(c)|0x100, 16)[1:]))
		}
	}
	return b.String()
}

func (r *renderer) dest(s string) string {
	if r.spec {
		return encodeURI(s)
	}
	return s
}

func (r *renderer) full() bool {
	if len(r.o.B) >= r.limit {
		r.o.Cut = true
		return true
	}
	return false
}

// gen writes generated markup standing for the Markdown at [m, mEnd).
func (r *renderer) gen(s string, m, mEnd int) {
	h := len(r.o.B)
	r.o.B = append(r.o.B, s...)
	r.o.segs = append(r.o.segs, seg{h, len(r.o.B), m, mEnd, false})
	r.o.B = append(r.o.B, '\n')
}

// span records that what was written since h stands for [m, mEnd).
func (r *renderer) span(h, m, mEnd int) {
	r.o.segs = append(r.o.segs, seg{h, len(r.o.B), m, mEnd, false})
	r.o.B = append(r.o.B, '\n')
}

func (r *renderer) block(b *block, tight bool) {
	if r.full() {
		return
	}
	switch b.kind {
	case kDoc:
		for _, c := range b.children {
			r.block(c, false)
		}
	case kFootnote:
		// Rendered at the end (footnotes).
	case kQuote:
		r.gen("<blockquote>", b.start, b.start)
		for _, c := range b.children {
			r.block(c, false)
		}
		r.gen("</blockquote>", b.end, b.end)
	case kList:
		tag := "ul"
		open := "<ul>"
		if b.ordered {
			tag, open = "ol", "<ol>"
			if b.startNum != 1 {
				open = `<ol start="` + strconv.Itoa(b.startNum) + `">`
			}
		}
		r.gen(open, b.start, b.start)
		for _, it := range b.children {
			r.gen("<li>", it.start, it.start)
			if r.gfm && len(it.children) > 0 && it.children[0].kind == kPara {
				taskItem(it.children[0])
			}
			for _, c := range it.children {
				r.block(c, b.tight)
			}
			r.gen("</li>", it.end, it.end)
		}
		r.gen("</"+tag+">", b.end, b.end)
	case kPara:
		h := len(r.o.B)
		if !tight {
			r.o.B = append(r.o.B, "<p>"...)
		}
		switch b.task {
		case 1:
			r.o.B = append(r.o.B, `<input type="checkbox" disabled="" /> `...)
		case 2:
			r.o.B = append(r.o.B, `<input type="checkbox" checked="" disabled="" /> `...)
		}
		r.inline(strings.Trim(b.content, " \t\n"))
		if !tight {
			r.o.B = append(r.o.B, "</p>"...)
		}
		r.span(h, b.start, b.end)
	case kHeading:
		h := len(r.o.B)
		n := strconv.Itoa(b.level)
		r.o.B = append(r.o.B, "<h"+n+">"...)
		r.inline(strings.Trim(b.content, " \t\n"))
		r.o.B = append(r.o.B, "</h"+n+">"...)
		r.span(h, b.start, b.end)
	case kCode:
		h := len(r.o.B)
		r.o.B = append(r.o.B, "<pre><code"...)
		if lang, _, _ := strings.Cut(b.info, " "); lang != "" {
			r.o.B = append(r.o.B, ` class="language-`...)
			r.esc(lang, true)
			r.o.B = append(r.o.B, '"')
		}
		r.o.B = append(r.o.B, '>')
		r.esc(b.content, false)
		r.o.B = append(r.o.B, "</code></pre>"...)
		r.span(h, b.start, b.end)
	case kHTML:
		for _, l := range b.lines {
			h := len(r.o.B)
			r.o.B = append(r.o.B, l.text...)
			r.o.segs = append(r.o.segs, seg{h, len(r.o.B), l.off, l.off + len(l.text), true})
			r.o.B = append(r.o.B, '\n')
		}
	case kHR:
		r.gen("<hr />", b.start, b.end)
	case kTable:
		// Each row stands for its line of the source, where the parser
		// kept the lines (a row's place); the rest of the table for the
		// table's start and end.
		h := len(r.o.B)
		rowed := len(b.lineAt) == len(b.rows)+1 // the delimiter row too
		r.o.B = append(r.o.B, "<table><thead>"...)
		if rowed {
			// The table begins at its first line, past any link reference
			// definitions the paragraph began with.
			r.o.segs = append(r.o.segs, seg{h, len(r.o.B), b.lineAt[0][0], b.lineAt[0][0], false})
		}
		last := b.start
		for i, row := range b.rows {
			if i == 1 {
				r.o.B = append(r.o.B, "</thead><tbody>"...)
			}
			rh := len(r.o.B)
			r.o.B = append(r.o.B, "<tr>"...)
			cell := "td"
			if i == 0 {
				cell = "th"
			}
			for _, c := range row {
				r.o.B = append(r.o.B, "<"+cell+">"...)
				r.inline(c)
				r.o.B = append(r.o.B, "</"+cell+">"...)
			}
			if r.spec {
				for range len(b.rows[0]) - len(row) {
					r.o.B = append(r.o.B, "<td></td>"...)
				}
			}
			r.o.B = append(r.o.B, "</tr>"...)
			if rowed {
				at := b.lineAt[i+min(i, 1)] // past the delimiter row
				r.o.segs = append(r.o.segs, seg{rh, len(r.o.B), at[0], at[1], false})
				last = at[1]
			}
			// A line break outside the row's segment, so that the end of
			// its tr maps to the end of its line, not the next row's start.
			r.o.B = append(r.o.B, '\n')
			if r.full() {
				break
			}
		}
		t := len(r.o.B)
		if len(b.rows) > 1 {
			r.o.B = append(r.o.B, "</tbody></table>"...)
		} else {
			r.o.B = append(r.o.B, "</thead></table>"...)
		}
		if rowed {
			r.span(t, last, b.end)
		} else {
			r.span(h, b.start, b.end)
		}
	}
}

// footnotes writes the footnote definitions after the document, as
// DPUB-ARIA endnotes, which the walker reads as footnote blocks: those
// referred to first, numbered in the order of their first references
// (as GFM numbers them), then the others in the order written, each
// mapped to its definition in the Markdown.
func (r *renderer) footnotes() {
	if len(r.notes) == 0 || r.noteNum == nil {
		return
	}
	first := map[string]*block{}
	for _, n := range r.notes {
		if first[n.label] == nil {
			first[n.label] = n
		}
	}
	end := r.notes[len(r.notes)-1].end
	r.gen(`<section role="doc-endnotes">`, end, end)
	done := map[*block]bool{}
	write := func(n *block, id string) {
		done[n] = true
		r.gen(`<div role="doc-endnote"`+id+`>`, n.start, n.start)
		for _, c := range n.children {
			r.block(c, false)
		}
		r.gen("</div>", n.end, n.end)
	}
	// References inside definitions add to noteOrder as they are written.
	for i := 0; i < len(r.noteOrder) && !r.full(); i++ {
		write(first[r.noteOrder[i]], ` id="fn-`+strconv.Itoa(i+1)+`"`)
	}
	for _, n := range r.notes {
		if !done[n] && !r.full() {
			write(n, "")
		}
	}
	r.gen("</section>", end, end)
}

// taskItem makes the first paragraph of a list item that begins with
// "[ ]", "[x]" or "[X]" and white space a GFM task-list item: the marker
// becomes a checkbox.
func taskItem(p *block) {
	c := strings.TrimLeft(p.content, " \t")
	if len(c) < 4 || c[0] != '[' || c[2] != ']' || c[3] != ' ' && c[3] != '\t' && c[3] != '\n' {
		return
	}
	switch c[1] {
	case ' ':
		p.task = 1
	case 'x', 'X':
		p.task = 2
	default:
		return
	}
	p.content = c[4:]
}

// inline renders the inline content s, walking the tree without
// recursion, since emphasis can nest as deep as the text is long. It
// stops at the size limit, as a block does, closing what is open: what a
// paragraph writes is not bounded by its source (a link reference's
// address is written at each link that uses it).
func (r *renderer) inline(s string) {
	root := inlines(s, r.refs, r.gfm, r.noteLabel, &r.o.Replaced)
	n := root.first
	for n != nil {
		if r.full() {
			for p := n.parent; p != nil && p != root; p = p.parent {
				r.close(p)
			}
			return
		}
		switch n.kind {
		case iText:
			r.esc(n.text, false)
		case iSoft:
			r.o.B = append(r.o.B, '\n')
		case iHard:
			r.o.B = append(r.o.B, "<br />\n"...)
		case iCode:
			r.o.B = append(r.o.B, "<code>"...)
			r.esc(n.text, false)
			r.o.B = append(r.o.B, "</code>"...)
		case iHTML:
			r.o.B = append(r.o.B, n.text...)
		case iEmph:
			r.o.B = append(r.o.B, "<em>"...)
		case iStrong:
			r.o.B = append(r.o.B, "<strong>"...)
		case iStrike:
			r.o.B = append(r.o.B, "<del>"...)
		case iNoteRef:
			num, ok := r.noteNum[n.text]
			if !ok {
				r.noteOrder = append(r.noteOrder, n.text)
				num = len(r.noteOrder)
				r.noteNum[n.text] = num
			}
			s := strconv.Itoa(num)
			r.o.B = append(r.o.B, `<sup><a href="#fn-`+s+`" role="doc-noteref">`+s+`</a></sup>`...)
		case iLink:
			r.o.B = append(r.o.B, `<a href="`...)
			r.esc(r.dest(n.dest), true)
			r.o.B = append(r.o.B, '"')
			if n.title != "" {
				r.o.B = append(r.o.B, ` title="`...)
				r.esc(n.title, true)
				r.o.B = append(r.o.B, '"')
			}
			r.o.B = append(r.o.B, '>')
		case iImage:
			r.o.B = append(r.o.B, `<img src="`...)
			r.esc(r.dest(n.dest), true)
			r.o.B = append(r.o.B, `" alt="`...)
			r.esc(plain(n), true)
			r.o.B = append(r.o.B, '"')
			if n.title != "" {
				r.o.B = append(r.o.B, ` title="`...)
				r.esc(n.title, true)
				r.o.B = append(r.o.B, '"')
			}
			r.o.B = append(r.o.B, " />"...)
		}
		// Down into the children (not of an image, whose text is its
		// alt), else on, closing what ends.
		if n.first != nil && n.kind != iImage {
			n = n.first
			continue
		}
		r.close(n) // an element with nothing in it
		for n != nil && n.next == nil {
			n = n.parent
			if n == nil || n == root {
				n = nil
				break
			}
			r.close(n)
		}
		if n != nil {
			n = n.next
		}
	}
}

func (r *renderer) close(n *inode) {
	switch n.kind {
	case iEmph:
		r.o.B = append(r.o.B, "</em>"...)
	case iStrong:
		r.o.B = append(r.o.B, "</strong>"...)
	case iStrike:
		r.o.B = append(r.o.B, "</del>"...)
	case iLink:
		r.o.B = append(r.o.B, "</a>"...)
	}
}

// plain returns the text under n, as image alt text.
func plain(root *inode) string {
	var b strings.Builder
	n := root.first
	for n != nil {
		switch n.kind {
		case iText, iCode:
			b.WriteString(n.text)
		case iSoft, iHard:
			b.WriteByte(' ')
		}
		if n.first != nil {
			n = n.first
			continue
		}
		for n != nil && n != root && n.next == nil {
			n = n.parent
		}
		if n == nil || n == root {
			break
		}
		n = n.next
	}
	return b.String()
}

// esc writes s escaped for HTML text or an attribute value. NUL is
// U+FFFD, as CommonMark has it.
func (r *renderer) esc(s string, attr bool) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '&':
			r.o.B = append(r.o.B, "&amp;"...)
		case '<':
			r.o.B = append(r.o.B, "&lt;"...)
		case '>':
			r.o.B = append(r.o.B, "&gt;"...)
		case '"':
			if attr {
				r.o.B = append(r.o.B, "&quot;"...)
			} else {
				r.o.B = append(r.o.B, c)
			}
		case 0:
			r.o.B = append(r.o.B, "\xEF\xBF\xBD"...)
		default:
			r.o.B = append(r.o.B, c)
		}
	}
}
