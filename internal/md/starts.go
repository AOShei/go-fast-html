package md

import (
	"strconv"
	"strings"
)

// starts are the block starts, tried in this order: 0 no match, 1 a
// container started, 2 a leaf started.
var starts = []func(*parser, *block) int{
	startQuote, startATX, startFence, startHTML, startSetext, startBreak, startItem, startIndented, startFootnote,
}

// startFootnote starts a GFM footnote definition, "[^label]:" with no
// white space in the label; the text after it, and the lines indented
// four columns below, are its content.
func startFootnote(p *parser, c *block) int {
	if p.indented || c.depth >= MaxNest {
		return 0
	}
	rest := p.line[p.nextNonspace:]
	if !strings.HasPrefix(rest, "[^") {
		return 0
	}
	j := 2
	for j < len(rest) && j < 1000 && rest[j] != ']' && rest[j] != '[' && rest[j] != ' ' && rest[j] != '\t' {
		j++
	}
	if j == 2 || j+1 >= len(rest) || rest[j] != ']' || rest[j+1] != ':' {
		return 0
	}
	label := normLabel(rest[2:j])
	p.advanceNextNonspace()
	p.advanceOffset(j+2, false)
	for p.peek(p.offset) == ' ' || p.peek(p.offset) == '\t' {
		p.advanceOffset(1, true)
	}
	p.closeUnmatched()
	f := p.addChild(kFootnote, p.nextNonspace)
	f.label = label
	if p.noteLabels == nil {
		p.noteLabels = map[string]bool{}
	}
	// Every definition is rendered (a later one of a label is not
	// referred to, but it is the author's text); references go to the
	// first.
	p.noteLabels[label] = true
	p.notes = append(p.notes, f)
	return 1
}

func startQuote(p *parser, c *block) int {
	if p.indented || p.peek(p.nextNonspace) != '>' || c.depth >= MaxNest {
		return 0
	}
	p.advanceNextNonspace()
	p.advanceOffset(1, false)
	if ch := p.peek(p.offset); ch == ' ' || ch == '\t' {
		p.advanceOffset(1, true)
	}
	p.closeUnmatched()
	p.addChild(kQuote, p.nextNonspace)
	return 1
}

func startATX(p *parser, c *block) int {
	if p.indented {
		return 0
	}
	rest := p.line[p.nextNonspace:]
	n := run(rest, '#')
	if n < 1 || n > 6 || n < len(rest) && rest[n] != ' ' && rest[n] != '\t' {
		return 0
	}
	p.advanceNextNonspace()
	p.closeUnmatched()
	h := p.addChild(kHeading, p.nextNonspace)
	h.level = n
	s := strings.Trim(rest[n:], " \t")
	from := p.lineStart + len(p.line) - len(rest) + n + len(rest[n:]) - len(strings.TrimLeft(rest[n:], " \t"))
	j := len(s)
	for j > 0 && s[j-1] == '#' {
		j--
	}
	if j == 0 {
		s = ""
	} else if j < len(s) && (s[j-1] == ' ' || s[j-1] == '\t') {
		s = strings.TrimRight(s[:j], " \t")
	}
	h.content = s
	h.lineAt = [][2]int{{from, from + len(s)}}
	p.offset = len(p.line)
	return 2
}

func startFence(p *parser, c *block) int {
	if p.indented {
		return 0
	}
	rest := p.line[p.nextNonspace:]
	if len(rest) < 3 || rest[0] != '`' && rest[0] != '~' {
		return 0
	}
	n := run(rest, rest[0])
	if n < 3 || rest[0] == '`' && strings.IndexByte(rest[n:], '`') >= 0 {
		return 0
	}
	p.closeUnmatched()
	b := p.addChild(kCode, p.nextNonspace)
	b.fenced, b.fence, b.fenceLen, b.fenceOff = true, rest[0], n, p.indent
	p.advanceNextNonspace()
	p.advanceOffset(n, false)
	return 2
}

// Type 1 and type 6 tag names of the HTML block start conditions.
var (
	rawTags   = []string{"pre", "script", "style", "textarea"}
	blockTags = set("address article aside base basefont blockquote body caption center col colgroup dd " +
		"details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 " +
		"h5 h6 head header hr html iframe legend li link main menu menuitem nav noframes ol optgroup " +
		"option p param search section summary table tbody td tfoot th thead title tr track ul")
)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// htmlStart returns the type of HTML block s starts, 0 if none.
func htmlStart(s string, inPara bool) int {
	ls := strings.ToLower(s)
	for _, t := range rawTags {
		if strings.HasPrefix(ls, "<"+t) {
			r := ls[1+len(t):]
			if r == "" || r[0] == ' ' || r[0] == '\t' || r[0] == '>' {
				return 1
			}
		}
	}
	switch {
	case strings.HasPrefix(s, "<!--"):
		return 2
	case strings.HasPrefix(s, "<?"):
		return 3
	case strings.HasPrefix(s, "<![CDATA["):
		return 5
	case len(s) > 2 && s[1] == '!' && isLetter(s[2]):
		return 4
	}
	i := 1
	if i < len(s) && s[i] == '/' {
		i++
	}
	j := i
	for j < len(s) && (isAlnum(s[j]) || s[j] == '-') {
		j++
	}
	if j > i && blockTags[ls[i:j]] {
		r := s[j:]
		if r == "" || r[0] == ' ' || r[0] == '\t' || r[0] == '>' || strings.HasPrefix(r, "/>") {
			return 6
		}
	}
	if !inPara {
		if n := scanTag(s, 0); n > 0 && strings.Trim(s[n:], " \t") == "" {
			name := ls[i:j]
			if name != "script" && name != "style" && name != "pre" && name != "textarea" {
				return 7
			}
		}
	}
	return 0
}

