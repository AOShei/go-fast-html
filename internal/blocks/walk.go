// Package blocks turns an HTML document tree into the blocks of the
// shared model: headings, paragraphs, list items, tables, code, quotes,
// captions, images, comments and form values, with white space collapsed
// as CSS white-space: normal does, links and styles as spans, and the
// display reasons the page declares.
package blocks

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/md"
)

// Config says what to produce.
type Config struct {
	Spans  bool
	Images gofastcore.ImageMode
	Budget *gofastcore.TextBudget
	Decode *gofastcore.DecodeBudget
	// Source maps an offset in the decoded text to one in the source.
	Source func(int) int64
	// Image resolves the address of an image inside the container the
	// page is in; Internal reports an address inside it, which is not
	// counted as an external reference. Both are nil for a page alone.
	Image    func(src string) (ImageRef, bool)
	Internal func(ref string) bool
	// PageTargets gives, by element id, the label of each page that the
	// publication's page list says begins at that element of the page
	// (an EPUB's page-list or pageList entries for its member), and
	// PageStart that of a page it says begins at the start of the page.
	// Both are unset for a page alone. Page-break markers the page itself
	// declares are read without them (pageBreak).
	PageTargets map[string]string
	PageStart   string
	// Path is the member the page is in a container (an EPUB chapter's
	// path), and Link writes a link's address inside the container with
	// the member it names and its fragment ("text/notes.xhtml#n1"), an
	// address outside it as it is: so that a link to another part of the
	// document can be followed (Part.Path). Both are unset for a page
	// alone.
	Path string
	Link func(ref string) string
	// Values are attribute values the page gives apart, each where its
	// value starts in the page (md.HTML.Values): the reader of the
	// attribute there reads Value.
	Values []md.Value
	// MaxDepth bounds element nesting, counted through iframe srcdoc
	// documents into the page; zero means dom.DefaultMaxDepth.
	MaxDepth int
}

// Result is what a walk produced.
type Result struct {
	Blocks   []gofastcore.Block
	Meta     gofastcore.Metadata
	Title    bool // a <title> was found
	Cut      bool // the text budget ran out; the blocks stop there
	Active   Acts // active content, by kind
	External Refs // resources the page loads from elsewhere, by kind
	// Inline counts the resources the page gives in a data: address and
	// that are not read, by kind (a data: picture of an img or SVG image
	// is read, as an image block; HTML or JavaScript in a frame's, embed's
	// or object's, and a script's code, are read: frameSrc, scriptSrc).
	Inline Refs
	// ImageData counts images whose bytes could not be had: data: URIs
	// that could not be decoded, and images in the container whose data
	// could not be read (ImageRef.Data).
	ImageData int
	// ImageBudget counts images given as data: URIs that were not
	// decoded, their bytes passing the decode budget: they have no ID
	// and no data.
	ImageBudget int
	// MetaCut counts the metadata values longer than MaxMeta, cut there;
	// TitleCut reports that the title was one of them.
	MetaCut  int
	TitleCut bool
	// AuthorsLeftOut and KeywordsLeftOut count the author and keyword
	// declarations past MaxMetaList, left out.
	AuthorsLeftOut, KeywordsLeftOut int
	// MathML counts the MathML formulas with no TeX annotation, whose
	// text is read as plain text where they stand.
	MathML int
	// MetaNamesLeftOut counts the meta elements whose name was left out
	// of Extra: past MaxMetaList names, or a name longer than MaxMetaName.
	MetaNamesLeftOut int
	// LangLeftOut reports an html lang longer than MaxLang, left out.
	LangLeftOut bool
	// AnchorsLeftOut counts the elements whose id (or an a's name) is
	// longer than MaxAnchor, not used as Loc.Anchor.
	AnchorsLeftOut int
	// LanguagesLeftOut counts the code blocks whose language is longer
	// than MaxLang, left out.
	LanguagesLeftOut int
	// PageLabelsLeftOut counts the page labels longer than MaxPageLabel,
	// not used as Loc.PageLabel: the blocks on those pages have none.
	PageLabelsLeftOut int
	// AnchorSpansLeftOut counts the ids inside a block left with no
	// anchor span, MaxOpenAnchors being open or waiting for text.
	AnchorSpansLeftOut int
	// NoteRefs are the declared note references to a note in another
	// member of the container (Config.Link), in the order met: an EPUB's
	// references to its endnotes, which give each its Marker.
	NoteRefs []NoteRef
	// Controls counts the control characters with no meaning as text
	// dropped from the text: of blocks, notes, alt text and metadata
	// values. White space, line ends and tabs are not counted, nor what
	// is dropped from addresses and names (anchors, links, languages).
	Controls int
	// Images counts img elements, whether or not blocks were made.
	Images int
	// Stylesheets counts style elements and linked stylesheets, whose
	// rules are not evaluated.
	Stylesheets int
	// Stored holds what the page keeps and shows nowhere: script and
	// style text, hidden form values. It goes to the stored part.
	Stored []gofastcore.Block
	// FrameDepth: an iframe srcdoc document was not read, being nested
	// at the depth limit. FrameFlattened counts the elements of srcdoc
	// documents at the depth limit, whose content was read side by side.
	// FrameDecode: the decode budget ran out in a srcdoc document, which
	// was cut there.
	FrameDepth, FrameDecode bool
	FrameFlattened          int
	// FrameCaps reports the bounds of the tree builder reached in iframe
	// srcdoc documents.
	FrameCaps dom.Caps
	// FrameReplaced counts the character references read as U+FFFD in
	// iframe srcdoc documents and the HTML documents of data: addresses
	// (dom.Doc.Replaced).
	FrameReplaced int
	// DataFrameDepth counts the HTML documents in data: addresses of
	// frames, iframes, embeds and objects not read, nested at the depth
	// limit. FrameFlattened, FrameCaps and FrameReplaced count in the ones
	// read as in srcdoc documents.
	DataFrameDepth int
	// DataCut counts the data: addresses read as text (a frame's HTML
	// document, a script's code) that the decode budget cut: the rest of
	// each was not read.
	DataCut int
	// DataBase64Repaired and DataPercentRepaired count the data: addresses
	// read as text whose base64 or percent encoding breaks its rules,
	// read past (dataBytes).
	DataBase64Repaired, DataPercentRepaired int
	// DataInvalid counts the byte sequences of the text of data: addresses
	// not valid in its encoding, read as U+FFFD.
	DataInvalid int
	// What deciding the encoding of the text of data: addresses found: a
	// charset parameter that names an encoding not decoded here, ignored;
	// a <meta> declaration in an HTML document that names one, which was
	// read as windows-1252; no declaration and bytes not UTF-8, read as
	// the encoding recognised from them (its name; "(not determined)"
	// after windows-1252 where none is certain).
	DataCharsetIgnored, DataCharsetUnsupported, DataEncodingGuessed Labels
}

