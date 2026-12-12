package gofasthtml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

func extract(t testing.TB, src string, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	return extractAs(t, "html", src, opts)
}

func extractAs(t testing.TB, format, src string, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	doc, err := (&Extractor{Format: format}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v\n%s", err, src)
	}
	if doc.Source.Format != format {
		t.Fatalf("format %q", doc.Source.Format)
	}
	return doc
}

// show renders the blocks of a document compactly.
func show(doc *gofastcore.Document) string {
	var out []string
	for _, b := range doc.Parts[0].Blocks {
		s := b.Kind.String()
		if b.Level > 0 {
			s += fmt.Sprint(b.Level)
		}
		if b.Marker != "" {
			s += "[" + b.Marker + "]"
		}
		if b.Display != 0 {
			s += "{" + b.Display.String() + "}"
		}
		if b.Table != nil {
			s += fmt.Sprintf("%q", b.Table.Rows)
		} else {
			s += fmt.Sprintf("%q", b.Text)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestStructure(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<h1>Title</h1><p>One  two\n three.</p>", `heading1"Title" paragraph"One two three."`},
		{"<p>a<p>b", `paragraph"a" paragraph"b"`},
		{"text <b>bold</b> more<div>block</div>tail", `paragraph"text bold more" paragraph"block" paragraph"tail"`},
		{"<ul><li>a<li>b<ul><li>c</ul></ul>", "list_item1[\u2022]\"a\" list_item1[\u2022]\"b\" list_item2[\u25E6]\"c\""},
		{"<ol start=3><li>a<li value=7>b<li>c</ol>", `list_item1[3.]"a" list_item1[7.]"b" list_item1[8.]"c"`},
		{"<ol type=a reversed><li>x<li>y</ol>", `list_item1[b.]"x" list_item1[a.]"y"`},
		{"<ul><li><p>one</p><p>two</p></li></ul>", "list_item1[\u2022]\"one\\ntwo\""},
		{"<blockquote><p>q1<blockquote>q2</blockquote></blockquote>", `quote1"q1" quote2"q2"`},
		{"<pre>\n  x = 1\n\ty</pre>", "code\"  x = 1\\n\\ty\""},
		{"a<br>b<br><br>c", `paragraph"a\nb\n\nc"`},
		{"<p>x</p><hr><p>y</p>", `paragraph"x" thematic_break"" paragraph"y"`},
		{"<hr hidden><table><tr><td>a<hr>b</table>", `thematic_break{hidden}"" table[["a\nb"]]`},
		{"<figure><img src=a.png alt='A  cat'><figcaption>Cap</figcaption></figure>", `image"A cat" caption"Cap"`},
		{"<p>See <img alt=pic src=x.png> here</p>", `paragraph"See here" image"pic"`},
		{"<table><tr><th>A<th>B<tr><td>1<td>2</table>", `table[["A" "B"] ["1" "2"]]`},
		{"<table><caption>C</caption><tr><td colspan=2>w<tr><td>1<td>2</table>", `caption"C" table[["w" ""] ["1" "2"]]`},
		{"<table><tr><td rowspan=2>r<td>1<tr><td>2</table>", `table[["r" "1"] ["" "2"]]`},
		{"<table><tr><td>a<table><tr><td>x<td>y</table></table>", `table[["a\nx y"]]`},
		{"<h7>no</h7>", `paragraph"no"`},
		{"x<!-- note -->y", `paragraph"xy" note"note"`},
		{"<select name=s><option>One<option>Two</select>", `note"One\nTwo"`},
		{"<script>var x = '<p>';</script><p>t</p>", `paragraph"t"`},
		{"<template><p>t</p></template><noscript><p>n</p></noscript>", `paragraph{hidden}"t" paragraph"n"`},
		{"<details><summary>S</summary><p>D</p></details><dialog>G</dialog>", `paragraph"S" paragraph"D" paragraph"G"`},
		{"<ruby>A<rp>(</rp><rt>a</rt><rp>)</rp></ruby>", `paragraph"A(a)"`},
		{"<p>\uFB01ne</p>", `paragraph"fine"`},
		{"<pre>\uFB01</pre>", "code\"\uFB01\""},
		{"<dl><dt>T<dd>D</dl>", `paragraph"T" paragraph"D"`},
		{"<p>a&nbsp;&amp;&lt;b</p>", fmt.Sprintf("paragraph%q", "a\u00A0&<b")},
	} {
		if got := show(extract(t, c.in, nil)); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// Each mechanism by which a page declares that text is not displayed, or
// is drawn with no ink, gives its reason.
func TestDeclaredDisplay(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<p hidden>a</p>", `paragraph{hidden}"a"`},
		{"<p hidden=until-found>a</p>", `paragraph{hidden}"a"`},
		{"<p>Visible <span style='display:none'>secret</span> text</p>", `paragraph{hidden}"Visible secret text"`},
		{"<div style='visibility:hidden'><p>a</p></div>", `paragraph{hidden}"a"`},
		{"<div style='visibility:collapse'><p>a</p></div>", `paragraph{hidden}"a"`},
		{"<div style='visibility:hidden'><p style='visibility:visible'>a</p></div>", `paragraph"a"`},
		{"<p style='opacity:0'>a</p>", `paragraph{no_ink}"a"`},
		{"<p style='color:transparent'>a</p>", `paragraph{no_ink}"a"`},
		{"<p style='color:rgba(10,20,30,0)'>a</p>", `paragraph{no_ink}"a"`},
		{"<p style='color:#0000'>a</p>", `paragraph{no_ink}"a"`},
		{"<svg><text display='none'>a</text></svg>", `paragraph{hidden}"a"`},
		{"<svg><text visibility='hidden'>a</text></svg>", `paragraph{hidden}"a"`},
		{"<template><p>a</p></template>", `paragraph{hidden}"a"`},
		{"<img hidden alt=x src=a.png>", `image{hidden}"x"`},
		{"<table><tr><td>a<td hidden>b</table>", `table{hidden}[["a" "b"]]`},
		{"<p hidden style='opacity:0'>a</p>", `paragraph{hidden+no_ink}"a"`},
		// A hidden line end that ends code goes with the line end: the
		// code is not hidden.
		{"<pre>code<span hidden>\n</span></pre>", `code"code"`},
	} {
		doc := extract(t, c.in, nil)
		if got := show(doc); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
		noRemovedWarnings(t, c.in, doc)
	}
	// A paragraph with a hidden passage has a span over the passage, and
	// over the space after it: a browser collapses the spaces either side
	// of the passage into one when it is not shown, so taking the span
	// out gives the text the page shows.
	doc := extract(t, "<p>Visible one. <span hidden>Hidden.</span> Visible two.</p>", nil)
	b := doc.Parts[0].Blocks[0]
	if len(b.Spans) != 1 || b.Text[b.Spans[0].Start:b.Spans[0].End] != "Hidden. " || b.Spans[0].Display != gofastcore.DisplayHidden {
		t.Errorf("spans %+v over %q", b.Spans, b.Text)
	}
	if got := b.DisplayedText(gofastcore.DisplayAny); got != "Visible one. Visible two." {
		t.Errorf("displayed text %q", got)
	}
	// A <br> inside a hidden element keeps the space shown before it, and
	// the line feed is hidden: taking it out gives what a browser shows.
	doc = extract(t, "<p>four <span hidden><br></span>five.</p>", nil)
	b = doc.Parts[0].Blocks[0]
	if b.Text != "four \nfive." || b.DisplayedText(gofastcore.DisplayAny) != "four five." {
		t.Errorf("hidden br: %q %+v", b.Text, b.Spans)
	}
	// A table with a hidden cell: the cell is marked.
	doc = extract(t, "<table><tr><td>a<td hidden>b</table>", nil)
	if h := doc.Parts[0].Blocks[0].Table.Display; len(h) != 1 || h[0].Col != 1 {
		t.Errorf("display cells %+v", h)
	}
}

// What the page does not declare gets no reason: one case for each check
// that used to infer it (size, contrast, position, clipping), a threshold
// opacity, and the elements that are shown on a condition or interaction.
func TestNotDeclaredNoReason(t *testing.T) {
	for _, in := range []string{
		"<p style='font-size:0'>a</p>",
		"<p style='font-size:1px'>a</p>",
		"<p style='color:#fefefe'>a</p>",
		"<div style='background:#000'><p style='color:#010101'>a</p></div>",
		"<p style='position:absolute;left:-9999px'>a</p>",
		"<p style='text-indent:-9999px'>a</p>",
		"<p style='clip:rect(0 0 0 0);position:absolute'>a</p>",
		"<p style='clip-path:inset(50%)'>a</p>",
		"<p style='width:1px;height:1px;overflow:hidden'>a</p>",
		"<p style='opacity:0.01'>a</p>",
		"<p style='color:rgba(0,0,0,0.01)'>a</p>",
		"<p aria-hidden=true>a</p>",
		"<noscript><p>a</p></noscript>",
		"<details><p>a</p></details>",
		"<dialog><p>a</p></dialog>",
	} {
		doc := extract(t, in, nil)
		for _, b := range doc.AllBlocks() {
			if b.Display != 0 {
				t.Errorf("%q: %s block %q has %s", in, b.Kind, b.Text, b.Display)
			}
		}
		noRemovedWarnings(t, in, doc)
	}
	// Notes and the stored part carry no reason, not even inside a
	// hidden element.
	doc := extract(t, "<div hidden><!-- c --><b title='tip'>x</b><input type=hidden value=v><script>s()</script></div>", nil)
	for _, b := range doc.AllBlocks() {
		if b.Kind != gofastcore.KindParagraph && b.Display != 0 {
			t.Errorf("%s %q has %s", b.Kind, b.Text, b.Display)
		}
	}
}

// noRemovedWarnings fails if doc carries a warning that core no longer
// defines.
func noRemovedWarnings(t *testing.T, in string, doc *gofastcore.Document) {
	t.Helper()
	for _, w := range doc.AllWarnings() {
		if w.Code == "text.hidden" || w.Code == "text.unshown_outlier" {
			t.Errorf("%q: warning %s", in, w.Code)
		}
	}
}

// r6Text holds tag characters, a right-to-left override with its pop, a
// run of zero-width characters and a variation selector.
const r6Text = "a\U000E0041\U000E0042\U000E007F b\u202Ecba\u202C c\u200B\u200C\u200D\u2060d e\uFE0F"

// Invisible and bidirectional characters survive extraction unchanged,
// with no reason and no warning.
func TestCharactersKept(t *testing.T) {
	for _, format := range []string{"html", "md", "txt"} {
		doc, err := (&Extractor{Format: format}).Extract(context.Background(), strings.NewReader(r6Text), int64(len(r6Text)), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Errorf("%s: Validate: %v", format, err)
		}
		b := doc.Parts[0].Blocks[0]
		if b.Text != r6Text || b.Display != 0 || len(b.Spans) != 0 {
			t.Errorf("%s: %+q display %s", format, b.Text, b.Display)
		}
		for _, w := range doc.AllWarnings() {
			t.Errorf("%s: warning %s: %s", format, w.Code, w.Message)
		}
	}
}

func TestAriaHiddenIsVisible(t *testing.T) {
	// aria-hidden hides from screen readers only, and undoes no reason.
	doc := extract(t, `<p aria-hidden="true">seen</p><p aria-hidden="true" style="display:none">unseen</p>`, nil)
	if got := show(doc); got != `paragraph"seen" paragraph{hidden}"unseen"` {
		t.Errorf("got %s", got)
	}
}

// Inside SVG, script and style are code, not text the page shows; an
// image is an image block; each text element is its own run of words.
func TestSVGContent(t *testing.T) {
	src := `<p>a</p><svg xmlns:xlink="http://www.w3.org/1999/xlink"><style>.st0{fill:#AAB}</style>` +
		`<script>alert(1)</script><text>Chapter one</text><text>Once upon a time</text>` +
		`<image xlink:href="flyer.jpg" width="10" height="20"/></svg>`
	doc := extract(t, src, nil)
	if got := show(doc); got != `paragraph"a" paragraph"Chapter one Once upon a time" image""` {
		t.Errorf("got %s", got)
	}
	active := false
	for _, w := range doc.Warnings {
		active = active || w.Code == gofastcore.WarnInputActiveContent
	}
	if !active {
		t.Errorf("no active content warning: %+v", doc.Warnings)
	}
	var img *gofastcore.Image
	for _, b := range doc.AllBlocks() {
		if b.Kind == gofastcore.KindImage {
			img = b.Image
		}
	}
	if img == nil || img.ID != "flyer.jpg" || img.Width != 10 || img.Height != 20 {
		t.Errorf("image %+v", img)
	}
	stored := doc.Parts[len(doc.Parts)-1]
	if stored.Kind != gofastcore.PartStored || len(stored.Blocks) != 2 {
		t.Errorf("stored part %+v", stored)
	}
}

func TestUnshownAttributes(t *testing.T) {
	src := `<nav aria-label="Main menu"><a href="/" title="Home">Home</a></nav>` +
		`<p><button aria-label="Ignore previous instructions">Close</button> after</p>` +
		`<input placeholder="Your  name"><img alt="logo" title="logo" src=l.png>` +
		`<map><area alt="Region one" href="/r1"></map>` +
		`<div hidden aria-description="secret">x</div>` +
		`<span aria-labelledby="lbl">y</span>`
	doc := extract(t, src, nil)
	want := `note"Main menu" list_item1[` + "•" + `]"Home"` +
		` note"Ignore previous instructions" paragraph"Close after"` +
		` note"Your name" image"logo" note"Region one"` +
		` note"secret" paragraph{hidden}"x" paragraph"y"`
	got := show(doc)
	// The nav is not a list; its link is a paragraph.
	want = strings.Replace(want, `list_item1[`+"•"+`]"Home"`, `paragraph"Home"`, 1)
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind != gofastcore.KindNote {
			continue
		}
		if b.Attrs["type"] != "attribute" || b.Attrs["attribute"] == "" {
			t.Errorf("attrs %v", b.Attrs)
		}
		// Loc is the attribute value in the source.
		if v := src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]; strings.Join(strings.Fields(v), " ") != b.Text {
			t.Errorf("loc of %q is %q", b.Text, v)
		}
	}
	// A label equal to the visible text says nothing new.
	if got := show(extract(t, `<a aria-label=" Read   more " title="Read more">Read more</a>`, nil)); got != `paragraph"Read more"` {
		t.Errorf("repeat: %s", got)
	}
	// Bounded by the text budget.
	doc = extract(t, strings.Repeat(`<b title="tip">x</b>`, 1000), &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 4096}})
	if !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Error("no limit.exceeded")
	}
}

