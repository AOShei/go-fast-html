package dom

import (
	"context"
	"strings"
	"sync"
	"unsafe"

	"github.com/go-fast-docs/go-fast-html/internal/css"
	"github.com/go-fast-docs/go-fast-html/internal/lexer"
)

// Defaults for Options.
const (
	// DefaultMaxDepth is the deepest an element is nested in the tree.
	// Browsers stop near the same depth (Blink at 512).
	DefaultMaxDepth = 512
	// DefaultMaxStack bounds the stack of open elements. Past it an
	// element is attached but not kept open, and the display reasons it
	// declares are given to the element it is in, so that its text keeps
	// them; text after it in that element may get them too.
	DefaultMaxStack = 4096
	// walkLimit bounds how far down the stack an end tag looks for its
	// element, which keeps the cost of each tag bounded.
	walkLimit = 512
)

// Options bounds the tree.
type Options struct {
	MaxDepth int
	MaxStack int
	// XHTML reads self-closing tags as empty elements (EPUB content).
	XHTML bool
	// Given is what the input holds apart (lexer.Given), nil for none.
	Given *lexer.Given
}

// Doc is a parsed document.
type Doc struct {
	Root *Node
	b    *builder // for Release
	// Limited reports that a nesting bound was reached and the structure
	// below it was flattened; Flattened counts the elements at the bound,
	// whose content was placed beside them rather than inside.
	Limited   bool
	Flattened int
	// Caps reports the other bounds of the builder that were reached.
	Caps Caps
	// Replaced counts the character references to no character (&#0;, a
	// surrogate, a number past U+10FFFF) read as U+FFFD.
	Replaced int
	// Cut reports that Options.Given refused a value to text, where the
	// input was read as ending (lexer.Given).
	Cut bool
}

// Caps reports bounds of the builder, other than nesting, that were
// reached. Text is never lost to them; what an element contributes
// besides its text (its spans, the display it declares) may be.
type Caps struct {
	// Formatting: more than MaxFormatting formatting elements were in
	// the list of those to reopen; the earliest were dropped from it.
	Formatting bool
	// Clones: the bound on formatting elements reopened after a block
	// was reached; past it they apply but are not put in the tree.
	Clones bool
	// Styles counts style attributes longer than css.MaxLen, of which
	// only the first css.MaxLen bytes were read.
	Styles int
}

// Add adds what o reports to c.
func (c *Caps) Add(o Caps) {
	c.Formatting = c.Formatting || o.Formatting
	c.Clones = c.Clones || o.Clones
	c.Styles += o.Styles
}

type entry struct {
	node *Node
	box  *Node // where content goes: node, or an ancestor past MaxDepth
	st   state
}

type afeItem struct {
	node *Node // nil for a marker
}

type builder struct {
	lx       *lexer.Lexer
	nodes    []Node    // a block of nodes not yet used; see node
	taken    []*[]Node // the blocks taken from nodePool, for Release
	root     *Node
	stack    []entry
	afe      []afeItem
	maxDepth int32
	maxStack int
	clones   int
	limited  bool
	flat     int // elements at the nesting bound
	caps     Caps
	skipLF   bool
	lastEnd  int
	seenHTML bool
	seenHead bool
	seenBody bool
	// headBegun says the head has begun: its tag, or an element that
	// belongs in it, was read before the body.
	headBegun bool
	// inBody says the body has begun: its tag, or content that belongs
	// in it, was read.
	inBody bool
	// form is the open form outside a template (the standard's form
	// element pointer): a form inside it is ignored.
	form   *Node
	styles map[*lexer.Attr]*css.Style
	xhtml  bool
}

// Parse builds the tree of src, which must be UTF-8. It returns ctx's
// error if ctx is cancelled.
func Parse(ctx context.Context, src []byte, opt Options) (*Doc, error) {
	b := &builder{
		lx:       lexer.New(src),
		root:     &Node{Type: DocumentNode, open: true},
		maxDepth: int32(opt.MaxDepth),
		maxStack: opt.MaxStack,
		clones:   len(src)/4 + 4096,
		xhtml:    opt.XHTML,
	}
	b.lx.Given = opt.Given
	if b.maxDepth <= 0 {
		b.maxDepth = DefaultMaxDepth
	}
	if b.maxStack <= 0 {
		b.maxStack = DefaultMaxStack
	}
	b.root.End = len(src)
	b.stack = append(b.stack, entry{node: b.root, box: b.root, st: rootState()})
	for n := 0; ; n++ {
		if n&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		t := b.lx.Next()
		if t.Kind == lexer.EOF {
			break
		}
		b.lastEnd = t.Start
		b.token(&t)
		top := b.top()
		b.lx.CDATA = top.node.NS != HTML
	}
	b.lastEnd = len(src)
	b.popTo(1)
	return &Doc{Root: b.root, Limited: b.limited, Flattened: b.flat, Caps: b.caps, Replaced: b.lx.Replaced, Cut: b.lx.Cut, b: b}, nil
}

