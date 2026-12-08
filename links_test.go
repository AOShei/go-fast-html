package gofasthtml

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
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
// Image.Href, as written, as a link span over text has it, whether or not
// Options.Spans asks for spans; an image map's areas are not this.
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
		for _, opts := range []*gofastcore.Options{spans, nil} {
			doc := extractAs(t, c.format, c.src, opts)
			if got := strings.Join(imageHrefs(doc), "|"); got != c.want {
				t.Errorf("%s (spans %v): got %q, want %q", c.src, opts != nil, got, c.want)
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
		spans bool
	}{{need + len(long), false, true}, {need + len(long) - 1, true, true}, {need + len(long), false, false}, {need + len(long) - 1, true, false}} {
		opts := &gofastcore.Options{Spans: c.spans, Limits: gofastcore.Limits{MaxTextBytes: int64(c.limit)}}
		doc, err := (&Extractor{Format: "html"}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(imageHrefs(doc)) == 0; got != c.cut {
			t.Errorf("limit %d, spans %v: cut %v, want %v", c.limit, c.spans, got, c.cut)
		}
	}
}

// TestAreaLinks: the notes of an image map's area carry its address as a
// link span over their whole text, with Options.Spans; an area with an
// address and no text has no note.
func TestAreaLinks(t *testing.T) {
	src := `<img usemap=#m src=m.png alt=Map><map name=m>` +
		`<area shape=rect coords=0,0,1,1 href=" /x " alt="Go to X" title="Section X">` +
		`<area shape=rect coords=1,1,2,2 href="https://example.org/y" title="Y">` +
		`<area shape=rect coords=2,2,3,3 href="/z">` +
		`<area shape=rect coords=3,3,4,4 alt="No link">` +
		`<area shape=rect coords=4,4,5,5 href="javascript:go()" alt="Run"></map>`
	notes := func(doc *gofastcore.Document) []string {
		var out []string
		for _, b := range doc.AllBlocks() {
			if b.Kind != gofastcore.KindNote {
				continue
			}
			s := b.Attrs["attribute"] + ":" + b.Text
			for _, sp := range b.Spans {
				s += fmt.Sprintf("[%d,%d %s]", sp.Start, sp.End, sp.Href)
			}
			out = append(out, s)
		}
		return out
	}
	doc := extract(t, src, &gofastcore.Options{Spans: true})
	want := "alt:Go to X[0,7 /x]|title:Section X[0,9 /x]|title:Y[0,1 https://example.org/y]|alt:No link|alt:Run[0,3 javascript:go()]"
	if got := strings.Join(notes(doc), "|"); got != want {
		t.Errorf("notes\n got %s\nwant %s", got, want)
	}
	active := false
	for _, w := range doc.Warnings {
		active = active || w.Code == gofastcore.WarnInputActiveContent
	}
	if !active {
		t.Errorf("a javascript: area is not counted as active content: %+v", doc.Warnings)
	}
	doc = extract(t, src, nil)
	if got := strings.Join(notes(doc), "|"); got != "alt:Go to X|title:Section X|title:Y|alt:No link|alt:Run" {
		t.Errorf("without spans: %s", got)
	}
}

// TestCidNotExternal: a cid: or mid: address names a part of the message
// the page is in (RFC 2392), as an HTML mail body's pictures do: it is
// not a reference outside the document.
func TestCidNotExternal(t *testing.T) {
	doc := extract(t, `<img src="cid:logo1@x" alt=L><img src="MID:m@x/p" alt=M><img src="http://x/y.png" alt=Y>`, nil)
	var got []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputExternalReference {
			got = append(got, w.Message)
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "1 reference to a file or address outside the document (a linked picture)") {
		t.Errorf("external references: %q", got)
	}
}
