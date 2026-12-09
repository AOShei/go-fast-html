package gofasthtml

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

func TestMarkdown(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"# Title\n\nSome *emphasis* and **strong** text.", `heading1"Title" paragraph"Some emphasis and strong text."`},
		{"Sub\n---\nline one\nline two", `heading2"Sub" paragraph"line one line two"`},
		{"- a\n- b\n  1. c\n  2. d", "list_item1[\u2022]\"a\" list_item1[\u2022]\"b\" list_item2[1.]\"c\" list_item2[2.]\"d\""},
		{"> quoted\n> > deeper", `quote1"quoted" quote2"deeper"`},
		{"```python\n  x = 1\n```", "code\"  x = 1\""},
		{"    indented\n    code", "code\"indented\\ncode\""},
		{"a\n\n---\n\nb", `paragraph"a" thematic_break"" paragraph"b"`},
		{"***\n___\n- - -", `thematic_break"" thematic_break"" thematic_break""`},
		{"[link](http://x) and ![alt text](p.png)", `paragraph"link and" image"alt text"`},
		{"`co*de*` \\*lit\\*", "paragraph\"co*de* *lit*\""},
		{"a  \nb", `paragraph"a\nb"`},
		{"| h1 | h2 |\n|----|----|\n| a  | b  |", `table[["h1" "h2"] ["a" "b"]]`},
		{"text <span style=\"display:none\">hidden</span> more", `paragraph{hidden}"text hidden more"`},
		{"<p style=\"opacity:0\">raw</p>", `paragraph{no_ink}"raw"`},
		{"<p style=\"font-size:1px;color:#fff\">raw</p>", `paragraph"raw"`},
		{"<!-- secret note -->\n\npara", `note"secret note" paragraph"para"`},
		{"<div hidden>\n\nhidden *para*\n\n</div>", `paragraph{hidden}"hidden para"`},
		{"\uFB01ne", `paragraph"fine"`},
	} {
		if got := show(extractAs(t, "md", c.in, nil)); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestMarkdownGFM(t *testing.T) {
	doc := extractAs(t, "md", "- [x] done ~~old~~\n- [ ] todo www.example.com\n- plain", &gofastcore.Options{Spans: true})
	bs := doc.Parts[0].Blocks
	if len(bs) != 3 || bs[0].Text != "done old" || bs[0].Attrs["checked"] != "true" ||
		bs[1].Text != "todo www.example.com" || bs[1].Attrs["checked"] != "false" || bs[2].Attrs != nil {
		t.Fatalf("blocks %s %+v", show(doc), bs)
	}
	var strike, link bool
	for _, s := range bs[0].Spans {
		strike = strike || s.Style == gofastcore.StyleStrike && bs[0].Text[s.Start:s.End] == "old"
	}
	for _, s := range bs[1].Spans {
		link = link || s.Href == "http://www.example.com"
	}
	if !strike || !link {
		t.Errorf("spans %+v %+v", bs[0].Spans, bs[1].Spans)
	}
	// HTML task lists read the same way.
	doc = extract(t, `<ul><li><input type=checkbox checked> a<li>b <input type=checkbox></ul>`, nil)
	if bs := doc.Parts[0].Blocks; bs[0].Attrs["checked"] != "true" || bs[1].Attrs != nil {
		t.Errorf("html task list %+v", bs)
	}
}

func TestThematicBreakRoundTrip(t *testing.T) {
	doc := extractAs(t, "md", "One\n\n* * *\n\nTwo", nil)
	md := doc.Markdown()
	if !strings.Contains(md, "\n---\n") {
		t.Fatalf("Markdown() = %q", md)
	}
	again := extractAs(t, "md", md, nil)
	if show(again) != show(doc) {
		t.Errorf("round trip: %s, want %s", show(again), show(doc))
	}
	b := doc.Parts[0].Blocks[1]
	if b.Kind != gofastcore.KindThematicBreak || b.Loc.Offset != 5 || b.Loc.Length != 5 {
		t.Errorf("break %+v", b)
	}
	if txt := doc.Text(); strings.Contains(txt, "---") {
		t.Errorf("Text() = %q", txt)
	}
}

func TestMarkdownLocations(t *testing.T) {
	src := "# Head\n\n> para one\n> line two\n\n- item\n\n<p id=raw>raw html</p>\n"
	doc := extractAs(t, "md", src, nil)
	want := []string{"# Head", "> para one\n> line two", "- item", "<p id=raw>raw html</p>"}
	bs := doc.Parts[0].Blocks
	if len(bs) != len(want) {
		t.Fatalf("blocks %s", show(doc))
	}
	for i, b := range bs {
		got := src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]
		// A quote's paragraph starts after the "> " that opens it.
		if got != want[i] && !strings.HasSuffix(want[i], got) {
			t.Errorf("block %d (%s) located at %q, want %q", i, b.Kind, got, want[i])
		}
	}
	if bs[3].Loc.Anchor != "raw" {
		t.Errorf("anchor %q", bs[3].Loc.Anchor)
	}
}

func TestMarkdownLinks(t *testing.T) {
	doc := extractAs(t, "md", "See [the docs][d].\n\n[d]: https://example.com/docs \"Docs\"", &gofastcore.Options{Spans: true})
	b := doc.Parts[0].Blocks[0]
	if b.Text != "See the docs." || len(b.Spans) != 1 || b.Spans[0].Href != "https://example.com/docs" {
		t.Errorf("block %+v", b)
	}
}

