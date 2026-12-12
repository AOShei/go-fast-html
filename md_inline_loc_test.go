package gofasthtml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// Images, link titles and inline raw HTML in Markdown each record their
// own location: the bytes of the Markdown they come from, not the start
// of their paragraph.
func TestMarkdownInlineLocations(t *testing.T) {
	type want struct {
		kind gofastcore.Kind
		text string
		src  string // the Markdown at the block's Loc
	}
	for _, c := range []struct {
		name, md string
		want     []want
	}{
		{"image", "Some text.\n\n![Alt text](pic.png)\n",
			[]want{{gofastcore.KindImage, "Alt text", "![Alt text](pic.png)"}}},
		{"image in a paragraph", "Text ![Alt](a.png) after.\n",
			[]want{{gofastcore.KindImage, "Alt", "![Alt](a.png)"}}},
		{"link title", "A [link](http://x.com \"Title here\") here.\n",
			[]want{{gofastcore.KindNote, "Title here", "Title here"}}},
		{"image title", "![Alt](a.png 'Pic title')\n",
			[]want{{gofastcore.KindNote, "Pic title", "Pic title"}, {gofastcore.KindImage, "Alt", "![Alt](a.png 'Pic title')"}}},
		{"image in a link", "[![Badge](b.svg)](http://y)\n",
			[]want{{gofastcore.KindImage, "Badge", "![Badge](b.svg)"}}},
		{"reference title", "See [a][r] and ![i][r].\n\n[r]: http://x.com\n  (Ref title)\n",
			[]want{{gofastcore.KindNote, "Ref title", "Ref title"}, {gofastcore.KindNote, "Ref title", "Ref title"}, {gofastcore.KindImage, "i", "![i][r]"}}},
		{"raw html", "Text <span title=\"Tip\">tip</span> and <abbr title=\"Abbrev\">AB</abbr>.\n",
			[]want{{gofastcore.KindNote, "Tip", "Tip"}, {gofastcore.KindNote, "Abbrev", "Abbrev"}}},
		{"raw html on two lines in a quote", "> a <span\n> title=\"Two\">b</span>\n",
			[]want{{gofastcore.KindNote, "Two", "Two"}}},
		{"raw image", "Text <img src=\"x.png\" alt=\"Raw\"> more.\n",
			[]want{{gofastcore.KindImage, "Raw", "<img src=\"x.png\" alt=\"Raw\">"}}},
		{"lazy line in a quote", "> text\n![x](y.png) more\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"heading", "# A ![x](y.png)\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"setext heading after a definition", "[r]: /u\nTitle ![x](y.png)\n===\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"task item", "- [x] see ![x](y.png)\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"tab", "- a\n\n\t![x](y.png)\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"crlf", "a ![x](y.png)\r\nb ![z](w.png)\r\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}, {gofastcore.KindImage, "z", "![z](w.png)"}}},
		{"footnote", "Text[^1].\n\n[^1]: Note ![x](y.png).\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}}},
		{"table cells", "| a | b |\n|---|---|\n| ![x](y.png) | <span title=\"T\">t</span> |\n| p\\|q ![z](w.png) | c |\n",
			[]want{{gofastcore.KindImage, "x", "![x](y.png)"}, {gofastcore.KindNote, "T", "T"}, {gofastcore.KindImage, "z", "![z](w.png)"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := extractAs(t, "md", c.md, nil)
			var got []want
			for _, p := range doc.Parts {
				for _, b := range p.Blocks {
					if b.Kind != gofastcore.KindImage && b.Kind != gofastcore.KindNote {
						continue
					}
					src := "NOLOC"
					if l := b.Loc; l.Length > 0 && l.Offset+l.Length <= int64(len(c.md)) {
						src = c.md[l.Offset : l.Offset+l.Length]
					}
					got = append(got, want{b.Kind, b.Text, src})
				}
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("%d: got %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
	// The blocks around them keep their locations: the paragraph is all
	// of its Markdown.
	md := "# Title\n\nPara ![x](y.png) and [l](u \"T\").\n\n- item\n"
	doc := extractAs(t, "md", md, nil)
	var locs []string
	for _, b := range doc.Parts[0].Blocks {
		locs = append(locs, md[b.Loc.Offset:b.Loc.Offset+b.Loc.Length])
	}
	if got := strings.Join(locs, "|"); got != "# Title|Para ![x](y.png) and [l](u \"T\").|![x](y.png)|T|- item" {
		t.Errorf("locations %q", got)
	}
}
