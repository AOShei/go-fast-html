package gofasthtml

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// pagesOPF is the package document of the page-label tests: a navigation
// document, an NCX, and two chapters.
const pagesOPF = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="uid">x</dc:identifier><dc:title>Paged</dc:title></metadata>
<manifest>
  <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
  <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
  <item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
  <item id="c2" href="c2.xhtml" media-type="application/xhtml+xml"/>
</manifest>
<spine toc="ncx"><itemref idref="c1"/><itemref idref="c2"/></spine>
</package>`

// pagesEPUB builds an EPUB of pagesOPF: nav is the body of the navigation
// document, after its table of contents; ncx the NCX after its navMap.
func pagesEPUB(t testing.TB, nav, ncx, c1, c2 string) []byte {
	return buildEPUB(t,
		"META-INF/container.xml", container,
		"OEBPS/content.opf", pagesOPF,
		"OEBPS/nav.xhtml", `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body>
<nav epub:type="toc"><ol><li><a href="c1.xhtml">One</a></li><li><a href="c2.xhtml">Two</a></li></ol></nav>`+nav+`</body></html>`,
		"OEBPS/toc.ncx", `<ncx><navMap><navPoint><navLabel><text>One</text></navLabel><content src="c1.xhtml"/></navPoint></navMap>`+ncx+`</ncx>`,
		"OEBPS/c1.xhtml", `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body>`+c1+`</body></html>`,
		"OEBPS/c2.xhtml", `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body>`+c2+`</body></html>`,
	)
}

// pageLabels gives each block of the chapters as "text@label".
func pageLabels(doc *gofastcore.Document) [][]string {
	var out [][]string
	for _, p := range doc.Parts {
		if p.Kind != gofastcore.PartChapter {
			continue
		}
		var bs []string
		for _, b := range p.Blocks {
			bs = append(bs, b.Text+"@"+b.Loc.PageLabel)
		}
		out = append(out, bs)
	}
	return out
}

func checkPageLabels(t *testing.T, doc *gofastcore.Document, want ...[]string) {
	t.Helper()
	got := pageLabels(doc)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("blocks@labels:\n got %q\nwant %q", got, want)
	}
}

// An EPUB 3 page list and the markers it targets: each block carries the
// label of the page it begins on, the markers' titles are no notes, and
// the pages before the first marker of a chapter have no label.
func TestEPUBPageList(t *testing.T) {
	nav := `<nav epub:type="page-list"><ol>
<li><a href="c1.xhtml#pxi">xi</a></li><li><a href="c1.xhtml#pxii">xii</a></li><li><a href="c2.xhtml#p1">1</a></li></ol></nav>`
	c1 := `<p>Before.</p><span epub:type="pagebreak" id="pxi" title="xi"/><h1>Preface</h1><p>On xi.</p>
<div epub:type="pagebreak" role="doc-pagebreak" id="pxii" title="xii" aria-label="xii"></div><p>On xii.</p>`
	c2 := `<p>Title page.</p><p><span epub:type="pagebreak" id="p1" title="1"/>Chapter text.</p>`
	doc := extractEPUB(t, pagesEPUB(t, nav, "", c1, c2), nil)
	checkPageLabels(t, doc,
		[]string{"Before.@", "Preface@xi", "On xi.@xi", "On xii.@xii"},
		[]string{"Title page.@", "Chapter text.@1"})
}

// An EPUB 2 NCX's pageList, targeting elements that are no markers: their
// text stays, and the blocks from there on carry the list's labels. A
// navigation document without a page list leaves it to the NCX.
func TestEPUBNCXPageList(t *testing.T) {
	ncx := `<pageList><pageTarget type="front" value="3"><navLabel><text>iii</text></navLabel><content src="c1.xhtml#page_iii"/></pageTarget>
<pageTarget type="normal" value="1"><navLabel><text>1</text></navLabel><content src="c1.xhtml#page_1"/></pageTarget>
<pageTarget type="normal" value="2"><navLabel><text>2</text></navLabel><content src="c2.xhtml"/></pageTarget></pageList>`
	c1 := `<p>Cover.</p><p id="page_iii">Contents.</p><p>More contents.</p><a id="page_1"/><p>Chapter.</p>`
	c2 := `<p>Next chapter.</p>`
	doc := extractEPUB(t, pagesEPUB(t, "", ncx, c1, c2), nil)
	checkPageLabels(t, doc,
		[]string{"Cover.@", "Contents.@iii", "More contents.@iii", "Chapter.@1"},
		[]string{"Next chapter.@2"})
}

// Markers with no page list: the label is the title, else the
// aria-label, else the text; a marker that gives none begins a page with
// no label, which is never numbered.
func TestEPUBPageBreakMarkers(t *testing.T) {
	c1 := `<p>Start.</p><span epub:type="pagebreak" title="IV"/><p>Four.</p>