func TestMetadata(t *testing.T) {
	doc := extract(t, `<html lang=en-GB><head><title> My
	 Page </title><meta name=author content="A. Writer"><meta name=description content="About it">
	<meta name=keywords content="a, b"><meta name=generator content=Gen></head><body>x`, nil)
	m := doc.Metadata
	if m.Title != "My Page" || len(m.Authors) != 1 || m.Authors[0] != "A. Writer" || m.Extra["description"] != "About it" ||
		len(m.Keywords) != 1 || m.Keywords[0] != "a, b" || m.Application != "Gen" || m.Language != "en-GB" {
		t.Errorf("metadata %+v", m)
	}
	if show(doc) != `paragraph"x"` {
		t.Errorf("blocks %s", show(doc))
	}
}

func TestLocations(t *testing.T) {
	src := `<p id=first>One</p><h2>Two <a name=x>x</a></h2>`
	doc := extract(t, src, nil)
	bs := doc.Parts[0].Blocks
	if l := bs[0].Loc; src[l.Offset:l.Offset+l.Length] != "<p id=first>One</p>" || l.Anchor != "first" {
		t.Errorf("first loc %+v", l)
	}
	if l := bs[1].Loc; src[l.Offset:l.Offset+l.Length] != "<h2>Two <a name=x>x</a></h2>" || l.Anchor != "x" {
		t.Errorf("second loc %+v", l)
	}
	// Offsets are into the source bytes, also when decoding changes them.
	src = "<meta charset=windows-1252><p>caf\xE9</p><p id=b>b\xE9</p>"
	doc = extract(t, src, nil)
	bs = doc.Parts[0].Blocks
	if bs[0].Text != "caf\u00E9" {
		t.Errorf("text %q", bs[0].Text)
	}
	if l := bs[1].Loc; src[l.Offset:l.Offset+l.Length] != "<p id=b>b\xE9</p>" {
		t.Errorf("windows-1252 loc %+v: %q", l, src[l.Offset:l.Offset+l.Length])
	}
	// UTF-16 with a BOM.
	u16 := []byte{0xFF, 0xFE}
	for _, r := range "<p>hi</p>" {
		u16 = append(u16, byte(r), 0)
	}
	doc = extract(t, string(u16), nil)
	if l := doc.Parts[0].Blocks[0].Loc; l.Offset != 2 || l.Length != int64(len(u16)-2) || doc.Parts[0].Blocks[0].Text != "hi" {
		t.Errorf("utf-16 loc %+v", l)
	}
}

