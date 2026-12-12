package blocks

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"strings"
)

// The note an attribute's text becomes says so in Attrs: type
// "attribute" (core's NoteAttribute), and the attribute's name under
// "attribute".
const (
	NoteAttribute = gofastcore.NoteAttribute
	AttrAttribute = "attribute"
	// AttrChecked is set on a list item that begins with a checkbox (a
	// task-list item): "true" when checked, "false" when not.
	AttrChecked = "checked"
)

// textAttr reports the attributes whose text a page keeps without drawing
// it in the flow of the page: what assistive technology reads
// (aria-label, aria-description, aria-roledescription, aria-placeholder),
// tooltips (title), the hint of an empty field (placeholder), and the alt
// text of an image map's area.
func textAttr(attr, element string) bool {
	switch attr {
	case "aria-label", "aria-description", "aria-roledescription", "aria-placeholder", "title", "placeholder":
		return true
	case "alt":
		return element == "area"
	}
	return false
}

// attrNotes emits a note for each attribute of n whose text the page
// keeps and does not draw (above), at n's place, with no display reason:
// the page declares nothing about its display. The notes of an image
// map's area with an address have it as a link span over their whole
// text, with Config.Spans; an area with an address and no text has no
// note, and its address is not given. A value that only repeats
// the element's own text, or an image's alt text, is left out, since that
// text is extracted already. Elements that aria-labelledby or
// aria-describedby point to are not resolved: they are read where they
// stand. A value that is the page label of a page-break marker (label)
// is left out, since it is the blocks' Loc.PageLabel.
func (w *walker) attrNotes(n *dom.Node, label string) {
	if w.inHead {
		return
	}
	// An image map's area links somewhere: its notes carry the address
	// as a link span over their text, as a link over text does.
	var link string
	if n.NS == dom.HTML && n.Name == "area" {
		if href, ok := n.Attr("href"); ok {
			if href = strings.TrimSpace(href); href != "" && w.cfg.Spans {
				link = cleanRef(href)
			}
		}
	}
	var seen []string
	for _, a := range n.Attrs {
		if !textAttr(a.Name, n.Name) {
			continue
		}
		v, ctl := cleanProse(a.Value, true)
		if v == "" || v == label || contains(seen, v) {
			continue
		}
		seen = append(seen, v)
		if own, ok := elementText(n, len(v)); ok && own == v {
			continue
		}
		if n.Name == "img" {
			if alt, ok := n.Attr("alt"); ok {
				if a, _ := cleanProse(alt, true); a == v {
					continue
				}
			}
		}
		w.res.Controls += ctl
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: v,
			Attrs: map[string]string{gofastcore.AttrNoteType: NoteAttribute, AttrAttribute: strings.Clone(a.Name)},
			Loc:   w.loc(a.ValStart, a.ValEnd, w.anchorOf(n))}
		if link != "" {
			b.Spans = []gofastcore.Span{{Start: 0, End: len(v), Href: link}}
		}
		w.later(b)
	}
}

// isSpaceByte reports ASCII white space as HTML has it.
func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// elementText returns the text under n, white space collapsed. It keeps no
// more than a few times limit bytes, white space counted once a run, and
// reads no more than some sixty times that; it reports false when there
// was more: the text is then longer than a value of limit bytes and
// cannot equal it.
func elementText(n *dom.Node, limit int) (string, bool) {
	max := 4*limit + 64
	var out []byte
	over, read := false, 0
	var walk func(*dom.Node)
	walk = func(p *dom.Node) {
		for c := p.FirstChild; c != nil && !over; c = c.Next {
			switch {
			case c.Type == dom.TextNode:
				// White space counts once a run, as it is read: how
				// the page lays out its source (CRLF or LF line ends,
				// indentation) does not decide whether the text is
				// short enough to compare.
				if read += len(c.Text); read > 64*max {
					over = true // bounded work, as on text
					return
				}
				for i := 0; i < len(c.Text); i++ {
					b := c.Text[i]
					if isSpaceByte(b) {
						if len(out) > 0 && out[len(out)-1] == ' ' {
							continue
						}
						b = ' '
					}
					if len(out) >= max {
						over = true
						return
					}
					out = append(out, b)
				}
			case c.Type == dom.ElementNode:
				if len(out) == 0 || out[len(out)-1] != ' ' {
					out = append(out, ' ')
				}
				walk(c)
			}
		}
	}
	walk(n)
	if over {
		return "", false
	}
	t, _ := cleanProse(string(out), true)
	return t, true
}
