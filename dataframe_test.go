package gofasthtml

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// warningsOf gives the messages of the part's warnings with the code.
func warningsOf(p gofastcore.Part, code string) []string {
	var out []string
	for _, w := range p.Warnings {
		if w.Code == code {
			out = append(out, w.Message)
		}
	}
	return out
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// TestDataFrames: an HTML or XHTML document in a data: address of an
// iframe, frame, object or embed is decoded (base64 or percent encoded)
// and read where the element stands, as an iframe's srcdoc document is:
// its blocks in the body in place, located at the attribute's value with
// the element's anchor, what the element declares added to them, its
// scripts in the stored part. JavaScript in such an address is stored as
// a data: script's code is, and counted as a script. Any other media type
// is counted as unread, as before.
func TestDataFrames(t *testing.T) {
	attrs := []string{
		`data:text/html,<h1>Percent</h1><p>caf%C3%A9 <b>bold</b>`,
		`data:text/html;base64,` + b64(`<p>Base64 frame</p><script>inFrame()</script>`),
		`data:text/html;base64,` + b64(`<p>Object doc</p>`),
		`data:application/xhtml+xml,<div><title/><p>XHTML shown</p></div>`,
		`data:application/javascript;base64,` + b64(`alert("embed")`),
		`data:text/javascript,go(%22obj%22)`,
		`data:image/png;base64,iVBORw0KGgo=`,
	}
	src := `<p>before</p>` +
		`<iframe id=f1 hidden src="` + attrs[0] + `"></iframe>` +
		`<frame src="` + attrs[1] + `">` +
		`<object id=o1 data="` + attrs[2] + `">fallback</object>` +
		`<embed src="` + attrs[3] + `">` +
		`<embed src="` + attrs[4] + `">` +
		`<object data="` + attrs[5] + `"></object>` +
		`<iframe src="` + attrs[6] + `"></iframe>` +
		`<p>after</p>`
	doc := extract(t, src, nil)
	body := doc.Parts[0]
	if got, want := strings.Join(blockTexts(body), "|"), "before|Percent|café bold|Base64 frame|Object doc|fallback|XHTML shown|after"; got != want {
		t.Fatalf("blocks\n got %q\nwant %q", got, want)
	}
	at := func(i int) (int64, int64) {
		s := int64(strings.Index(src, attrs[i]))
		return s, int64(len(attrs[i]))
	}
	for i, want := range []struct {
		block, attr int
		anchor      string
		hidden      bool
	}{{1, 0, "f1", true}, {2, 0, "f1", true}, {3, 1, "", false}, {4, 2, "o1", false}, {6, 3, "", false}} {
		b := body.Blocks[want.block]
		off, n := at(want.attr)
		if b.Loc.Offset != off || b.Loc.Length != n || b.Loc.Anchor != want.anchor {
			t.Errorf("%d: %q at %+v, want offset %d length %d anchor %q", i, b.Text, b.Loc, off, n, want.anchor)
		}
		if (b.Display&gofastcore.DisplayHidden != 0) != want.hidden {
			t.Errorf("%d: %q display %v", i, b.Text, b.Display)
		}
	}
	if body.Blocks[1].Kind != gofastcore.KindHeading {
		t.Errorf("kind %v", body.Blocks[1].Kind)
	}
	if got := warningsOf(body, gofastcore.WarnInputUnreadContent); strings.Join(got, "|") != "1 frame in a data: address" {
		t.Errorf("unread: %q", got)
	}
	var active []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputActiveContent {
			active = append(active, w.Message)
		}
	}
	if want := "3 scripts (read as text into the stored part); none of it is run"; strings.Join(active, "|") != want {
		t.Errorf("active: %q", active)
	}
	var code []string
	for _, b := range doc.Parts[1].Blocks {
		code = append(code, b.Attrs[gofastcore.AttrName]+" "+b.Language+": "+b.Text)
		switch b.Attrs[gofastcore.AttrName] {
		case "src", "data":
			if s := src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]; s != attrs[4] && s != attrs[5] {
				t.Errorf("%q stands at %q", b.Text, s)
			}
		default:
			if off, n := at(1); b.Loc.Offset != off || b.Loc.Length != n {
				t.Errorf("%q at %+v", b.Text, b.Loc)
			}
		}
	}
	if got, want := strings.Join(code, "|"), ` javascript: inFrame()|src javascript: alert("embed")|data javascript: go("obj")`; got != want {
		t.Errorf("stored\n got %q\nwant %q", got, want)
	}
	if body.Has(gofastcore.WarnInputRepaired) || body.Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("warnings: %+v", body.Warnings)
	}
}

