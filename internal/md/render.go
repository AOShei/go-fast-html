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
	// Values are the values of the attributes that stand for a reference
	// definition's destination or title, in order: in B such a value is
	// one byte, for the reader of the HTML to replace with Value
	// (blocks.Config.Values). A reference is used as often as a file
	// likes; were its destination written at each use, a short file
	// would make HTML as long as the square of its length.
	Values []Value
}

// Value is the value of the attribute whose value starts at byte At of
// HTML.B, as the HTML parser reads it.
type Value struct {
	At    int
	Value string
}

// valueMark is what B holds where a Value goes.
const valueMark = "-"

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
	src   string // the Markdown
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
	// st is the stretch of HTML being written for a paragraph or a
	// heading whose inline content maps to the source (src): from st.h
	// on, it stands for the Markdown from st.m on.
	st struct {
		on   bool
		h, m int
	}
	// at maps an offset in the inline content being written to the
	// source, while st is on.
	srcOf func(int) int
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
	r := &renderer{src: d.src, o: &HTML{Replaced: d.replaced}, refs: d.refs, limit: limit, spec: spec, gfm: gfm}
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

// inlineBlock writes the inline content of b, a paragraph or a heading,
// between open and close, standing for [b.start, b.end). Where b's
// content maps to the source (srcMap), the links, images and raw HTML in
// it stand for their own Markdown (at), and the text between them for
// where it begins; else all of it stands for b.
func (r *renderer) inlineBlock(b *block, open, close string) {
	h := len(r.o.B)
	r.o.B = append(r.o.B, open...)
	switch b.task {
	case 1:
		r.o.B = append(r.o.B, `<input type="checkbox" disabled="" /> `...)
	case 2:
		r.o.B = append(r.o.B, `<input type="checkbox" checked="" disabled="" /> `...)
	}
	content := strings.Trim(b.content, " \t\n")
	m := newSrcMap(b.content, b.lineAt, b.cut)
	if m == nil {
		r.inline(content)
		r.o.B = append(r.o.B, close...)
		r.span(h, b.start, b.end)
		return
	}
	lead := len(b.content) - len(strings.TrimLeft(b.content, " \t\n"))
	r.st.on, r.st.h, r.st.m = true, h, b.start
	r.srcOf = func(c int) int { return m.at(lead + c) }
	r.inline(content)
	r.o.B = append(r.o.B, close...)
	r.at(b.end)
	r.st.on, r.srcOf = false, nil
	r.o.B = append(r.o.B, '\n')
}

// at ends the stretch of HTML being written, which ends at m in the
// Markdown, and begins the next, from m on; a stretch with nothing in it
// keeps where it began.
func (r *renderer) at(m int) {
	if !r.st.on {
		return
	}
	if h := len(r.o.B); h > r.st.h {
		r.o.segs = append(r.o.segs, seg{r.st.h, h, r.st.m, m, false})
		r.st.h, r.st.m = h, m
	}
}

// atNode is at for the start (end false) or the end of n, a located node.
func (r *renderer) atNode(n *inode, end bool) {
	if r.st.on && n.located {
		r.at(r.srcOf(n.at[btoi(end)]))
	}
}

