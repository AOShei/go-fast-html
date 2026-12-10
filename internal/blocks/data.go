package blocks

import (
	"encoding/base64"
	"net/url"
	"slices"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/lexer"
)

// dataAddr is a data: address taken apart (RFC 2397): the essence of its
// media type, lowercase ("" when it names none), its charset parameter,
// whether its data is base64, and the data as written.
type dataAddr struct {
	mime, charset string
	base64        bool
	body          string
}

// parseData takes apart data: address s, which begins with "data:". ok is
// false when it has no comma, which ends the media type: nothing then
// says where its data begins.
func parseData(s string) (d dataAddr, ok bool) {
	head, body, found := strings.Cut(s[5:], ",")
	if !found {
		return dataAddr{}, false
	}
	d.body = body
	mime, params, _ := strings.Cut(head, ";")
	d.mime = strings.ToLower(strings.TrimSpace(mime))
	for params != "" {
		var p string
		p, params, _ = strings.Cut(params, ";")
		p = strings.TrimSpace(p)
		if strings.EqualFold(p, "base64") {
			d.base64 = true
		} else if k, v, found := strings.Cut(p, "="); found && strings.EqualFold(strings.TrimSpace(k), "charset") {
			d.charset = strings.Trim(strings.TrimSpace(v), "\"'")
		}
	}
	return d, true
}

// isHTML reports a media type of HTML or XHTML.
func (d dataAddr) isHTML() bool {
	return d.mime == "text/html" || d.mime == "application/xhtml+xml"
}

// isJavaScript reports a JavaScript media type (scriptLanguage's).
func (d dataAddr) isJavaScript() bool {
	lang, runs := scriptLanguage(d.mime)
	return runs && lang == "javascript" && strings.Contains(d.mime, "/")
}

// dataBytes decodes the data of d, at most limit bytes of it; cut reports
// that there was more. Base64 is read as the URL standard's forgiving
// base64 reads it: white space skipped, the padding at its end optional.
// Where it breaks those rules, a character outside base64's alphabet
// (padding before the end among them) is left out, and so is a last
// character that makes no byte (a length of 4n+1); padding that makes a
// wrong length is ignored. Percent encoding has each %XX read as the byte
// it gives; a % not followed by two hexadecimal digits is kept as written,
// as the URL standard keeps it. repaired reports either kind of fault.
func dataBytes(d dataAddr, limit int) (data []byte, repaired, cut bool) {
	if d.base64 {
		return decodeBase64(d.body, limit)
	}
	return decodePercent(d.body, limit)
}

func decodeBase64(body string, limit int) (data []byte, repaired, cut bool) {
	clean := make([]byte, 0, len(body))
	pad := 0 // padding since the last character of the alphabet
	for i := 0; i < len(body); i++ {
		switch c := body[i]; {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/':
			if pad > 0 {
				repaired = true // padding before the end
				pad = 0
			}
			clean = append(clean, c)
		case c == '=':
			pad++
		case c == ' ', c == '\t', c == '\n', c == '\r', c == '\f':
		default:
			repaired = true
		}
	}
	if pad > 0 && (pad > 2 || (len(clean)+pad)%4 != 0) {
		repaired = true
	}
	if len(clean)%4 == 1 {
		clean = clean[:len(clean)-1]
		repaired = true
	}
	if n := (limit/3 + 1) * 4; len(clean) > n {
		clean, cut = clean[:n], true
	}
	data = make([]byte, base64.RawStdEncoding.DecodedLen(len(clean)))
	// Only the alphabet, and no length of 4n+1: it cannot fail.
	n, _ := base64.RawStdEncoding.Decode(data, clean)
	data = data[:n]
	if len(data) > limit {
		data, cut = data[:limit], true
	}
	return data, repaired, cut
}

