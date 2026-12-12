package gofasthtml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// altNotes returns the blocks of doc's parts that are the note an
// image's alt text becomes with ImagesNone.
func altNotes(doc *gofastcore.Document) []gofastcore.Block {
	var out []gofastcore.Block
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteAttribute && b.Attrs["attribute"] == "alt" {
				out = append(out, b)
			}
		}
	}
	return out
}

// TestAltKeptWithImagesNone: with ImagesNone an image's alt text is a
// note of type "attribute", attribute "alt", where the image block
// stands with images on, once; with images on the blocks are as before;
// an image with no alt text has no note.
func TestAltKeptWithImagesNone(t *testing.T) {
	for _, c := range []struct{ name, format, in, meta, none string }{
		{"between paragraphs", "html", `<p>Before.</p><img alt="A red kite" src=k.png><p>After.</p>`,
			`paragraph"Before." image"A red kite" paragraph"After."`,
			`paragraph"Before." note"A red kite" paragraph"After."`},
		{"in a paragraph", "html", `<p>a<img alt=i src=x.png>b</p><p>d</p>`,
			`paragraph"ab" image"i" paragraph"d"`,
			`paragraph"ab" note"i" paragraph"d"`},
		{"white space collapsed", "html", "<img alt=' A  red\n kite ' src=k.png>",
			`image"A red kite"`, `note"A red kite"`},
		{"no alt", "html", `<p>a</p><img src=k.png>`,
			`paragraph"a" image""`, `paragraph"a"`},
		{"empty alt", "html", `<p>a</p><img alt="" src=k.png>`,
			`paragraph"a" image""`, `paragraph"a"`},
		{"alt of white space", "html", `<p>a</p><img alt="  " src=k.png>`,
			`paragraph"a" image""`, `paragraph"a"`},
		{"title repeats alt", "html", `<img alt="A kite" title="A kite" src=k.png>`,
			`image"A kite"`, `note"A kite"`},
		{"title of its own", "html", `<img alt="A kite" title="Seen in May" src=k.png>`,
			`note"Seen in May" image"A kite"`, `note"Seen in May" note"A kite"`},
		{"in a link", "html", `<p><a href="/home"><img alt="Home" src=h.png></a></p>`,
			`image"Home"`, `note"Home"`},
		{"in a table cell", "html", `<table><tr><td>x<img alt="In a cell" src=c.png></td></tr></table><p>z</p>`,
			`table[["x"]] image"In a cell" paragraph"z"`,
			`table[["x"]] note"In a cell" paragraph"z"`},
		{"two images", "html", `<img alt=one src=1.png><img src=2.png><img alt=three src=3.png>`,
			`image"one" image"" image"three"`, `note"one" note"three"`},
		{"svg image", "html", `<svg><image href="k.png" alt="In SVG"/></svg>`,
			`image"In SVG"`, `note"In SVG"`},
		{"in pre", "html", "<pre>a<img alt=p src=x.png>b</pre>",
			`code"ab" image"p"`, `code"ab" note"p"`},
		{"markdown", "md", "Before.\n\n![A red kite](k.png)\n\nAfter.\n",
			`paragraph"Before." image"A red kite" paragraph"After."`,
			`paragraph"Before." note"A red kite" paragraph"After."`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := show(extractAs(t, c.format, c.in, nil)); got != c.meta {
				t.Errorf("images on:\n got %s\nwant %s", got, c.meta)
			}
			if got := show(extractAs(t, c.format, c.in, &gofastcore.Options{Images: gofastcore.ImagesData})); got != c.meta {
				t.Errorf("ImagesData:\n got %s\nwant %s", got, c.meta)
			}
			if n := altNotes(extractAs(t, c.format, c.in, nil)); len(n) != 0 {
				t.Errorf("images on: %d alt notes", len(n))
			}
			doc := extractAs(t, c.format, c.in, &gofastcore.Options{Images: gofastcore.ImagesNone})
			if got := show(doc); got != c.none {
				t.Errorf("ImagesNone:\n got %s\nwant %s", got, c.none)
			}
			if got, want := len(altNotes(doc)), strings.Count(c.none, "note")-strings.Count(c.none, `note"Seen`); got != want {
				t.Errorf("ImagesNone: %d alt notes, want %d", got, want)
			}
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind == gofastcore.KindImage {
					t.Errorf("ImagesNone: an image block")
				}
			}
		})
	}
}

