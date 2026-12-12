package blocks

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/lexer"
)

func (w *walker) title(n *dom.Node) {
	if w.res.Title || n.NS != dom.HTML || w.frame != nil {
		return
	}
	w.res.Title = true
	t, ctl := cleanProse(string(textOf(n)), true)
	before := w.res.MetaCut
	w.res.Meta.Title = w.metaValue(t, ctl)
	w.res.TitleCut = w.res.MetaCut > before
}

func (w *walker) meta(n *dom.Node) {
	content, _ := n.Attr("content")
	if eq, ok := n.Attr("http-equiv"); ok && strings.EqualFold(strings.TrimSpace(eq), "refresh") {
		if strings.Contains(strings.ToLower(content), "url") {
			w.res.External[RefReload]++
		}
		return
	}
	if w.frame != nil {
		return // a srcdoc document's meta is not the page's
	}
	name, ok := n.Attr("name")
	if !ok {
		// RDFa's property (Open Graph's og:title, article:published_time).
		name, _ = n.Attr("property")
	}
	m := &w.res.Meta
	v, ctl := cleanProse(content, true)
	if v == "" {
		return
	}
	// A value is cut, and counted, only where it is used.
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "author":
		if len(m.Authors) < MaxMetaList {
			m.Authors = append(m.Authors, w.metaValue(v, ctl))
		} else {
			w.res.AuthorsLeftOut++
		}
	case "description":
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		if _, ok := m.Extra["description"]; !ok {
			m.Extra["description"] = w.metaValue(v, ctl)
		}
	case "keywords":
		if len(m.Keywords) < MaxMetaList {
			m.Keywords = append(m.Keywords, w.metaValue(v, ctl))
		} else {
			w.res.KeywordsLeftOut++
		}
	case "generator":
		if m.Application == "" {
			m.Application = w.metaValue(v, ctl)
		}
	default:
		// Any other: in Extra["meta.<name>"], the name as written, the
		// values of one name a line each.
		key := cleanRef(name)
		if key == "" {
			return
		}
		key = ExtraMetaPrefix + key
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		old, seen := m.Extra[key]
		if !seen && (w.metaNames >= MaxMetaList || len(key) > MaxMetaName) {
			w.res.MetaNamesLeftOut++
			return
		}
		v = w.metaValue(v, ctl)
		if seen {
			v = old + "\n" + v
			if len(v) > MaxMeta {
				w.res.MetaCut++
				return // the values past the bound are left out
			}
		} else {
			w.metaNames++
		}
		m.Extra[key] = v
	}
}

// canonical puts the address a <link rel=canonical> gives in
// Extra["url"], the first one, as written.
func (w *walker) canonical(n *dom.Node, rel string) {
	if w.frame != nil || w.res.Meta.Extra["url"] != "" {
		return
	}
	for _, r := range strings.Fields(strings.ToLower(rel)) {
		if r != "canonical" {
			continue
		}
		href, _ := n.Attr("href")
		if href = cleanRef(href); href == "" {
			return
		}
		if len(href) > MaxMeta {
			w.res.MetaCut++
			return
		}
		if w.res.Meta.Extra == nil {
			w.res.Meta.Extra = map[string]string{}
		}
		w.res.Meta.Extra["url"] = href
		return
	}
}

// metaValue returns a metadata value used, cut to MaxMeta, and counts the
// control characters ctl dropped from it.
func (w *walker) metaValue(s string, ctl int) string {
	w.res.Controls += ctl
	if len(s) <= MaxMeta {
		return s
	}
	w.res.MetaCut++
	n := MaxMeta
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return strings.TrimSpace(s[:n])
}