// MaxMeta bounds the length of one metadata value.
const MaxMeta = 64 << 10

// MaxMetaList bounds the author and the keyword declarations read.
const MaxMetaList = 256

// MaxMetaName bounds the key a meta element's name makes in
// Metadata.Extra ("meta." and the name): a longer one is left out.
const MaxMetaName = 256

// ExtraMetaPrefix begins the key of Metadata.Extra under which a meta
// element's value is, its name as written after it ("meta.og:title"),
// for the names not read into a field of their own.
const ExtraMetaPrefix = "meta."

// MaxLang bounds the length of the html element's lang and of a code
// block's language; a longer one is left out.
const MaxLang = 64

// MaxAnchor bounds the length of an id used as Loc.Anchor; a longer id
// is not used.
const MaxAnchor = 1024

type listCtx struct {
	ordered  bool
	reversed bool
	n        int64
	typ      string
}

type liCtx struct {
	marker  string
	ordered bool
	level   int
	used    bool
	checked string // "true" or "false" for a task-list item
}

type walker struct {
	ctx     context.Context
	cfg     Config
	res     *Result
	buf     *buf
	owner   *dom.Node // block element whose text buf holds, if one does
	pending []gofastcore.Block
	lists   []listCtx
	li      *liCtx
	heading int
	quote   int
	caption int
	cell    int  // inside a table cell: block boundaries are line breaks
	inHead  bool // inside <head>
	steps   int
	stop    bool
	// frame is the outermost element whose srcdoc or data: document is
	// being read, in the page's own tree, and frameStart and frameEnd the
	// bytes its blocks are located at (the element, or the attribute's
	// value of a data: address); frameDepth is the nesting depth in the
	// page of the inner document's root.
	frame                *dom.Node
	frameStart, frameEnd int
	frameDepth           int
	// opaque: the walk is inside an HTML document in a data: address (or
	// a srcdoc document in one), which has no base address of its own to
	// resolve a relative address against; dataBase is its <base href>
	// when that is an absolute address (containerRef).
	opaque   bool
	dataBase *url.URL
	// longIDs holds the elements whose id was too long to be an anchor,
	// to count each once.
	longIDs map[*dom.Node]bool
	// link is the address of the a element the walk is inside, as a link
	// span over its text has it: an image there links to it, with or
	// without spans.
	link string
	// lastHref is the last address linkRef was given, as the page has
	// it, and lastRef what it made of it.
	lastHref, lastRef string
	// metaNames counts the names of meta elements in Extra.
	metaNames int
	// footnoteIDs: the id of each footnote block, by its index;
	// noteRefs: the note references, in the order met.
	footnoteIDs map[int]string
	noteRefs    []noteRefAt
	// pages are the pages begun in the page, in the order of their
	// offsets (pageBreak); muted is the page-break marker whose text is
	// its label, which is not read as text.
	pages []pageStart
	muted *dom.Node
}

// newBuf returns a buffer whose dropped control characters are counted
// in the result.
func (w *walker) newBuf() *buf {
	b := newBuf()
	b.controls = &w.res.Controls
	return b
}

// Walk produces the blocks of the tree under root.
func Walk(ctx context.Context, root *dom.Node, cfg Config) (*Result, error) {
	w := &walker{ctx: ctx, cfg: cfg, res: &Result{}}
	// About one block for each KiB of the page (the median page of a web
	// crawl has one for each 500 bytes): fewer copies as the list grows.
	if root.LastChild != nil {
		w.res.Blocks = make([]gofastcore.Block, 0, min(max(root.LastChild.End/1024, 8), 8192))
	}
	w.buf = w.newBuf()
	if len(cfg.Values) > 0 {
		setValues(root, cfg.Values)
	}
	w.children(root)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w.flush()
	w.placeNotes()
	return w.res, nil
}

// setValues gives the attributes in the tree at root whose values start
// where one of values is (sorted by At) that value. The tree shares no
// memory with them: an attribute's value is replaced, not written into.
func setValues(root *dom.Node, values []md.Value) {
	for n := root; n != nil; {
		for i := range n.Attrs {
			a := &n.Attrs[i]
			at := a.ValStart
			j, ok := slices.BinarySearchFunc(values, at, func(v md.Value, at int) int { return cmp.Compare(v.At, at) })
			if ok && a.ValEnd == at+1 {
				a.Value = values[j].Value
			}
		}
		switch {
		case n.FirstChild != nil:
			n = n.FirstChild
		default:
			for n != root && n.Next == nil {
				n = n.Parent
			}
			if n == root {
				n = nil
			} else {
				n = n.Next
			}
		}
	}
}

func (w *walker) children(n *dom.Node) {
	if n == w.muted {
		return
	}
	for c := n.FirstChild; c != nil && !w.stop; c = c.Next {
		w.node(c)
	}
}

func (w *walker) node(n *dom.Node) {
	w.steps++
	if w.steps&4095 == 0 && w.ctx.Err() != nil {
		w.stop = true
		return
	}
	switch n.Type {
	case dom.TextNode:
		if w.buf.first < 0 && !isBlank(n.Text) {
			w.buf.first = n.Start
		}
		w.buf.add(n.Text, n.WS, n.Display, false)
		w.buf.cover(n.Start, n.End)
	case dom.CommentNode:
		w.comment(n)
	case dom.ElementNode:
		w.element(n)
	}
}

