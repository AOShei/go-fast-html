package gofasthtml

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestNestedStyleOneSpan checks that an element nested in elements that
// already give its text its style opens no span of its own: spans grow
// with the text, not with the elements around it.
func TestNestedStyleOneSpan(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<p><b><b><b>x</b></b></b></p>", "[0,1 bold]"},
		{"<p><b>a<strong>b</strong>c</b></p>", "[0,3 bold]"},
		{"<p><b><i><b>x</b></i></b></p>", "[0,1 bold] [0,1 italic]"},
		{"<p><b>a<i>b</i></b></p>", "[0,2 bold] [1,2 italic]"},
		{"<p><b><i>a<b>b</b></i>c</b></p>", "[0,2 italic] [0,3 bold]"},
		{"<p><b><a href=u><b>x</b></a></b></p>", "[0,1 bold] [0,1 u]"},
		{"<p id=p><b><span id=s><b>x</b></span></b></p>", "[0,1 #s] [0,1 bold]"},
	} {
		doc := extract(t, c.in, &gofastcore.Options{Spans: true})
		var got []string
		for _, s := range doc.Parts[0].Blocks[0].Spans {
			v := s.Style.String() + s.Href
			if s.Anchor != "" {
				v = "#" + s.Anchor
			}
			got = append(got, fmt.Sprintf("[%d,%d %s]", s.Start, s.End, v))
		}
		sort.Strings(got)
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: %s, want %s", c.in, g, c.want)
		}
	}
	// Elements nested deep, each with the style of those around it, make
	// one span.
	const n = 400
	in := strings.Repeat("<b><i>", n) + "x" + strings.Repeat("</i></b>", n)
	doc := extract(t, in, &gofastcore.Options{Spans: true})
	if s := doc.Parts[0].Blocks[0].Spans; len(s) != 2 {
		t.Errorf("%d nested elements: %d spans", 2*n, len(s))
	}
}

// TestSpansCostText checks that each span takes CellCost from the text
// budget, as a table cell does.
func TestSpansCostText(t *testing.T) {
	const n = 1000
	in := "<p>" + strings.Repeat("<b>x</b>y", n) + "</p>"
	// The text and the block fit; with the spans they do not.
	limit := int64(gofastcore.BlockCost + 2*n + n*gofastcore.CellCost/2)
	opts := &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}}
	doc := extract(t, in, opts)
	cut := false
	for _, w := range doc.Parts[0].Warnings {
		cut = cut || w.Code == gofastcore.WarnLimitExceeded
	}
	if !cut {
		t.Errorf("%d spans in a budget of %d bytes: not cut", n, limit)
	}
	opts.Spans = false
	doc = extract(t, in, opts)
	if len(doc.Parts[0].Warnings) > 0 {
		t.Errorf("without spans: %v", doc.Parts[0].Warnings)
	}
}
