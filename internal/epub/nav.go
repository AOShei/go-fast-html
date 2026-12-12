package epub

import (
	"context"
	"encoding/xml"
	"strings"

	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/xmldecl"
)

// Entry is one entry of the table of contents.
type Entry struct {
	Title string
	Level int
	// Path is the member the entry points to, without its fragment;
	// empty when it points nowhere in the archive.
	Path string
}

// Bounds of a table of contents.
const (
	// MaxEntries bounds the entries read; the rest are left out.
	MaxEntries = 100_000
	// MaxLevel bounds how deeply the lists of a navigation document are
	// read; lists nested deeper are left out.
	MaxLevel = 64
	// MaxTitle bounds the length of an entry's title; the rest is cut
	// off.
	MaxTitle = 4 << 10
)

// Cut reports the bounds of a table of contents that were reached.
type Cut struct {
	Entries bool // there were more than MaxEntries entries
	Deep    bool // lists were nested deeper than MaxLevel
	Titles  int  // titles longer than MaxTitle, which were cut there
}

// Page is one entry of a publication's page list: a page of the print
// edition, by its label, and where in the archive it begins.
type Page struct {
	// Label is the entry's text as written, cut at MaxTitle bytes, which
	// Long reports.
	Label string
	Long  bool
	// Path is the member the entry points to, without its fragment;
	// empty when it points nowhere in the archive. Fragment is the
	// fragment of its address as written, empty when it has none.
	Path, Fragment string
}

// Navigation is what a navigation document or an NCX gives: the table of
// contents, and the page list.
type Navigation struct {
	Entries []Entry
	Cut     Cut
	Pages   []Page
	// PagesCut: the page list has more than MaxEntries entries; the rest
	// were not read.
	PagesCut bool
	// Repair says what reading the document repaired, or could not read;
	// nil when there is nothing to say.
	Repair *XMLRepair
}

// fragment returns the fragment of an address, "" for none.
func fragment(ref string) string {
	_, f, _ := strings.Cut(strings.TrimSpace(ref), "#")
	return f
}

// NCX reads the table of contents of an EPUB 2 NCX document at ncxPath.
func NCX(ncxPath string, b []byte) ([]Entry, Cut) {
	n := ReadNCX(ncxPath, b)
	return n.Entries, n.Cut
}

// ReadNCX reads an EPUB 2 NCX document at ncxPath: its navMap, the table
// of contents, and its pageList, the page list.
func ReadNCX(ncxPath string, b []byte) (nv Navigation) {
	out := &nv.Entries
	cut := &nv.Cut
	var open []int // indexes in out of the navPoints open; -1 for one left out
	var page *Page // the pageTarget open
	d := decoder(ncxPath, b)
	defer func() {
		if r, ok := d.repair(); ok {
			nv.Repair = &r
		}
	}()
	inText := false
	var text []byte
	textCut := false
	for {
		tok, err := d.Token()
		if err != nil {
			d.done(err)
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "navPoint":
				if len(*out) >= MaxEntries {
					cut.Entries = true
					open = append(open, -1)
					continue
				}
				*out = append(*out, Entry{Level: len(open) + 1})
				open = append(open, len(*out)-1)
			case "pageTarget":
				if len(nv.Pages) >= MaxEntries {
					nv.PagesCut = true
					page = nil
					continue
				}
				nv.Pages = append(nv.Pages, Page{})
				page = &nv.Pages[len(nv.Pages)-1]
			case "text":
				inText = page != nil || len(open) > 0 && open[len(open)-1] >= 0
				text, textCut = text[:0], false
			case "content":
				src := attr(t, "src")
				switch {
				case page != nil:
					if page.Path == "" {
						page.Path, _ = Resolve(ncxPath, src)
						page.Fragment = fragment(src)
					}
				case len(open) > 0 && open[len(open)-1] >= 0:
					e := &(*out)[open[len(open)-1]]
					if e.Path == "" {
						e.Path, _ = Resolve(ncxPath, src)
					}
				}
			}
		case xml.CharData:
			if inText {
				var c bool
				text, c = appendCapped(text, t, MaxTitle)
				textCut = textCut || c
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "text":
				switch {
				case !inText:
				case page != nil:
					if page.Label == "" {
						page.Label, page.Long = string(text), textCut
					}
				default:
					e := &(*out)[open[len(open)-1]]
					if e.Title == "" {
						e.Title = string(text)
						if textCut {
							cut.Titles++
						}
					}
				}
				inText = false
			case "navPoint":
				if len(open) > 0 {
					open = open[:len(open)-1]
				}
			case "pageTarget":
				page = nil
			}
		}
	}
	return nv
}

// Nav reads the table of contents of an EPUB 3 navigation document at
// navPath: the nav element whose epub:type includes "toc".
func Nav(ctx context.Context, navPath string, b []byte) ([]Entry, Cut) {
	n := ReadNav(ctx, navPath, b)
	return n.Entries, n.Cut
}

