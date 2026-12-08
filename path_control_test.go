package gofasthtml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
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

// TestEPUBControlInMembers: names taken from an EPUB's members (images a
// chapter shows, images no chapter shows, the targets of links, the
// manifest's media types) put no control character into the document:
// a name that is no path (gofastcore.PathOK) is cleaned as every library
// cleans a name (clean.Label), and a link's fragment, percent-decoded,
// loses its control characters as an element's id does as Loc.Anchor.
// FuzzEPUB has this input as a seed.
func TestEPUBControlInMembers(t *testing.T) {
	b := controlMembersEPUB(t)
	doc := extractEPUB(t, b, &gofastcore.Options{Spans: true, Images: gofastcore.ImagesData}) // validated
	var ids, hrefs, mimes []string
	for _, p := range doc.Parts {
		for _, bl := range p.Blocks {
			if bl.Image != nil {
				kind := "chapter"
				if p.Kind == gofastcore.PartStored {
					kind = "stored"
				}
				ids = append(ids, kind+" "+bl.Image.ID+" "+bl.Attrs[gofastcore.AttrName])
				mimes = append(mimes, bl.Image.MIME)
			}
			for _, s := range bl.Spans {
				if s.Href != "" {
					hrefs = append(hrefs, s.Href)
				}
			}
		}
	}
	for _, c := range doc.Children {
		mimes = append(mimes, c.Source.MIME)
	}
	wantIDs := []string{"chapter OEBPS/q .png ", "stored OEBPS/p .png OEBPS/p .png", "stored OEBPS/r.png OEBPS/r.png"}
	if strings.Join(ids, "|") != strings.Join(wantIDs, "|") {
		t.Errorf("images %q, want %q", ids, wantIDs)
	}
	// The link to the member, to the chapter's own id (#a%C2%85b: the
	// id a\u0085b is the anchor ab), and one outside the archive as
	// written.
	wantHrefs := []string{"OEBPS/q .png", "OEBPS/c1.xhtml#ab", "http://x/%C2%85"}
	if strings.Join(hrefs, "|") != strings.Join(wantHrefs, "|") {
		t.Errorf("hrefs %q, want %q", hrefs, wantHrefs)
	}
	wantMIMEs := []string{"image/png", "image/png", "image/p ng", "text/pl ain"}
	if strings.Join(mimes, "|") != strings.Join(wantMIMEs, "|") {
		t.Errorf("media types %q, want %q", mimes, wantMIMEs)
	}
	for _, p := range doc.Parts {
		for _, bl := range p.Blocks {
			if bl.Text == "t" && bl.Loc.Anchor != "ab" {
				t.Errorf("anchor %q, want ab", bl.Loc.Anchor)
			}
		}
	}
}

// controlMembersEPUB is an EPUB whose members' names, manifest media
// types and a link's fragment hold U+0085 (NEL, a C1 control).
func controlMembersEPUB(t testing.TB) []byte {
	opf := `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="u">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="u">x</dc:identifier><dc:title>T</dc:title></metadata>
<manifest><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
<item id="i" href="p%C2%85.png" media-type="image/png"/><item id="i2" href="q%C2%85.png" media-type="image/png"/>
<item id="i3" href="r.png" media-type="image/p` + "\u0085" + `ng"/><item id="d" href="d%C2%85.txt" media-type="text/pl` + "\u0085" + `ain"/></manifest>
<spine><itemref idref="c1"/></spine></package>`
	return buildEPUB(t, "META-INF/container.xml", container, "OEBPS/content.opf", opf,
		"OEBPS/c1.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>hi <a href="q%C2%85.png">l</a> <a href="c1.xhtml#a%C2%85b">m</a> <a href="http://x/%C2%85">n</a></p>`+
			"<p id=\"a\u0085b\">t</p><img src=\"q%C2%85.png\" alt=\"x\"/></body></html>",
		"OEBPS/p\u0085.png", "PNG", "OEBPS/q\u0085.png", "PNG", "OEBPS/r.png", "PNG", "OEBPS/d\u0085.txt", "text")
}
