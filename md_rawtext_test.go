package gofasthtml

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/md"
)

// fullHTML is the HTML the Markdown src becomes with the values it gives
// apart (md.HTML.Values) written in, escaped, as a renderer writing them
// at each use does.
func fullHTML(t *testing.T, src string) string {
	t.Helper()
	d, err := md.Parse(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	h := d.Render(1 << 30)
	var b strings.Builder
	last := 0
	for _, v := range h.Values {
		b.Write(h.B[last:v.At])
		b.WriteString(strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(v.Value))
		last = v.At + 1
	}
	b.Write(h.B[last:])
	return b.String()
}

// textsOf is the blocks of doc as JSON, with no locations.
func textsOf(t *testing.T, doc *gofastcore.Document) string {
	t.Helper()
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

// TestMarkdownReferenceInRawText checks that a reference link inside an
// element whose content HTML reads as text, not markup (raw HTML left
// open before it), reads as the HTML written in full: its destination
// and title are in that text.
func TestMarkdownReferenceInRawText(t *testing.T) {
	const def = "\n\n[a]: /d?x=1&y=\"2\" \"T <&> 'q'\"\n"
	for _, src := range []string{
		"x <textarea> [a] y</textarea>" + def,
		"x <textarea> [one][a] ![two][a] y" + def,
		"x <title> [a] y" + def,
		"x <script> [a] </script> y" + def,
		"x <style> [a] </style> y" + def,
		"x <xmp> [a] </xmp> y" + def,
		"<textarea>\nx\n</textarea>\n\npara [a]" + def,
		"x <noembed> [a]" + def,
		"x <plaintext> [a] y" + def,
	} {
		opts := &gofastcore.Options{Spans: true}
		got := textsOf(t, extractAs(t, "md", src, opts))
		want := textsOf(t, extractAs(t, "html", fullHTML(t, src), opts))
		if got != want {
			t.Errorf("%q:\n got %s\nwant %s", src, got, want)
		}
		if strings.Contains(got, `href=\"-\"`) || strings.Contains(got, `href=\u0026quot;-`) {
			t.Errorf("%q: a mark left in the text: %s", src, got)
		}
	}
}

// TestMarkdownReferenceInRawTextBudget checks that the destinations
// written into such text take from the text budget: a definition used
// many times in a script left open is cut off at the limit, with
// limit.exceeded, and the HTML stays as long as before.
func TestMarkdownReferenceInRawTextBudget(t *testing.T) {
	dest := "/" + strings.Repeat("d", 1000)
	const uses = 2000
	src := "x <script> " + strings.Repeat("[a] ", uses) + "\n\n[a]: " + dest + "\n"
	limit := int64(256 << 10) // a tenth of what the uses would write
	doc := extractAs(t, "md", src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: limit}})
	cut := false
	for _, w := range doc.Parts[0].Warnings {
		cut = cut || w.Code == gofastcore.WarnLimitExceeded
	}
	if !cut {
		t.Errorf("%d uses of %d bytes in a budget of %d: no limit.exceeded", uses, len(dest), limit)
	}
	var text int
	for _, b := range doc.Parts[0].Blocks {
		text += len(b.Text)
	}
	if int64(text) > limit {
		t.Errorf("%d bytes of text kept under a limit of %d", text, limit)
	}
}