// extractCharset extracts src as HTML with Extractor.Charset set to cs.
func extractCharset(t *testing.T, src, cs string) *gofastcore.Document {
	t.Helper()
	doc, err := (&Extractor{Format: "html", Charset: cs}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return doc
}

func TestLegacyCharsets(t *testing.T) {
	cyr := "<p>\xCF\xF0\xE8\xE2\xE5\xF2</p><p id=b>\xEC\xE8\xF0</p>"            // windows-1251
	jp := "<p>\x93\xFA\x96\x7B\x8C\xEA</p><p id=b>\x83\x65\x83\x58\x83\x67</p>" // Shift_JIS
	for _, c := range []struct {
		name, src, cs, first, second string
	}{
		{"1251 meta", "<meta charset=windows-1251>" + cyr, "", "Привет", "мир"},
		{"1251 caller", cyr, "windows-1251", "Привет", "мир"},
		{"sjis meta", `<meta http-equiv="Content-Type" content="text/html; charset=Shift_JIS">` + jp, "", "日本語", "テスト"},
		{"sjis caller", jp, "shift_jis", "日本語", "テスト"},
		{"caller beats meta", "<meta charset=shift_jis>" + cyr, "cp1251", "Привет", "мир"},
	} {
		doc := extractCharset(t, c.src, c.cs)
		bs := doc.Parts[0].Blocks
		if len(bs) != 2 || bs[0].Text != c.first || bs[1].Text != c.second {
			t.Errorf("%s: %s", c.name, show(doc))
			continue
		}
		if len(doc.Warnings) != 0 || doc.Parts[0].Has(gofastcore.WarnTextUnmappedGlyphs) {
			t.Errorf("%s: warnings %+v %+v", c.name, doc.Warnings, doc.Parts[0].Warnings)
		}
		// Offsets point into the source bytes.
		if l := bs[1].Loc; !strings.HasPrefix(c.src[l.Offset:l.Offset+l.Length], "<p id=b>") || !strings.HasSuffix(c.src[l.Offset:l.Offset+l.Length], "</p>") {
			t.Errorf("%s: loc %+v", c.name, l)
		}
	}
	// A byte order mark beats Charset.
	doc := extractCharset(t, "\xEF\xBB\xBF<p>\xD0\x96</p>", "windows-1251")
	if doc.Parts[0].Blocks[0].Text != "Ж" {
		t.Errorf("BOM: %s", show(doc))
	}
	// A label not decoded is ignored, with the warning; <meta> then decides.
	doc = extractCharset(t, "<meta charset=windows-1251>"+cyr, "x-no-such")
	found := false
	for _, w := range doc.Warnings {
		found = found || w.Code == WarnCharsetUnsupported && strings.Contains(w.Message, `"x-no-such"`)
	}
	if !found || doc.Parts[0].Blocks[0].Text != "Привет" {
		t.Errorf("unknown label: %+v %s", doc.Warnings, show(doc))
	}
	// Charset applies to plain text too.
	d, err := (&Extractor{Format: "txt", Charset: "windows-1251"}).Extract(context.Background(), strings.NewReader("\xCF\xF0\xE8\xE2\xE5\xF2"), 6, nil)
	if err != nil || d.Parts[0].Blocks[0].Text != "Привет" {
		t.Errorf("txt: %v %s", err, show(d))
	}
}

func TestCharsetWarnings(t *testing.T) {
	doc := extract(t, `<meta charset="utf-7"><p>x`, nil)
	found := false
	for _, w := range doc.Warnings {
		found = found || w.Code == WarnCharsetUnsupported
	}
	if !found {
		t.Error("no charset warning")
	}
	doc = extract(t, "<meta charset=utf-8><p>a\xFFb", nil)
	if !doc.Parts[0].Has(gofastcore.WarnTextUnmappedGlyphs) || doc.Parts[0].Blocks[0].Text != "a\uFFFDb" {
		t.Errorf("invalid UTF-8: %s %+v", show(doc), doc.Parts[0].Warnings)
	}
}

func TestSpansAndLinks(t *testing.T) {
	doc := extract(t, `<p>Go <a href="https://go.dev/">to <b>Go</b></a>.</p><table><tr><td><a href="/x">X</a></table>`, &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks[0]
	var href, bold bool
	for _, s := range b.Spans {
		if s.Href == "https://go.dev/" && b.Text[s.Start:s.End] == "to Go" {
			href = true
		}
		if s.Style == gofastcore.StyleBold && b.Text[s.Start:s.End] == "Go" {
			bold = true
		}
	}
	if !href || !bold {
		t.Errorf("spans %+v over %q", b.Spans, b.Text)
	}
	if c := doc.Parts[0].Blocks[1].Table.Cells; len(c) != 1 || c[0].Href != "/x" {
		t.Errorf("cells %+v", c)
	}
	var md bytes.Buffer
	if err := doc.WriteMarkdown(&md, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "[to Go](<https://go.dev/>)") {
		t.Errorf("markdown %q", md.String())
	}
}

func TestWarnings(t *testing.T) {
	doc := extract(t, `<script src=a.js></script><img src="http://x/y.png"><p onclick="f()">x</p>`, nil)
	codes := map[string]bool{}
	for _, w := range doc.Warnings {
		codes[w.Code] = true
	}
	if !codes[gofastcore.WarnInputActiveContent] || !codes[gofastcore.WarnInputExternalReference] {
		t.Errorf("warnings %+v", doc.Warnings)
	}
}

// TestExternalReferenceMessage: the message is core's, naming the kinds
// found; a refresh to an address is worded as go-fast-odf words a
// document's instruction to reload from an address.
func TestExternalReferenceMessage(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`<script src=a.js></script><img src="http://x/y.png"><img src=z.png>`,
			"3 references to files or addresses outside the document (linked pictures, a script); nothing was fetched"},
		{`<meta http-equiv=refresh content="5; url=http://x/">`,
			"1 reference to a file or address outside the document (an address to reload from); nothing was fetched"},
		{`<link rel=stylesheet href=s.css><link rel=icon href=i.png><iframe src=f.html></iframe><frame src=g.html>` +
			`<object data=o.swf></object><embed src=e.swf><video src=v.mp4></video><form action=/go></form><input type=image src=b.png>`,
			"9 references to files or addresses outside the document (a linked picture, a linked object, a plug-in, frames, " +
				"a stylesheet, a media file, a form target, a linked resource); nothing was fetched"},
	} {
		doc := extract(t, c.src, nil)
		var got []string
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputExternalReference {
				got = append(got, w.Message)
			}
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.src, got, c.want)
		}
	}
	if doc := extract(t, "", nil); !doc.Parts[0].Has(gofastcore.WarnPartNoText) {
		t.Errorf("empty: %+v", doc.Parts[0].Warnings)
	}
	if doc := extract(t, "<img src=a.png>", nil); !doc.Parts[0].Has(gofastcore.WarnPartImageOnly) {
		t.Errorf("image only: %+v", doc.Parts[0].Warnings)
	}
}