func (w *walker) element(n *dom.Node) {
	label, mute := w.pageBreak(n)
	if mute {
		w.muted = n
	}
	w.activeAttrs(n)
	w.attrNotes(n, label)
	w.itemValue(n)
	if w.cell == 0 && !w.inHead && isFootnote(n) {
		w.footnote(n)
		return
	}
	if n.NS == dom.MathML && n.Name == "math" {
		w.math(n)
		return
	}
	if n.NS != dom.HTML {
		if n.NS == dom.SVG {
			switch n.Name {
			case "script":
				w.script(n, "href", "xlink:href")
				return
			case "style":
				w.res.Stylesheets++
				w.storedCode(n, "css", StoredStylesheet)
				return
			case "image":
				w.image(n)
				return
			case "text":
				// Each text element is placed on its own: keep its words
				// apart from its neighbours'.
				w.buf.space()
				w.inline(n, 0)
				w.buf.space()
				return
			}
		}
		// SVG and MathML: their text is shown where they stand.
		w.inline(n, 0)
		return
	}
	name := n.Name
	switch name {
	case "html":
		// A srcdoc document's language, title and meta elements are its
		// own, not the page's metadata.
		if lang, ok := n.Attr("lang"); ok && w.res.Meta.Language == "" && w.frame == nil {
			if l := cleanRef(lang); len(l) <= MaxLang {
				w.res.Meta.Language = l
			} else {
				w.res.LangLeftOut = true
			}
		}
	case "head":
		w.inHead = true
		w.children(n)
		w.inHead = false
		return
	case "title":
		w.title(n)
		return
	case "meta":
		w.meta(n)
		return
	case "link":
		rel, _ := n.Attr("rel")
		w.canonical(n, rel)
		if strings.Contains(strings.ToLower(rel), "stylesheet") {
			w.res.Stylesheets++
		}
		if loadsResource(rel) {
			if href, _ := n.Attr("href"); strings.TrimSpace(href) != "" {
				kind := RefResource
				if strings.Contains(strings.ToLower(rel), "stylesheet") {
					kind = RefStylesheet
				}
				w.external(href, kind)
			}
		}
		return
	case "bgsound", "source", "track":
		w.srcRef(n, "src", RefMedia)
		return
	case "area":
		// Its address is a link, as an a element's is; its text is in
		// attribute notes (attrNotes), which carry the address with
		// Config.Spans. An area with no such text gives its address in no
		// note: the code of a javascript: or vbscript: one is stored.
		if a, ok := attrOf(n, "href"); ok && isScriptURL(a.Value) {
			if hasAttrText(n) {
				w.res.Active[ActAddress]++
			} else {
				w.res.Active[ActResource]++
				w.attrCode(n, a.Name, a.Value, a.ValStart, a.ValEnd, scriptURLLanguage(a.Value))
			}
		}
		w.srcRef(n, "src", RefResource)
		return
	case "base", "basefont", "col", "colgroup", "param", "wbr", "keygen":
		w.srcRef(n, "src", RefResource)
		return
	case "script":
		w.script(n, "src")
		return
	case "style":
		w.res.Stylesheets++
		w.storedCode(n, "css", StoredStylesheet)
		return
	case "br":
		w.buf.lineBreak(n.Display)
		return
	case "hr":
		// A thematic break; in a table cell, only a line break.
		w.hardFlush()
		if w.cell == 0 {
			w.emit(gofastcore.Block{Kind: gofastcore.KindThematicBreak, Display: n.Display,
				Loc: w.loc(n.Start, n.End, w.anchorOf(n))})
		}
		return
	case "img":
		w.image(n)
		return
	case "iframe":
		if doc, ok := n.Attr("srcdoc"); ok {
			w.softFlush()
			w.srcdoc(n, doc)
		}
		w.frameSrc(n, "src", RefFrame)
		w.block(n)
		return
	case "frame":
		w.frameSrc(n, "src", RefFrame)
		w.block(n)
		return
	case "embed":
		w.frameSrc(n, "src", RefPlugin)
		w.block(n)
		return
	case "applet":
		// A Java applet: its code is a class file or an archive the
		// element names (archive, code, or object, a serialized applet),
		// one plug-in whichever it names.
		for _, attr := range [...]string{"archive", "code", "object"} {
			if v, _ := n.Attr(attr); strings.TrimSpace(v) != "" {
				w.srcRef(n, attr, RefPlugin)
				break
			}
		}
		w.block(n)
		return
	case "object":
		w.frameSrc(n, "data", RefObject)
		w.block(n)
		return
	case "audio", "video":
		w.srcRef(n, "src", RefMedia)
		w.block(n)
		return
	case "pre", "listing", "xmp", "plaintext":
		if w.cell > 0 {
			w.inline(n, 0)
			return
		}
		lang, long := codeLanguage(n)
		if long {
			w.res.LanguagesLeftOut++
		}
		w.code(n, lang)
		return
	case "table":
		w.table(n)
		return
	case "ul", "ol", "menu", "dir":
		w.list(n)
		return
	case "li":
		w.listItem(n)
		return
	case "h1", "h2", "h3", "h4", "h5", "h6":
		w.hardFlush()
		w.heading = int(name[1] - '0')
		w.own(n)
		w.children(n)
		w.hardFlush()
		w.heading = 0
		return
	case "blockquote":
		w.hardFlush()
		w.quote++
		w.own(n)
		w.children(n)
		w.hardFlush()
		w.quote--
		return
	case "figcaption", "caption", "legend":
		w.softFlush()
		w.caption++
		w.own(n)
		w.children(n)
		w.softFlush()
		w.caption--
		return
	case "select":
		w.choices(n)
		return
	case "textarea":
		w.field(n, string(textOf(n)), dom.Pre)
		return
	case "input":
		w.input(n)
		return
	case "rp":
		// Parentheses for browsers without ruby; read as text, with no
		// display reason.
		w.inline(n, 0)
		return
	case "form":
		if a, _ := n.Attr("action"); strings.TrimSpace(a) != "" && !isScriptURL(a) {
			w.external(a, RefForm)
		}
		w.block(n)
		return
	}
	if blockElements[name] {
		w.block(n)
		return
	}
	w.inline(n, inlineStyle[name])
}

