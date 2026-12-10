package epub

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// The page list of a navigation document and of an NCX: each entry's
// label, member and fragment, in order; the table of contents read as
// before beside it.
func TestPageLists(t *testing.T) {
	nav := ReadNav(context.Background(), "OPS/nav.xhtml", []byte(`<html xmlns:epub="http://www.idpf.org/2007/ops"><body>
<nav epub:type="toc"><ol><li><a href="text/a.xhtml">A</a></li></ol></nav>
<nav epub:type="landmarks"><ol><li><a href="text/a.xhtml#start">Start</a></li></ol></nav>
<nav epub:type="page-list" hidden=""><ol><li><a href="text/a.xhtml#p%20i"> i </a></li><li><a href="text/a.xhtml">ii</a></li>
<li><span>iii</span></li><li><a href="http://example.com/x#4">4</a></li></ol></nav></body></html>`))
	want := `[{ i  false OPS/text/a.xhtml p%20i} {ii false OPS/text/a.xhtml } {iii false  } {4 false  4}]`
	if got := fmt.Sprint(nav.Pages); got != want || nav.PagesCut || len(nav.Entries) != 1 {
		t.Errorf("nav: %s, cut %v, %d entries\nwant %s", got, nav.PagesCut, len(nav.Entries), want)
	}
	ncx := ReadNCX("OPS/toc.ncx", []byte(`<ncx><navMap><navPoint><navLabel><text>A</text></navLabel><content src="a.html"/></navPoint></navMap>
<pageList><navLabel><text>Pages</text></navLabel>
<pageTarget type="front" value="1"><navLabel><text>i</text></navLabel><content src="a.html#pi"/></pageTarget>
<pageTarget type="normal" value="2"><navLabel><text>1</text></navLabel><content src="b.html"/></pageTarget></pageList></ncx>`))
	want = `[{i false OPS/a.html pi} {1 false OPS/b.html }]`
	if got := fmt.Sprint(ncx.Pages); got != want || ncx.PagesCut || len(ncx.Entries) != 1 || ncx.Entries[0].Title != "A" {
		t.Errorf("ncx: %s, cut %v, entries %+v\nwant %s", got, ncx.PagesCut, ncx.Entries, want)
	}
}

// Past MaxEntries the page list is cut and says so; in an NCX whose
// table of contents is cut, the page list after it is still read.
func TestPageListBounds(t *testing.T) {
	if testing.Short() {
		return // 100,000 entries
	}
	var ol, ncx strings.Builder
	ol.WriteString(`<html xmlns:epub="http://www.idpf.org/2007/ops"><body><nav epub:type="page-list"><ol>`)
	ncx.WriteString("<ncx><navMap>")
	for range MaxEntries + 1 {
		ol.WriteString(`<li><a href="a.xhtml#p">1</a></li>`)
		ncx.WriteString(`<navPoint><navLabel><text>E</text></navLabel><navPoint><navLabel><text>F</text></navLabel></navPoint></navPoint>`)
	}
	ol.WriteString("</ol></nav></body></html>")
	ncx.WriteString(`</navMap><pageList><pageTarget><navLabel><text>7</text></navLabel><content src="a.html#p7"/></pageTarget></pageList></ncx>`)
	if nav := ReadNav(context.Background(), "nav.xhtml", []byte(ol.String())); len(nav.Pages) != MaxEntries || !nav.PagesCut {
		t.Errorf("nav: %d pages, cut %v", len(nav.Pages), nav.PagesCut)
	}
	n := ReadNCX("toc.ncx", []byte(ncx.String()))
	if len(n.Entries) != MaxEntries || !n.Cut.Entries || n.Entries[MaxEntries-1].Title != "F" || n.Entries[MaxEntries-2].Title != "E" {
		t.Errorf("ncx: %d entries, %+v", len(n.Entries), n.Cut)
	}
	if fmt.Sprint(n.Pages) != `[{7 false a.html p7}]` || n.PagesCut {
		t.Errorf("ncx pages: %+v", n.Pages)
	}
}