// TestDataFrameCharset: the text of a data: address is decoded in the
// encoding its charset parameter names; an HTML document with none is read
// as an HTML page is (a <meta> declaration, else the bytes). An encoding
// not decoded, bytes not valid in the encoding and an encoding recognised
// from the bytes are each warned of, as for a page.
func TestDataFrameCharset(t *testing.T) {
	src := `<p>x</p>` +
		`<iframe src="data:text/html;charset=iso-8859-1,<p>caf%E9</p>"></iframe>` +
		`<iframe src="data:text/html;charset=windows-1251;base64,` + base64.StdEncoding.EncodeToString([]byte("<p>\xcf\xf0\xe8\xe2\xe5\xf2</p>")) + `"></iframe>` +
		`<iframe src="data:text/html,<meta charset=windows-1251><p>%CF%F0%E8%E2%E5%F2 meta</p>"></iframe>` +
		`<iframe src="data:text/html;charset=x-bogus,<p>bogus</p>"></iframe>` +
		`<iframe src="data:text/html;charset=utf-8,<p>a%FFb</p>"></iframe>` +
		`<iframe src="data:text/html,<p>L'%E9t%E9 dernier, au caf%E9, une na%EFve m%E8re et son %E9l%E8ve ont parl%E9 fran%E7ais.</p>"></iframe>`
	doc := extract(t, src, nil)
	body := doc.Parts[0]
	want := "x|café|Привет|Привет meta|bogus|a�b|L'été dernier, au café, une naïve mère et son élève ont parlé français."
	if got := strings.Join(blockTexts(body), "|"); got != want {
		t.Errorf("blocks\n got %q\nwant %q", got, want)
	}
	for code, want := range map[string]string{
		WarnCharsetUnsupported:            `1 data: address names in its charset parameter an encoding that is not decoded ("x-bogus"); it was ignored`,
		gofastcore.WarnTextUnmappedGlyphs: "1 byte sequence in the text read from data: addresses is not valid in the encoding read and is read as U+FFFD",
		gofastcore.WarnTextEncodingDetected: "1 data: address read as text declares no encoding and is not UTF-8; it was read as windows-1252, " +
			"recognised from the bytes",
	} {
		if got := warningsOf(body, code); strings.Join(got, "|") != want {
			t.Errorf("%s\n got %q\nwant %q", code, got, want)
		}
	}
	// A <meta> declaration of an encoding not decoded: windows-1252.
	doc = extract(t, `<iframe src="data:text/html,<meta charset=x-other><p>caf%E9</p>"></iframe>`, nil)
	if got := strings.Join(blockTexts(doc.Parts[0]), "|"); got != "café" {
		t.Errorf("meta not decoded: %q", got)
	}
	if got := warningsOf(doc.Parts[0], WarnCharsetUnsupported); strings.Join(got, "|") !=
		`1 HTML document in a data: address declares an encoding that is not decoded ("x-other"); it was read as windows-1252` {
		t.Errorf("meta not decoded: %q", got)
	}
}