<span role="doc-pagebreak" aria-label="V"/><p>Five.</p>
<span epub:type="pagebreak">VI</span><p>Six.</p>
<span epub:type="pagebreak"/><p>Unlabelled.</p>`
	doc := extractEPUB(t, pagesEPUB(t, "", "", c1, "<p>Two.</p>"), nil)
	checkPageLabels(t, doc,
		[]string{"Start.@", "Four.@IV", "Five.@V", "Six.@VI", "Unlabelled.@"},
		[]string{"Two.@"})
	if hasNotes(doc) {
		t.Errorf("a marker's label is a note: %+v", doc.Parts[0].Blocks)
	}
}

// A marker inside a paragraph: the paragraph is on the page it begins on,
// and its text has no trace of the marker; what follows is on the new
// page. A marker before the first text of a paragraph puts it on the new
// page.
func TestEPUBPageBreakInParagraph(t *testing.T) {
	c1 := `<span epub:type="pagebreak" title="12"/><p>The end of a sentence on twelve and <span epub:type="pagebreak" id="p13" title="13">13</span>its rest on thirteen.</p>
<p>Next paragraph.</p><p><span epub:type="pagebreak" title="14"/> Starts fourteen.</p><ul><li>Item.</li></ul>`
	doc := extractEPUB(t, pagesEPUB(t, "", "", c1, "<p>Two.</p>"), nil)
	checkPageLabels(t, doc,
		[]string{"The end of a sentence on twelve and its rest on thirteen.@12", "Next paragraph.@13", "Starts fourteen.@14", "Item.@14"},
		[]string{"Two.@"})
	// The marker's id is still read: the paragraph, which has none of its
	// own, has it as its anchor, as with any element in it.
	if b := doc.Parts[0].Blocks[0]; b.Loc.Anchor != "p13" {
		t.Errorf("anchor %q", b.Loc.Anchor)
	}
}

// A marker's text that is not its label is text the page shows: it
// stays, and so does an attribute that is not the label.
func TestEPUBPageBreakOtherText(t *testing.T) {
	c1 := `<p>A <span epub:type="pagebreak" title="5" aria-label="Page 5">[p. 5]</span> B</p><p>C</p>`
	doc := extractEPUB(t, pagesEPUB(t, "", "", c1, "<p>Two.</p>"), nil)
	bs := doc.Parts[0].Blocks
	var texts []string
	for _, b := range bs {
		texts = append(texts, b.Text+"@"+b.Loc.PageLabel)
	}
	want := []string{"A [p. 5] B@", "Page 5@5", "C@5"}
	if fmt.Sprint(texts) != fmt.Sprint(want) {
		t.Errorf("got %q, want %q", texts, want)
	}
}

// A label longer than the bound is not used: the page has none, and the
// limit says so; the marker's text stays.
func TestEPUBPageLabelTooLong(t *testing.T) {
	long := strings.Repeat("x", 300)
	nav := `<nav epub:type="page-list"><ol><li><a href="c2.xhtml#q">` + long + `</a></li></ol></nav>`
	c1 := `<span epub:type="pagebreak" title="1"/><p>One.</p><span epub:type="pagebreak" title="` + long + `"/><p>Long.</p>`
	c2 := `<p>Before.</p><a id="q"/><p>After.</p>`
	doc := extractEPUB(t, pagesEPUB(t, nav, "", c1, c2), nil)
	checkPageLabels(t, doc,
		[]string{"One.@1", long + "@", "Long.@"},
		[]string{"Before.@", "After.@"})
	if !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) || !warned(doc.Warnings, gofastcore.WarnLimitExceeded) {
		t.Errorf("no limit.exceeded: %+v / %+v", doc.Parts[0].Warnings, doc.Warnings)
	}
}

// A page-break marker in an HTML page is read as in an EPUB.
func TestHTMLPageBreak(t *testing.T) {
	doc := extractAs(t, "html", `<p>One.</p><span role="doc-pagebreak" aria-label="7"></span><p>Two.</p>`, nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		got = append(got, b.Text+"@"+b.Loc.PageLabel)
	}
	if fmt.Sprint(got) != fmt.Sprint([]string{"One.@", "Two.@7"}) {
		t.Errorf("got %q", got)
	}
}

func hasNotes(doc *gofastcore.Document) bool {
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Kind == gofastcore.KindNote {
				return true
			}
		}
	}
	return false
}

func warned(ws []gofastcore.Warning, code string) bool {
	for _, w := range ws {
		if w.Code == code {
			return true
		}
	}
	return false
}
