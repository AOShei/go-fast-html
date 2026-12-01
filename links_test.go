package gofasthtml

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
)

// imageHrefs gives each image block's alt text and Image.Href.
func imageHrefs(doc *gofastcore.Document) []string {
	var out []string
	for _, b := range doc.AllBlocks() {
		if b.Kind == gofastcore.KindImage {
			out = append(out, b.Text+"="+b.Image.Href)
		}
	}
	return out
}

// TestImageHref: a picture inside a link has the link's address in
// Image.Href, as written, as a link span over text has it, with
// Options.Spans; an image map's areas are not this.
func TestImageHref(t *testing.T) {
	spans := &gofastcore.Options{Spans: true}
	for _, c := range []struct {
		format, src, want string
	}{
		{"html", `<p><a href=" https://example.org/a b "><img src=a.png alt=A></a> <img src=b.png alt=B></p>`,
			"A=https://example.org/a b|B="},
		{"html", `<a href=/p><picture><source srcset=c.webp><img src=c.png alt=C></picture></a>`, "C=/p"},
		{"html", `<a href=#top><svg><image href=d.png /></svg></a>`, "=#top"},
		{"html", `<a href="x.html"><div><span><img src=e.png alt=E></span></div></a><img src=f.png alt=F>`, "E=x.html|F="},
		{"html", `<a><img src=g.png alt=G></a><a href=""><img src=h.png alt=H></a>`, "G=|H="},
		{"html", `<img src=m.png alt=M usemap=#m><map name=m><area href=/x alt=X shape=rect coords=0,0,1,1></map>`, "M="},
		{"md", "[![R](r.png)](https://example.org/r) ![S](s.png)\n", "R=https://example.org/r|S="},
	} {
		doc := extractAs(t, c.format, c.src, spans)
		if got := strings.Join(imageHrefs(doc), "|"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
		// Without spans, no link is given, on text or on a picture.
		doc = extractAs(t, c.format, c.src, nil)
		for _, b := range doc.AllBlocks() {
			if b.Image != nil && b.Image.Href != "" {
				t.Errorf("%s without spans: href %q", c.src, b.Image.Href)
			}
		}
	}

	// Markdown writes the link around the picture.
	doc := extract(t, `<a href="https://example.org/"><img src=a.png alt=Logo></a>`, spans)
	var md bytes.Buffer
	if err := doc.WriteMarkdown(&md, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "[![Logo](a.png)](<https://example.org/>)") {
		t.Errorf("markdown %q", md.String())
	}
}

// TestImageHrefBudget: the address counts against the text budget, as a
// link span's does.
func TestImageHrefBudget(t *testing.T) {
	long := strings.Repeat("x", 4000)
	src := `<a href="` + long + `"><img src=a.png alt=A></a>`
	need := gofastcore.BlockCost + len("A") + len("a.png")
	for _, c := range []struct {
		limit int
		cut   bool
	}{{need + len(long), false}, {need + len(long) - 1, true}} {
		opts := &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: int64(c.limit)}}
		doc, err := (&Extractor{Format: "html"}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(imageHrefs(doc)) == 0; got != c.cut {
			t.Errorf("limit %d: cut %v, want %v", c.limit, got, c.cut)
		}
	}
}