// TestDataFrameMalformed: base64 that breaks its rules (a character outside
// its alphabet, padding before the end, a length of 4n+1) is read past,
// what is not base64 left out; a % not followed by two hexadecimal digits
// is kept as written. Each is flagged with input.repaired, never read
// silently; well-formed addresses raise nothing.
func TestDataFrameMalformed(t *testing.T) {
	good := b64("<p>good one</p>")
	src := `<iframe src="data:text/html;base64,` + good[:8] + "!*\n" + good[8:] + `"></iframe>` +
		`<object data="data:text/html;base64,` + b64("<p>padded</p>") + "=" + `"></object>` +
		`<embed src="data:text/html;base64,` + b64("<p>tail</p>") + "Q" + `">` +
		`<iframe src="data:text/html,<p>100%25 and 50%</p>"></iframe>` +
		`<iframe src="data:text/html,<p>%zz</p>"></iframe>`
	doc := extract(t, src, nil)
	body := doc.Parts[0]
	if got, want := strings.Join(blockTexts(body), "|"), "good one|padded|tail|100% and 50%|%zz"; got != want {
		t.Errorf("blocks\n got %q\nwant %q", got, want)
	}
	want := "3 data: addresses have base64 that breaks its rules (a character outside its alphabet, padding out of place, or a length base64 cannot have); " +
		"what could not be read as base64 was left out; 2 percent-encoded data: addresses have a % not followed by two hexadecimal digits, kept as written"
	if got := warningsOf(body, gofastcore.WarnInputRepaired); strings.Join(got, "|") != want {
		t.Errorf("repaired\n got %q\nwant %q", got, want)
	}
	if body.Has(gofastcore.WarnInputUnreadContent) {
		t.Errorf("unread: %+v", body.Warnings)
	}
	// White space in base64, and its padding left out, are allowed.
	src = `<iframe src="data:text/html;base64,` + good[:6] + " \n\t" + strings.TrimRight(good[6:], "=") + `"></iframe>`
	doc = extract(t, src, nil)
	if got := strings.Join(blockTexts(doc.Parts[0]), "|"); got != "good one" || doc.Parts[0].Has(gofastcore.WarnInputRepaired) {
		t.Errorf("well formed: %q %+v", got, doc.Parts[0].Warnings)
	}
	// No comma: nothing says where the data begins; unread, as before.
	doc = extract(t, `<iframe src="data:text/html;base64"></iframe>`, nil)
	if got := warningsOf(doc.Parts[0], gofastcore.WarnInputUnreadContent); strings.Join(got, "|") != "1 frame in a data: address" {
		t.Errorf("no comma: %q", got)
	}
}

// nestData returns n iframes, each in the data: address of the one before,
// the innermost holding a paragraph.
func nestData(n int) string {
	s := "<p>deep</p>"
	for range n {
		s = `<iframe src="data:text/html;base64,` + b64(s) + `"></iframe>`
	}
	return s
}

