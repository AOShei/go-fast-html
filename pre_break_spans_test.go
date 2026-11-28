package gofasthtml

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	gofastcore "github.com/AOShei/go-fast-core"
)

// A line break takes the white space before it off the text. Under CSS
// white-space pre or pre-wrap that white space is in the text when an
// inline element opens after it; the element's text then starts where
// the break leaves the text, not past it. (go-fast-xml found the same
// bug in its own builder; see XML_TO_CORE_V0_1_18.md.)
func TestSpanStartAfterBreakTakesSpaces(t *testing.T) {
	e := string(rune(0xE9))
	cases := []struct {
		src, text string
		spans     []gofastcore.Span
	}{
		// The start was 3, inside the e-acute at 2.
		{`<p style="white-space:pre">a  <b><br>` + e + `x</b> y</p>`, "a\n" + e + "x y",
			[]gofastcore.Span{{Start: 2, End: 5, Style: gofastcore.StyleBold}}},
		// The start was 4, on a character boundary: one character short.
		{`<p style="white-space:pre-wrap">a   <a href="u"><br>` + e + e + e + `</a></p>`, "a\n" + e + e + e,
			[]gofastcore.Span{{Start: 2, End: 8, Href: "u"}}},
		// Spaces inside the element are taken by the break; a span
		// starts after a line break that leads it.
		{`<p style="white-space:pre">a<b>  <br>c</b></p>`, "a\nc",
			[]gofastcore.Span{{Start: 2, End: 3, Style: gofastcore.StyleBold}}},
		// White space collapsed as usual: unchanged.
		{`<p>a  <b><br>` + e + `x</b></p>`, "a\n" + e + "x",
			[]gofastcore.Span{{Start: 2, End: 5, Style: gofastcore.StyleBold}}},
	}
	for _, c := range cases {
		doc := extract(t, c.src, &gofastcore.Options{Spans: true})
		if err := doc.Validate(); err != nil {
			t.Errorf("%q: %v", c.src, err)
		}
		var blocks []gofastcore.Block
		for _, p := range doc.Parts {
			blocks = append(blocks, p.Blocks...)
		}
		if len(blocks) != 1 || blocks[0].Text != c.text || !spansEqual(blocks[0].Spans, c.spans) {
			t.Errorf("%q:\n got %+v\nwant %q %+v", c.src, blocks, c.text, c.spans)
		}
	}
}

func spansEqual(a, b []gofastcore.Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Random paragraphs in each white-space mode, with spaces, line breaks
// and characters of one to four bytes around and inside one bold
// element: the document is valid (no span splits a character), and the
// bold span covers exactly the element's letters, which no other text
// has.
func TestSpanStartAfterBreakRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	outside := []string{"a", " ", "  ", "<br>", string(rune(0xE9)), string(rune(0x20AC))}
	inside := []string{"X", " ", "<br>", string(rune(0xC9)), string(rune(0x1F600))}
	modes := []string{"normal", "pre", "pre-wrap", "pre-line"}
	piece := func(set []string, n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(set[r.IntN(len(set))])
		}
		return b.String()
	}
	for i := range 3000 {
		in := piece(inside, 1+r.IntN(6))
		src := `<p style="white-space:` + modes[i%len(modes)] + `">a` + piece(outside, r.IntN(6)) + `<b>` + in + `</b>` + piece(outside, r.IntN(6)) + `a</p>`
		doc := extract(t, src, &gofastcore.Options{Spans: true})
		if err := doc.Validate(); err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		letters := strings.Map(func(c rune) rune {
			if c == 'X' || c == 0xC9 || c == 0x1F600 {
				return c
			}
			return -1
		}, strings.ReplaceAll(in, "<br>", ""))
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				var got string
				for _, s := range b.Spans {
					if s.Style == gofastcore.StyleBold {
						got += b.Text[s.Start:s.End]
					}
				}
				// The span holds all the element's letters and nothing
				// else that is not white space.
				kept := strings.Map(func(c rune) rune {
					if c == ' ' || c == '\n' || c == '\t' {
						return -1
					}
					return c
				}, got)
				if kept != letters || !utf8.ValidString(got) {
					t.Fatalf("%q: text %q, bold %q, want the letters %q", src, b.Text, got, letters)
				}
			}
		}
	}
}
