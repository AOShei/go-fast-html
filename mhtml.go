package gofasthtml

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/rfc822"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
)

// maxMIMEHeader bounds the header section of an MHTML file and of each of
// its parts.
const maxMIMEHeader = 1 << 20

// maxPartRef bounds the Content-Location or Content-ID used as an image's
// ID and a child's name; a longer one is replaced by a hash.
const maxPartRef = 2048

// mpart is one part of an MHTML file.
type mpart struct {
	mediatype string
	params    map[string]string
	cte       string
	location  string // Content-Location as written
	resolved  string // Content-Location resolved against the base, without fragment
	id        string // Content-ID without its angle brackets
	body      []byte // still in its transfer encoding

	decoded    []byte // body decoded, once it has been
	overBudget bool   // decoding it would pass the decode budget
	// own says decoded is a buffer of its own, made by decoding the
	// transfer encoding, and not body itself (a slice of the input).
	own bool
}

// ref is how the part is named: its location, else its Content-ID.
func (p *mpart) ref() string {
	r := p.location
	if r == "" && p.id != "" {
		r = "cid:" + p.id
	}
	if len(r) > maxPartRef {
		sum := sha256.Sum256([]byte(r))
		r = "sha256:" + hex.EncodeToString(sum[:16])
	}
	return r
}

// mhtmlArchive is what an MHTML file holds, and the lookups of a page's
// references in it.
type mhtmlArchive struct {
	parts   []mpart
	base    *url.URL
	byLoc   map[string]int
	byID    map[string]int
	decode  *gofastcore.DecodeBudget
	repairs []mhtmlRepair // what input.repaired says, in the order met
	// encodings are the transfer encodings not known, each once.
	encodings []string

	tooMany, headerCut, tooDeep bool // bounds reached while splitting

	// src is the file, which the parts' bodies are slices of (place).
	src []byte
}

// place returns where a part's body is in the file, in its transfer
// encoding: nothing for a body that is not a slice of the file.
func (a *mhtmlArchive) place(p *mpart) gofastcore.Location {
	at := cap(a.src) - cap(p.body)
	if len(p.body) == 0 || at < 0 || at+len(p.body) > len(a.src) || &a.src[at] != &p.body[0] {
		return gofastcore.Location{}
	}
	return gofastcore.Location{Offset: int64(at), Length: int64(len(p.body))}
}

// maxMIMEDepth bounds how deeply multipart parts nest in an MHTML file.
const maxMIMEDepth = 8

// split adds the parts of a multipart body to a.parts, the parts of a
// multipart part in its place (Internet Explorer puts the page in a
// multipart/alternative). It reports whether the boundary was found.
func (a *mhtmlArchive) split(body []byte, boundary string, depth, maxParts int) bool {
	mp := rfc822.Split(body, boundary, maxParts)
	delim := []byte("--" + boundary)
	for _, p := range mp.Parts {
		if bytes.Contains(p, delim) {
			// A boundary that does not begin a line, after a part in
			// binary encoding with no line break at its end.
			mp = rfc822.SplitAnywhere(body, boundary, maxParts)
			a.repaired("boundaries that do not begin a line were taken as boundaries")
			break
		}
	}
	if len(mp.Parts) == 0 {
		return false
	}
	if !mp.Closed {
		a.repaired("a multipart body has no closing boundary; its last part runs to the end of the body")
	}
	a.tooMany = a.tooMany || mp.More
	for _, raw := range mp.Parts {
		if len(a.parts) >= maxParts {
			a.tooMany = true
			return true
		}
		ph, pat, pprob := rfc822.ParseHeader(raw, maxMIMEHeader)
		a.headerCut = a.headerCut || pprob.Truncated || pprob.TooMany
		p := newPart(ph, raw[pat:])
		if strings.HasPrefix(p.mediatype, "multipart/") && p.params["boundary"] != "" {
			if depth+1 >= maxMIMEDepth {
				a.tooDeep = true
				continue
			}
			if a.split(p.body, p.params["boundary"], depth+1, maxParts) {
				continue
			}
		}
		a.parts = append(a.parts, p)
	}
	return true
}