func decodePercent(body string, limit int) (data []byte, repaired, cut bool) {
	data = make([]byte, 0, min(len(body), limit))
	for i := 0; i < len(body); i++ {
		if len(data) == limit {
			return data, repaired, true
		}
		c := body[i]
		if c == '%' {
			if i+2 < len(body) && isHex(body[i+1]) && isHex(body[i+2]) {
				data = append(data, unhex(body[i+1])<<4|unhex(body[i+2]))
				i += 2
				continue
			}
			repaired = true
		}
		data = append(data, c)
	}
	return data, repaired, false
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// dataText decodes the text of d into UTF-8 and takes it from the decode
// budget, cut there (cut). html decides its encoding as for an HTML
// document (a byte order mark, the charset parameter, a <meta>
// declaration, the bytes), else as for text (no <meta>); what deciding it
// found is counted in the result, as are faults of the encoding of the
// data (dataBytes) and bytes not valid in the text's encoding. Of the data,
// at most four bytes for each byte the budget has left are decoded (and
// 64): no encoding read here makes less than a byte of text of four bytes,
// but for ISO-2022-JP's escape sequences, which make none.
func (w *walker) dataText(d dataAddr, html bool) (text []byte, cut bool) {
	if d.body == "" {
		return nil, false
	}
	left := max(w.cfg.Decode.Left(), 0)
	if left == 0 {
		return nil, true
	}
	limit := len(d.body)
	if left < int64(limit)/4 {
		limit = int(left)*4 + 64
	}
	data, repaired, cut := dataBytes(d, limit)
	if repaired {
		if d.base64 {
			w.res.DataBase64Repaired++
		} else {
			w.res.DataPercentRepaired++
		}
	}
	var enc charset.Result
	if html {
		enc = charset.SniffHTML(data, d.charset)
	} else {
		enc = charset.SniffText(data, d.charset)
	}
	if enc.Transport != "" {
		w.res.DataCharsetIgnored.add(enc.Transport)
	}
	if enc.Unsupported {
		w.res.DataCharsetUnsupported.add(enc.Declared)
	}
	if enc.Guessed || enc.Unknown {
		label := enc.Enc.String()
		if enc.Unknown {
			label += " (not determined)"
		}
		w.res.DataEncodingGuessed.add(label)
	}
	text, _, invalid, cutText := charset.Decode(data, enc, left)
	w.res.DataInvalid += invalid
	w.cfg.Decode.Take(int64(len(text)))
	return text, cut || cutText
}

// dataCode stores the code that data: address d, in attribute a of n,
// holds, as a script's inline code is: a code block in the stored part,
// Attrs["stored"] macro, Attrs["name"] the attribute's name, Loc the
// attribute's value. It reports whether code was stored.
func (w *walker) dataCode(n *dom.Node, a lexer.Attr, d dataAddr, lang string) bool {
	if w.stop {
		return false
	}
	out, cut := w.dataText(d, false)
	if cut {
		w.res.DataCut++
	}
	if len(out) == 0 {
		return false
	}
	b := w.newBuf()
	b.add(string(out), dom.Pre, 0, true)
	text, _, _ := b.verbatimText()
	if text == "" {
		return false
	}
	return w.store(gofastcore.Block{Kind: gofastcore.KindCode, Text: text, Language: lang,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro, gofastcore.AttrName: cleanRef(a.Name)},
		Loc:   w.loc(a.ValStart, a.ValEnd, w.anchorOf(n))})
}

// frameSrc reads what a frame, iframe, embed or object loads from its
// attribute attr, a resource of the given kind. An HTML or XHTML document
// in a data: address is read where the element stands (dataFrame);
// JavaScript in a data: address is stored as a script's in one is
// (dataCode) and counted as a script. Anything else is counted as srcRef
// counts it: an outside reference, or a resource in a data: address not
// read (Result.Inline), as is a data: address with no comma.
func (w *walker) frameSrc(n *dom.Node, attr string, kind Ref) {
	a, ok := attrOf(n, attr)
	v := strings.TrimSpace(a.Value)
	if !ok || !hasScheme(v, "data") {
		w.srcRef(n, attr, kind)
		return
	}
	d, ok := parseData(v)
	switch {
	case ok && d.isHTML():
		w.dataFrame(n, a, d)
	case ok && d.isJavaScript():
		if w.dataCode(n, a, d, "javascript") {
			w.res.Active[ActScript]++
		}
	default:
		w.res.Inline[kind]++
	}
}