// TestDataFrameNested: data: documents nest in each other and in srcdoc
// documents, located at the page's outermost frame, bounded by the depth
// limit as srcdoc documents are, with limit.exceeded.
func TestDataFrameNested(t *testing.T) {
	src := "<p>top</p>" + nestData(3)
	doc := extract(t, src, nil)
	p := doc.Parts[0]
	if got := strings.Join(blockTexts(p), "|"); got != "top|deep" {
		t.Errorf("nested: %q", got)
	}
	start := int64(strings.Index(src, "data:"))
	if l := p.Blocks[1].Loc; l.Offset != start || l.Offset+l.Length != int64(len(src))-int64(len(`"></iframe>`)) {
		t.Errorf("nested at %+v, want the outer address at %d", l, start)
	}
	// In a srcdoc document, and a srcdoc document in a data: one.
	inner := `<p>in srcdoc</p><iframe src="data:text/html,<p onclick=f()>in data</p>"></iframe>`
	src = `<iframe id=s srcdoc='` + inner + `'></iframe>` +
		`<iframe src="data:text/html;base64,` + b64(`<iframe srcdoc="<p>srcdoc in data</p>"></iframe>`) + `"></iframe>`
	doc = extract(t, src, nil)
	p = doc.Parts[0]
	if got := strings.Join(blockTexts(p), "|"); got != "in srcdoc|in data|srcdoc in data" {
		t.Fatalf("mixed: %q", got)
	}
	frame := int64(len(`<iframe id=s srcdoc='` + inner + `'></iframe>`))
	for _, b := range append(p.Blocks[:2:2], doc.Parts[1].Blocks...) {
		if b.Loc.Offset != 0 || b.Loc.Length != frame || b.Loc.Anchor != "s" {
			t.Errorf("%q at %+v, want the srcdoc iframe", b.Text, b.Loc)
		}
	}
	if l := p.Blocks[2].Loc; l.Offset != frame+int64(len(`<iframe src="`)) {
		t.Errorf("srcdoc in data at %+v", l)
	}
	// Each iframe is one level deeper: with a limit of 3 the first data:
	// document is read and the second is at the limit.
	src = "<p>top</p>" + nestData(3)
	doc, err := (&Extractor{MaxDepth: 3}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	p = doc.Parts[0]
	if got := strings.Join(blockTexts(p), "|"); got != "top" {
		t.Errorf("at the limit: %q", got)
	}
	want := "1 HTML document in a data: address of a frame, embed or object is nested at the depth limit and was not read"
	if got := warningsOf(p, gofastcore.WarnLimitExceeded); strings.Join(got, "|") != want {
		t.Errorf("at the limit:\n got %q\nwant %q", got, want)
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
}

// TestDataFrameBudget: the text of a data: address counts against the
// decode budget like any decoded content, and is cut there with
// limit.exceeded; past the budget nothing more is decoded.
func TestDataFrameBudget(t *testing.T) {
	inner := strings.Repeat("<p>word word word</p>", 5000)
	frame := `<iframe src="data:text/html;base64,` + b64(inner) + `"></iframe>`
	script := `<object data="data:text/javascript,` + strings.Repeat("x();", 2000) + `"></object>`
	src := "<p>top</p>" + frame + script + frame
	limit := int64(len(src)) + 1000
	doc := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
	p := doc.Parts[0]
	want := gofastcore.DecodeLimitMessage("3 data: addresses read as text (HTML documents, code) were cut there; the rest of each was not read")
	if got := warningsOf(p, gofastcore.WarnLimitExceeded); strings.Join(got, "|") != want {
		t.Errorf("limit:\n got %q\nwant %q", got, want)
	}
	n := 0
	for _, b := range p.Blocks {
		n += len(b.Text)
	}
	if len(p.Blocks) < 2 || len(p.Blocks) > 100 || n > 1000 {
		t.Errorf("%d blocks, %d bytes", len(p.Blocks), n)
	}
	if len(doc.Parts) > 1 {
		t.Errorf("code stored past the budget: %+v", doc.Parts[1].Blocks)
	}
	// The text budget too, as for a srcdoc document.
	doc = extract(t, frame, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 4000}})
	p = doc.Parts[0]
	if !p.Has(gofastcore.WarnLimitExceeded) {
		t.Error("text budget: no limit.exceeded")
	}
	n = 0
	for _, b := range p.Blocks {
		n += len(b.Text)
	}
	if n > 4000 {
		t.Errorf("text budget: %d bytes", n)
	}
}

// TestSrcdocAttributeLoc: code in an attribute of a srcdoc document (an
// event handler) is located at the iframe in the page, as its text is: the
// attribute's offsets are in the srcdoc document, not the page.
func TestSrcdocAttributeLoc(t *testing.T) {
	src := `<p>some text first</p><iframe id=f srcdoc="<p onclick=go()>x</p>"></iframe>`
	doc := extract(t, src, nil)
	start := int64(strings.Index(src, "<iframe"))
	for _, p := range doc.Parts {
		for _, b := range p.Blocks[min(1, len(p.Blocks)-1):] {
			if b.Loc.Offset != start || b.Loc.Length != int64(len(src))-start || b.Loc.Anchor != "f" {
				t.Errorf("%q at %+v, want the iframe at %d", b.Text, b.Loc, start)
			}
		}
	}
}

