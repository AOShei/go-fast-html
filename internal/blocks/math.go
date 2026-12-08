package blocks

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// math reads a MathML formula. With a TeX annotation (<annotation
// encoding="application/x-tex">, as Wikipedia and many converters write
// it), that is its text: a formula displayed as a block
// (display="block") is a formula block, notation latex, and one in the
// flow of a line gives its TeX there. Without one, its text is read as
// plain text where it stands, as before, and it is counted: the
// structure of the formula (exponents, fractions) is not in it.
func (w *walker) math(n *dom.Node) {
	tex := texAnnotation(n)
	if tex == "" {
		w.res.MathML++
		w.inline(n, 0)
		return
	}
	if d, _ := n.Attr("display"); strings.EqualFold(strings.TrimSpace(d), "block") && w.cell == 0 {
		w.hardFlush()
		w.emit(gofastcore.Block{Kind: gofastcore.KindFormula, Text: w.prose(tex, false), Display: n.Display,
			Attrs: map[string]string{gofastcore.AttrNotation: gofastcore.NotationLaTeX},
			Loc:   w.loc(n.Start, n.End, w.anchorOf(n))})
		w.emitPending()
		return
	}
	w.buf.add(tex, dom.Normal, n.Display, false)
	w.buf.cover(n.Start, n.End)
}

// texAnnotation returns the TeX of a MathML formula's annotation, white
// space trimmed; "" when it has none.
func texAnnotation(n *dom.Node) string {
	var found string
	var walk func(*dom.Node) bool
	walk = func(p *dom.Node) bool {
		for c := p.FirstChild; c != nil; c = c.Next {
			if c.Type != dom.ElementNode {
				continue
			}
			if c.Name == "annotation" {
				enc, _ := c.Attr("encoding")
				switch strings.ToLower(strings.TrimSpace(enc)) {
				case "application/x-tex", "application/x-latex", "tex", "latex":
					found = strings.TrimSpace(string(textOf(c)))
					return found != ""
				}
				continue
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(n)
	return found
}