// image emits an img as an image block, after the block it stands in.
// Inside an a element with an address, Image.Href is that address,
// whatever Config.Spans says. With ImagesNone there is no image block,
// and the alt text is a note where the block would stand (altNote).
func (w *walker) image(n *dom.Node) {
	w.res.Images++
	src, _ := n.Attr("src")
	if n.NS == dom.SVG {
		// An SVG image: href, or xlink:href in SVG 1.1.
		var ok bool
		if src, ok = n.Attr("href"); !ok {
			src, _ = n.Attr("xlink:href")
		}
	}
	src = strings.TrimSpace(src)
	data := hasScheme(src, "data")
	if src != "" && !data && !isScriptURL(src) {
		w.external(src, RefPicture)
	}
	if w.cfg.Images == gofastcore.ImagesNone {
		w.altNote(n)
		return
	}
	alt, _ := n.Attr("alt")
	// A picture inside a link: where the link goes, as written, whether
	// or not spans are asked for (the link is the image's own field).
	img := &gofastcore.Image{Href: w.link}
	if v, ok := n.Attr("width"); ok {
		if x, ok := parseInt(v); ok && x > 0 && x < 1<<24 {
			img.Width = int(x)
		}
	}
	if v, ok := n.Attr("height"); ok {
		if x, ok := parseInt(v); ok && x > 0 && x < 1<<24 {
			img.Height = int(x)
		}
	}
	if data {
		mime, bytes, ok, overBudget := w.dataURI(src)
		switch {
		case overBudget:
			w.res.ImageBudget++
		case ok:
			sum := sha256.Sum256(bytes)
			img.ID = "sha256:" + hex.EncodeToString(sum[:16])
			img.MIME = mime
			if w.cfg.Images == gofastcore.ImagesData {
				img.Data = bytes
			}
		default:
			w.res.ImageData++
		}
	} else if ref, ok := w.resolveImage(n, src); ok {
		img.ID, img.MIME = ref.ID, ref.MIME
		if w.cfg.Images == gofastcore.ImagesData {
			if d, ok := ref.Data(); ok {
				img.Data = d
			} else {
				w.res.ImageData++
			}
		}
	} else if src != "" {
		img.ID = cleanRef(src)
		if len(img.ID) > 2048 {
			sum := sha256.Sum256([]byte(src))
			img.ID = "sha256:" + hex.EncodeToString(sum[:16])
		}
	}
	w.later(gofastcore.Block{Kind: gofastcore.KindImage, Text: w.prose(alt, true), Image: img,
		Display: n.Display, Loc: w.loc(n.Start, n.End, w.anchorOf(n))})
}

// altNote emits, with ImagesNone, the alt text of an image as a note
// where its image block would stand: type "attribute", attribute "alt",
// as the notes of the other attributes are (attrNotes). The text, the
// Loc and the display reason are what the image block's would be: the
// note stands for that block, so the alt text of an image the page
// declares hidden is not given as shown (the other attribute notes carry
// no display reason), and Loc is the image's place, the bytes of its
// element, not those of the attribute's value as for the other
// attribute notes (an image Markdown writes has an alt text that is not
// a run of bytes of the source). An image with no alt attribute, or one
// whose alt holds no text (alt=""), has no note, as its image block has
// no text.
func (w *walker) altNote(n *dom.Node) {
	alt, ok := n.Attr("alt")
	if !ok {
		return
	}
	v := w.prose(alt, true)
	if v == "" {
		return
	}
	w.later(gofastcore.Block{Kind: gofastcore.KindNote, Text: v,
		Attrs:   map[string]string{gofastcore.AttrNoteType: NoteAttribute, AttrAttribute: "alt"},
		Display: n.Display, Loc: w.loc(n.Start, n.End, w.anchorOf(n))})
}

// ImageRef is an image a page refers to that is inside the container the
// page is in (an EPUB or an MHTML file).
type ImageRef struct {
	ID, MIME string
	// Data reads the image's bytes, within the decode budget.
	Data func() ([]byte, bool)
}