func (b *builder) top() *entry { return &b.stack[len(b.stack)-1] }

func (b *builder) token(t *lexer.Token) {
	switch t.Kind {
	case lexer.Text:
		b.text(t)
	case lexer.Comment:
		if b.xhtml && strings.HasPrefix(t.Data, "?") {
			// An XML declaration or processing instruction, not a
			// comment, in XHTML.
			return
		}
		top := b.top()
		n := b.node(Node{Type: CommentNode, Text: t.Data, Start: t.Start, End: t.End, Display: top.st.display()})
		b.attach(top.box, n, nil)
	case lexer.StartTag:
		if b.inForeign() {
			b.foreignStart(t)
			return
		}
		if n := b.top().node; n.NS == MathML && n.Name != "annotation-xml" && (t.Name == "mglyph" || t.Name == "malignmark") {
			// In a MathML text element, these two stay MathML.
			b.insert(t, MathML, t.SelfClosing)
			return
		}
		b.startTag(t)
	case lexer.EndTag:
		// End tags take the rules for foreign content whenever the
		// current node is foreign, integration point or not.
		if b.top().node.NS != HTML {
			b.foreignEnd(t)
			return
		}
		b.endTag(t)
	}
}

// attach adds n under parent, before ref.
func (b *builder) attach(parent, n, ref *Node) {
	parent.insertBefore(n, ref)
}

func (b *builder) text(t *lexer.Token) {
	data := t.Data
	if b.skipLF {
		b.skipLF = false
		switch {
		case strings.HasPrefix(data, "\r\n"):
			data = data[2:]
		case strings.HasPrefix(data, "\n"), strings.HasPrefix(data, "\r"):
			data = data[1:]
		}
	}
	if data == "" {
		return
	}
	top := b.top()
	if !b.inBody && !b.headBegun && (top.node.Type == DocumentNode || top.node.NS == HTML && top.node.Name == "html") {
		// White space before the head is not text of the document;
		// the standard drops it.
		data = strings.TrimLeft(data, " \t\n\f\r")
		if data == "" {
			return
		}
	}
	space := allSpace(data)
	if !space && top.node.NS == HTML && top.node.Name == "head" {
		b.closeHead()
		top = b.top()
	}
	if !space && !(top.node.NS == HTML && headContent[top.node.Name]) {
		b.inBody = true
	}
	if !space && b.currentIs("colgroup") {
		// Text closes a column group, and goes in front of the table;
		// the white space before it stays in the group.
		if n := len(data) - len(strings.TrimLeft(data, " \t\n\f\r")); n > 0 {
			b.text(&lexer.Token{Kind: lexer.Text, Data: data[:n], Start: t.Start, End: t.Start})
			data = data[n:]
		}
		b.popTo(len(b.stack) - 1)
		top = b.top()
	}
	parent, ref, st := top.box, (*Node)(nil), &top.st
	switch {
	case space:
		// White space goes where the current node is: in a table it
		// stays in the table, and it reopens no formatting element.
	case isTableContext(top.node):
		// Other text goes in front of the table (foster parenting),
		// inside the formatting elements a block closed, reopened
		// there, as the standard's "in body" rules do.
		b.reconstruct()
		top = b.top()
		parent, st = top.box, &top.st
		if isTableContext(top.node) {
			parent, ref, st = b.fosterPlace()
		}
	default:
		b.reconstruct()
		top = b.top()
		parent, st = top.box, &top.st
	}
	d := st.display()
	// Join to the text before it when nothing differs.
	prev := parent.LastChild
	if ref != nil {
		prev = ref.Prev
	}
	if prev != nil && prev.Type == TextNode && prev.Display == d && prev.WS == st.ws && prev.End == t.Start {
		prev.Text += data
		prev.End = t.End
		return
	}
	n := b.node(Node{Type: TextNode, Text: data, Start: t.Start, End: t.End, Display: d, WS: st.ws})
	b.attach(parent, n, ref)
}

// fosterPlace returns where content misplaced in a table goes: before the
// table, in the table's parent.
func (b *builder) fosterPlace() (*Node, *Node, *state) {
	for i := len(b.stack) - 1; i > 0; i-- {
		e := &b.stack[i]
		if e.node.NS == HTML && e.node.Name == "table" {
			below := &b.stack[i-1]
			ref := e.node
			if ref.Parent != below.box {
				ref = nil
			}
			return below.box, ref, &below.st
		}
	}
	top := b.top()
	return top.box, nil, &top.st
}

// insert creates the element of t, attaches it and, unless void, pushes
// it. It returns the node.
func (b *builder) insert(t *lexer.Token, ns NS, void bool) *Node {
	top := b.top()
	parent, ref, pst := top.box, (*Node)(nil), &top.st
	if isTableContext(top.node) && (ns != HTML || !tableContent(t)) {
		parent, ref, pst = b.fosterPlace()
	}
	return b.insertAt(t, ns, void, parent, ref, pst, true)
}