// find returns the part a reference of the page names: "cid:" and a
// Content-ID, or an address resolved against the page's location and
// compared with the parts' resolved locations, or failing that the
// address as written.
func (a *mhtmlArchive) find(ref string) (int, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, false
	}
	if len(ref) > 4 && strings.EqualFold(ref[:4], "cid:") {
		id := ref[4:]
		if u, err := url.PathUnescape(id); err == nil {
			id = u
		}
		i, ok := a.byID[strings.Trim(id, "<>")]
		return i, ok
	}
	if i, ok := a.byLoc[a.resolve(ref)]; ok {
		return i, true
	}
	i, ok := a.byLoc[ref]
	return i, ok
}

// resolve resolves an address against the base, without its fragment.
func (a *mhtmlArchive) resolve(ref string) string {
	ref = windowsPath(ref)
	if a.base != nil && a.base.Scheme == "file" {
		// Internet Explorer writes Windows paths, with backslashes.
		ref = strings.ReplaceAll(ref, "\\", "/")
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	if a.base != nil {
		u = a.base.ResolveReference(u)
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

// windowsPath turns a Windows path with a drive letter ("C:\\dir\\a.htm"),
// as Internet Explorer writes locations, into a file URL
// ("file:///C:/dir/a.htm"); anything else is returned as it is.
func windowsPath(s string) string {
	if len(s) >= 3 && (s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z') && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
		return "file:///" + strings.ReplaceAll(s, "\\", "/")
	}
	return s
}

// data decodes a part's body from its transfer encoding, within the
// decode budget. ok is false past the budget.
func (a *mhtmlArchive) data(p *mpart) ([]byte, bool) {
	if p.decoded != nil || p.overBudget {
		return p.decoded, !p.overBudget
	}
	var out []byte
	switch p.cte {
	case "base64", "quoted-printable":
		// Decoded once, and only when the budget can hold it: base64
		// gives at most three quarters of its length, quoted-printable
		// at most its length.
		most := int64(len(p.body))
		if p.cte == "base64" {
			most = most/4*3 + 3
		}
		if a.decode.Left() < most {
			p.overBudget = true
			return nil, false
		}
		if p.cte == "base64" {
			out = rfc822.Base64(p.body)
			if rfc822.Base64Bad(p.body) {
				a.repaired("base64 with characters outside its alphabet; they were skipped")
			}
		} else {
			out = quotedPrintable(p.body)
		}
		if !a.decode.Take(int64(len(out))) {
			p.overBudget = true
			return nil, false
		}
		p.own = true
	case "", "7bit", "8bit", "binary":
		// Nothing is decoded: the bytes are the file's.
		out = p.body
	default:
		// The part is read undecoded: what it holds may be read wrong, a
		// warning (as go-fast-email gives it).
		a.repairedAt(gofastcore.SeverityWarning, "parts declare a transfer encoding that is not base64, quoted-printable, 7bit, 8bit or binary; their bytes were taken as they are")
		name := blocksLabel(p.cte)
		for len(name) > 64 {
			_, n := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-n]
		}
		if len(a.encodings) < 8 && !slices.Contains(a.encodings, name) {
			a.encodings = append(a.encodings, name)
		}
		out = p.body
	}
	if out == nil {
		out = []byte{}
	}
	p.decoded = out
	return out, true
}

// mhtmlRepair is a kind of damage read past, how often, and how grave.
type mhtmlRepair struct {
	msg string
	n   int
	sev gofastcore.Severity
}

// repaired counts damage that was read past with nothing lost: info.
func (a *mhtmlArchive) repaired(msg string) { a.repairedAt(gofastcore.SeverityInfo, msg) }

func (a *mhtmlArchive) repairedAt(sev gofastcore.Severity, msg string) {
	for i := range a.repairs {
		if a.repairs[i].msg == msg {
			a.repairs[i].n++
			return
		}
	}
	a.repairs = append(a.repairs, mhtmlRepair{msg: msg, n: 1, sev: sev})
}

// fieldValue returns a header field's value, unfolded, as text.
func fieldValue(h rfc822.Header, name string) string {
	v, ok := h.Get(name)
	if !ok {
		return ""
	}
	return strings.TrimSpace(string(v))
}

// isMHTML reports whether src begins with the header of an MHTML file
// that a browser saved: a Snapshot-Content-Location field (Chrome, Edge)
// or a From field "<Saved by ...>" (Internet Explorer, Chrome, UnMHT),
// with a multipart/related Content-Type. A message is not taken for one.
func isMHTML(src []byte) bool {
	h, _, _ := rfc822.ParseHeader(src[:min(len(src), 16<<10)], 16<<10)
	ct, _ := rfc822.ParamsRelaxed([]byte(fieldValue(h, "Content-Type")))
	if ct != "multipart/related" {
		return false
	}
	if _, ok := h.Get("Snapshot-Content-Location"); ok {
		return true
	}
	_, ok := savedBy(fieldValue(h, "From"))
	return ok
}

// savedBy returns the program a From field "<Saved by X>" or "Saved by
// X" (quoted, as Internet Explorer writes it) names, and whether it is
// one.
func savedBy(from string) (string, bool) {
	from = strings.TrimSpace(from)
	if len(from) >= 2 && (from[0] == '<' && from[len(from)-1] == '>' || from[0] == '"' && from[len(from)-1] == '"') {
		from = from[1 : len(from)-1]
	}
	if len(from) <= 9 || !strings.EqualFold(from[:9], "saved by ") {
		return "", false
	}
	return strings.TrimSpace(from[9:]), true
}

var wordDecoder = &mime.WordDecoder{CharsetReader: func(label string, r io.Reader) (io.Reader, error) {
	enc, ok := charset.Lookup(label)
	if !ok {
		return nil, fmt.Errorf("charset %q not decoded", label)
	}
	b, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return nil, err
	}
	out, _, _, _ := charset.Decode(b, charset.Result{Enc: enc}, 4<<20)
	return bytes.NewReader(out), nil
}}

// headerText decodes the encoded words of a header value (RFC 2047);
// a value that cannot be decoded is kept as written.
func headerText(v string) string {
	if !strings.Contains(v, "=?") {
		return v
	}
	if d, err := wordDecoder.DecodeHeader(v); err == nil {
		return d
	}
	return v
}

// mhtml reads a web page saved as one file (MHTML, RFC 2557): a MIME
// message whose parts are the page and the resources it uses. The page,
// the part the Content-Type's start parameter names or else the first
// HTML part, is read as HTML into the body part, with its images taken
// from the file; images no page shows go to the stored part, as an EPUB's
// do; other HTML parts (frames) and other files are embedded documents;
// style sheets and fonts are styling and are not listed.
func (e *Extractor) mhtml(ctx context.Context, doc *gofastcore.Document, src []byte, opts *gofastcore.Options,
	text *gofastcore.TextBudget, decode *gofastcore.DecodeBudget) (*gofastcore.Document, error) {
	h, at, prob := rfc822.ParseHeader(src, maxMIMEHeader)
	if prob.TooMany {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the file's header section has more than %d fields; the rest were not read", rfc822.MaxFields))
	}
	if prob.Truncated {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the file's header section is longer than %d bytes; the rest of it was not read", maxMIMEHeader))
	}
	a := &mhtmlArchive{byLoc: map[string]int{}, byID: map[string]int{}, decode: decode, src: src}
	ct, ctParams := rfc822.ParamsRelaxed([]byte(fieldValue(h, "Content-Type")))
	if len(h) == 0 {
		// No header at all: the file is taken as the page itself.
		a.repaired("the file has no MIME header; it was read as one HTML page")
		a.parts = append(a.parts, mpart{mediatype: "text/html", params: map[string]string{}, body: src})
	} else if strings.HasPrefix(ct, "multipart/") && ctParams["boundary"] != "" {
		maxParts := int(min(gofastcore.ResolveLimit(int64(e.MaxArchiveMembers), DefaultMaxArchiveMembers), 1<<30))
		if !a.split(src[at:], ctParams["boundary"], 0, maxParts) {
			a.repaired("the boundary of the multipart body is never found; the body was read as one HTML page")
			a.parts = append(a.parts, mpart{mediatype: "text/html", params: map[string]string{}, body: src[at:]})
		}
		if a.tooMany {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("the file has more than %d parts; the rest were not read", maxParts))
		}
		if a.headerCut {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("a part's header section is longer than %d bytes or has more than %d fields; the rest of it was not read", maxMIMEHeader, rfc822.MaxFields))
		}
		if a.tooDeep {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("multipart parts nest more than %d deep; the deeper ones were not read", maxMIMEDepth))
		}
	} else {
		// A single-part file: the message is the page.
		a.parts = append(a.parts, newPart(h, src[at:]))
	}

	// The page: the start parameter's part, else the first HTML part, else
	// the first part.
	root := -1
	if start := strings.Trim(ctParams["start"], "<> \t"); start != "" {
		for i := range a.parts {
			if a.parts[i].id == start {
				root = i
				break
			}
		}
	}
	if root < 0 {
		for i := range a.parts {
			if a.parts[i].mediatype == "text/html" || a.parts[i].mediatype == "application/xhtml+xml" {
				root = i
				break
			}
		}
	}
	if root < 0 && len(a.parts) > 0 {
		root = 0
	}

	// Addresses are resolved against the page's location.
	// The page's location, resolved against the snapshot's when it is
	// relative.
	baseRef := fieldValue(h, "Snapshot-Content-Location")
	if u, err := url.Parse(windowsPath(baseRef)); err == nil && baseRef != "" {
		a.base = u
	}
	if root >= 0 && a.parts[root].location != "" {
		baseRef = a.parts[root].location
		if a.base != nil {
			baseRef = a.resolve(baseRef)
		}
		if u, err := url.Parse(windowsPath(baseRef)); err == nil {
			a.base = u
		}
	}
	for i := range a.parts {
		p := &a.parts[i]
		if p.location != "" {
			p.resolved = a.resolve(p.location)
			for _, k := range []string{p.resolved, p.location} {
				if _, dup := a.byLoc[k]; !dup {
					a.byLoc[k] = i
				}
			}
		}
		if p.id != "" {
			if _, dup := a.byID[p.id]; !dup {
				a.byID[p.id] = i
			}
		}
	}

	part := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	t := &tally{}
	shown := map[int]bool{}
	var res *blocks.Result
	if root >= 0 && !isPage(a.parts[root].mediatype) {
		// The file holds no page, only a resource saved on its own (an
		// image a browser showed by itself).
		rp := &a.parts[root]
		shown[root] = true
		if strings.HasPrefix(rp.mediatype, "image/") && opts.Images != gofastcore.ImagesNone {
			ref := rp.ref()
			img := &gofastcore.Image{ID: ref, MIME: rp.mediatype}
			if opts.Images == gofastcore.ImagesData {
				if d, ok := a.data(rp); ok {
					img.Data = d
				} else {
					part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
						gofastcore.DecodeLimitMessage("1 image has no data"))
				}
			}
			if text.Take(gofastcore.BlockCost + len(ref) + len(img.Data)) {
				part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img})
				part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, "1 image, no text")
			} else {
				part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.TextLimitMessage("the body is cut off there"))
			}
		} else {
			shown[root] = false // listed with the rest
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText,
				fmt.Sprintf("the file holds no HTML page; its first part is %s", blocksLabel(rp.mediatype[:min(len(rp.mediatype), 100)])))
		}
		part.Finish()
	} else if root >= 0 {
		rp := &a.parts[root]
		shown[root] = true
		page, ok := a.data(rp)
		if !ok {
			part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.DecodeLimitMessage("the page was not read"))
			part.Finish()
		} else {
			overBudget := 0
			// The part's charset, else Extractor.Charset; a label not
			// decoded here gives way to Extractor.Charset when one is
			// given, and is otherwise reported as one not decoded.
			cs := rp.params["charset"]
			if _, known := charset.Lookup(strings.Trim(cs, "\"' ")); e.Charset != "" && (cs == "" || !known) {
				cs = e.Charset
			}
			pc := pageConfig{opts: opts, text: text, decode: decode, charset: cs,
				xhtml: rp.mediatype == "application/xhtml+xml",
				image: func(ref string) (blocks.ImageRef, bool) {
					i, ok := a.find(ref)
					if !ok || i == root || !strings.HasPrefix(a.parts[i].mediatype, "image/") {
						// A frame or a script named by an <img> stays an
						// embedded document.
						return blocks.ImageRef{}, false
					}
					shown[i] = true
					p := &a.parts[i]
					return blocks.ImageRef{ID: p.ref(), MIME: p.mediatype, Data: func() ([]byte, bool) {
						d, ok := a.data(p)
						if !ok {
							overBudget++
						}
						return d, ok
					}}, true
				},
				internal: func(ref string) bool {
					_, ok := a.find(ref)
					return ok
				},
				noDataElsewhere: func() int { return overBudget },
			}
			var err error
			res, err = e.page(ctx, page, "html", pc, &part, t)
			if err != nil {
				return nil, err
			}
			if overBudget > 0 {
				part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.DecodeLimitMessage(count(overBudget, "image has", "images have")+" no data"))
			}
		}
	} else {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the file has no parts")
		part.Finish()
	}
	if res != nil {
		doc.Metadata = res.Meta
	}
	mhtmlMetadata(&doc.Metadata, h, baseRef)
	doc.Parts = append(doc.Parts, part)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.mhtmlRest(ctx, a, shown, opts, text, doc, t)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// One input.repaired for the document, every kind in the order met,
	// at the highest severity (an unknown transfer encoding: warning).
	if len(a.repairs) > 0 {
		var msgs []string
		sev := gofastcore.SeverityInfo
		for _, r := range a.repairs {
			msg := r.msg
			if strings.HasPrefix(msg, "parts declare a transfer encoding") && len(a.encodings) > 0 {
				msg = strings.Replace(msg, "; their bytes", " ("+strings.Join(a.encodings, ", ")+"); their bytes", 1)
			}
			if r.n > 1 {
				msg = fmt.Sprintf("%s (%d times)", msg, r.n)
			}
			msgs = append(msgs, msg)
			sev = max(sev, r.sev)
		}
		doc.Warn(sev, gofastcore.WarnInputRepaired, strings.Join(msgs, "; "))
	}
	t.finish(doc)
	return doc, nil
}