// TestAltNoteShape: the note has the type and attribute keys the notes
// of the other attributes have and no spans; its Loc and its display
// reason are the image block's: the bytes of the image's element, and
// what the page declares of the image.
func TestAltNoteShape(t *testing.T) {
	opts := &gofastcore.Options{Images: gofastcore.ImagesNone, Spans: true}
	for _, c := range []struct{ format, src, cited string }{
		{"html", `<p>Before.</p><img id=fig1 hidden alt="A red  kite" title="Seen in May" src=k.png><p>After.</p>`,
			`<img id=fig1 hidden alt="A red  kite" title="Seen in May" src=k.png>`},
		{"md", "Before.\n\n![A red  *kite*](k.png \"Seen in May\")\n\nAfter.\n", `![A red  *kite*](k.png "Seen in May")`},
	} {
		on := extractAs(t, c.format, c.src, &gofastcore.Options{Spans: true})
		var image gofastcore.Block
		for _, b := range on.Parts[0].Blocks {
			if b.Kind == gofastcore.KindImage {
				image = b
			}
		}
		doc := extractAs(t, c.format, c.src, opts)
		notes := altNotes(doc)
		if len(notes) != 1 {
			t.Fatalf("%s: %d alt notes: %s", c.format, len(notes), show(doc))
		}
		b := notes[0]
		if b.Text != "A red kite" || b.Text != image.Text || len(b.Attrs) != 2 || b.Display != image.Display || len(b.Spans) != 0 || b.Image != nil {
			t.Errorf("%s: note %+v", c.format, b)
		}
		if got := c.src[b.Loc.Offset : b.Loc.Offset+b.Loc.Length]; got != c.cited || b.Loc != image.Loc {
			t.Errorf("%s: Loc %+v cites %q; the image block's is %+v", c.format, b.Loc, got, image.Loc)
		}
		// The title's note has the same kind and keys, and, as every
		// other attribute note, no display reason.
		titles := 0
		for _, o := range doc.Parts[0].Blocks {
			if o.Attrs["attribute"] != "title" {
				continue
			}
			titles++
			if o.Kind != b.Kind || o.Attrs[gofastcore.AttrNoteType] != b.Attrs[gofastcore.AttrNoteType] || len(o.Attrs) != len(b.Attrs) || o.Display != 0 {
				t.Errorf("%s: title note %+v, alt note %+v", c.format, o, b)
			}
		}
		if titles != 1 {
			t.Errorf("%s: %d title notes", c.format, titles)
		}
	}
	if got := extract(t, `<img id=fig1 alt=kite src=k.png>`, opts).Parts[0].Blocks[0].Loc.Anchor; got != "fig1" {
		t.Errorf("anchor %q", got)
	}
	// A picture with no text beside it is still reported, and one whose
	// alt text is kept is not a part without text.
	doc := extract(t, `<img src=k.png>`, opts)
	if len(doc.Parts[0].Blocks) != 0 || len(warnings(doc, gofastcore.WarnPartImageOnly)) != 1 {
		t.Errorf("no alt: %s, %+v", show(doc), doc.Parts[0].Warnings)
	}
	doc = extract(t, `<img alt=kite src=k.png>`, opts)
	if len(warnings(doc, gofastcore.WarnPartImageOnly)) != 0 || len(warnings(doc, gofastcore.WarnPartNoText)) != 0 {
		t.Errorf("alt kept: %+v", doc.Parts[0].Warnings)
	}
}