func (b *builder) insertAt(t *lexer.Token, ns NS, void bool, parent, ref *Node, pst *state, attach bool) *Node {
	st := pst.child(t.Name, ns, t.Attrs, b.style(t.Attrs))
	n := b.node(Node{Type: ElementNode, Name: t.Name, NS: ns, Attrs: t.Attrs, Start: t.Start, End: t.End, Display: st.display(), WS: st.ws})
	box := parent
	if attach {
		b.attach(parent, n, ref)
		if n.depth < b.maxDepth {
			box = n
		} else {
			b.limited = true
			b.flat++
		}
	}
	if void {
		return n
	}
	if len(b.stack) >= b.maxStack {
		// Not kept open: the reasons it declares are given to the element
		// it is in, so that its content keeps them.
		b.limited = true
		b.flat++
		b.top().st.sticky |= st.display()
		return n
	}
	n.open = true
	b.stack = append(b.stack, entry{node: n, box: box, st: st})
	return n
}

// style parses the style attribute among attrs. A formatting element
// reopened many times shares its attributes with the original, so the
// parse is kept for it.
func (b *builder) style(attrs []lexer.Attr) *css.Style {
	for i := range attrs {
		if attrs[i].Name != "style" {
			continue
		}
		key := &attrs[i]
		if st, ok := b.styles[key]; ok {
			return st
		}
		if len(attrs[i].Value) > css.MaxLen {
			b.caps.Styles++
		}
		st := css.Parse(attrs[i].Value)
		if b.styles == nil {
			b.styles = map[*lexer.Attr]*css.Style{}
		}
		b.styles[key] = &st
		return &st
	}
	return nil
}

// closeSelectInTable closes a select open in a table, which a table
// or a part of one ends, as the standard's "in select in table"
// insertion mode does.
func (b *builder) closeSelectInTable() {
	if i := b.find("select", defaultScope); i >= 0 && b.find("table", tableScope) >= 0 && b.find("table", tableScope) < i {
		b.popTo(i)
	}
}

// generateImplied closes the elements the standard's "generate implied
// end tags" closes (dd, dt, li, optgroup, option, p, rb, rp, rt, rtc)
// while one is the current node, but for except.
func (b *builder) generateImplied(except string) {
	for b.currentIs("dd", "dt", "li", "optgroup", "option", "p", "rb", "rp", "rt", "rtc") &&
		(except == "" || !b.currentIs(except)) {
		b.popTo(len(b.stack) - 1)
	}
}

// popTo pops the open elements from index i up.
func (b *builder) popTo(i int) {
	if i < 1 {
		i = 1
	}
	for len(b.stack) > i {
		e := b.stack[len(b.stack)-1]
		b.stack = b.stack[:len(b.stack)-1]
		e.node.open = false
		if b.lastEnd > e.node.End {
			e.node.End = b.lastEnd
		}
		if e.node.NS == HTML && pushesMarker[e.node.Name] {
			b.clearToMarker()
		}
	}
}

// find returns the stack index of the nearest open HTML element named
// name, looking no further than a boundary of the given scope; -1 if
// there is none.
func (b *builder) find(name string, sc scope) int {
	for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
		n := b.stack[i].node
		if n.NS == HTML && n.Name == name {
			return i
		}
		if sc != 0 && isBoundary(n, sc) {
			return -1
		}
	}
	return -1
}

// scope is a set of the scopes of the HTML standard's "has an element in
// scope" (a bit each), for which an element is a boundary.
type scope uint8

const (
	defaultScope scope = 1 << iota
	listItemScope
	buttonScope
	tableScope
	foreignBoundary // a MathML or SVG element that bounds every scope but the table's
	scopesKnown     // the bits of a node are computed
)

// isBoundary reports whether n bounds scope sc. A node's scopes are
// computed on its first check and kept.
func isBoundary(n *Node, sc scope) bool {
	if n.scopes == 0 {
		n.scopes = scopesOf(n) | scopesKnown
	}
	return n.scopes&sc != 0
}

func scopesOf(n *Node) scope {
	switch n.NS {
	case HTML:
		switch n.Name {
		case "applet", "caption", "td", "th", "marquee", "object":
			return defaultScope | listItemScope | buttonScope
		case "html", "table", "template":
			return defaultScope | listItemScope | buttonScope | tableScope
		case "ol", "ul":
			return listItemScope
		case "button":
			return buttonScope
		}
	case MathML:
		switch n.Name {
		case "mi", "mo", "mn", "ms", "mtext", "annotation-xml":
			return defaultScope | listItemScope | buttonScope | foreignBoundary
		}
	case SVG:
		switch n.Name {
		case "foreignobject", "desc", "title":
			return defaultScope | listItemScope | buttonScope | foreignBoundary
		}
	}
	return 0
}

func (b *builder) closeP() {
	if i := b.find("p", buttonScope); i >= 0 {
		b.popTo(i)
	}
}

func (b *builder) closeHead() {
	if i := b.find("head", 0); i >= 0 {
		b.popTo(i)
	}
}