// mediaType reports whether s is a media type: a type and a subtype,
// each a MIME token (RFC 2045), at most 127 bytes.
func mediaType(s string) bool {
	t, sub, ok := strings.Cut(s, "/")
	return ok && len(s) <= 127 && mimeToken(t) && mimeToken(sub)
}

func mimeToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7F || strings.IndexByte("()<>@,;:\\\"/[]?=", c) >= 0 {
			return false
		}
	}
	return true
}

// isPage reports whether a media type is a page read as HTML.
func isPage(mt string) bool { return mt == "text/html" || mt == "application/xhtml+xml" }

// newPart reads a part's header.
func newPart(h rfc822.Header, body []byte) mpart {
	mt, params := rfc822.ParamsRelaxed([]byte(fieldValue(h, "Content-Type")))
	if _, ok := h.Get("Content-Type"); !ok {
		mt = "text/plain" // RFC 2045's default
	} else if !mediaType(mt) {
		mt = "application/octet-stream"
	}
	cte, _ := rfc822.ParamsRelaxed([]byte(fieldValue(h, "Content-Transfer-Encoding")))
	return mpart{mediatype: mt, params: params, cte: cte,
		location: cleanLine(fieldValue(h, "Content-Location")),
		id:       cleanLine(strings.Trim(fieldValue(h, "Content-ID"), "<> \t")),
		body:     body}
}

