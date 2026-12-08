package gofasthtml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// noteBlocks gives each block as kind[marker]:text.
func noteBlocks(doc *gofastcore.Document) string {
	var out []string
	for _, b := range doc.Parts[0].Blocks {
		s := b.Kind.String()
		if b.Marker != "" {
			s += "[" + b.Marker + "]"
		}
		out = append(out, s+":"+b.Text)
	}
	return strings.Join(out, "|")
}

// TestFootnotes: footnotes the page declares (EPUB's epub:type footnote,
// endnote, rearnote; DPUB-ARIA's doc-footnote, doc-endnote) are footnote
// blocks, their paragraphs a line each; one a declared note reference
// points to has the reference's text as Marker and follows the block the
// reference stands in (core's rule 9); one no reference points to stays
// where it is.
func TestFootnotes(t *testing.T) {
	src := `<p>A note<a epub:type="noteref" href="#n1">1</a> and another<a role="doc-noteref" href="#n2">*</a>.</p>` +
		`<p>Second.</p>` +
		`<aside epub:type="footnote" id="n1"><p>The first note.</p><p>Its second paragraph.</p></aside>` +
		`<div role="doc-endnote" id="n2">Endnote <em>text</em>.</div>` +
		`<aside epub:type="rearnote" id="n3"><p>Not referred to.</p></aside>`
	want := "paragraph:A note1 and another*.|footnote[1]:The first note.\nIts second paragraph.|footnote[*]:Endnote text.|paragraph:Second.|footnote:Not referred to."
	if got := noteBlocks(extract(t, src, nil)); got != want {
		t.Errorf("html\n got %q\nwant %q", got, want)
	}
}

// TestGFMFootnotes: Markdown's footnotes (GFM, [^label] and
// "[^label]: text") are footnote blocks, numbered in the order of their
// first references as GFM numbers them, each after the paragraph that
// first refers to it, located at its definition; a definition nothing
// refers to is kept, at the end.
func TestGFMFootnotes(t *testing.T) {
	src := "Text with a note[^a] and another[^b].\n\nSecond paragraph[^a].\n\n[^b]: The b note,\n    continued.\n\n    Its second paragraph.\n[^a]: The a note.\n[^z]: Never referred to.\n\nAfter.\n"
	doc := extractAs(t, "md", src, nil)
	want := "paragraph:Text with a note1 and another2.|footnote[1]:The a note.|footnote[2]:The b note, continued.\nIts second paragraph.|paragraph:Second paragraph1.|paragraph:After.|footnote:Never referred to."
	if got := noteBlocks(doc); got != want {
		t.Errorf("md\n got %q\nwant %q", got, want)
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindFootnote && !strings.HasPrefix(src[b.Loc.Offset:], "[^") {
			t.Errorf("footnote %q located at %q", b.Text, src[b.Loc.Offset:b.Loc.Offset+b.Loc.Length])
		}
	}
	// Without a definition, [^x] is text.
	if got := noteBlocks(extractAs(t, "md", "A [^x] b.\n", nil)); got != "paragraph:A [^x] b." {
		t.Errorf("no definition: %q", got)
	}
}

// TestMathML: a MathML formula with a TeX annotation gives its TeX: a
// formula block (notation latex) when displayed as a block, its TeX in
// the line otherwise; one without is read as plain text where it stands
// and counted in input.unread_content, worded as go-fast-xml words it.
func TestMathML(t *testing.T) {
	ann := `<semantics><mrow><msup><mi>x</mi><mn>2</mn></msup></mrow><annotation encoding="application/x-tex">x^{2}</annotation></semantics>`
	src := `<p>Inline <math>` + ann + `</math> here.</p><math display="block">` + ann + `</math>` +
		`<p>Bare <math><msup><mi>y</mi><mn>3</mn></msup></math>.</p>`
	doc := extract(t, src, nil)
	if got := noteBlocks(doc); got != "paragraph:Inline x^{2} here.|formula:x^{2}|paragraph:Bare y3." {
		t.Errorf("blocks %q", got)
	}
	if b := doc.Parts[0].Blocks[1]; b.Attrs[gofastcore.AttrNotation] != gofastcore.NotationLaTeX {
		t.Errorf("formula attrs %v", b.Attrs)
	}
	var got []string
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnInputUnreadContent {
			got = append(got, w.Severity.String()+": "+w.Message)
		}
	}
	if len(got) != 1 || got[0] != "warning: 1 MathML formula (its text kept as plain text)" {
		t.Errorf("unread content: %q", got)
	}
}