func (b *builder) currentIs(names ...string) bool {
	n := b.top().node
	if n.NS != HTML {
		return false
	}
	for _, name := range names {
		if n.Name == name {
			return true
		}
	}
	return false
}

// startTag handles a start tag. In XHTML a self-closing tag is an empty
// element, as XML has it, where HTML would leave the element open.
func (b *builder) startTag(t *lexer.Token) {
	if !b.xhtml || !t.SelfClosing || void[t.Name] {
		b.startTagHTML(t)
		return
	}
	n := len(b.stack)
	b.startTagHTML(t)
	b.lx.SetRaw(lexer.Data, "")
	b.skipLF = false
	if len(b.stack) > n {
		top := b.top().node
		if top.Name == t.Name || t.Name == "image" && top.Name == "img" {
			b.popTo(len(b.stack) - 1)
			b.removeAfe(top)
		}
	}
}

func (b *builder) startTagHTML(t *lexer.Token) {
	name := t.Name
	if name == "image" {
		name = "img"
		t.Name = name
	}
	if b.currentIs("head") && !headContent[name] {
		b.closeHead()
	}
	if !headContent[name] && name != "html" {
		b.inBody = true
	} else if name != "html" && !b.inBody {
		b.headBegun = true
	}
	if b.currentIs("colgroup") && name != "col" && name != "template" {
		// A column group holds only columns: anything else closes it.
		b.popTo(len(b.stack) - 1)
	}
	if name == "input" || name == "textarea" {
		// These close a select they stand in.
		if i := b.find("select", defaultScope); i >= 0 {
			b.lastEnd = t.Start
			b.popTo(i)
		}
	}
	switch {
	case name == "html":
		if !b.seenHTML && len(b.stack) == 1 {
			b.seenHTML = true
			b.insert(t, HTML, false)
		}
	case name == "head":
		if !b.seenHead && !b.seenBody {
			b.seenHead = true
			b.insert(t, HTML, false)
		}
	case name == "body":
		if !b.seenBody {
			b.seenBody = true
			b.insert(t, HTML, false)
		}
	case name == "frameset":
	case name == "form":
		inTemplate := b.find("template", 0) >= 0
		if b.form != nil && !inTemplate {
			return // a form in a form
		}
		if isTableContext(b.top().node) {
			// A form in a table is an empty element there.
			n := b.insert(t, HTML, false)
			if n.open {
				b.popTo(len(b.stack) - 1)
			}
			if !inTemplate {
				b.form = n
			}
			return
		}
		b.closeP()
		n := b.insert(t, HTML, false)
		if !inTemplate {
			b.form = n
		}
	case closesP[name]:
		b.closeP()
		if headings[name] && b.currentIs("h1", "h2", "h3", "h4", "h5", "h6") {
			b.popTo(len(b.stack) - 1)
		}
		switch name {
		case "pre", "listing":
			b.insert(t, HTML, false)
			b.skipLF = true
		case "plaintext":
			b.insert(t, HTML, false)
			b.lx.SetRaw(lexer.Plaintext, name)
		case "xmp":
			b.reconstruct()
			b.insert(t, HTML, false)
			b.lx.SetRaw(lexer.RAWTEXT, name)
		case "table":
			b.closeSelectInTable()
			if isTableContext(b.top().node) {
				if i := b.find("table", tableScope); i >= 0 {
					b.popTo(i)
				}
			}
			b.insert(t, HTML, false)
		case "hr":
			if b.find("select", defaultScope) >= 0 {
				b.generateImplied("")
			}
			b.insert(t, HTML, true)
		default:
			b.insert(t, HTML, false)
		}
	case name == "li" || name == "dd" || name == "dt":
		for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
			n := b.stack[i].node
			if n.NS == HTML && (n.Name == name || name != "li" && (n.Name == "dd" || n.Name == "dt")) {
				b.popTo(i)
				break
			}
			if isSpecial(n) && n.Name != "address" && n.Name != "div" && n.Name != "p" {
				break
			}
		}
		b.closeP()
		b.insert(t, HTML, false)
	case name == "button":
		if i := b.find("button", defaultScope); i >= 0 {
			b.popTo(i)
		}
		b.reconstruct()
		b.insert(t, HTML, false)
	case name == "a":
		for i := len(b.afe) - 1; i >= 0 && b.afe[i].node != nil; i-- {
			if b.afe[i].node.Name == "a" {
				old := b.afe[i].node
				b.adoption("a", t.Start)
				b.removeAfe(old)
				b.removeFromStack(old)
				break
			}
		}
		b.reconstruct()
		b.pushAfe(b.insert(t, HTML, false))
	case formatting[name]:
		if name == "nobr" {
			b.reconstruct()
			if b.find("nobr", defaultScope) >= 0 {
				b.adoption("nobr", t.Start)
			}
		}
		b.reconstruct()
		b.pushAfe(b.insert(t, HTML, false))
	case name == "applet" || name == "marquee" || name == "object":
		b.reconstruct()
		b.insert(t, HTML, false)
		b.afe = append(b.afe, afeItem{})
	case name == "template":
		b.insert(t, HTML, false)
		b.afe = append(b.afe, afeItem{})
	case name == "textarea":
		b.insert(t, HTML, false)
		b.lx.SetRaw(lexer.RCDATA, name)
		b.skipLF = true
	case name == "title":
		b.insert(t, HTML, false)
		b.lx.SetRaw(lexer.RCDATA, name)
	case name == "style" || name == "iframe" || name == "noembed" || name == "noframes":
		b.insert(t, HTML, false)
		b.lx.SetRaw(lexer.RAWTEXT, name)
	case name == "script":
		b.insert(t, HTML, false)
		b.lx.SetRaw(lexer.ScriptData, name)
	case name == "select":
		// A select in a select closes it and is not opened.
		if i := b.find("select", defaultScope); i >= 0 {
			b.lastEnd = t.Start
			b.popTo(i)
			return
		}
		b.reconstruct()
		b.insert(t, HTML, false)
	case name == "option" || name == "optgroup":
		// In a select, an option closes the option before it, and an
		// optgroup the option and optgroup before it.
		if b.find("select", defaultScope) >= 0 {
			except := ""
			if name == "option" {
				except = "optgroup"
			}
			b.generateImplied(except)
		} else if b.currentIs("option") {
			b.popTo(len(b.stack) - 1)
		}
		b.reconstruct()
		b.insert(t, HTML, false)
	case name == "rb" || name == "rtc" || name == "rp" || name == "rt":
		// Ruby: an annotation closes the base or annotation before it,
		// as the standard's implied end tags do (rt and rp leave an
		// open rtc, which holds them).
		if b.find("ruby", defaultScope) >= 0 {
			except := ""
			if name == "rp" || name == "rt" {
				except = "rtc"
			}
			b.generateImplied(except)
		}
		b.insert(t, HTML, false)
	case name == "svg" || name == "math":
		b.reconstruct()
		ns := SVG
		if name == "math" {
			ns = MathML
		}
		b.insert(t, ns, t.SelfClosing)
	case tableParts[name]:
		b.closeSelectInTable()
		b.tablePart(t)
	case void[name]:
		// The elements of the head reopen no formatting element.
		if name != "meta" && name != "link" && name != "base" && name != "basefont" && name != "bgsound" {
			b.reconstruct()
		}
		b.insert(t, HTML, true)
	default:
		b.reconstruct()
		b.insert(t, HTML, false)
	}
}