// block walks a block element: what it holds is a block of its own.
func (w *walker) block(n *dom.Node) {
	w.softFlush()
	w.own(n)
	w.children(n)
	w.softFlush()
}

// own makes n the element whose block the buffer holds, so that the
// block's range and anchor are n's.
func (w *walker) own(n *dom.Node) {
	if w.cell > 0 {
		return
	}
	w.owner = n
	w.buf.cover(n.Start, n.End)
	if id := w.anchorOf(n); id != "" {
		w.buf.anchor = id
	}
}

// inline walks an inline element, recording its style, link and anchor.
func (w *walker) inline(n *dom.Node, style gofastcore.Style) {
	b := w.buf
	// The element's id is the block's anchor when the block has none yet;
	// otherwise, with spans, an HTML element's is the anchor of a span
	// over its text, so that a link to it lands on its place (an id in SVG
	// names a part of a picture, for the picture's own use).
	anchor := w.anchorOf(n)
	if b.anchor == "" {
		b.anchor, anchor = anchor, ""
	} else if n.NS != dom.HTML {
		anchor = ""
	}
	href := ""
	if n.NS == dom.HTML && n.Name == "a" {
		href, _ = n.Attr("href")
		href = strings.TrimSpace(href)
		if isNoteRef(n) {
			text, ok := elementText(n, 64)
			if !ok || len(text) > 64 {
				text = "" // not a mark: no Marker
			}
			// A reference within the page ("#id", or the page's own
			// member with a fragment) places its note after it; one to
			// another member gives the note there its Marker.
			id := ""
			if len(href) > 1 && href[0] == '#' {
				id = href[1:]
			} else if w.cfg.Link != nil && href != "" {
				target := w.containerLink(cleanRef(href))
				if p, frag, ok := strings.Cut(target, "#"); ok && frag != "" {
					if p == w.cfg.Path {
						id = frag
					} else {
						w.res.NoteRefs = append(w.res.NoteRefs, NoteRef{Target: target, Text: text})
					}
				}
			}
			if id != "" {
				w.noteRefs = append(w.noteRefs, noteRefAt{id: id, text: text, at: -1})
			}
		}
		if isScriptURL(href) {
			// A link with text gives its address over that text (with
			// Config.Spans); one with none gives it nowhere: its code is
			// stored.
			if t, ok := elementText(n, 1); ok && t == "" {
				w.res.Active[ActResource]++
				if a, ok := attrOf(n, "href"); ok {
					w.attrCode(n, a.Name, a.Value, a.ValStart, a.ValEnd, scriptURLLanguage(a.Value))
				}
			} else {
				w.res.Active[ActAddress]++
			}
		}
	}
	if href != "" {
		href = w.linkRef(href)
		if b.href == "" {
			b.href = href
		}
		outer := w.link
		w.link = href
		defer func() { w.link = outer }()
	}
	// A style the elements around n already give its text is not given
	// again: <b><b>x</b></b> is one span, not one an element, which a
	// page nested deep would make as many as the elements times the
	// text.
	style &^= b.style
	if !w.cfg.Spans || style == 0 && href == "" && anchor == "" {
		w.children(n)
		b.cover(n.Start, n.End)
		return
	}
	// The builder keeps the spans' starts true, and gives a block that
	// ends inside n its part, the next block the rest.
	var styled, linked blocktext.Span
	if style != 0 {
		styled = b.t.Open(gofastcore.Span{Style: style})
		outer := b.style
		b.style |= style
		defer func() { b.style = outer }()
	}
	if href != "" {
		linked = b.t.Open(gofastcore.Span{Href: href})
	}
	anchored := 0
	if anchor != "" {
		if anchored = b.openAnchor(anchor); anchored == 0 {
			w.res.AnchorSpansLeftOut++
		}
	}
	w.children(n)
	b.cover(n.Start, n.End)
	if style != 0 {
		b.t.Close(styled)
	}
	if href != "" {
		b.t.Close(linked)
	}
	if anchored != 0 {
		b.closeAnchor(anchored)
	}
}

// softFlush ends a block at a block boundary. Inside a list item or a
// table cell the boundary is a line break instead.
func (w *walker) softFlush() {
	if w.cell > 0 || w.li != nil && w.heading == 0 && w.quote == 0 && w.caption == 0 && !w.li.used {
		w.buf.softBreak()
		return
	}
	w.flush()
}

// hardFlush ends a block before a list, table, heading or code block.
// Inside a table cell it is a line break.
func (w *walker) hardFlush() {
	if w.cell > 0 {
		w.buf.softBreak()
		return
	}
	w.flush()
}

// flush emits the block the buffer holds, then what waited for it.
func (w *walker) flush() {
	if w.cell > 0 {
		w.buf.softBreak()
		return
	}
	text, display, spans := w.buf.finish()
	if text != "" {
		b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Display: display, Spans: spans}
		switch {
		case w.heading > 0:
			b.Kind, b.Level = gofastcore.KindHeading, uint8(w.heading)
		case w.li != nil && !w.li.used:
			b.Kind, b.Level, b.Ordered, b.Marker = gofastcore.KindListItem, uint8(min(w.li.level, 255)), w.li.ordered, w.li.marker
			if w.li.checked != "" {
				b.Attrs = map[string]string{AttrChecked: w.li.checked}
			}
			w.li.used = true
		case w.caption > 0:
			b.Kind = gofastcore.KindCaption
		case w.quote > 0:
			b.Kind, b.Level = gofastcore.KindQuote, uint8(min(w.quote, 255))
		}
		b.Loc = w.loc(w.buf.start, w.buf.end, w.buf.anchor)
		if w.buf.first >= 0 && w.frame == nil {
			// The block is on the page its text begins on.
			b.Loc.PageLabel = w.pageAt(w.buf.first)
		}
		w.emit(b)
	}
	w.buf.reset()
	w.owner = nil
	w.emitPending()
}

