package gofasthtml

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/go-fast-docs/go-fast-core"
)

// The XML members of an EPUB (the package document, the NCX) are decoded
// in the encoding their byte order mark or declaration names; what is not
// valid in it is read as U+FFFD and reported, and the rest is read.

// opfOf is a package document with title, two chapters and an NCX.
func opfOf(decl, title string) string {
	return decl + `<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">` +
		`<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + title + `</dc:title><dc:language>fr</dc:language></metadata>` +
		`<manifest><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` +
		`<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="c2" href="c2.xhtml" media-type="application/xhtml+xml"/></manifest>` +
		`<spine toc="ncx"><itemref idref="c1"/><itemref idref="c2"/></spine></package>`
}

func chapterOf(title, body string) string {
	return `<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>` + title + `</title></head><body>` + body + `</body></html>`
}

func ncxOf(decl, one, two string) string {
	return decl + `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>` +
		`<navPoint id="n1"><navLabel><text>` + one + `</text></navLabel><content src="c1.xhtml"/></navPoint>` +
		`<navPoint id="n2"><navLabel><text>` + two + `</text></navLabel><content src="c2.xhtml"/></navPoint></navMap></ncx>`
}

func xmlEPUB(t *testing.T, opf, ncx string) *gofastcore.Document {
	t.Helper()
	return extractEPUB(t, buildEPUB(t,
		"META-INF/container.xml", container,
		"OEBPS/content.opf", opf,
		"OEBPS/toc.ncx", ncx,
		"OEBPS/c1.xhtml", chapterOf("t1", "<p>Chapitre un.</p>"),
		"OEBPS/c2.xhtml", chapterOf("t2", "<p>Chapitre deux.</p>"),
	), nil)
}

func utf16LE(s string) string {
	var b []byte
	b = append(b, 0xFF, 0xFE)
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return string(b)
}

// latin1 writes s, of runes below U+0100, a byte each.
func latin1(s string) string {
	var b []byte
	for _, r := range s {
		b = append(b, byte(r))
	}
	return string(b)
}

func docWarnings(doc *gofastcore.Document, code string) []string {
	var ms []string
	for _, w := range doc.Warnings {
		if w.Code == code {
			ms = append(ms, w.Message)
		}
	}
	return ms
}

func checkTwoChapters(t *testing.T, doc *gofastcore.Document, title, one, two string) {
	t.Helper()
	if doc.Metadata.Title != title {
		t.Errorf("title %q, want %q", doc.Metadata.Title, title)
	}
	if len(doc.Parts) != 2 {
		t.Fatalf("%d parts, want 2: %s", len(doc.Parts), show(doc))
	}
	if doc.Parts[0].Name != one || doc.Parts[1].Name != two {
		t.Errorf("names %q, %q, want %q, %q", doc.Parts[0].Name, doc.Parts[1].Name, one, two)
	}
	if len(doc.Outline) != 2 {
		t.Errorf("outline %+v", doc.Outline)
	}
	if got := showAll(doc); !strings.Contains(got, `"Chapitre un."`) || !strings.Contains(got, `"Chapitre deux."`) {
		t.Errorf("chapters: %s", got)
	}
}

func TestEPUBPackageEncodings(t *testing.T) {
	ncx := ncxOf(`<?xml version="1.0" encoding="utf-8"?>`, "Premier", "Deuxième")
	t.Run("utf-16", func(t *testing.T) {
		doc := xmlEPUB(t, utf16LE(opfOf(`<?xml version="1.0" encoding="UTF-16"?>`, "Le Rouge et le Noir")), ncx)
		checkTwoChapters(t, doc, "Le Rouge et le Noir", "Premier", "Deuxième")
		if ws := docWarnings(doc, gofastcore.WarnInputRepaired); len(ws) > 0 {
			t.Errorf("repaired: %q", ws)
		}
	})
	t.Run("iso-8859-1", func(t *testing.T) {
		doc := xmlEPUB(t, latin1(opfOf(`<?xml version="1.0" encoding="iso-8859-1"?>`, "Les Misérables")), ncx)
		checkTwoChapters(t, doc, "Les Misérables", "Premier", "Deuxième")
		if ws := docWarnings(doc, gofastcore.WarnInputRepaired); len(ws) > 0 {
			t.Errorf("repaired: %q", ws)
		}
	})
	t.Run("invalid byte", func(t *testing.T) {
		// A UTF-8 package document with a stray windows-1252 byte (0x92):
		// it is read as U+FFFD, said, and the manifest and spine after
		// it are read.
		doc := xmlEPUB(t, opfOf(`<?xml version="1.0" encoding="utf-8"?>`, "L\x92Assommoir"), ncx)
		checkTwoChapters(t, doc, "L�Assommoir", "Premier", "Deuxième")
		ws := docWarnings(doc, gofastcore.WarnInputRepaired)
		if len(ws) != 1 || ws[0] != "OEBPS/content.opf has 1 byte sequence not valid in utf-8, read as U+FFFD" {
			t.Errorf("repaired: %q", ws)
		}
	})
	t.Run("control character", func(t *testing.T) {
		doc := xmlEPUB(t, opfOf(`<?xml version="1.0"?>`, "Titre\x01"), ncx)
		checkTwoChapters(t, doc, "Titre�", "Premier", "Deuxième")
		ws := docWarnings(doc, gofastcore.WarnInputRepaired)
		if len(ws) != 1 || ws[0] != "OEBPS/content.opf has 1 character XML does not allow, read as U+FFFD" {
			t.Errorf("repaired: %q", ws)
		}
	})
	t.Run("damaged", func(t *testing.T) {
		// A package document broken after its first chapter: what came
		// before is used, and the damage is said.
		opf := strings.Replace(opfOf(`<?xml version="1.0"?>`, "Titre"), `<itemref idref="c2"/>`, `</manifest>`, 1)
		doc := xmlEPUB(t, opf, ncx)
		if len(doc.Parts) != 1 {
			t.Errorf("%d parts", len(doc.Parts))
		}
		ws := docWarnings(doc, gofastcore.WarnInputStreamDamaged)
		if len(ws) != 1 || !strings.HasPrefix(ws[0], "OEBPS/content.opf could not be read to its end (") {
			t.Errorf("damaged: %q", ws)
		}
	})
}

func TestEPUBNCXEncodings(t *testing.T) {
	opf := opfOf(`<?xml version="1.0" encoding="utf-8"?>`, "Livre")
	t.Run("iso-8859-1", func(t *testing.T) {
		doc := xmlEPUB(t, opf, latin1(ncxOf(`<?xml version="1.0" encoding="ISO-8859-1"?>`, "Première", "Deuxième")))
		checkTwoChapters(t, doc, "Livre", "Première", "Deuxième")
	})
	t.Run("utf-16", func(t *testing.T) {
		doc := xmlEPUB(t, opf, utf16LE(ncxOf(`<?xml version="1.0" encoding="utf-16"?>`, "Première", "Deuxième")))
		checkTwoChapters(t, doc, "Livre", "Première", "Deuxième")
	})
	t.Run("invalid byte", func(t *testing.T) {
		// Declared UTF-8, written in latin-1: each é is read as U+FFFD,
		// and the second entry is read.
		doc := xmlEPUB(t, opf, latin1(ncxOf(`<?xml version="1.0" encoding="utf-8"?>`, "Première", "Deuxième")))
		checkTwoChapters(t, doc, "Livre", "Premi�re", "Deuxi�me")
		ws := docWarnings(doc, gofastcore.WarnInputRepaired)
		if len(ws) != 1 || ws[0] != "OEBPS/toc.ncx has 2 byte sequences not valid in utf-8, read as U+FFFD" {
			t.Errorf("repaired: %q", ws)
		}
	})
}

// A chapter's, and an XHTML page's, XML declaration names its encoding.
func TestXHTMLDeclaredEncoding(t *testing.T) {
	cp1251 := "\xcf\xf0\xe8\xe2\xe5\xf2 \xec\xe8\xf0." // Привет мир. in windows-1251
	t.Run("chapter", func(t *testing.T) {
		doc := extractEPUB(t, buildEPUB(t,
			"META-INF/container.xml", container,
			"OEBPS/content.opf", opfOf(`<?xml version="1.0"?>`, "Livre"),
			"OEBPS/toc.ncx", ncxOf("", "Un", "Deux"),
			"OEBPS/c1.xhtml", `<?xml version="1.0" encoding="windows-1251"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>`+cp1251+`</p></body></html>`,
			"OEBPS/c2.xhtml", latin1(`<?xml version='1.0' encoding='iso-8859-1' standalone='yes'?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>C'est déjà l'été.</p></body></html>`),
		), nil)
		if got := showAll(doc); !strings.Contains(got, `"Привет мир."`) || !strings.Contains(got, `"C'est déjà l'été."`) {
			t.Errorf("chapters: %s", got)
		}
		if ws := docWarnings(doc, gofastcore.WarnTextEncodingDetected); len(ws) > 0 {
			t.Errorf("encoding_detected though declared: %q", ws)
		}
	})
	t.Run("xhtml", func(t *testing.T) {
		src := `<?xml version="1.0" encoding="windows-1251"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>` + cp1251 + `</p></body></html>`
		doc, err := extractWith(&Extractor{Format: "xhtml"}, src)
		if err != nil {
			t.Fatal(err)
		}
		if got := show(doc); !strings.Contains(got, `"Привет мир."`) {
			t.Errorf("got %s", got)
		}
		if len(doc.Warnings) > 0 {
			t.Errorf("warnings %+v", doc.Warnings)
		}
	})
	t.Run("not decoded", func(t *testing.T) {
		src := `<?xml version="1.0" encoding="x-unknown"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>caf` + "\xe9" + `</p></body></html>`
		doc, err := extractWith(&Extractor{Format: "xhtml"}, src)
		if err != nil {
			t.Fatal(err)
		}
		if got := show(doc); !strings.Contains(got, `"café"`) {
			t.Errorf("got %s", got)
		}
		ws := docWarnings(doc, WarnCharsetUnsupported)
		if len(ws) != 1 || !strings.Contains(ws[0], `"x-unknown"`) {
			t.Errorf("warnings %+v", doc.Warnings)
		}
	})
	t.Run("transport first", func(t *testing.T) {
		// The caller's label comes before the declaration.
		src := `<?xml version="1.0" encoding="windows-1251"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>caf` + "\xe9" + `</p></body></html>`
		doc, err := extractWith(&Extractor{Format: "xhtml", Charset: "windows-1252"}, src)
		if err != nil {
			t.Fatal(err)
		}
		if got := show(doc); !strings.Contains(got, `"café"`) {
			t.Errorf("got %s", got)
		}
	})
	t.Run("html", func(t *testing.T) {
		// HTML is not XML: the declaration is not looked at.
		src := `<?xml version="1.0" encoding="windows-1251"?><html><body><p>` + cp1251 + `</p></body></html>`
		_, err := extractWith(&Extractor{Format: "html"}, src)
		if !errors.Is(err, ErrEncodingUnknown) {
			t.Errorf("err %v", err)
		}
	})
}

func extractWith(e *Extractor, src string) (*gofastcore.Document, error) {
	doc, err := e.Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err == nil {
		err = doc.Validate()
	}
	return doc, err
}

// showAll renders the blocks of every part, as show those of the first.
func showAll(doc *gofastcore.Document) string {
	var out []string
	for _, p := range doc.Parts {
		out = append(out, show(&gofastcore.Document{Parts: []gofastcore.Part{p}}))
	}
	return strings.Join(out, " | ")
}