// tablePart handles caption, colgroup, col, tbody, thead, tfoot, tr, td
// and th. Outside a table they are ignored, as the standard does.
func (b *builder) tablePart(t *lexer.Token) {
	if b.find("table", tableScope) < 0 {
		return
	}
	name := t.Name
	closeCell := func() {
		for _, c := range []string{"td", "th"} {
			if i := b.find(c, tableScope); i >= 0 {
				b.popTo(i)
			}
		}
	}
	clearTo := func(stops ...string) {
		for len(b.stack) > 1 && !b.currentIs(stops...) {
			b.popTo(len(b.stack) - 1)
		}
	}
	switch name {
	case "caption", "colgroup", "tbody", "thead", "tfoot":
		closeCell()
		clearTo("table", "template")
		b.insert(t, HTML, false)
		if name == "caption" {
			b.afe = append(b.afe, afeItem{})
		}
	case "col":
		closeCell()
		if !b.currentIs("colgroup") {
			clearTo("table", "template")
			// A column outside a column group is in one the table implies.
			b.insert(&lexer.Token{Kind: lexer.StartTag, Name: "colgroup", Start: t.Start, End: t.Start}, HTML, false)
		}
		b.insert(t, HTML, true)
	case "tr":
		closeCell()
		if i := b.find("tr", tableScope); i >= 0 {
			b.popTo(i)
		}
		clearTo("tbody", "thead", "tfoot", "table", "template")
		b.insert(t, HTML, false)
	case "td", "th":
		closeCell()
		if i := b.find("tr", tableScope); i >= 0 {
			b.popTo(i + 1)
		} else {
			clearTo("tbody", "thead", "tfoot", "table", "template")
			b.insert(&lexer.Token{Kind: lexer.StartTag, Name: "tr", Start: t.Start, End: t.Start}, HTML, false)
		}
		b.insert(t, HTML, false)
		b.afe = append(b.afe, afeItem{})
	}
}