// htmlEnds reports whether line ends an HTML block of type 1 to 5.
func htmlEnds(t int, line string) bool {
	switch t {
	case 1:
		l := strings.ToLower(line)
		for _, tag := range rawTags {
			if strings.Contains(l, "</"+tag+">") {
				return true
			}
		}
		return false
	case 2:
		return strings.Contains(line, "-->")
	case 3:
		return strings.Contains(line, "?>")
	case 4:
		return strings.Contains(line, ">")
	case 5:
		return strings.Contains(line, "]]>")
	}
	return false
}

func startHTML(p *parser, c *block) int {
	if p.indented || p.peek(p.nextNonspace) != '<' {
		return 0
	}
	lazy := !p.allClosed && !p.blank && p.tip.kind == kPara
	t := htmlStart(p.line[p.nextNonspace:], c.kind == kPara || lazy)
	if t == 0 {
		return 0
	}
	p.closeUnmatched()
	b := p.addChild(kHTML, p.offset)
	b.htmlType = t
	return 2
}

func startSetext(p *parser, c *block) int {
	if p.indented || c.kind != kPara {
		return 0
	}
	rest := strings.TrimRight(p.line[p.nextNonspace:], " \t")
	if rest == "" || rest[0] != '=' && rest[0] != '-' || run(rest, rest[0]) != len(rest) {
		return 0
	}
	p.closeUnmatched()
	c.content = p.takeRefdefs(c.cb.String(), newSrcMap(c.cb.String(), c.lineAt, 0))
	c.cb.Reset()
	c.cb.WriteString(c.content)
	if strings.Trim(c.content, " \t\n") == "" {
		return 0
	}
	// The lines left after the definitions taken from the front.
	if n := strings.Count(strings.TrimRight(c.content, "\n"), "\n") + 1; len(c.lineAt) >= n {
		c.lineAt = c.lineAt[len(c.lineAt)-n:]
	} else {
		c.lineAt = nil
	}
	c.kind = kHeading
	c.level = 1
	if rest[0] == '-' {
		c.level = 2
	}
	p.touch(c, p.lineStart+len(p.line))
	c.open = false
	p.tip = c.parent
	p.offset = len(p.line)
	return 2
}

func isBreak(s string) bool {
	var ch byte
	n := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ', '\t':
		case '*', '-', '_':
			if ch != 0 && c != ch {
				return false
			}
			ch = c
			n++
		default:
			return false
		}
	}
	return n >= 3
}

func startBreak(p *parser, c *block) int {
	if p.indented || !isBreak(p.line[p.nextNonspace:]) {
		return 0
	}
	p.closeUnmatched()
	p.addChild(kHR, p.nextNonspace)
	p.offset = len(p.line)
	return 2
}

func startItem(p *parser, c *block) int {
	if p.indented && c.kind != kList || p.indent >= 4 || c.depth >= MaxNest {
		return 0
	}
	rest := p.line[p.nextNonspace:]
	var ordered bool
	var bullet, delim byte
	num, n := 0, 0
	switch {
	case rest != "" && (rest[0] == '*' || rest[0] == '+' || rest[0] == '-'):
		bullet, n = rest[0], 1
	default:
		for n < len(rest) && n < 9 && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 || n >= len(rest) || rest[n] != '.' && rest[n] != ')' {
			return 0
		}
		num, _ = strconv.Atoi(rest[:n])
		if c.kind == kPara && num != 1 {
			return 0
		}
		ordered, delim = true, rest[n]
		n++
	}
	if n < len(rest) && rest[n] != ' ' && rest[n] != '\t' {
		return 0
	}
	if c.kind == kPara && strings.Trim(rest[n:], " \t") == "" {
		return 0
	}
	markerOffset := p.indent
	p.advanceNextNonspace()
	p.advanceOffset(n, true)
	sc, so := p.column, p.offset
	for {
		p.advanceOffset(1, true)
		if ch := p.peek(p.offset); p.column-sc >= 5 || ch != ' ' && ch != '\t' {
			break
		}
	}
	blankItem := p.peek(p.offset) == -1
	after := p.column - sc
	padding := n + after
	if after >= 5 || after < 1 || blankItem {
		padding = n + 1
		p.column, p.offset = sc, so
		if ch := p.peek(p.offset); ch == ' ' || ch == '\t' {
			p.advanceOffset(1, true)
		}
	}
	p.closeUnmatched()
	if t := p.tip; t.kind != kList || t.ordered != ordered || t.bullet != bullet || t.delim != delim {
		l := p.addChild(kList, p.nextNonspace)
		l.ordered, l.bullet, l.delim, l.startNum = ordered, bullet, delim, num
	}
	it := p.addChild(kItem, p.nextNonspace)
	it.markerOffset, it.padding = markerOffset, padding
	return 1
}