// mhtmlMetadata adds what the file's header says to what the page's own
// metadata says: the page's title, else the Subject (the title the
// browser wrote); the Date as Created; the program in a From field
// "<Saved by X>" as Application; the page's address and every header
// field in Extra under its lowercase name.
func mhtmlMetadata(md *gofastcore.Metadata, h rfc822.Header, location string) {
	if md.Title == "" {
		md.Title = gofastcore.ExpandLigatures(cleanLine(headerText(fieldValue(h, "Subject"))))
	}
	if md.Created.IsZero() {
		if t, err := mail.ParseDate(fieldValue(h, "Date")); err == nil {
			md.Created = t
		}
	}
	if app, ok := savedBy(fieldValue(h, "From")); md.Application == "" && ok && app != "" {
		md.Application = cleanLine(app)
	}
	for _, f := range h {
		key := strings.ToLower(f.Name)
		v := cleanLine(headerText(strings.TrimSpace(string(f.Value))))
		if key == "" || v == "" {
			continue
		}
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		if old, ok := md.Extra[key]; ok {
			v = old + "\n" + v
		}
		md.Extra[key] = v
	}
	if location != "" {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		if _, ok := md.Extra["url"]; !ok {
			md.Extra["url"] = cleanLine(location)
		}
	}
}