func (b *builder) endTag(t *lexer.Token) {
	name := t.Name
	if name == "head" || name == "body" || name == "html" || name == "br" {
		// Before the head, these end tags imply it, as the standard
		// reads them: white space after them is kept.
		b.headBegun = true
	}
	switch {
	case name == "body" || name == "html":
	case name == "head":
		b.closeHead()
	case name == "br":
		// </br> is a line break, which begins the body.
		b.inBody = true
		b.reconstruct()
		b.insert(&lexer.Token{Kind: lexer.StartTag, Name: "br", Start: t.Start, End: t.End}, HTML, true)
	case name == "p":
		i := b.find("p", buttonScope)
		if i < 0 && !b.inBody {
			return // before the body, </p> is ignored
		}
		if i < 0 {
			// With no p open, </p> stands for an empty paragraph, as
			// the standard reads it.
			b.insert(&lexer.Token{Kind: lexer.StartTag, Name: "p", Start: t.Start, End: t.Start}, HTML, false)
			i = len(b.stack) - 1
		}
		b.popEnd(i, t)
	case name == "li":
		if i := b.find("li", listItemScope); i >= 0 {
			b.popEnd(i, t)
		}
	case name == "dd" || name == "dt":
		if i := b.find(name, defaultScope); i >= 0 {
			b.popEnd(i, t)
		}
	case headings[name]:
		for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
			n := b.stack[i].node
			if n.NS == HTML && headings[n.Name] {
				b.popEnd(i, t)
				return
			}
			if isBoundary(n, defaultScope) {
				return
			}
		}
	case formatting[name] || name == "a":
		b.lastEnd = t.End
		b.adoption(name, t.End)
	case name == "table" || tableParts[name]:
		if i := b.find(name, tableScope); i >= 0 {
			b.popEnd(i, t)
		}
	case name == "form":
		if b.find("template", 0) >= 0 {
			if i := b.find("form", defaultScope); i >= 0 {
				b.popEnd(i, t)
			}
			return
		}
		n := b.form
		b.form = nil
		if n == nil || !n.open {
			return
		}
		if i := b.find("form", defaultScope); i >= 0 && b.stack[i].node == n {
			// Only the form is closed: what is open inside it stays
			// open, as the standard has it.
			b.lastEnd = t.End
			if t.End > n.End {
				n.End = t.End
			}
			if i == len(b.stack)-1 {
				b.popTo(i)
			} else {
				b.removeFromStack(n)
			}
		}
	case blockEnd[name]:
		// The standard closes what is open inside the element (implied
		// end tags), not only formatting: </div> closes an open <p>.
		if i := b.find(name, defaultScope); i >= 0 {
			b.popEnd(i, t)
		}
	default:
		b.anyOtherEnd(t)
	}
}

func (b *builder) popEnd(i int, t *lexer.Token) {
	b.lastEnd = t.End
	b.popTo(i)
}

func (b *builder) anyOtherEnd(t *lexer.Token) {
	for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
		n := b.stack[i].node
		if n.NS == HTML && n.Name == t.Name {
			b.popEnd(i, t)
			return
		}
		if isSpecial(n) {
			return
		}
	}
}

// adoption is a simplified adoption agency algorithm for the end tag of
// a formatting element. When no block was opened inside the element, the
// element is closed and the formatting elements inside it are reopened
// for what follows. When one was, the element is only taken off the stack
// and the block stays open, so that its text stays where it is.
func (b *builder) adoption(name string, end int) {
	fi := -1
	for i := len(b.afe) - 1; i >= 0 && b.afe[i].node != nil; i-- {
		if b.afe[i].node.Name == name {
			fi = i
			break
		}
	}
	if fi < 0 {
		b.anyOtherEnd(&lexer.Token{Name: name, End: end})
		return
	}
	fe := b.afe[fi].node
	si := -1
	for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
		if b.stack[i].node == fe {
			si = i
			break
		}
		if isBoundary(b.stack[i].node, defaultScope) {
			return // not in scope: ignored
		}
	}
	if si < 0 {
		b.removeAfe(fe)
		return
	}
	for i := si + 1; i < len(b.stack); i++ {
		if isSpecial(b.stack[i].node) {
			b.removeAfe(fe)
			b.removeFromStack(fe)
			if end > fe.End {
				fe.End = end
			}
			return
		}
	}
	b.removeAfe(fe)
	b.popTo(si)
}

func (b *builder) removeAfe(n *Node) {
	for i := len(b.afe) - 1; i >= 0; i-- {
		if b.afe[i].node == n {
			b.afe = append(b.afe[:i], b.afe[i+1:]...)
			return
		}
	}
}

func (b *builder) removeFromStack(n *Node) {
	for i := len(b.stack) - 1; i > 0; i-- {
		if b.stack[i].node == n {
			n.open = false
			b.stack = append(b.stack[:i], b.stack[i+1:]...)
			return
		}
	}
}

// MaxFormatting bounds the list of formatting elements to reopen after
// a block. It is a bound of this library, not of the HTML standard; past
// it the earliest entry is dropped.
const MaxFormatting = 64

func (b *builder) pushAfe(n *Node) {
	if !n.open {
		return
	}
	// Noah's ark: no more than three equal elements since the last marker.
	same, first := 0, -1
	for i := len(b.afe) - 1; i >= 0 && b.afe[i].node != nil; i-- {
		if o := b.afe[i].node; o.Name == n.Name && equalAttrs(o.Attrs, n.Attrs) {
			same++
			first = i
		}
	}
	if same >= 3 {
		b.afe = append(b.afe[:first], b.afe[first+1:]...)
	}
	if len(b.afe) >= MaxFormatting {
		b.caps.Formatting = true
		b.afe = append(b.afe[:0], b.afe[1:]...)
	}
	b.afe = append(b.afe, afeItem{node: n})
}