// emit appends a block if the budget allows; otherwise the walk stops.
func (w *walker) emit(b gofastcore.Block) {
	if w.stop {
		return
	}
	// A span costs what a table cell does: a page decides how many
	// there are as freely as how long its text is.
	cost := gofastcore.BlockCost + len(b.Text) + len(b.Marker)
	for _, s := range b.Spans {
		cost += gofastcore.CellCost + len(s.Href)
	}
	if b.Image != nil {
		cost += len(b.Image.ID) + len(b.Image.Href) + len(b.Image.Data)
	}
	if !w.cfg.Budget.Take(cost) {
		w.res.Cut = true
		w.stop = true
		return
	}
	if w.cell == 0 && b.Kind != gofastcore.KindNote && b.Kind != gofastcore.KindFootnote {
		// The note references read since the last such block stand in
		// this one.
		for i := len(w.noteRefs) - 1; i >= 0 && w.noteRefs[i].at < 0; i-- {
			w.noteRefs[i].at = len(w.res.Blocks)
		}
	}
	w.res.Blocks = append(w.res.Blocks, b)
}

func (w *walker) emitPending() {
	if w.cell > 0 {
		return
	}
	for i := range w.pending {
		w.emit(w.pending[i])
	}
	w.pending = w.pending[:0]
}

// later queues a block to follow the block being read, or emits it now
// when there is none.
func (w *walker) later(b gofastcore.Block) {
	if w.cell == 0 && w.buf.empty() {
		w.emit(b)
		return
	}
	w.pending = append(w.pending, b)
}

// maxDepth is the bound on element nesting.
func (w *walker) maxDepth() int {
	if w.cfg.MaxDepth <= 0 {
		return dom.DefaultMaxDepth
	}
	return w.cfg.MaxDepth
}

// srcdoc reads the document in iframe n's srcdoc attribute where n
// stands (frameDoc), its nesting counted from n's depth against MaxDepth
// and its bytes against the decode budget. Its blocks are located at the
// page's outermost iframe.
func (w *walker) srcdoc(n *dom.Node, doc string) {
	limit := w.maxDepth()
	base := w.frameDepth + n.Depth()
	if base+1 >= limit {
		w.res.FrameDepth = true
		return
	}
	if left := w.cfg.Decode.Left(); int64(len(doc)) > left {
		cut := int(max(left, 0))
		for cut > 0 && !utf8.RuneStart(doc[cut]) {
			cut--
		}
		doc = doc[:cut]
		w.res.FrameDecode = true
	}
	w.cfg.Decode.Take(int64(len(doc)))
	if doc == "" {
		return
	}
	// The document is parsed where it is, not copied: the parser does not
	// write into what it reads (the tests give it the page in memory that
	// faults on a write), and its tree shares doc's memory as the page's
	// tree shares the page's, which nothing kept may share. Each level of
	// srcdoc documents nested in each other is then held once, in the
	// attribute of the level above, not twice.
	w.frameDoc(n, n.Start, n.End, unsafe.Slice(unsafe.StringData(doc), len(doc)), false, false, limit, base)
}

// frameDoc reads doc, the document element n shows, where n stands: it is
// parsed as HTML (as XHTML if xhtml), with the depth left under limit
// below base, the depth of n in the page, and walked in the page's
// context. What n declares is added to every node of it. Its blocks are
// located at bytes start to end of the page, or inside another such
// document at the page's outermost element that shows one. A document
// from a data: address (data) has no base address but its own <base
// href>: a srcdoc document takes its parent's, the page's or that of the
// data: document it is in (containerRef).
func (w *walker) frameDoc(n *dom.Node, start, end int, doc []byte, xhtml, data bool, limit, base int) {
	tree, err := dom.Parse(w.ctx, doc, dom.Options{MaxDepth: limit - base, XHTML: xhtml})
	if err != nil {
		w.stop = true
		return
	}
	w.res.FrameFlattened += tree.Flattened
	w.res.FrameCaps.Add(tree.Caps)
	w.res.FrameReplaced += tree.Replaced
	outer := n
	if w.frame != nil {
		outer, start, end = w.frame, w.frameStart, w.frameEnd
	}
	// Add what n declares to every node and place it at the page's
	// element, without recursion.
	for c := tree.Root.FirstChild; c != nil; {
		c.Display |= n.Display
		c.Start, c.End = start, end
		if c.FirstChild != nil {
			c = c.FirstChild
			continue
		}
		for c != nil && c.Next == nil {
			c = c.Parent
			if c == tree.Root {
				c = nil
			}
		}
		if c != nil {
			c = c.Next
		}
	}
	frame, fs, fe, depth := w.frame, w.frameStart, w.frameEnd, w.frameDepth
	opaque, dataBase := w.opaque, w.dataBase
	w.frame, w.frameStart, w.frameEnd = outer, start, end
	w.frameDepth = base
	if data {
		w.opaque, w.dataBase = true, docBase(tree.Root)
	}
	// A link's address is made anew: the same address may name another
	// thing in this document (linkRef).
	w.lastHref, w.lastRef = "", ""
	w.children(tree.Root)
	w.softFlush()
	w.frame, w.frameStart, w.frameEnd, w.frameDepth = frame, fs, fe, depth
	w.opaque, w.dataBase = opaque, dataBase
	w.lastHref, w.lastRef = "", ""
}

func (w *walker) loc(start, end int, anchor string) gofastcore.Location {
	var l gofastcore.Location
	if w.frame != nil {
		// Inside a srcdoc or data: document: the element in the page, at
		// the bytes its nodes were given; an attribute's offsets are in
		// that document, not the page.
		anchor = w.anchorOf(w.frame)
		if start >= 0 && end > start {
			start, end = w.frameStart, w.frameEnd
		}
	}
	if start >= 0 && end > start && w.cfg.Source != nil {
		l.Offset = w.cfg.Source(start)
		l.Length = w.cfg.Source(end) - l.Offset
	}
	l.Anchor = anchor
	l.PageLabel = w.pageAt(start)
	return l
}