// resolveImage resolves an img's address in the container, and when its
// src is not there, the candidates of its srcset and of the srcset of
// the <source> elements of a <picture> it stands in, in order: a page
// saved as MHTML holds the candidate the browser showed, which need not
// be the src.
func (w *walker) resolveImage(n *dom.Node, src string) (ImageRef, bool) {
	if ref, ok := w.resolve(src); ok || w.cfg.Image == nil {
		return ref, ok
	}
	try := func(e *dom.Node) (ImageRef, bool) {
		set, _ := e.Attr("srcset")
		for i, c := range strings.SplitN(set, ",", maxSrcset+1) {
			if i >= maxSrcset {
				break
			}
			f := strings.Fields(c)
			if len(f) == 0 {
				continue
			}
			if ref, ok := w.resolve(f[0]); ok {
				return ref, true
			}
		}
		return ImageRef{}, false
	}
	if ref, ok := try(n); ok {
		return ref, true
	}
	if p := n.Parent; p != nil && p.Name == "picture" {
		for c, k := p.FirstChild, 0; c != nil && k < maxSrcset; c, k = c.Next, k+1 {
			if c.Name == "source" {
				if ref, ok := try(c); ok {
					return ref, true
				}
			}
		}
	}
	return ImageRef{}, false
}

// maxSrcset bounds the srcset candidates, and the children of a
// <picture>, looked at for one image.
const maxSrcset = 64

func (w *walker) resolve(src string) (ImageRef, bool) {
	if w.cfg.Image == nil || src == "" {
		return ImageRef{}, false
	}
	src, ok := w.containerRef(src)
	if !ok {
		return ImageRef{}, false
	}
	return w.cfg.Image(src)
}

// dataURI decodes a data: URI. The bytes are decoded whatever the images
// mode, since the image's ID is their hash. overBudget reports that they
// would pass the decode budget and were not decoded.
func (w *walker) dataURI(s string) (mime string, data []byte, ok, overBudget bool) {
	rest := s[5:]
	head, body, found := strings.Cut(rest, ",")
	if !found {
		return "", nil, false, false
	}
	params := strings.Split(head, ";")
	mime = strings.ToLower(strings.TrimSpace(params[0]))
	b64 := false
	for _, p := range params[1:] {
		if strings.EqualFold(strings.TrimSpace(p), "base64") {
			b64 = true
		}
	}
	size := int64(len(body))
	if b64 {
		size = int64(base64.StdEncoding.DecodedLen(len(body)))
	}
	if !w.cfg.Decode.Take(size) {
		return "", nil, false, true
	}
	if b64 {
		clean := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
				return -1
			}
			return r
		}, body)
		clean = strings.TrimRight(clean, "=")
		d, err := base64.RawStdEncoding.DecodeString(clean)
		if err != nil {
			return "", nil, false, false
		}
		data = d
	} else {
		d, err := url.PathUnescape(body)
		if err != nil {
			return "", nil, false, false
		}
		data = []byte(d)
	}
	if strings.ContainsFunc(mime, func(r rune) bool { return r < 0x21 || r > 0x7E }) {
		mime = ""
	}
	// strings.ToLower returns s itself when it is lower case already: a
	// copy, so that the document does not share the page's memory, which
	// the next document reuses.
	return strings.Clone(mime), data, true, false
}