func (b *builder) clearToMarker() {
	for len(b.afe) > 0 {
		last := b.afe[len(b.afe)-1]
		b.afe = b.afe[:len(b.afe)-1]
		if last.node == nil {
			return
		}
	}
}

// reconstruct reopens the formatting elements that a block closed, so
// that they apply to what follows, as browsers do.
func (b *builder) reconstruct() {
	n := len(b.afe)
	if n == 0 || b.afe[n-1].node == nil || b.afe[n-1].node.open {
		return
	}
	i := n - 1
	for i > 0 && b.afe[i-1].node != nil && !b.afe[i-1].node.open {
		i--
	}
	for ; i < n; i++ {
		old := b.afe[i].node
		t := &lexer.Token{Kind: lexer.StartTag, Name: old.Name, Attrs: old.Attrs, Start: b.lastEnd, End: b.lastEnd}
		top := b.top()
		parent, ref, pst := top.box, (*Node)(nil), &top.st
		if isTableContext(top.node) {
			parent, ref, pst = b.fosterPlace()
		}
		// Past the bound on clones, the element still applies to what
		// follows but is not put in the tree.
		attach := b.clones > 0
		if !attach {
			b.caps.Clones = true
		}
		b.clones--
		b.afe[i].node = b.insertAt(t, HTML, false, parent, ref, pst, attach)
		b.afe[i].node.Reopened = true
	}
}

func (b *builder) inForeign() bool {
	n := b.top().node
	switch n.NS {
	case SVG:
		return n.Name != "foreignobject" && n.Name != "desc" && n.Name != "title"
	case MathML:
		switch n.Name {
		case "mi", "mo", "mn", "ms", "mtext":
			return false
		case "annotation-xml":
			enc, _ := n.Attr("encoding")
			enc = strings.ToLower(enc)
			return enc != "text/html" && enc != "application/xhtml+xml"
		}
		return true
	}
	return false
}

func (b *builder) foreignStart(t *lexer.Token) {
	breakout := breakoutTags[t.Name]
	if t.Name == "font" {
		for _, a := range t.Attrs {
			if a.Name == "color" || a.Name == "face" || a.Name == "size" {
				breakout = true
			}
		}
	}
	if breakout {
		for len(b.stack) > 1 && b.inForeign() {
			b.popTo(len(b.stack) - 1)
		}
		b.startTag(t)
		return
	}
	ns := b.top().node.NS
	if t.Name == "svg" {
		ns = SVG
	} else if t.Name == "math" {
		ns = MathML
	}
	b.insert(t, ns, t.SelfClosing)
}

func (b *builder) foreignEnd(t *lexer.Token) {
	if t.Name == "br" || t.Name == "p" {
		// These two end the foreign content they stand in, as the
		// standard reads them, and are read as HTML.
		for len(b.stack) > 1 && b.top().node.NS != HTML && !isBoundary(b.top().node, foreignBoundary) {
			b.popTo(len(b.stack) - 1)
		}
		b.endTag(t)
		return
	}
	for i := len(b.stack) - 1; i > 0 && i >= len(b.stack)-walkLimit; i-- {
		n := b.stack[i].node
		if n.NS == HTML {
			b.endTag(t)
			return
		}
		if n.Name == t.Name {
			b.popEnd(i, t)
			return
		}
	}
}

func isTableContext(n *Node) bool {
	if n.NS != HTML {
		return false
	}
	switch n.Name {
	case "table", "tbody", "thead", "tfoot", "tr":
		return true
	}
	return false
}

// tableContent reports whether a start tag belongs inside a table rather
// than being fostered out of it.
func tableContent(t *lexer.Token) bool {
	switch t.Name {
	case "caption", "colgroup", "col", "tbody", "thead", "tfoot", "tr", "td", "th",
		"table", "style", "script", "template", "form":
		return true
	case "input":
		v, _ := t.Attr("type")
		return strings.EqualFold(v, "hidden")
	}
	return false
}

func isSpecial(n *Node) bool {
	if n.NS != HTML {
		return isBoundary(n, foreignBoundary)
	}
	return special[n.Name]
}

func allSpace(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\f', '\r':
		default:
			return false
		}
	}
	return true
}

