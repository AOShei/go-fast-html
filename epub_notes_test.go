package gofasthtml

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
)

// An EPUB's endnotes, gathered in a chapter of their own (as Standard
// Ebooks makes them): each takes the text of its first reference as its
// Marker and stays in its chapter; each chapter has its Path; and every
// link, a reference to its note and the note's link back, names a part's
// Path and an anchor a block of that part has, so that it can be followed
// both ways.
func TestEPUBEndnotes(t *testing.T) {
	const ops = ` xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"`
	b := buildEPUB(t,
		"META-INF/container.xml", container,
		"OEBPS/content.opf", opf3,
		"OEBPS/nav.xhtml", nav,
		"OEBPS/text/ch1.xhtml", `<?xml version="1.0"?><html`+ops+`><body><h1>One</h1>
<p id="p1">A claim<a href="notes.xhtml#note-1" id="noteref-1" epub:type="noteref">1</a> and another<a href="notes.xhtml#note%202" id="noteref-2" epub:type="noteref">2</a>.</p>
<p>Again<a href="notes.xhtml#note-1" epub:type="noteref">1</a>.</p></body></html>`,
		"OEBPS/text/ch 2.xhtml", `<?xml version="1.0"?><html`+ops+`><body><h1>Two</h1>
<p id="p2">A third<a href="../text/notes.xhtml#note-3" id="noteref-3" epub:type="noteref">3</a>.</p></body></html>`,
		"OEBPS/text/notes.xhtml", `<?xml version="1.0"?><html`+ops+`><body><section epub:type="endnotes"><ol>
<li id="note-1" epub:type="endnote"><p>The first note. <a href="ch1.xhtml#noteref-1" epub:type="backlink">back</a></p></li>
<li id="note 2" epub:type="endnote"><p>The second note. <a href="ch1.xhtml#noteref-2" epub:type="backlink">back</a></p></li>
<li id="note-3" epub:type="endnote"><p>The third note. <a href="ch%202.xhtml#noteref-3" epub:type="backlink">back</a></p></li>
<li id="note-4" epub:type="endnote"><p>A note nothing refers to.</p></li>
</ol></section></body></html>`,
		"OEBPS/extra.xhtml", `<html><body><p>x</p></body></html>`,
		"OEBPS/img/pic.png", "\x89PNG", "OEBPS/img/cover.jpg", "\xFF\xD8", "OEBPS/style.css", "", "OEBPS/f.otf", "",
	)
	doc := extractEPUB(t, b, &gofastcore.Options{Spans: true})
	paths := []string{"OEBPS/text/ch1.xhtml", "OEBPS/text/ch 2.xhtml", "OEBPS/text/notes.xhtml"}
	for i, want := range paths {
		if i >= len(doc.Parts) || doc.Parts[i].Path != want {
			t.Fatalf("part %d: path %q, want %q", i+1, doc.Parts[i].Path, want)
		}
	}
	// The endnotes, with their marks, where they stand.
	var got []string
	for _, b := range doc.Parts[2].Blocks {
		if b.Kind == gofastcore.KindFootnote {
			got = append(got, b.Marker+"|"+b.Loc.Anchor)
		}
	}
	if want := []string{"1|note-1", "2|note 2", "3|note-3", "|note-4"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("endnotes %q, want %q", got, want)
	}
	// Every link inside the publication lands on a block.
	anchors := map[string]bool{} // a block's anchor, or a span's in it
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Loc.Anchor != "" {
				anchors[p.Path+"#"+b.Loc.Anchor] = true
			}
			for _, s := range b.Spans {
				if s.Anchor != "" {
					anchors[p.Path+"#"+s.Anchor] = true
				}
			}
		}
	}
	links := 0
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			for _, s := range b.Spans {
				if s.Href == "" || !strings.HasPrefix(s.Href, "OEBPS/") {
					continue
				}
				links++
				if !anchors[s.Href] {
					t.Errorf("part %d: the link %q lands on no block", p.Number, s.Href)
				}
			}
		}
	}
	if links != 7 {
		t.Errorf("%d links inside the publication, want 7 (4 references, 3 links back)", links)
	}
}

// An id inside a block is an anchor span over the first text of its
// element, once: an element left open across blocks gives its anchor to
// the first block that has some of its text, and not to those after,
// where its style goes on.
func TestAnchorSpanOnce(t *testing.T) {
	src := `<p id=p>A <b id=x><i id=y></p><p>B</p><p>C</p>`
	doc, err := (&Extractor{}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Spans: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		for _, s := range b.Spans {
			if s.Anchor != "" {
				got = append(got, b.Text[s.Start:s.End]+"#"+s.Anchor)
			}
		}
	}
	if want := []string{"B#x", "B#y"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("anchor spans %q, want %q", got, want)
	}
}

// Past MaxOpenAnchors ids waiting for text at once, an id is left out,
// and the part says how many.
func TestAnchorSpansBounded(t *testing.T) {
	src := `<p id=p>A ` + strings.Repeat(`<a id=x></a>`, blocks.MaxOpenAnchors+3) + `B</p>`
	doc, err := (&Extractor{}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Spans: true})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range doc.Parts[0].Blocks[0].Spans {
		if s.Anchor != "" {
			n++
		}
	}
	if n != blocks.MaxOpenAnchors || len(doc.Parts[0].Warnings) != 1 || !strings.Contains(doc.Parts[0].Warnings[0].Message, "3 ids inside a block have no anchor span") {
		t.Errorf("%d anchor spans, warnings %+v", n, doc.Parts[0].Warnings)
	}
}