// list walks ul, ol, menu or dir.
func (w *walker) list(n *dom.Node) {
	w.hardFlush()
	lc := listCtx{ordered: n.Name == "ol"}
	lc.typ, _ = n.Attr("type")
	if _, ok := n.Attr("reversed"); ok && lc.ordered {
		lc.reversed = true
	}
	lc.n = 1
	if lc.reversed {
		lc.n = 0
		for c := n.FirstChild; c != nil; c = c.Next {
			if c.Type == dom.ElementNode && c.Name == "li" {
				lc.n++
			}
		}
	}
	if s, ok := n.Attr("start"); ok && lc.ordered {
		if v, ok := parseInt(s); ok {
			lc.n = v
		}
	}
	w.lists = append(w.lists, lc)
	w.children(n)
	w.hardFlush()
	w.lists = w.lists[:len(w.lists)-1]
}

// listItem walks an li. Its text up to the first nested list, table,
// heading or code block is the list item; block boundaries within it
// are line breaks.
func (w *walker) listItem(n *dom.Node) {
	w.hardFlush()
	li := &liCtx{level: max(len(w.lists), 1)}
	if len(w.lists) > 0 {
		lc := &w.lists[len(w.lists)-1]
		li.ordered = lc.ordered
		if v, ok := n.Attr("value"); ok && lc.ordered {
			if x, ok := parseInt(v); ok {
				lc.n = x
			}
		}
		li.marker = marker(lc, len(w.lists))
		if lc.reversed {
			lc.n--
		} else {
			lc.n++
		}
	} else {
		li.marker = "•"
	}
	saved, savedCell := w.li, w.cell
	if w.cell > 0 {
		w.children(n)
		w.buf.softBreak()
		return
	}
	w.li = li
	w.own(n)
	w.children(n)
	w.hardFlush()
	w.li, w.cell = saved, savedCell
}

// code emits the text of a pre, script or style element as a code block,
// verbatim.
func (w *walker) code(n *dom.Node, lang string) {
	w.hardFlush()
	if w.stop {
		return
	}
	saved := w.buf
	w.buf = w.newBuf()
	w.verbatim(n)
	b := w.buf
	w.buf = saved
	text, display, spans := b.verbatimText()
	if text == "" {
		return
	}
	blk := gofastcore.Block{Kind: gofastcore.KindCode, Text: text, Display: display, Spans: spans,
		Loc: w.loc(n.Start, n.End, w.anchorOf(n)), Language: lang}
	if w.cell > 0 {
		w.pending = append(w.pending, blk)
		return
	}
	w.emit(blk)
}

// storedCode puts the text of a script or style element in the stored
// part, as code, verbatim, with Attrs["stored"] saying what it is, and no
// display reason. It reports whether it stored text.
func (w *walker) storedCode(n *dom.Node, lang, stored string) bool {
	if w.stop {
		return false
	}
	var text string
	if c := n.FirstChild; c != nil && c.Next == nil && c.Type == dom.TextNode && verbatimAsIs(c.Text) {
		// One text node with nothing to drop or change, as most scripts
		// and style sheets are: what verbatimText would give, in one copy.
		if !isBlankString(c.Text) {
			text = strings.Clone(strings.TrimSuffix(c.Text, "\n"))
		}
	} else {
		saved := w.buf
		w.buf = w.newBuf()
		w.verbatim(n)
		b := w.buf
		w.buf = saved
		text, _, _ = b.verbatimText()
	}
	if text == "" {
		return false
	}
	blk := gofastcore.Block{Kind: gofastcore.KindCode, Text: text,
		Loc: w.loc(n.Start, n.End, w.anchorOf(n)), Language: lang, Attrs: map[string]string{gofastcore.AttrStored: stored}}
	return w.store(blk)
}

// store adds a block to the stored part, within the text budget, and
// reports whether it did.
func (w *walker) store(b gofastcore.Block) bool {
	if w.stop {
		return false
	}
	if !w.cfg.Budget.Take(gofastcore.BlockCost + len(b.Text)) {
		w.res.Cut, w.stop = true, true
		return false
	}
	w.res.Stored = append(w.res.Stored, b)
	return true
}

// verbatim adds the text under n as it stands, a <br> as a line break.
func (w *walker) verbatim(n *dom.Node) {
	for c := n.FirstChild; c != nil; c = c.Next {
		switch c.Type {
		case dom.TextNode:
			w.buf.add(c.Text, dom.Pre, c.Display, true)
		case dom.ElementNode:
			w.activeAttrs(c)
			if c.Name == "br" {
				w.buf.add("\n", dom.Pre, 0, true)
				continue
			}
			if c.Name == "img" {
				w.image(c)
				continue
			}
			w.verbatim(c)
		case dom.CommentNode:
			w.comment(c)
		}
	}
}

// verbatimText returns code text as it stands; only a text of nothing
// but white space is dropped.
func (b *buf) verbatimText() (string, gofastcore.Display, []gofastcore.Span) {
	b.closeAnchors()
	text, spans, display := b.t.Finish()
	if isBlank(text) {
		return "", 0, nil
	}
	// The line ending that ends the last line is not shown as a line of
	// its own (a browser draws <pre>x\n</pre> as one line), and Markdown
	// code ends with one.
	if n := len(text); text[n-1] == '\n' {
		// A span left empty goes, and its reasons with it: a reason no
		// span carries would say the whole block (core's model).
		var before gofastcore.Display
		for _, sp := range spans {
			before |= sp.Display
		}
		text = text[:n-1]
		spans = gofastcore.AppendSpansIn(spans[:0], spans, 0, n-1, text)
		display &^= before
		for _, sp := range spans {
			display |= sp.Display
		}
		if len(spans) == 0 {
			spans = nil
		}
	}
	return text, display, spans
}