// cleanLine drops control characters and makes the text valid UTF-8.
func cleanLine(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F || r >= 0x80 && r < 0xA0 {
			return -1
		}
		return r
	}, s)
}

// styling reports whether a media type is styling: a style sheet or a
// font. Such parts are not listed, as an EPUB's style sheets are not.
func styling(mt string) bool {
	return mt == "text/css" || strings.HasPrefix(mt, "font/") || strings.Contains(mt, "font") ||
		mt == "application/vnd.ms-fontobject"
}

// mhtmlRest lists the parts besides the page: images it does not show in
// a stored part, as manifest items; other documents as embedded
// documents. Styling is not listed.
func (e *Extractor) mhtmlRest(ctx context.Context, a *mhtmlArchive, shown map[int]bool, opts *gofastcore.Options,
	text *gofastcore.TextBudget, doc *gofastcore.Document, t *tally) {
	if opts.Parts != (gofastcore.PartRange{}) {
		return // as an EPUB's manifest, read with the whole document only
	}
	stored := gofastcore.Part{Kind: gofastcore.PartStored, Number: 2, Blocks: t.stored}
	whole := true
	overBudget, childOverBudget, cut := 0, 0, false
	for i := range a.parts {
		p := &a.parts[i]
		if shown[i] || styling(p.mediatype) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return
		}
		if strings.HasPrefix(p.mediatype, "image/") {
			if !whole || opts.Images == gofastcore.ImagesNone || cut {
				continue
			}
			ref := p.ref()
			img := &gofastcore.Image{ID: ref, MIME: p.mediatype}
			if opts.Images == gofastcore.ImagesData {
				if d, ok := a.data(p); ok {
					img.Data = d
				} else {
					overBudget++
				}
			}
			if !text.Take(gofastcore.BlockCost + len(ref)*2 + len(img.Data)) {
				cut = true
				stored.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.TextLimitMessage("the stored part is cut off there"))
				continue
			}
			b := gofastcore.Block{Kind: gofastcore.KindImage, Image: img,
				Attrs: map[string]string{gofastcore.AttrStored: StoredManifestItem}}
			if ref != "" {
				b.Attrs[gofastcore.AttrName] = ref
			}
			stored.Blocks = append(stored.Blocks, b)
			continue
		}
		if strings.Contains(p.mediatype, "javascript") || strings.Contains(p.mediatype, "ecmascript") {
			t.active[blocks.ActFile]++
		}
		mt := p.mediatype
		if cs := p.params["charset"]; cs != "" && strings.HasPrefix(mt, "text/") && len(cs) <= 64 && mimeToken(cs) {
			mt += "; charset=" + cs
		}
		name := p.ref()
		if opts.Child == nil {
			a.addPart(doc, opts.ExtractChild(ctx, name, mt, nil, int64(len(p.body))), p)
			continue
		}
		data, ok := a.data(p)
		if !ok {
			childOverBudget++
			a.addPart(doc, opts.ExtractChild(ctx, name, mt, nil, int64(len(p.body))), p)
			continue
		}
		// A part decoded from base64 or quoted-printable is handed over
		// for good; one taken as it is, a slice of the input buffer, is
		// not.
		var r io.ReaderAt = bytes.NewReader(data)
		if p.own {
			r = gofastcore.OwnedBytes(data)
		}
		a.addPart(doc, opts.ExtractChild(ctx, name, mt, r, int64(len(data))), p)
	}
	if overBudget > 0 {
		stored.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(overBudget, "image has", "images have")+" no data"))
	}
	if childOverBudget > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(childOverBudget, "embedded document was", "embedded documents were")+" not read"))
	}
	if whole && len(stored.Blocks) > 0 {
		stored.Finish()
		doc.Parts = append(doc.Parts, stored)
	} else {
		for _, w := range stored.Warnings {
			doc.Warn(w.Severity, w.Code, w.Message)
		}
	}
}

