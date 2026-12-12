package gofasthtml

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/md"
)

// TestMarkdownReferenceValues checks that a link or an image by reference
// reads as the same link or image written inline: its destination and
// title, which the HTML gives apart (md.HTML.Values), are those the HTML
// written in full gives.
func TestMarkdownReferenceValues(t *testing.T) {
	for _, c := range []struct{ dest, title string }{
		{"/a", ""},
		{"/a", `"T"`},
		{"/a?b=1&c=2", `"x & y < z > w"`},
		{`/a"b`, `'it\'s "q"'`},
		{"</with space>", `(paren)`},
		{`/a\_b`, `"a \" b"`},
		{"/a&amp;b&#65;", `"&eacute;&#0;&bogus;"`},
		{"/a", "\"t\x00u\""},
		{"/caf\u00e9/\u65e5\u672c", "\"two\nlines\""},
		{"/a", "\"crlf\r\nline\""},
		{"</a\tb>", ""},
		{"<>", `"empty"`},
	} {
		def := c.dest
		if c.title != "" {
			def += " " + c.title
		}
		ref := "[x]: " + def + "\n\n*[one][x]* and ![two][x] and [x]\n"
		inline := "*[one](" + def + ")* and ![two](" + def + ") and [x](" + def + ")\n"
		if !strings.ContainsAny(def, "\r\n") {
			ref += "\n| h |\n|---|\n| [x] |\n"
			inline += "\n| h |\n|---|\n| [x](" + def + ") |\n"
		}
		opts := &gofastcore.Options{Spans: true}
		got, want := blocksOf(t, ref, opts), blocksOf(t, inline, opts)
		if got != want {
			t.Errorf("%q %q:\nreference %s\ninline    %s", c.dest, c.title, got, want)
		}
	}
}

// blocksOf is the blocks of the Markdown src as JSON, with no Loc.
func blocksOf(t *testing.T, src string, opts *gofastcore.Options) string {
	t.Helper()
	doc := extractAs(t, "md", src, opts)
	var bs []gofastcore.Block
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			b.Loc = gofastcore.Location{}
			if b.Table != nil {
				b.Table.RowLocs = nil
			}
			bs = append(bs, b)
		}
	}
	j, err := json.Marshal(bs)
	if err != nil {
		t.Fatal(err)
	}
	return string(j)
}

// TestMarkdownReferencesLinear checks that the HTML a Markdown text
// becomes grows with the text, not with the uses of its references times
// their length, and that every use keeps its destination.
func TestMarkdownReferencesLinear(t *testing.T) {
	dest, title := "/"+strings.Repeat("d", 1000), strings.Repeat("t", 1000)
	for _, c := range []struct{ name, defs, use string }{
		{"link", "[a]: " + dest + "\n\n", "[a] x "},
		{"titled", "[a]: " + dest + " \"" + title + "\"\n\n", "[a] x "},
		{"image", "[a]: " + dest + " \"" + title + "\"\n\n", "![a] x "},
		{"full", "[a]: " + dest + "\n\n", "[t][a] x "},
		{"table", "[a]: " + dest + "\n\n| h |\n|---|\n", "| [a] |\n"},
		{"heading", "[a]: " + dest + "\n\n", "# [a]\n"},
	} {
		const uses = 1000
		src := c.defs + strings.Repeat(c.use, uses) + "\n"
		d, err := md.Parse(context.Background(), src)
		if err != nil {
			t.Fatal(err)
		}
		// HTML bytes per byte of Markdown: a use of six bytes ("[a] x ")
		// is some thirty of HTML.
		h := d.Render(1 << 30)
		if r := float64(len(h.B)) / float64(len(src)); r > 16 {
			t.Errorf("%s: %d bytes of HTML for %d of Markdown (%.0f a byte)", c.name, len(h.B), len(src), r)
			continue
		}
		doc := extractAs(t, "md", src, &gofastcore.Options{Spans: true})
		for _, w := range append(doc.Warnings, doc.Parts[0].Warnings...) {
			if w.Code != gofastcore.WarnInputExternalReference {
				t.Errorf("%s: warning %v", c.name, w)
			}
		}
		j, err := json.Marshal(doc.Parts[0].Blocks)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(j), dest); n != uses {
			t.Errorf("%s: %d uses with their destination, want %d", c.name, n, uses)
		}
	}
}