// script reads a script element: its code, inline or in a data: address
// in one of srcAttrs, is stored (storedCode, scriptSrc), and an address
// elsewhere is an outside reference. It is counted as active content when
// it is of a type a browser runs and code of it is stored; a script only
// loaded from elsewhere is counted as the outside reference it is, and a
// script of another type (a template, data for a program) is stored and
// not counted.
func (w *walker) script(n *dom.Node, srcAttrs ...string) {
	typ, hasType := n.Attr("type")
	typ = strings.ToLower(strings.TrimSpace(typ))
	if !hasType {
		// No type attribute: the language attribute names one (HTML's
		// "prepare the script element").
		if l, _ := n.Attr("language"); strings.TrimSpace(l) != "" {
			typ = "text/" + strings.ToLower(strings.TrimSpace(l))
		}
	}
	lang, runs := scriptLanguage(typ)
	if lang == "json" {
		// JSON-LD, or another JSON data island: data a page carries for
		// programs, not code to run.
		for _, attr := range srcAttrs {
			w.srcRef(n, attr, RefScript)
		}
		w.storedCode(n, "json", gofastcore.StoredStructuredData)
		return
	}
	stored := false
	for _, attr := range srcAttrs {
		if w.scriptSrc(n, attr, lang) {
			stored = true
		}
	}
	if w.storedCode(n, lang, gofastcore.StoredMacro) {
		stored = true
	}
	if runs && stored {
		w.res.Active[ActScript]++
	}
}

// scriptLanguage gives the language of a script of type typ (lowercase,
// its parameters aside), and whether a browser runs it: the JavaScript
// MIME types and module (HTML), VBScript, which Internet Explorer ran.
// "json" is a JSON data island's (a type that names JSON); any other type
// is not run and has no language.
func scriptLanguage(typ string) (lang string, runs bool) {
	essence, _, _ := strings.Cut(typ, ";")
	switch strings.TrimSpace(essence) {
	case "", "module", "application/ecmascript", "application/javascript", "application/x-ecmascript",
		"application/x-javascript", "text/ecmascript", "text/javascript", "text/javascript1.0",
		"text/javascript1.1", "text/javascript1.2", "text/javascript1.3", "text/javascript1.4",
		"text/javascript1.5", "text/jscript", "text/livescript", "text/x-ecmascript", "text/x-javascript":
		return "javascript", true
	case "text/vbscript", "text/vbs", "application/vbscript", "application/x-vbscript":
		return "vbscript", true
	}
	if strings.Contains(typ, "json") {
		return "json", false
	}
	return "", false
}

// scriptSrc reads a script's address in attribute attr: the code a data:
// address holds is decoded and stored, as inline code is, Loc the
// attribute's value (dataCode; Result.Inline counts one with no comma,
// whose data cannot be found); any other address is an outside reference.
// It reports whether code was stored.
func (w *walker) scriptSrc(n *dom.Node, attr, lang string) bool {
	a, ok := attrOf(n, attr)
	v := strings.TrimSpace(a.Value)
	if !ok || v == "" || isScriptURL(v) {
		return false
	}
	if !hasScheme(v, "data") {
		w.external(v, RefScript)
		return false
	}
	d, ok := parseData(v)
	if !ok {
		w.res.Inline[RefScript]++
		return false
	}
	return w.dataCode(n, a, d, lang)
}

// itemValue stores a value a page gives a program and does not show,
// with its name: a microdata <meta itemprop content> or <link itemprop
// href>, and an RDFa content attribute (which a program reads instead of
// the element's text). A head's <meta property> is page metadata, not
// this.
func (w *walker) itemValue(n *dom.Node) {
	if n.NS != dom.HTML {
		return
	}
	var name, attr string
	switch {
	case n.Name == "meta":
		if p, ok := n.Attr("itemprop"); ok {
			name, attr = p, "content"
		} else if p, ok := n.Attr("property"); ok && !w.inHead {
			name, attr = p, "content"
		}
	case n.Name == "link":
		if p, ok := n.Attr("itemprop"); ok {
			name, attr = p, "href"
		}
	default:
		if p, ok := n.Attr("property"); ok {
			if _, has := n.Attr("content"); has {
				name, attr = p, "content"
			}
		}
	}
	if name = cleanRef(name); name == "" {
		return
	}
	for _, a := range n.Attrs {
		if a.Name != attr {
			continue
		}
		v := w.prose(a.Value, false)
		if attr == "href" {
			v = cleanRef(a.Value)
		}
		if strings.TrimSpace(v) == "" {
			return
		}
		w.store(gofastcore.Block{Kind: gofastcore.KindParagraph, Text: v,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredStructuredData, gofastcore.AttrName: name},
			Loc:   w.loc(a.ValStart, a.ValEnd, w.anchorOf(n))})
		return
	}
}

// StoredStylesheet is the Attrs["stored"] value of the text of a style
// element in the stored part.
const StoredStylesheet = gofastcore.StoredStylesheet

func (w *walker) comment(n *dom.Node) {
	text := w.prose(string(n.Text), false)
	if text == "" {
		return
	}
	// A markup comment is stored data: the page keeps it and shows it
	// nowhere. It stays where it stands, as a note marked
	// stored=markup_comment, with no note type (core's NoteComment is a
	// reviewer's comment, which is displayed) and no display reason.
	w.later(gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMarkupComment},
		Loc:   w.loc(n.Start, n.End, "")})
}

// choices emits the options of a select as a note of type choices. An
// option at the depth limit keeps nothing inside, and what it holds
// follows it (dom.Parse): text and elements beside it, up to the next
// option or optgroup, are its text.
func (w *walker) choices(n *dom.Node) {
	var lines []string
	option := func(c *dom.Node, text []byte) {
		t, ctl := cleanProse(string(text), true)
		if t == "" {
			label, _ := c.Attr("label")
			t, ctl = cleanProse(label, true)
		}
		if t != "" {
			lines = append(lines, t)
			w.res.Controls += ctl
		}
	}
	var limited *dom.Node // an option at the limit, while what follows it is its text
	var beside []byte
	flush := func() {
		if limited != nil {
			option(limited, beside)
			limited, beside = nil, nil
		}
	}
	var walk func(*dom.Node)
	walk = func(p *dom.Node) {
		for c := p.FirstChild; c != nil; c = c.Next {
			if c.Type == dom.TextNode && limited != nil {
				beside = append(beside, c.Text...)
			}
			if c.Type != dom.ElementNode {
				continue
			}
			w.activeAttrs(c)
			if limited != nil && c.Name != "option" && c.Name != "optgroup" {
				beside = append(beside, textOf(c)...)
				continue
			}
			flush()
			if c.Name == "option" {
				if w.atLimit(c) {
					limited, beside = c, textOf(c)
					continue
				}
				option(c, textOf(c))
				continue
			}
			walk(c)
		}
	}
	walk(n)
	flush()
	if len(lines) == 0 {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.Join(lines, "\n"), Display: n.Display,
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices},
		Loc:   w.loc(n.Start, n.End, w.anchorOf(n))}
	if name, _ := n.Attr("name"); cleanRef(name) != "" {
		b.Attrs[gofastcore.AttrField] = cleanRef(name)
	}
	w.later(b)
}

