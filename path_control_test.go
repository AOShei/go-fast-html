package gofasthtml

import (
	"strings"
	"testing"
)

// Members whose names hold a control character (U+0080 here, U+0000 in
// the next) are read, and give no place: no Part.Path for a chapter, no
// Source.Origin for an embedded file, and an embedded file's name
// without it. go-fast-core's Validate allows no control character.
func TestEPUBControlInNames(t *testing.T) {
	for _, ctl := range []string{"\u0080", "\x00"} {
		esc := map[string]string{"\u0080": "%C2%80", "\x00": "%00"}[ctl]
		opf := `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="u">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="u">x</dc:identifier><dc:title>T</dc:title></metadata>
<manifest><item id="c1" href="ch` + esc + `1.xhtml" media-type="application/xhtml+xml"/>
<item id="d" href="data` + esc + `.pdf" media-type="application/pdf"/></manifest>
<spine><itemref idref="c1"/></spine></package>`
		b := buildEPUB(t, "META-INF/container.xml", container, "OEBPS/content.opf", opf,
			"OEBPS/ch"+ctl+"1.xhtml", `<html><body><p>Chapter text.</p></body></html>`,
			"OEBPS/data"+ctl+".pdf", "%PDF-1.4")
		doc := extractEPUB(t, b, nil) // validated
		found := false
		for _, p := range doc.Parts {
			for _, bl := range p.Blocks {
				found = found || bl.Text == "Chapter text."
			}
			if strings.ContainsRune(p.Path, []rune(ctl)[0]) {
				t.Errorf("%q: part path %q", ctl, p.Path)
			}
		}
		if !found {
			t.Errorf("%q: the chapter is not read: %+v", ctl, doc.Parts)
		}
		for _, c := range doc.Children {
			if c.Source.Origin != nil && c.Source.Origin.Loc.Path != "" {
				t.Errorf("%q: child place %q", ctl, c.Source.Origin.Loc.Path)
			}
		}
	}
}