// equalAttrs reports whether two elements have the same attributes,
// names and values, in any order, as the standard's Noah's Ark clause
// compares them (where they stand in the source does not count).
func equalAttrs(a, b []lexer.Attr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		found := false
		for j := range b {
			if a[i].Name == b[j].Name {
				found = a[i].Value == b[j].Value
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	pushesMarker = set("applet", "marquee", "object", "template", "td", "th", "caption")

	headings = set("h1", "h2", "h3", "h4", "h5", "h6")

	closesP = set("address", "article", "aside", "blockquote", "center", "details", "dialog",
		"dir", "div", "dl", "fieldset", "figcaption", "figure", "footer", "header", "hgroup",
		"main", "menu", "nav", "ol", "p", "search", "section", "summary", "ul",
		"h1", "h2", "h3", "h4", "h5", "h6", "pre", "listing", "form", "plaintext", "xmp",
		"table", "hr")

	formatting = set("b", "big", "code", "em", "font", "i", "nobr", "s", "small", "strike",
		"strong", "tt", "u")

	// blockEnd are the elements whose end tag closes everything open
	// inside them when they are in scope ("an end tag whose tag name is
	// one of address, article, ..." and "applet, marquee, object" in the
	// standard's "in body" insertion mode).
	blockEnd = set("address", "article", "aside", "blockquote", "button", "center", "details",
		"dialog", "dir", "div", "dl", "fieldset", "figcaption", "figure", "footer", "header",
		"hgroup", "listing", "main", "menu", "nav", "ol", "pre", "search", "section", "summary",
		"ul", "applet", "marquee", "object")

	tableParts = set("caption", "colgroup", "col", "tbody", "thead", "tfoot", "tr", "td", "th")

	void = set("area", "base", "basefont", "bgsound", "br", "col", "embed", "frame", "img",
		"input", "keygen", "link", "meta", "param", "source", "track", "wbr")

	headContent = set("base", "basefont", "bgsound", "link", "meta", "title", "noscript",
		"noframes", "style", "script", "template", "head")

	special = set("address", "applet", "area", "article", "aside", "base", "basefont",
		"bgsound", "blockquote", "body", "br", "button", "caption", "center", "col", "colgroup",
		"dd", "details", "dir", "div", "dl", "dt", "embed", "fieldset", "figcaption", "figure",
		"footer", "form", "frame", "frameset", "h1", "h2", "h3", "h4", "h5", "h6", "head",
		"header", "hgroup", "hr", "html", "iframe", "img", "input", "keygen", "li", "link",
		"listing", "main", "marquee", "menu", "meta", "nav", "noembed", "noframes", "noscript",
		"object", "ol", "p", "param", "plaintext", "pre", "script", "search", "section", "select",
		"source", "style", "summary", "table", "tbody", "td", "template", "textarea", "tfoot",
		"th", "thead", "title", "tr", "track", "ul", "wbr", "xmp")

	breakoutTags = set("b", "big", "blockquote", "body", "br", "center", "code", "dd", "div",
		"dl", "dt", "em", "embed", "h1", "h2", "h3", "h4", "h5", "h6", "head", "hr", "i", "img",
		"li", "listing", "menu", "meta", "nobr", "ol", "p", "pre", "ruby", "s", "small", "span",
		"strong", "strike", "sub", "sup", "table", "tt", "u", "ul", "var")
)

// nodeBlock is how many nodes are allocated at once: one allocation for
// many nodes, which all live as long as the tree. 224 nodes of 144 bytes
// stay under 32 KiB, above which the runtime allocates more slowly.
const nodeBlock = 224

// node returns a new node with the value v, from the current block.
func (b *builder) node(v Node) *Node {
	if len(b.nodes) == 0 {
		p := nodePool.Get().(*[]Node)
		b.taken = append(b.taken, p)
		b.nodes = *p
	}
	n := &b.nodes[0]
	*n = v
	b.nodes = b.nodes[1:]
	return n
}

// nodePool holds blocks of nodes for reuse from one document to the next.
var nodePool = sync.Pool{New: func() any { b := make([]Node, nodeBlock); return &b }}

// maxPooled is the most memory a tree, its nodes and their attributes,
// may take and still go back to the pools: 8 MiB. A larger tree gives none
// of it back and is left to the garbage collector, as an input buffer
// larger than 8 MiB is: a pool keeps what is put in it until the second
// collection after, so the tree of one large page stayed alive after it,
// in the pools, whether or not other pages came to reuse it. Of the 9,835
// pages of the benchmark's web crawl, 4 have a tree larger than that, the
// largest of 16.4 MiB.
const maxPooled = 8 << 20

// blockBytes is the size of a block of nodes.
const blockBytes = nodeBlock * int(unsafe.Sizeof(Node{}))

// Release gives the memory of the tree back for the next document to be
// parsed: d, its nodes and their attributes must not be used after it.
// Nothing made from the tree that is kept (a walk's result) may share its
// memory. The blocks are cleared, so that they keep nothing of this
// document alive; those of a tree larger than maxPooled are not given
// back. Release on a released Doc does nothing.
func (d *Doc) Release() {
	b := d.b
	if b == nil {
		return
	}
	d.b, d.Root = nil, nil
	pool := len(b.taken)*blockBytes+b.lx.Taken() <= maxPooled
	if pool {
		for _, p := range b.taken {
			clear(*p)
			nodePool.Put(p)
		}
	}
	b.taken, b.nodes = nil, nil
	b.lx.Release(pool)
}