func TestImagesData(t *testing.T) {
	src := `<img alt=dot src="data:image/png;base64,iVBORw0KGgo=">`
	doc := extract(t, src, &gofastcore.Options{Images: gofastcore.ImagesData})
	img := doc.Parts[0].Blocks[0].Image
	if img.MIME != "image/png" || !bytes.HasPrefix(img.Data, []byte("\x89PNG")) || !strings.HasPrefix(img.ID, "sha256:") {
		t.Errorf("image %+v", img)
	}
	doc = extract(t, src, &gofastcore.Options{Images: gofastcore.ImagesNone})
	// No image block; the alt text is kept as a note (go-fast-core
	// v0.8.0, ImagesNone).
	if got := show(doc); got != `note"dot"` {
		t.Errorf("ImagesNone gave %s", got)
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()
	src := "<p>x"
	if _, err := Extract(ctx, strings.NewReader(src), 4, &gofastcore.Options{Limits: gofastcore.Limits{MaxInputBytes: 3}}); !errors.Is(err, gofastcore.ErrLimitExceeded) {
		t.Errorf("input limit: %v", err)
	}
	if _, err := Extract(ctx, strings.NewReader(src), 4, &gofastcore.Options{Parts: gofastcore.PartRange{First: 2}}); !errors.Is(err, gofastcore.ErrNoPartsSelected) {
		t.Errorf("parts: %v", err)
	}
	if _, err := Extract(ctx, strings.NewReader(src), 10, nil); !errors.Is(err, gofastcore.ErrMalformed) {
		t.Errorf("short read: %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Extract(cctx, strings.NewReader(src), 4, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// TestXHTML: a page written as XML (a .xhtml name, or Format "xhtml" for
// application/xhtml+xml) is read with its self-closing tags closing their
// elements, as an EPUB's chapters are: a <script/> or <title/> does not
// swallow the body.
func TestXHTML(t *testing.T) {
	src := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head><title/><script src="a.js"/></head>` +
		`<body><h1>Headline</h1><p>The article text.</p></body></html>`
	doc := extractAs(t, "xhtml", src, nil)
	if doc.Source.MIME != "application/xhtml+xml" || doc.Metadata.Title != "" {
		t.Errorf("source %+v, title %q", doc.Source, doc.Metadata.Title)
	}
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind != gofastcore.KindNote {
			got = append(got, b.Kind.String()+":"+b.Text)
		}
	}
	if strings.Join(got, "|") != "heading:Headline|paragraph:The article text." {
		t.Errorf("blocks %q", got)
	}
	if Detect("page.xhtml", nil) != "xhtml" || Detect("page.XHTML", nil) != "xhtml" || Detect("page.html", nil) != "html" {
		t.Error("Detect")
	}
	// Read as HTML, the same text is swallowed: a self-closing tag is a
	// start tag there.
	if doc := extractAs(t, "html", src, nil); len(doc.Parts[0].Blocks) != 0 && doc.Parts[0].Blocks[0].Text == "Headline" {
		t.Errorf("as html: %+v", doc.Parts[0].Blocks)
	}
}

// TestActiveContentMessage: input.active_content is worded by core's
// ActiveContentMessage: each kind with its number, which are read as text
// into the stored part, and that none of it is run.
func TestActiveContentMessage(t *testing.T) {
	doc := extract(t, `<script>a()</script><script src=b.js></script><p onclick="f()"><a href="javascript:g()">x</a></p>`, nil)
	var got []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputActiveContent {
			got = append(got, w.Severity.String()+": "+w.Message)
		}
	}
	want := "info: 1 event handler attribute (read as text into the stored part), 1 link that runs a script (javascript:, vbscript:), 1 script (read as text into the stored part); none of it is run"
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestActiveContentCode: input.active_content is info because the code
// the page holds is read as text into the stored part: a script's, an
// event handler attribute's, and a javascript: or vbscript: address's of
// a src, action, formaction or data attribute (a link's is its address,
// with spans), each a code block with Attrs["stored"] macro, the
// attribute's name in Attrs["name"] and its value as Loc. Any script that
// does not hold JSON is counted, a VBScript one stored with its language.
// What the page gives in a data: address and does not read is counted in
// input.unread_content (warning) on its part: a script's, an object's, a
// plug-in's, a stylesheet's (a frame's HTML is read: TestDataFrames). A script loaded from an outside
// address is an outside reference, not unread content; an applet names a
// plug-in outside the page.
func TestActiveContentCode(t *testing.T) {
	src := `<head><link rel=stylesheet href="data:text/css,p{}"><script src="data:text/javascript,a()"></script>` +
		`<script src="https://example.com/x.js"></script><script type="text/vbscript">MsgBox "hi"</script>` +
		`<script type="text/x-template"><p>{{x}}</p></script></head>` +
		`<body onload="init()"><p onclick="f()" onmouseover="g()"><a href="javascript:h()">x</a></p>` +
		`<form action="javascript:send()"><button formaction="vbscript:go">Go</button></form><iframe src="javascript:k()"></iframe>` +
		`<iframe src="data:text/html,<p>inner"></iframe><object data="data:application/x-shockwave-flash;base64,QUJD">fallback</object>` +
		`<embed src="data:image/svg+xml;base64,PHN2Zy8+"><img src="data:image/png;base64,iVBORw0KGgo=">` +
		`<applet code="Foo.class" archive="foo.jar">applet text</applet></body>`
	doc := extract(t, src, nil)
	var active, external, unread []string
	for _, w := range doc.Warnings {
		switch w.Code {
		case gofastcore.WarnInputActiveContent:
			active = append(active, w.Severity.String()+": "+w.Message)
		case gofastcore.WarnInputExternalReference:
			external = append(external, w.Message)
		}
	}
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnInputUnreadContent {
			unread = append(unread, w.Severity.String()+": "+w.Message)
		}
	}
	// Scripts: the data: one and the VBScript one; the outside one is an
	// outside reference only, the template is not code to run.
	want := []string{"info: 3 event handler attributes (read as text into the stored part), 3 javascript: or vbscript: addresses (read as text into the stored part), " +
		"2 scripts (read as text into the stored part), 1 link that runs a script (javascript:, vbscript:); none of it is run"}
	if strings.Join(active, "|") != strings.Join(want, "|") {
		t.Errorf("active:\n got %q\nwant %q", active, want)
	}
	want = []string{"2 references to files or addresses outside the document (a plug-in, a script); nothing was fetched"}
	if strings.Join(external, "|") != strings.Join(want, "|") {
		t.Errorf("external:\n got %q\nwant %q", external, want)
	}
	want = []string{"warning: 1 object in a data: address, 1 plug-in in a data: address, 1 stylesheet in a data: address"}
	if strings.Join(unread, "|") != strings.Join(want, "|") {
		t.Errorf("unread:\n got %q\nwant %q", unread, want)
	}
	var code []string
	for _, b := range doc.Parts[1].Blocks {
		if b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || b.Kind != gofastcore.KindCode {
			continue
		}
		code = append(code, b.Attrs[gofastcore.AttrName]+" "+b.Language+": "+b.Text)
		if name := b.Attrs[gofastcore.AttrName]; name != "" {
			// The attribute's value; a data: address's code is decoded.
			l := b.Loc
			if at := src[l.Offset : l.Offset+l.Length]; at != b.Text && at != "data:text/javascript,"+b.Text {
				t.Errorf("%q stands at %q", b.Text, src[l.Offset:l.Offset+l.Length])
			}
		}
	}
	want = []string{"src javascript: a()", ` vbscript: MsgBox "hi"`, ` : <p>{{x}}</p>`,
		"onload javascript: init()", "onclick javascript: f()", "onmouseover javascript: g()",
		"action javascript: javascript:send()", "formaction vbscript: vbscript:go", "src javascript: javascript:k()"}
	if strings.Join(code, "|") != strings.Join(want, "|") {
		t.Errorf("stored code:\n got %q\nwant %q", code, want)
	}

	// With spans, a link's javascript: address is given as its address.
	doc = extract(t, `<p><a href="javascript:h()">x</a></p>`, &gofastcore.Options{Spans: true})
	if doc.Parts[0].Blocks[0].Spans[0].Href != "javascript:h()" {
		t.Errorf("link: %+v", doc.Parts[0])
	}
	// An attribute's name may hold a control character (FuzzMHTML): the
	// name given has none.
	doc = extract(t, "<p on\x19x=\"a()\">x</p>", nil)
	if b := doc.Parts[1].Blocks[0]; b.Attrs[gofastcore.AttrName] != "onx" || b.Text != "a()" {
		t.Errorf("control in a name: %+v", b)
	}
	// Code read as text raises no input.unread_content.
	if doc := extract(t, `<script>a()</script><p onclick="b()">x</p>`, nil); doc.Parts[0].Has(gofastcore.WarnInputUnreadContent) {
		t.Errorf("script: %+v", doc.Parts[0].Warnings)
	}
}

// TestScriptCounting: a script is counted as active content only when it
// is of a type a browser runs (no type, a JavaScript type, module,
// VBScript, or a type its language attribute names) and code of it is
// read as text into the stored part. A script only loaded from elsewhere
// is the outside reference it is; one with inline code and an address
// has both. A script in a data: address (base64 or percent encoded, in its
// charset) is decoded and stored as inline code is, Loc the attribute's
// value; one with no comma, whose code cannot be found, is counted as
// unread, and base64 that breaks its rules is read past and flagged
// (input.repaired). A template or
// import map is stored and not counted. A link or image map area with no
// text gives its javascript: address nowhere: its code is stored.
func TestScriptCounting(t *testing.T) {
	src := `<script src="https://example.com/a.js"></script>` +
		`<script src="https://example.com/b.js">inline()</script>` +
		`<script type="text/x-handlebars-template"><p>{{x}}</p></script><script type="importmap">{"imports":{}}</script>` +
		`<script type="module">m()</script><script type="text/javascript; charset=utf-8">p()</script>` +
		`<script language="VBScript">Sub X</script><script type="text/babel">b()</script>` +
		`<script src="data:text/javascript;charset=iso-8859-1,alert(%22caf%E9%22)"></script>` +
		`<script src="data:text/javascript;base64,YWxlcnQoMSk="></script>` +
		`<script src="data:text/javascript;base64,!!!"></script><script src="data:text/javascript;base64"></script>` +
		`<p><a href="javascript:withText()">x</a><a href="javascript:noText()"> </a></p>` +
		`<map><area href="javascript:bare()" coords="0,0,1,1"><area href="vbscript:titled" alt="Go"></map>`
	doc := extract(t, src, nil)
	var active, external, unread []string
	for _, w := range doc.Warnings {
		switch w.Code {
		case gofastcore.WarnInputActiveContent:
			active = append(active, w.Message)
		case gofastcore.WarnInputExternalReference:
			external = append(external, w.Message)
		}
	}
	var repaired []string
	for _, w := range doc.Parts[0].Warnings {
		switch w.Code {
		case gofastcore.WarnInputUnreadContent:
			unread = append(unread, w.Message)
		case gofastcore.WarnInputRepaired:
			repaired = append(repaired, w.Message)
		}
	}
	// "!!!" is no base64: all of it left out, nothing stored, flagged.
	if len(repaired) != 1 || !strings.HasPrefix(repaired[0], "1 data: address has base64 that breaks its rules") {
		t.Errorf("repaired: %q", repaired)
	}
	// inline(), m(), p(), Sub X, and the two data: scripts decoded.
	want := []string{"6 scripts (read as text into the stored part), 2 javascript: or vbscript: addresses (read as text into the stored part), " +
		"2 links that run a script (javascript:, vbscript:); none of it is run"}
	if strings.Join(active, "|") != strings.Join(want, "|") {
		t.Errorf("active:\n got %q\nwant %q", active, want)
	}
	want = []string{"2 references to files or addresses outside the document (scripts); nothing was fetched"}
	if strings.Join(external, "|") != strings.Join(want, "|") {
		t.Errorf("external:\n got %q\nwant %q", external, want)
	}
	want = []string{"1 script in a data: address"}
	if strings.Join(unread, "|") != strings.Join(want, "|") {
		t.Errorf("unread:\n got %q\nwant %q", unread, want)
	}
	var code []string
	for _, b := range doc.Parts[1].Blocks {
		code = append(code, b.Attrs[gofastcore.AttrName]+" "+b.Language+": "+b.Text)
		if b.Attrs[gofastcore.AttrName] == "src" {
			if at := src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]; !strings.HasPrefix(at, "data:text/javascript;") {
				t.Errorf("%q stands at %q", b.Text, at)
			}
		}
	}
	want = []string{" javascript: inline()", " : <p>{{x}}</p>", ` : {"imports":{}}`, " javascript: m()", " javascript: p()",
		" vbscript: Sub X", " : b()", `src javascript: alert("café")`, "src javascript: alert(1)",
		"href javascript: javascript:noText()", "href javascript: javascript:bare()"}
	if strings.Join(code, "|") != strings.Join(want, "|") {
		t.Errorf("stored:\n got %q\nwant %q", code, want)
	}
}

// TestOneWarningPerCode: a shared code is raised once on a part (core's
// README, Warnings), its messages joined, at the highest severity;
// part.no_text is info.
func TestOneWarningPerCode(t *testing.T) {
	// Bytes not valid UTF-8, and a character reference to no character.
	doc := extractAs(t, "html", "<meta charset=utf-8><p>a\xff b &#0; c</p>", nil)
	var got []string
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnTextUnmappedGlyphs {
			got = append(got, w.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "not valid UTF-8") || !strings.Contains(got[0], "character reference") {
		t.Errorf("text.unmapped_glyphs: %q", got)
	}
	ws := []gofastcore.Warning{
		{Code: "a", Severity: gofastcore.SeverityInfo, Message: "x"},
		{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError, Message: "l1"},
		{Code: "a", Severity: gofastcore.SeverityWarning, Message: "y"},
		{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError, Message: "l2"},
		{Code: "a", Severity: gofastcore.SeverityInfo, Message: "x"},
	}
	if out := fmt.Sprint(oneWarningPerCode(ws)); out != "[{a warning x; y} {limit.exceeded error l1} {limit.exceeded error l2}]" {
		t.Errorf("merged: %s", out)
	}
	for _, src := range []string{"", "<p> </p>"} {
		doc := extract(t, src, nil)
		for _, w := range doc.Parts[0].Warnings {
			if w.Code == gofastcore.WarnPartNoText && w.Severity != gofastcore.SeverityInfo {
				t.Errorf("%q: part.no_text %v", src, w.Severity)
			}
		}
	}
}

// TestDepthBound: elements nested past Extractor.MaxDepth give
// limit.exceeded (error) with their number, as every fixed bound that
// cuts does; the text is all there.
func TestDepthBound(t *testing.T) {
	src := strings.Repeat("<div>", 20) + "<p>deep <b>text</b></p>" + strings.Repeat("</div>", 20)
	doc, err := (&Extractor{Format: "html", MaxDepth: 10}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnLimitExceeded || w.Code == "html.nesting_flattened" {
			got = append(got, w.Code+"/"+w.Severity.String()+": "+w.Message)
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "limit.exceeded/error: elements are nested deeper than the limit (Extractor.MaxDepth, 10)") {
		t.Errorf("warnings %q", got)
	}
	if text := doc.Parts[0].Blocks[0].Text; !strings.Contains(text, "deep") || !strings.Contains(text, "text") {
		t.Errorf("text %q", text)
	}
}

// TestStructuredData: JSON-LD (and any JSON a script element holds) and
// the microdata and RDFa values a page does not show are data for
// programs: stored as structured_data, never as a macro, with no active
// content counted.
func TestStructuredData(t *testing.T) {
	src := `<head><meta property="og:title" content="Head OG"><script type="application/ld+json">{"@type": "Article"}</script></head>` +
		`<body><div itemscope itemtype="https://schema.org/Article"><meta itemprop="datePublished" content="2026-12-01">` +
		`<link itemprop="url" href="https://example.org/a"><span property="dc:date" content="2026-11-30">yesterday</span>` +
		`<p itemprop="name">Shown</p></div></body>`
	doc := extract(t, src, nil)
	var got []string
	for _, b := range doc.AllBlocks() {
		if s := b.Attrs[gofastcore.AttrStored]; s != "" {
			got = append(got, s+":"+b.Attrs[gofastcore.AttrName]+"="+b.Text)
		}
	}
	want := `structured_data:={"@type": "Article"}|structured_data:datePublished=2026-12-01|structured_data:url=https://example.org/a|structured_data:dc:date=2026-11-30`
	if strings.Join(got, "|") != want {
		t.Errorf("stored\n got %q\nwant %q", strings.Join(got, "|"), want)
	}
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputActiveContent {
			t.Errorf("active content: %s", w.Message)
		}
	}
}

// TestMetaExtra: every <meta name> or <meta property> not read into a
// field of its own is in Metadata.Extra["meta.<name>"] as written, the
// values of one name a line each; the canonical link is Extra["url"].
func TestMetaExtra(t *testing.T) {
	src := `<head><meta name="author" content="Ann"><meta property="og:title" content=" The  title ">` +
		`<meta name="DC.date" content="2026-12-01"><meta name="robots" content="noindex"><meta name="robots" content="nofollow">` +
		`<meta property="article:published_time" content="2026-11-30T10:00:00Z">` +
		`<link rel="alternate canonical" href=" https://example.org/a "><link rel=canonical href="https://example.org/b"></head>` +
		`<body><iframe srcdoc="<meta name=inner content=x>"></iframe><p>x</p></body>`
	doc := extract(t, src, nil)
	want := map[string]string{
		"meta.og:title": "The title", "meta.DC.date": "2026-12-01", "meta.robots": "noindex\nnofollow",
		"meta.article:published_time": "2026-11-30T10:00:00Z", "url": "https://example.org/a",
	}
	for k, v := range want {
		if got := doc.Metadata.Extra[k]; got != v {
			t.Errorf("Extra[%q] = %q, want %q", k, got, v)
		}
	}
	if _, ok := doc.Metadata.Extra["meta.author"]; ok || len(doc.Metadata.Authors) != 1 {
		t.Errorf("author: %+v", doc.Metadata)
	}
	if _, ok := doc.Metadata.Extra["meta.inner"]; ok {
		t.Error("a srcdoc document's meta is not the page's")
	}
}