// textOf returns all text under n.
func textOf(n *dom.Node) []byte {
	var out []byte
	var walk func(*dom.Node)
	walk = func(p *dom.Node) {
		for c := p.FirstChild; c != nil; c = c.Next {
			if c.Type == dom.TextNode {
				out = append(out, c.Text...)
			} else if c.Type == dom.ElementNode {
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

// Clean makes a string read from outside a page (EPUB metadata, a table
// of contents) into prose: invalid UTF-8 replaced, white space collapsed,
// control characters dropped, ligatures written as letters. It returns
// the number of control characters dropped.
func Clean(s string) (string, int) {
	return cleanProse(strings.ToValidUTF8(s, "\uFFFD"), true)
}

// cleanProse collapses white space (keeping line breaks when lines is
// false), drops control characters and writes ligatures as letters. It
// returns the number of control characters dropped (white space and line
// ends are not counted).
func cleanProse(s string, collapse bool) (string, int) {
	if proseAsIs(s) {
		return strings.Clone(s), 0
	}
	n := 0
	b := newBuf()
	b.controls = &n
	ws := dom.Normal
	if !collapse {
		ws = dom.PreLine
	}
	b.add(s, ws, 0, false)
	t, _, _ := b.finish()
	return t, n
}

// CleanRef is cleanRef, for a reference made outside the walk: an EPUB
// link's fragment, percent-decoded, cleaned as an element's id is. s must
// be valid UTF-8.
func CleanRef(s string) string { return cleanRef(s) }

// cleanRef drops control characters and surrounding white space from an
// address or name, which is otherwise left as the source has it. What it
// drops is not counted in Result.Controls: an address or a name
// identifies something, and is not text. The result is a copy: the
// strings of the tree share the memory of the whole page, which a
// document kept for long must not hold.
func cleanRef(s string) string {
	if !hasControl(s) {
		return strings.Clone(strings.TrimSpace(s))
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// prose is cleanProse for a value that is output: it counts what is
// dropped.
func (w *walker) prose(s string, collapse bool) string {
	t, n := cleanProse(s, collapse)
	w.res.Controls += n
	return t
}

// anchorOf returns n's id, or for an <a>, its name; an id longer than
// MaxAnchor is not used, and counted. A reopened element gives none: its
// id stands once in the source, where the original is.
func (w *walker) anchorOf(n *dom.Node) string {
	if n.Reopened {
		return ""
	}
	id, ok := n.Attr("id")
	if !ok && n.Name == "a" {
		id, ok = n.Attr("name")
	}
	if !ok {
		return ""
	}
	id = cleanRef(id)
	if len(id) > MaxAnchor {
		if !w.longIDs[n] {
			if w.longIDs == nil {
				w.longIDs = map[*dom.Node]bool{}
			}
			w.longIDs[n] = true
			w.res.AnchorsLeftOut++
		}
		return ""
	}
	return id
}

// codeLanguage reads the language of a code block from a class such as
// "language-go" or "lang-go" on the element or the code element in it. A
// language longer than MaxLang is left out, and long reports it.
func codeLanguage(n *dom.Node) (lang string, long bool) {
	for _, e := range []*dom.Node{n, firstElement(n, "code")} {
		if e == nil {
			continue
		}
		class, _ := e.Attr("class")
		for _, c := range strings.Fields(class) {
			for _, p := range []string{"language-", "lang-"} {
				if l, ok := strings.CutPrefix(c, p); ok && l != "" {
					if len(l) > MaxLang {
						long = true
						continue
					}
					return cleanRef(strings.ToLower(l)), false
				}
			}
		}
	}
	return "", long
}

func firstElement(n *dom.Node, name string) *dom.Node {
	for c := n.FirstChild; c != nil; c = c.Next {
		if c.Type == dom.ElementNode && c.Name == name {
			return c
		}
	}
	return nil
}

func hasScheme(s, scheme string) bool {
	// The white space HTML allows before an address (a loop: TrimLeft with
	// a set of characters builds the set on every call).
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r' || s[0] == '\f') {
		s = s[1:]
	}
	return len(s) > len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) && s[len(scheme)] == ':'
}

// isScriptURL reports a javascript: or vbscript: address. Browsers strip
// tabs and newlines from addresses before reading the scheme. Only the
// address's start is read, the white space before it and as long as
// "javascript:" with what is stripped: the time it takes does not grow
// with the address.
func isScriptURL(s string) bool {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f') {
		i++
	}
	var b [len("javascript:")]byte
	n := 0
	for ; i < len(s) && n < len(b); i++ {
		if c := s[i]; c != '\t' && c != '\n' && c != '\r' {
			b[n] = c
			n++
		}
	}
	p := string(b[:n])
	return hasScheme(p, "javascript") || hasScheme(p, "vbscript")
}

func loadsResource(rel string) bool {
	for _, r := range strings.Fields(strings.ToLower(rel)) {
		switch r {
		case "stylesheet", "icon", "preload", "prefetch", "modulepreload", "import", "manifest", "apple-touch-icon":
			return true
		}
	}
	return false
}

// parseInt reads the integer at the start of s, as the HTML rules for
// parsing integers do. A number of more than 18 digits is not valid
// (an overflow, as browsers find it); it is not cut to fewer digits.
func parseInt(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	sign := 0
	if sign < len(s) && (s[sign] == '-' || s[sign] == '+') {
		sign++
	}
	end := sign
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end-sign > 18 {
		return 0, false
	}
	v, err := strconv.ParseInt(s[:end], 10, 64)
	return v, err == nil
}

// marker returns the label of the next item of a list.
func marker(lc *listCtx, depth int) string {
	if !lc.ordered {
		switch strings.ToLower(lc.typ) {
		case "none":
			return ""
		case "circle":
			return "◦"
		case "square":
			return "▪"
		case "disc":
			return "•"
		}
		switch (depth - 1) % 3 {
		case 1:
			return "◦"
		case 2:
			return "▪"
		}
		return "•"
	}
	n := lc.n
	switch lc.typ {
	case "a":
		return alpha(n, 'a') + "."
	case "A":
		return alpha(n, 'A') + "."
	case "i":
		return strings.ToLower(roman(n)) + "."
	case "I":
		return roman(n) + "."
	}
	return strconv.FormatInt(n, 10) + "."
}

func alpha(n int64, base byte) string {
	if n <= 0 {
		return strconv.FormatInt(n, 10)
	}
	var b []byte
	for n > 0 {
		n--
		b = append([]byte{base + byte(n%26)}, b...)
		n /= 26
	}
	return string(b)
}

func roman(n int64) string {
	if n <= 0 || n >= 4000 {
		return strconv.FormatInt(n, 10)
	}
	vals := []int64{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// blockElements are the elements a browser lays out as blocks, besides
// those with handling of their own.
var blockElements = set("address", "article", "aside", "body", "center", "dd", "details",
	"dialog", "div", "dl", "dt", "fieldset", "figure", "footer", "frameset", "header",
	"hgroup", "html", "main", "nav", "noframes", "noscript", "p", "search", "section",
	"summary", "template", "tr", "td", "th", "tbody", "thead", "tfoot", "option", "optgroup",
	"noembed", "output")

var inlineStyle = map[string]gofastcore.Style{
	"b": gofastcore.StyleBold, "strong": gofastcore.StyleBold,
	"i": gofastcore.StyleItalic, "em": gofastcore.StyleItalic, "cite": gofastcore.StyleItalic,
	"dfn": gofastcore.StyleItalic, "var": gofastcore.StyleItalic,
	"u": gofastcore.StyleUnderline, "ins": gofastcore.StyleUnderline,
	"s": gofastcore.StyleStrike, "strike": gofastcore.StyleStrike, "del": gofastcore.StyleStrike,
	"code": gofastcore.StyleCode, "kbd": gofastcore.StyleCode, "samp": gofastcore.StyleCode,
	"tt":  gofastcore.StyleCode,
	"sub": gofastcore.StyleSub, "sup": gofastcore.StyleSuper,
}

// hasControl reports whether s holds a control character (Unicode Cc:
// a byte below 0x20, 0x7F, or C2 80 to C2 9F).
func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c == 0x7F || c == 0xC2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9F {
			return true
		}
	}
	return false
}

// verbatimAsIs reports whether buf.add, in verbatim text, would append s
// as it is: no control character but tab and line feed (no CR, which
// becomes a line feed), and no C1 control.
//
// Scripts and style sheets are long: s is looked at eight bytes at a
// time, and a byte at a time only in the eight bytes that hold a byte
// below 0x20 other than tab and line feed, 0x7F, or 0xC2 (the first byte
// of a C1 control, and of other characters).
func verbatimAsIs(s string) bool {
	for t := s; len(t) >= 8; t = t[8:] {
		x := uint64(t[0]) | uint64(t[1])<<8 | uint64(t[2])<<16 | uint64(t[3])<<24 |
			uint64(t[4])<<32 | uint64(t[5])<<40 | uint64(t[6])<<48 | uint64(t[7])<<56
		// Most words have no byte below 0x20, 0x7F or 0xC2 at all
		// (the test for a byte below 0x20, and hasZeroByte, are exact
		// about whether there is one); when one has a byte below 0x20, only tab and line feed are
		// let pass, byte by byte (zeroBytes).
		const hi = 0x80 * ones
		odd := hasZeroByte(x^(0x7F*ones)) || hasZeroByte(x^(0xC2*ones))
		if !odd && (x-0x20*ones)&^x&hi != 0 {
			odd = zeroBytes(x&(0xE0*ones))&^(zeroBytes(x^('\t'*ones))|zeroBytes(x^('\n'*ones))) != 0
		}
		if odd {
			for i := len(s) - len(t); i < len(s)-len(t)+8; i++ {
				if !verbatimByte(s, i) {
					return false
				}
			}
		}
	}
	for i := len(s) &^ 7; i < len(s); i++ {
		if !verbatimByte(s, i) {
			return false
		}
	}
	return true
}

// hasZeroByte reports whether a byte of v is zero.
func hasZeroByte(v uint64) bool { return (v-ones)&^v&(0x80*ones) != 0 }

// verbatimByte reports whether the byte at i of s is kept as it is in
// verbatim text (verbatimAsIs).
func verbatimByte(s string, i int) bool {
	c := s[i]
	return !(c < 0x20 && c != '\n' && c != '\t' || c == 0x7F || c == 0xC2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9F)
}

// ones has the byte 1 eight times: c*ones has the byte c eight times.
const ones = 0x0101010101010101

// zeroBytes returns, for each byte of v that is zero, 0x80 in that byte,
// and 0 in every other byte. It is exact: no carry crosses a byte.
func zeroBytes(v uint64) uint64 {
	const low7 = 0x7F * ones
	return ^((v&low7 + low7) | v) & (0x80 * ones)
}

// isBlankString is isBlank for a string: only HTML's white space (space,
// tab, line feed, carriage return, form feed).
func isBlankString(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != ' ' && c != '\n' && c != '\t' && c != '\r' && c != '\f' {
			return false
		}
	}
	return true
}

// proseAsIs reports whether cleanProse would give s back as it is: no
// white space but single spaces between words, no control character, no
// ligature.
func proseAsIs(s string) bool {
	if s == "" || s[0] == ' ' || s[len(s)-1] == ' ' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c < 0x20 || c == 0x7F:
			return false
		case c == ' ' && s[i+1] == ' ':
			return false
		case c == 0xC2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9F:
			return false
		case c == 0xEF && i+2 < len(s) && s[i+1] == 0xAC && s[i+2] <= 0x86:
			return false
		case c >= 0x80:
			// Any other space character is collapsed as white space.
			if r, _ := utf8.DecodeRuneInString(s[i:]); unicode.IsSpace(r) {
				return false
			}
		}
	}
	return true
}

// attrOf returns n's attribute of the given name, with its value's place.
func attrOf(n *dom.Node, name string) (lexer.Attr, bool) {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a, true
		}
	}
	return lexer.Attr{}, false
}

// hasAttrText reports whether n has text in an attribute that attrNotes
// gives as a note.
func hasAttrText(n *dom.Node) bool {
	for _, a := range n.Attrs {
		if textAttr(a.Name, n.Name) {
			if v, _ := cleanProse(a.Value, true); v != "" {
				return true
			}
		}
	}
	return false
}

// scriptURLLanguage is the language of the code of a javascript: or
// vbscript: address.
func scriptURLLanguage(s string) string {
	if hasScheme(strings.TrimSpace(s), "vbscript") {
		return "vbscript"
	}
	return "javascript"
}