// addPart adds the document of a part, which stands in the file where its
// body is (Source.Origin).
func (a *mhtmlArchive) addPart(doc *gofastcore.Document, c *gofastcore.Document, p *mpart) {
	if c != nil && c.Source.Origin == nil {
		if loc := a.place(p); loc.Length > 0 {
			c.Source.Origin = &gofastcore.ChildPlace{Loc: loc}
		}
	}
	doc.Children = append(doc.Children, c)
}

// quotedPrintable decodes the quoted-printable encoding (RFC 2045, 6.7)
// as go-fast-core's rfc822.QuotedPrintable does, leniently, but keeps
// each line break as the input writes it (CRLF, or LF), as a decoder of
// the standard gives the text (Go's mime/quotedprintable): Loc offsets
// into the page are offsets into what such a decoder gives. "=XX" is a
// byte; "=" at the end of a line joins it to the next; white space at the
// end of a line is removed; an "=" followed by anything else is kept as
// it is.
func quotedPrintable(in []byte) []byte {
	out := make([]byte, 0, len(in))
	for len(in) > 0 {
		line, eol := in, []byte(nil)
		if i := bytes.IndexByte(in, '\n'); i >= 0 {
			line, in = in[:i+1], in[i+1:]
			eol = []byte("\n")
			if bytes.HasSuffix(line, []byte("\r\n")) {
				eol = []byte("\r\n")
			}
		} else {
			in = nil
		}
		line = bytes.TrimRight(line, " \t\r\n")
		if bytes.HasSuffix(line, []byte("=")) {
			line, eol = line[:len(line)-1], nil // a soft line break
		}
		for i := 0; i < len(line); i++ {
			if c := line[i]; c == '=' && i+2 < len(line) && unhex(line[i+1]) >= 0 && unhex(line[i+2]) >= 0 {
				out = append(out, byte(unhex(line[i+1])<<4|unhex(line[i+2])))
				i += 2
			} else {
				out = append(out, c)
			}
		}
		out = append(out, eol...)
	}
	return out
}

// unhex is the value of a hexadecimal digit, -1 for another byte.
func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return -1
}
