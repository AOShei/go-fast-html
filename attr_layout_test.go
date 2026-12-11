package gofasthtml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestAttrNoteRepeatsLaidOutText checks that a label that repeats its
// element's text gives no note however the page lays that text out: line
// ends (CRLF, as a quoted-printable MHTML page keeps them, or LF) and
// indentation are white space, counted once a run.
func TestAttrNoteRepeatsLaidOutText(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		pad := nl + strings.Repeat(" ", 40)
		in := `<p>x</p><svg role="img" aria-label="GOV.UK">` + pad + `<title>GOV.UK</title>` + pad + `<g>` + pad + `<circle r="1"></circle>` + pad + `</g>` + pad + `</svg>`
		in += `<p><span aria-label="Hi">` + strings.Repeat(nl+"  ", 30) + `Hi` + strings.Repeat(nl+"  ", 30) + `</span></p>`
		doc := extract(t, in, nil)
		for _, b := range doc.Parts[0].Blocks {
			if b.Kind == gofastcore.KindNote {
				t.Errorf("%q: note %q repeats its element's text", nl, b.Text)
			}
		}
	}
}

// TestCRLFBlankText checks that white space with CR line ends is white
// space: a block's page label is that of its first text, not of the line
// end before it.
func TestCRLFBlankText(t *testing.T) {
	var labels []string
	for _, nl := range []string{"\n", "\r\n", "\r"} {
		in := `<div><span role="doc-pagebreak" aria-label="1"></span>a</div><div>` + nl + `<span role="doc-pagebreak" aria-label="2"></span>b` + nl + `</div>`
		doc := extract(t, in, nil)
		var got []string
		for _, b := range doc.Parts[0].Blocks {
			got = append(got, b.Text+"@"+b.Loc.PageLabel)
		}
		labels = append(labels, strings.Join(got, " "))
	}
	if labels[0] != "a@1 b@2" || labels[1] != labels[0] || labels[2] != labels[0] {
		t.Errorf("page labels with LF, CRLF, CR: %q", labels)
	}
}