// atTitle is at for the start or the end of n's title.
func (r *renderer) atTitle(n *inode, end bool) {
	switch {
	case !r.st.on:
	case n.titleIn:
		r.at(r.srcOf(n.titleAt[btoi(end)]))
	case n.titleSrc:
		r.at(n.titleAt[btoi(end)])
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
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
		if tight {
			r.inlineBlock(b, "", "")
		} else {
			r.inlineBlock(b, "<p>", "</p>")
		}
	case kHeading:
		n := strconv.Itoa(b.level)
		r.inlineBlock(b, "<h"+n+">", "</h"+n+">")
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
			// Where the row's line maps to the source, each cell's
			// images, titles and raw HTML stand for their own Markdown,
			// as in a paragraph (inlineBlock).
			var at [2]int
			var starts []int
			var drops [][]int
			if rowed {
				at = b.lineAt[i+min(i, 1)] // past the delimiter row
				starts, drops = r.cellsIn(at, row)
				if starts != nil {
					r.st.on, r.st.h, r.st.m = true, rh, at[0]
				}
			}
			for j, c := range row {
				r.o.B = append(r.o.B, "<"+cell+">"...)
				if starts != nil {
					from, d := at[0]+starts[j], drops[j]
					r.srcOf = func(x int) int {
						n := 0
						for n < len(d) && d[n] <= x {
							n++
						}
						return from + x + n
					}
					r.at(from)
				}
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
				if starts != nil {
					r.at(at[1])
					r.st.on, r.srcOf = false, nil
				} else {
					r.o.segs = append(r.o.segs, seg{rh, len(r.o.B), at[0], at[1], false})
				}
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

// cellsIn finds the cells of row, a table row whose line is at at in the
// source: where each begins in the line, and the offsets in it of the
// escaping backslashes the cell does not have (cellsAt); nil when the
// line does not give the row's cells.
func (r *renderer) cellsIn(at [2]int, row []string) ([]int, [][]int) {
	if at[0] < 0 || at[1] > len(r.src) || at[0] > at[1] {
		return nil, nil
	}
	cells, starts, drops := cellsAt(r.src[at[0]:at[1]])
	if len(cells) < len(row) {
		return nil, nil
	}
	for j, c := range row {
		if cells[j] != c {
			return nil, nil
		}
	}
	return starts, drops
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
	p.cut += len(p.content) - len(c) + 4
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
			r.rawHTML(n)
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
			r.atNode(n, false)
			r.o.B = append(r.o.B, `<a href="`...)
			r.destOf(n)
			r.o.B = append(r.o.B, '"')
			if n.title != "" {
				r.o.B = append(r.o.B, ` title="`...)
				r.title(n)
				r.o.B = append(r.o.B, '"')
			}
			r.o.B = append(r.o.B, '>')
		case iImage:
			r.atNode(n, false)
			r.o.B = append(r.o.B, `<img src="`...)
			r.destOf(n)
			r.o.B = append(r.o.B, `" alt="`...)
			r.esc(plain(n), true)
			r.o.B = append(r.o.B, '"')
			if n.title != "" {
				r.o.B = append(r.o.B, ` title="`...)
				r.title(n)
				r.o.B = append(r.o.B, '"')
			}
			r.o.B = append(r.o.B, " />"...)
			r.atNode(n, true)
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
		r.atNode(n, true)
	}
}

// rawHTML writes n, inline raw HTML, as it is. Where it maps to the
// source, each of its lines stands for itself there, byte for byte (but
// for spaces that stand for part of a tab), and each line end for the
// source's, with what a container took from the start of the next line
// (a block quote's ">").
func (r *renderer) rawHTML(n *inode) {
	if !r.st.on || !n.located {
		r.o.B = append(r.o.B, n.text...)
		return
	}
	for c, rest := n.at[0], n.text; ; {
		line, more := rest, false
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			line, rest, more = rest[:i], rest[i:], true
		}
		m, mEnd := r.srcOf(c), r.srcOf(c+len(line))
		r.at(m)
		h := len(r.o.B)
		r.o.B = append(r.o.B, line...)
		switch {
		case h == len(r.o.B):
		case mEnd-m == len(line):
			r.o.segs = append(r.o.segs, seg{h, len(r.o.B), m, mEnd, true})
			r.st.h, r.st.m = len(r.o.B), mEnd
		default:
			r.at(mEnd) // spaces that stand for part of a tab
		}
		c += len(line)
		if !more {
			return
		}
		r.o.B = append(r.o.B, '\n') // the line end, mapped by the next at
		rest = rest[1:]
		c++
	}
}

// title writes the title of n, a link or an image, as an attribute value,
// standing for the title in the Markdown.
func (r *renderer) title(n *inode) {
	r.atTitle(n, false)
	if n.ref && !r.spec {
		r.value(n.title)
	} else {
		r.esc(n.title, true)
	}
	r.atTitle(n, true)
}

// destOf writes the destination of n, a link or an image, as an
// attribute value.
func (r *renderer) destOf(n *inode) {
	if n.ref && !r.spec {
		r.value(r.dest(n.dest))
		return
	}
	r.esc(r.dest(n.dest), true)
}

// value writes an attribute value given in HTML.Values: s, as the HTML
// parser reads it written escaped (esc), which a reference definition
// gives with U+FFFD for NUL already (refdef).
func (r *renderer) value(s string) {
	r.o.Values = append(r.o.Values, Value{len(r.o.B), s})
	r.o.B = append(r.o.B, valueMark...)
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