// TestDataFrameNoBase: a data: document has no base address (a data:
// address is opaque), so a relative address in it names no part of the
// MHTML file or member of the EPUB the page is in, though one of that name
// is there: it is kept as written, unresolved (an image with no data, a
// link as written), and counted as an address outside the document, as in
// a page alone. An absolute address, a fragment alone, and an address
// resolved by the data: document's own absolute <base href> are resolved
// as on the page. A srcdoc document in a data: one has no base either.
func TestDataFrameNoBase(t *testing.T) {
	inner := `<img src='x.png' alt=rel><img src='https://example.org/x.png' alt=abs><iframe srcdoc="<img src=x.png alt=srcdoc>"></iframe>`
	based := `<base href='https://example.org/'><img src='x.png' alt=based>`
	page := `<img src="x.png" alt=page><iframe src="data:text/html;base64,` + b64(inner) + `"></iframe>` +
		`<iframe src="data:text/html;base64,` + b64(based) + `"></iframe>`
	src := mhtOf(page, "Content-Type: image/png\r\nContent-Location: https://example.org/x.png\r\n\r\nPNG")
	doc, err := (&Extractor{Format: "mht"}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Images: gofastcore.ImagesData})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindImage {
			got = append(got, b.Text+" "+b.Image.ID+" "+b.Image.MIME+" "+string(b.Image.Data))
		}
	}
	want := "page https://example.org/x.png image/png PNG|rel x.png  |abs https://example.org/x.png image/png PNG|srcdoc x.png  |" +
		"based https://example.org/x.png image/png PNG"
	if strings.Join(got, "|") != want {
		t.Errorf("images\n got %q\nwant %q", got, want)
	}
	var external []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputExternalReference {
			external = append(external, w.Message)
		}
	}
	if want := "2 references to files or addresses outside the document (linked pictures); nothing was fetched"; strings.Join(external, "|") != want {
		t.Errorf("external: %q", external)
	}

	// In an EPUB: a link is not written with a member it never named.
	chapter := xhtml("C", `<p><a href="c2.xhtml">page link</a></p><iframe src="data:text/html,`+
		`<p><a href='c2.xhtml'>rel</a> <a href='#n'>frag</a></p><img src='i.png' alt=img/>"/>`)
	book := ampEPUB(`<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="c2" href="c2.xhtml" media-type="application/xhtml+xml"/>`+
		`<item id="i" href="i.png" media-type="image/png"/>`,
		`<itemref idref="c1"/><itemref idref="c2"/>`,
		limittest.Member{Name: "OEBPS/c1.xhtml", Data: []byte(chapter)}, limittest.Member{Name: "OEBPS/c2.xhtml", Data: []byte(xhtml("D", "<p>d</p>"))},
		limittest.Member{Name: "OEBPS/i.png", Data: []byte("PNG")})
	doc, err = (&Extractor{}).Extract(context.Background(), bytes.NewReader(book), int64(len(book)), &gofastcore.Options{Spans: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, b := range doc.Parts[0].Blocks {
		for _, sp := range b.Spans {
			if sp.Href != "" {
				got = append(got, sp.Href)
			}
		}
		if b.Image != nil {
			got = append(got, "img "+b.Image.ID)
		}
	}
	if want := "OEBPS/c2.xhtml|c2.xhtml|OEBPS/c1.xhtml#n|img i.png"; strings.Join(got, "|") != want {
		t.Errorf("EPUB\n got %q\nwant %q", got, want)
	}
}