// TestAltNoteDisplay: the note carries the display reason the image
// block carries with images on, so that the alt text of an image the
// page declares hidden, or drawn with no ink, is not given as shown.
func TestAltNoteDisplay(t *testing.T) {
	for _, c := range []struct {
		format, src string
		want        gofastcore.Display
	}{
		{"html", `<img hidden alt="A kite" src=k.png>`, gofastcore.DisplayHidden},
		{"html", `<img hidden=until-found alt="A kite" src=k.png>`, gofastcore.DisplayHidden},
		{"html", `<img style="display:none" alt="A kite" src=k.png>`, gofastcore.DisplayHidden},
		{"html", `<div style="display: none"><p>x <img alt="A kite" src=k.png></p></div>`, gofastcore.DisplayHidden},
		{"html", `<div hidden><img alt="A kite" src=k.png></div>`, gofastcore.DisplayHidden},
		{"html", `<p style="visibility:hidden">x <img alt="A kite" src=k.png></p>`, gofastcore.DisplayHidden},
		{"html", `<p style="visibility:hidden">x <img style="visibility:visible" alt="A kite" src=k.png></p>`, 0},
		{"html", `<template><img alt="A kite" src=k.png></template>`, gofastcore.DisplayHidden},
		{"html", `<svg><image display="none" href="k.png" alt="A kite"/></svg>`, gofastcore.DisplayHidden},
		{"html", `<svg visibility="hidden"><image href="k.png" alt="A kite"/></svg>`, gofastcore.DisplayHidden},
		{"html", `<img style="opacity:0" alt="A kite" src=k.png>`, gofastcore.DisplayNoInk},
		{"html", `<table><tr><td>x<img hidden alt="A kite" src=k.png></td></tr></table>`, gofastcore.DisplayHidden},
		{"html", `<p>x <img alt="A kite" src=k.png></p>`, 0},
		{"md", "x\n\n<div hidden>\n\n![A kite](k.png)\n\n</div>\n", gofastcore.DisplayHidden},
		{"md", "x ![A kite](k.png)\n", 0},
	} {
		on := extractAs(t, c.format, c.src, nil)
		var image *gofastcore.Block
		for i, b := range on.Parts[0].Blocks {
			if b.Kind == gofastcore.KindImage {
				image = &on.Parts[0].Blocks[i]
			}
		}
		if image == nil || image.Text != "A kite" {
			t.Fatalf("%s: images on: %s", c.src, show(on))
		}
		if image.Display != c.want {
			t.Errorf("%s: the image block's display reason is %v, want %v", c.src, image.Display, c.want)
		}
		notes := altNotes(extractAs(t, c.format, c.src, &gofastcore.Options{Images: gofastcore.ImagesNone}))
		if len(notes) != 1 || notes[0].Text != "A kite" {
			t.Fatalf("%s: ImagesNone: alt notes %+v", c.src, notes)
		}
		if notes[0].Display != image.Display {
			t.Errorf("%s: the note's display reason is %v, the image block's %v", c.src, notes[0].Display, image.Display)
		}
	}
	// An EPUB chapter: as a page.
	b := buildEPUB(t,
		"META-INF/container.xml", container,
		"OEBPS/content.opf", opf3,
		"OEBPS/nav.xhtml", nav,
		"OEBPS/text/ch1.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>One.</p><img hidden="hidden" src="../img/pic.png" alt="A picture"/></body></html>`,
		"OEBPS/text/ch 2.xhtml", `<html><body><p>Two.</p></body></html>`,
		"OEBPS/text/notes.xhtml", `<html><body><p>A note.</p></body></html>`,
		"OEBPS/img/pic.png", "\x89PNG pic",
	)
	notes := altNotes(extractEPUB(t, b, &gofastcore.Options{Images: gofastcore.ImagesNone}))
	if len(notes) != 1 || notes[0].Display != gofastcore.DisplayHidden {
		t.Errorf("EPUB: alt notes %+v", notes)
	}
}

// TestAltKeptWithImagesNoneEPUB: a chapter's image, in an EPUB.
func TestAltKeptWithImagesNoneEPUB(t *testing.T) {
	b := sampleEPUB(t)
	kinds := func(doc *gofastcore.Document) string {
		var out []string
		for _, b := range doc.Parts[0].Blocks {
			out = append(out, b.Kind.String()+":"+b.Text)
		}
		return strings.Join(out, "|")
	}
	on := extractEPUB(t, b, nil)
	none := extractEPUB(t, b, &gofastcore.Options{Images: gofastcore.ImagesNone})
	if len(altNotes(on)) != 0 {
		t.Errorf("images on: alt notes")
	}
	notes := altNotes(none)
	if len(notes) != 1 || notes[0].Text != "A picture" {
		t.Fatalf("ImagesNone: alt notes %+v", notes)
	}
	want := strings.Replace(kinds(on), "image:A picture", "note:A picture", 1)
	if got := kinds(none); got != want || !strings.Contains(kinds(on), "image:A picture") {
		t.Errorf("ImagesNone:\n got %s\nwant %s", got, want)
	}
	for _, p := range none.Parts {
		for _, b := range p.Blocks {
			if b.Kind == gofastcore.KindImage {
				t.Errorf("ImagesNone: an image block in part %s", p.Kind)
			}
		}
	}
}

// TestAltKeptWithImagesNoneMHTML: the page's image, in an MHTML file.
func TestAltKeptWithImagesNoneMHTML(t *testing.T) {
	on := extractMHT(t, chromeMHTML(), nil)
	none := extractMHT(t, chromeMHTML(), &gofastcore.Options{Images: gofastcore.ImagesNone})
	at := func(doc *gofastcore.Document, kind gofastcore.Kind) int {
		for i, b := range doc.Parts[0].Blocks {
			if b.Kind == kind && b.Text == "pixel" {
				return i
			}
		}
		return -1
	}
	if i, j := at(on, gofastcore.KindImage), at(none, gofastcore.KindNote); i < 0 || i != j {
		t.Errorf("image block %d with images on, note %d with ImagesNone", i, j)
	}
	if len(altNotes(on)) != 0 || len(altNotes(none)) != 1 {
		t.Errorf("alt notes: %d with images on, %d with ImagesNone", len(altNotes(on)), len(altNotes(none)))
	}
}