// dataFrame reads the HTML or XHTML document that data: address d, in
// attribute a of n, holds where n stands, as an iframe's srcdoc document
// is (frameDoc): decoded (dataText), its nesting counted from n's depth
// against MaxDepth. Its blocks are located at the attribute's value, or
// inside a srcdoc or data: document at the page's outermost frame.
func (w *walker) dataFrame(n *dom.Node, a lexer.Attr, d dataAddr) {
	limit := w.maxDepth()
	base := w.frameDepth + n.Depth()
	if base+1 >= limit {
		w.res.DataFrameDepth++
		return
	}
	if w.stop {
		return
	}
	text, cut := w.dataText(d, true)
	if cut {
		w.res.DataCut++
	}
	if len(text) == 0 {
		return
	}
	w.softFlush()
	w.frameDoc(n, a.ValStart, a.ValEnd, text, d.mime == "application/xhtml+xml", true, limit, base)
}

// containerRef gives the address the container the page is in is asked
// for (Config.Image, Internal and Link) for address ref, or false when it
// must not be asked. Inside an HTML document in a data: address a
// relative address resolves against nothing (the URL standard: a data:
// address is opaque, no base for another), so it names no member or part
// of the container, which may well hold one of that name the document
// never referred to: it is kept as written, and counted as an address
// outside the document as a page alone has it counted. With an absolute
// <base href> in that document it is resolved against that. Elsewhere,
// and for an absolute address or a fragment alone ("#id", which names a
// place in the document itself, read here in the page), ref is given as
// it is.
func (w *walker) containerRef(ref string) (string, bool) {
	if !w.opaque || hasAnyScheme(ref) || strings.HasPrefix(strings.TrimLeft(ref, " \t\n\r\f"), "#") {
		return ref, true
	}
	if w.dataBase == nil {
		return ref, false
	}
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ref, false
	}
	return w.dataBase.ResolveReference(u).String(), true
}

// containerLink is a link's address inside the container (Config.Link,
// which must be set), the address as written when it names nothing in the
// container (containerRef) or is resolved against a data: document's
// <base href> to an address outside it.
func (w *walker) containerLink(ref string) string {
	r, ok := w.containerRef(ref)
	if !ok {
		return ref
	}
	if out := w.cfg.Link(r); out != r || r == ref {
		return out
	}
	return ref
}

// hasAnyScheme reports an address that begins with a scheme (a letter,
// then letters, digits, "+", "-" or ".", then ":"), after the white space
// HTML allows before it: an absolute address.
func hasAnyScheme(s string) bool {
	s = strings.TrimLeft(s, " \t\n\r\f")
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case i > 0 && c == ':':
			return true
		default:
			return false
		}
	}
	return false
}

// docBase is the address of the first base element with an href in the
// tree under root, when it is absolute: a data: document's base address.
// A relative one would resolve against the data: address, which gives
// none.
func docBase(root *dom.Node) *url.URL {
	for c := root.FirstChild; c != nil; {
		if c.Type == dom.ElementNode && c.NS == dom.HTML && c.Name == "base" {
			if href, ok := c.Attr("href"); ok {
				u, err := url.Parse(strings.TrimSpace(href))
				if err != nil || !u.IsAbs() {
					return nil
				}
				return u
			}
		}
		if c.FirstChild != nil {
			c = c.FirstChild
			continue
		}
		for c != nil && c.Next == nil {
			c = c.Parent
			if c == root {
				c = nil
			}
		}
		if c != nil {
			c = c.Next
		}
	}
	return nil
}

// MaxLabels bounds the labels a Labels lists.
const MaxLabels = 8

// Labels counts things named by a label (an encoding's), listing each
// label once in the order met, up to MaxLabels.
type Labels struct {
	N    int
	List []string
	More bool // a label past MaxLabels is not listed
}

func (l *Labels) add(s string) {
	l.N++
	if slices.Contains(l.List, s) {
		return
	}
	if len(l.List) == MaxLabels {
		l.More = true
		return
	}
	l.List = append(l.List, strings.Clone(s))
}