func startIndented(p *parser, c *block) int {
	if !p.indented || p.tip.kind == kPara || p.blank {
		return 0
	}
	p.advanceOffset(4, true)
	p.closeUnmatched()
	p.addChild(kCode, p.offset)
	return 2
}

// tableHead reports whether line is a GFM table's header row and next
// its delimiter row.
func tableHead(line, next string) bool {
	if !strings.Contains(line, "|") && !strings.Contains(next, "|") {
		return false
	}
	head, delims := cells(line), cells(next)
	if len(head) != len(delims) {
		return false
	}
	for _, d := range delims {
		d = strings.TrimSuffix(strings.TrimPrefix(d, ":"), ":")
		if d == "" || run(d, '-') != len(d) {
			return false
		}
	}
	return true
}

// table makes a paragraph that has a header row followed by a GFM
// delimiter row a table. Where the header row is not the paragraph's
// first line, the lines before it stay a paragraph, which the table
// follows, as GFM (cmark-gfm) reads a table that interrupts a paragraph;
// it returns that table, else nil. lineAt must hold the place of each
// line of the paragraph's content.
func (p *parser) table(b *block) *block {
	lines := strings.Split(strings.TrimRight(b.content, "\n"), "\n")
	at := -1
	for i := 1; i < len(lines); i++ {
		if tableHead(lines[i-1], lines[i]) {
			at = i - 1
			break
		}
	}
	if at < 0 {
		return nil
	}
	if at > 0 {
		if len(b.lineAt) != len(lines) {
			return nil // where the table begins is not known
		}
		// The paragraph's lines are consecutive and end at endLine.
		first := b.endLine - (len(lines) - 1 - at)
		t := &block{kind: kPara, parent: b.parent, depth: b.depth, start: b.lineAt[at][0], end: b.end,
			startLine: first, endLine: b.endLine,
			content: strings.Join(lines[at:], "\n") + "\n", lineAt: b.lineAt[at:]}
		b.content = strings.Join(lines[:at], "\n") + "\n"
		b.end = b.lineAt[at-1][1]
		b.endLine = first - 1
		b.lineAt = b.lineAt[:at]
		if par := b.parent; par != nil {
			for i, c := range par.children {
				if c == b {
					par.children = append(par.children[:i+1], append([]*block{t}, par.children[i+1:]...)...)
					break
				}
			}
		}
		p.table(t)
		return t
	}
	head := cells(lines[0])
	b.kind = kTable
	b.rows = append(b.rows, head)
	// A short row is not padded here: padding a narrow row to a wide
	// header costs nothing in the source and much in memory. The table
	// reader pads the grid within the cell budget; RenderSpec pads.
	for _, l := range lines[2:] {
		row := cells(l)
		b.rows = append(b.rows, row[:min(len(row), len(head))])
	}
	return nil
}

// cells splits a table row at the pipes that are not escaped.
func cells(line string) []string {
	s := strings.Trim(line, " \t")
	s = strings.TrimPrefix(s, "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, "\\|") {
		s = s[:len(s)-1]
	}
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteByte('|')
			i++
		case s[i] == '|':
			out = append(out, strings.Trim(cur.String(), " \t"))
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(out, strings.Trim(cur.String(), " \t"))
}

// cellsAt splits a table row as cells does, and says where each cell is
// in the line: the offset of its first byte, and the offsets in the cell
// of the pipes whose escaping backslash was dropped.
func cellsAt(line string) (out []string, starts []int, drops [][]int) {
	s := strings.TrimLeft(line, " \t")
	base := len(line) - len(s)
	s = strings.TrimRight(s, " \t")
	if strings.HasPrefix(s, "|") {
		s, base = s[1:], base+1
	}
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, "\\|") {
		s = s[:len(s)-1]
	}
	var cur strings.Builder
	var dropped []int
	from := 0 // where the cell begins in s
	end := func(i int) {
		c := cur.String()
		lead := len(c) - len(strings.TrimLeft(c, " \t"))
		var d []int
		for _, x := range dropped {
			d = append(d, x-lead)
		}
		out = append(out, strings.Trim(c, " \t"))
		starts = append(starts, base+from+lead)
		drops = append(drops, d)
		cur.Reset()
		dropped = nil
		from = i + 1
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			dropped = append(dropped, cur.Len())
			cur.WriteByte('|')
			i++
		case s[i] == '|':
			end(i)
		default:
			cur.WriteByte(s[i])
		}
	}
	end(len(s))
	return out, starts, drops
}

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isAlnum(c byte) bool  { return isLetter(c) || c >= '0' && c <= '9' }