// input reads the value of a form control.
func (w *walker) input(n *dom.Node) {
	typ, _ := n.Attr("type")
	typ = strings.ToLower(strings.TrimSpace(typ))
	switch typ {
	case "image":
		w.srcRef(n, "src", RefPicture)
		if alt, _ := n.Attr("alt"); alt != "" {
			w.buf.add(alt, dom.Normal, n.Display, false)
			w.buf.cover(n.Start, n.End) // the text is the element's, as a text node's is its own
		}
		return
	case "submit", "button", "reset":
		// The value is the button's label, shown where it stands.
		if v, ok := n.Attr("value"); ok {
			w.buf.space()
			w.buf.add(v, dom.Normal, n.Display, false)
			w.buf.space()
			w.buf.cover(n.Start, n.End)
		}
		return
	case "checkbox":
		// A checkbox that begins a list item makes it a task: whether it
		// is checked goes to the item's Attrs["checked"].
		if w.li != nil && !w.li.used && w.cell == 0 && w.buf.empty() {
			w.li.checked = "false"
			if _, on := n.Attr("checked"); on {
				w.li.checked = "true"
			}
		}
		return
	case "radio", "file", "range", "color":
		return
	}
	v, ok := n.Attr("value")
	if !ok || strings.TrimSpace(v) == "" {
		return
	}
	if typ == "hidden" {
		// Form data the page sends and does not show: the stored part.
		text := w.prose(v, true)
		if text == "" {
			return
		}
		attrs := map[string]string{gofastcore.AttrStored: gofastcore.StoredFormField}
		if name, _ := n.Attr("name"); cleanRef(name) != "" {
			attrs[gofastcore.AttrField] = cleanRef(name)
		}
		w.store(gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Attrs: attrs,
			Loc: w.loc(n.Start, n.End, w.anchorOf(n))})
		return
	}
	w.field(n, v, dom.Normal)
}

// field emits the value of a form control as a paragraph that names the
// control.
func (w *walker) field(n *dom.Node, value string, ws dom.WS) {
	b := w.newBuf()
	b.add(value, ws, n.Display, false)
	text, display, spans := b.finish()
	if text == "" {
		return
	}
	blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Display: display, Spans: spans,
		Loc: w.loc(n.Start, n.End, w.anchorOf(n))}
	if name, _ := n.Attr("name"); cleanRef(name) != "" {
		blk.Attrs = map[string]string{gofastcore.AttrField: cleanRef(name)}
	}
	w.later(blk)
}

// activeAttrs counts event handler attributes and javascript: and
// vbscript: addresses, and stores the code the page holds in them (see
// attrCode): an event handler's, and the address of a src, action,
// formaction or data attribute (a link's address is given as its link).
func (w *walker) activeAttrs(n *dom.Node) {
	for _, a := range n.Attrs {
		if strings.HasPrefix(a.Name, "on") && len(a.Name) > 2 {
			w.res.Active[ActHandler]++
			w.attrCode(n, a.Name, a.Value, a.ValStart, a.ValEnd, "javascript")
			continue
		}
		switch a.Name {
		case "src", "action", "formaction", "data":
			if isScriptURL(a.Value) {
				w.res.Active[ActResource]++
				w.attrCode(n, a.Name, a.Value, a.ValStart, a.ValEnd, scriptURLLanguage(a.Value))
			}
		}
	}
}

// attrCode stores the code an attribute of n holds, as written, as a
// script's is: a code block in the stored part, Attrs["stored"] macro,
// Attrs["name"] the attribute's name (without control characters, which a
// name may hold), Loc the attribute's value.
func (w *walker) attrCode(n *dom.Node, name, value string, start, end int, lang string) {
	if w.stop {
		return
	}
	b := w.newBuf()
	b.add(value, dom.Pre, 0, true)
	text, _, _ := b.verbatimText()
	if text == "" {
		return
	}
	w.store(gofastcore.Block{Kind: gofastcore.KindCode, Text: text, Language: lang,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro, gofastcore.AttrName: cleanRef(name)},
		Loc:   w.loc(start, end, w.anchorOf(n))})
}

// srcRef counts a resource of the given kind the element loads from
// elsewhere, or gives in a data: address (see external).
func (w *walker) srcRef(n *dom.Node, attr string, kind Ref) {
	v, ok := n.Attr(attr)
	v = strings.TrimSpace(v)
	if !ok || v == "" || isScriptURL(v) {
		return
	}
	w.external(v, kind)
}

// external counts a reference to a resource of the given kind, unless it
// is inside the container the page is in, or names a part of the message
// it is in (cid:, mid:). A resource given in a data: address is in the
// page, not outside it: it is counted as not read (Result.Inline).
func (w *walker) external(ref string, kind Ref) {
	if hasScheme(ref, "data") {
		w.res.Inline[kind]++
		return
	}
	if r, ok := w.containerRef(strings.TrimSpace(ref)); ok && w.cfg.Internal != nil && w.cfg.Internal(r) {
		return
	}
	if hasScheme(ref, "cid") || hasScheme(ref, "mid") {
		// A part of the message the page is in (RFC 2392): not outside
		// it, whether or not the part is there.
		return
	}
	w.res.External[kind]++
}