func TestPlainText(t *testing.T) {
	src := "First line\r\nsecond line   \n\n\n  Para \uFB01 two\twith tab\x07\n\fPage two\n"
	doc := extractAs(t, "txt", src, nil)
	if got, want := show(doc), `paragraph"First line\nsecond line" paragraph"Para fi two\twith tab" paragraph"Page two"`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	b := doc.Parts[0].Blocks[1]
	if got := src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]; got != "  Para \uFB01 two\twith tab\x07" {
		t.Errorf("loc %q", got)
	}
	// windows-1252 text, located in the source bytes.
	src = "caf\xE9\n\nna\xEFve"
	doc = extractAs(t, "txt", src, nil)
	if b := doc.Parts[0].Blocks[1]; b.Text != "na\u00EFve" || src[b.Loc.Offset:b.Loc.Offset+b.Loc.Length] != "na\xEFve" {
		t.Errorf("block %+v", b)
	}
	if doc := extractAs(t, "txt", " \n\n", nil); !doc.Parts[0].Has(gofastcore.WarnPartNoText) {
		t.Error("no part.no_text")
	}
	doc = extractAs(t, "txt", strings.Repeat("para\n\n", 100), &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 1000}})
	if !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Error("no limit.exceeded")
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a.HTML", "plain", "html"},
		{"a.md", "<p>x</p>", "md"},
		{"notes.txt", "<p>x</p>", "txt"},
		{"", "<!DOCTYPE html><p>", "html"},
		{"", "\xEF\xBB\xBF  <html>", "html"},
		{"", "Some text with a <b>bold</b> word", "html"},
		{"", "# Heading\n\ntext", "txt"},
		{"", "a < b and c > d", "txt"},
		{"", "\xFF\xFE<\x00p\x00>\x00", "html"},
		// An XML declaration and an html root: XHTML.
		{"", `<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title/></head></html>`, "xhtml"},
		{"", "\xEF\xBB\xBF<?xml version='1.0'?>\n<!-- c -->\n<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.1//EN\" \"x\">\n<HTML>", "xhtml"},
		{"", `<?xml version="1.0"?><!DOCTYPE h:html [<!ENTITY a "<b>">]><h:html xmlns:h="http://www.w3.org/1999/xhtml">`, "xhtml"},
		{"page.html", `<?xml version="1.0"?><html>`, "html"}, // the name decides
		{"", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><text>x</text></svg>`, "html"},
		{"", `<?xml version="1.0"?><htmlx>`, "html"},
		{"", `<?xml-stylesheet href="a"?><html>`, "html"},                                               // not a declaration
		{"", `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head></html>`, "html"}, // no declaration
	} {
		if got := Detect(c.name, []byte(c.src)); got != c.want {
			t.Errorf("Detect(%q, %q) = %s, want %s", c.name, c.src, got, c.want)
		}
	}
}

// TestDetectSVG: an input whose first element is svg is markup, with or
// without an XML declaration, the SVG namespace or a namespace prefix, and
// with no HTML tag in it; it is read as it is with a declaration. Plain
// text that only mentions an svg tag later stays text.
func TestDetectSVG(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"><text>hi there</text></svg>`
	for _, c := range []struct{ name, src, want string }{
		{"a.svg", svg, "html"},
		{"", svg, "html"},
		{"", `<svg><text>hi there</text></svg>`, "html"},
		{"", `<SVG viewBox="0 0 10 10"/>`, "html"},
		{"", `<svg:svg xmlns:svg="http://www.w3.org/2000/svg"><svg:text>hi there</svg:text></svg:svg>`, "html"},
		{"", "\xEF\xBB\xBF \n<svg\n  xmlns=\"http://www.w3.org/2000/svg\">", "html"},
		{"", "<?pi x?>\n<svg>", "html"},
		{"", "\xFF\xFE<\x00s\x00v\x00g\x00>\x00", "html"},
		{"", "A note about <svg><text>x</text></svg> in a text.", "txt"},
		{"", "<svgx>text</svgx>", "txt"},
		{"", "<svg.x> is not an element", "txt"},
		{"a.txt", svg, "txt"}, // the name decides
	} {
		if got := Detect(c.name, []byte(c.src)); got != c.want {
			t.Errorf("Detect(%q, %q) = %s, want %s", c.name, c.src, got, c.want)
		}
	}
	for _, src := range []string{svg, `<?xml version="1.0"?>` + "\n" + svg} {
		for _, name := range []string{"a.svg", ""} {
			doc, err := (&Extractor{}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Name: name})
			if err != nil {
				t.Fatal(err)
			}
			var text []string
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind == gofastcore.KindParagraph {
					text = append(text, b.Text)
				}
			}
			if doc.Source.Format != "html" || strings.Join(text, "|") != "hi there" {
				t.Errorf("%q named %q: format %q, paragraphs %q", src, name, doc.Source.Format, text)
			}
		}
	}
}

// FuzzDetect: Detect never panics, and calls input xhtml only when it
// begins with an XML declaration.
func FuzzDetect(f *testing.F) {
	f.Add([]byte(`<?xml version="1.0"?><!DOCTYPE html [<!ENTITY a "]>">]><html>`))
	f.Add([]byte(`<?xml version="1.0"?><!-- x --><?pi?><h:html>`))
	f.Add([]byte("<?xml "))
	f.Fuzz(func(t *testing.T, src []byte) {
		if Detect("", src) == "xhtml" && !bytes.Contains(bytes.ToLower(src), []byte("<?xml")) {
			t.Errorf("xhtml without a declaration: %q", src)
		}
	})
}