// ReadNav reads an EPUB 3 navigation document at navPath: the table of
// contents, from the nav element whose epub:type includes "toc", and the
// page list, from the one whose epub:type includes "page-list". The
// document is decoded as XML is (xmldecl), what is not valid in its
// encoding read as U+FFFD.
func ReadNav(ctx context.Context, navPath string, b []byte) Navigation {
	var nv Navigation
	t := xmldecl.Decode(b, false)
	if t.Invalid > 0 || t.Unsupported != "" {
		nv.Repair = &XMLRepair{Member: navPath, Enc: t.Enc, Invalid: t.Invalid, Unsupported: t.Unsupported}
	}
	d, err := dom.Parse(ctx, t.B, dom.Options{XHTML: true})
	if err != nil {
		return nv
	}
	navOf := func(typ string) *dom.Node {
		return find(d.Root, func(n *dom.Node) bool {
			if n.Name != "nav" {
				return false
			}
			v, _ := n.Attr("epub:type")
			for _, f := range strings.Fields(v) {
				if f == typ {
					return true
				}
			}
			return false
		})
	}
	if nav := navOf("toc"); nav != nil {
		nv.Entries, nv.Cut = toc(nav, navPath)
	}
	if nav := navOf("page-list"); nav != nil {
		nv.Pages, nv.PagesCut = pageList(nav, navPath)
	}
	return nv
}

// pageList reads the entries of a page-list nav element, in their order,
// nested lists included: each item's first a or span gives a page's
// label and where it begins. It reports whether there were more than
// MaxEntries, which are left out.
func pageList(nav *dom.Node, navPath string) ([]Page, bool) {
	var out []Page
	full := false
	var list func(ol *dom.Node, level int)
	list = func(ol *dom.Node, level int) {
		for li := ol.FirstChild; li != nil && !full; li = li.Next {
			if li.Type != dom.ElementNode || li.Name != "li" {
				continue
			}
			taken := false
			for c := li.FirstChild; c != nil && !full; c = c.Next {
				switch {
				case c.Type != dom.ElementNode:
				case (c.Name == "a" || c.Name == "span") && !taken:
					taken = true
					if len(out) >= MaxEntries {
						full = true
						return
					}
					var p Page
					p.Label, p.Long = text(c)
					if href, ok := c.Attr("href"); ok {
						p.Path, _ = Resolve(navPath, href)
						p.Fragment = fragment(href)
					}
					out = append(out, p)
				case (c.Name == "ol" || c.Name == "ul") && level < MaxLevel:
					list(c, level+1)
				}
			}
		}
	}
	if ol := find(nav, func(n *dom.Node) bool { return n.Name == "ol" || n.Name == "ul" }); ol != nil {
		list(ol, 1)
	}
	return out, full
}

// toc reads the entries of a toc nav element.
func toc(nav *dom.Node, navPath string) ([]Entry, Cut) {
	var cut Cut
	var out []Entry
	var list func(ol *dom.Node, level int)
	list = func(ol *dom.Node, level int) {
		for li := ol.FirstChild; li != nil && !cut.Entries; li = li.Next {
			if li.Type != dom.ElementNode || li.Name != "li" {
				continue
			}
			if len(out) >= MaxEntries {
				cut.Entries = true
				return
			}
			var sub *dom.Node
			e := Entry{Level: level}
			for c := li.FirstChild; c != nil; c = c.Next {
				switch {
				case c.Type != dom.ElementNode:
				case (c.Name == "a" || c.Name == "span") && e.Title == "":
					var titleCut bool
					e.Title, titleCut = text(c)
					if titleCut {
						cut.Titles++
					}
					if href, ok := c.Attr("href"); ok {
						e.Path, _ = Resolve(navPath, href)
					}
				case c.Name == "ol" || c.Name == "ul":
					sub = c
				}
			}
			out = append(out, e)
			if sub != nil {
				if level < MaxLevel {
					list(sub, level+1)
				} else if hasItem(sub) {
					cut.Deep = true
				}
			}
		}
	}
	if ol := find(nav, func(n *dom.Node) bool { return n.Name == "ol" || n.Name == "ul" }); ol != nil {
		list(ol, 1)
	}
	return out, cut
}

func hasItem(ol *dom.Node) bool {
	for li := ol.FirstChild; li != nil; li = li.Next {
		if li.Type == dom.ElementNode && li.Name == "li" {
			return true
		}
	}
	return false
}

func find(n *dom.Node, match func(*dom.Node) bool) *dom.Node {
	for c := n.FirstChild; c != nil; c = c.Next {
		if c.Type != dom.ElementNode {
			continue
		}
		if match(c) {
			return c
		}
		if f := find(c, match); f != nil {
			return f
		}
	}
	return nil
}

// text returns the text of n, cut at MaxTitle bytes, and whether it was
// cut.
func text(n *dom.Node) (string, bool) {
	var b []byte
	cut := false
	var walk func(*dom.Node)
	walk = func(p *dom.Node) {
		for c := p.FirstChild; c != nil && !cut; c = c.Next {
			if c.Type == dom.TextNode {
				b, cut = appendCapped(b, []byte(c.Text), MaxTitle)
			} else if c.Type == dom.ElementNode {
				walk(c)
			}
		}
	}
	walk(n)
	return string(b), cut
}
