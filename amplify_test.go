package gofasthtml

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// ampPara is the paragraph the large inputs repeat.
const ampPara = "<p>Lorem ipsum dolor sit amet, consectetur adipiscing elit.</p>"

// ampNeed is the least an input must stand for.
const ampNeed = limittest.Ratio * limittest.High

// ampCase is an input that stands for far more than it is, the options
// it is read with, and the limits it is read under: "decoded"
// (Limits.MaxDecodedBytes) and "text" (Limits.MaxTextBytes, with
// Limits.MaxDecodedBytes set to the same limit).
type ampCase struct {
	name   string
	format string // Extractor.Format; empty to detect it
	data   []byte
	stands int64
	opts   gofastcore.Options // Limits are set for each run
	limits []string
	// check judges what Extract gave; nil for: no error, a limit warning
	// in the document or one embedded in it, and a valid document.
	check func(doc *gofastcore.Document, err error) error
}

func TestAmplification(t *testing.T) {
	both := []string{"decoded", "text"}
	child := gofastcore.ChildFunc(func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		return (&Extractor{}).Extract(ctx, r, size, o)
	})
	var cases []ampCase

	// An EPUB whose one chapter is a deflated XHTML document of 1600 MiB
	// of paragraphs: the archive is a few megabytes.
	{
		ch := ampXHTML(ampNeed)
		book := ampEPUB(`<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>`, `<itemref idref="c1"/>`,
			limittest.Member{Name: "OEBPS/c1.xhtml", Big: &ch})
		cases = append(cases, ampCase{name: "EPUB chapter bomb", data: book, stands: ch.Len(), limits: both})
	}

	// The same chapter in an archive cut off before its central
	// directory, its sizes in a data descriptor after its data: the
	// archive is read by its local headers, and where the chapter ends is
	// found by inflating it. The limit is met there, as an error, or later,
	// as a warning.
	{
		ch := ampXHTML(ampNeed)
		book := ampCutZip(ampEPUBMembers(`<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>`, `<itemref idref="c1"/>`,
			limittest.Member{Name: "OEBPS/c1.xhtml", Big: &ch})...)
		cases = append(cases, ampCase{name: "EPUB chapter bomb, no central directory", format: "epub", data: book, stands: ch.Len(), limits: both,
			check: func(doc *gofastcore.Document, err error) error {
				if err != nil {
					if !errors.Is(err, gofastcore.ErrLimitExceeded) {
						return err
					}
					return nil
				}
				if !ampLimitWarned(doc) {
					return errors.New("no limit warning")
				}
				return doc.Validate()
			}})
	}

	// EPUBs nested seven deep, past Limits.MaxDepth (4): each holds the
	// next, stored, before a deflated XHTML document of its own that is a
	// seventh of 1600 MiB, so that the nesting is followed to the depth
	// limit first and every level read has its share to inflate.
	{
		const levels = 7
		var inner []byte
		var stands int64
		for k := levels - 1; k >= 0; k-- {
			big := ampXHTML(ampNeed / levels)
			stands += big.Len()
			manifest := `<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>`
			members := []limittest.Member{{Name: "OEBPS/c1.xhtml", Data: []byte(xhtml("T", "<p>level</p>"))}}
			if inner != nil {
				manifest += `<item id="in" href="inner.epub" media-type="application/epub+zip"/>`
				members = append(members, limittest.Member{Name: "OEBPS/inner.epub", Data: inner})
			}
			manifest += `<item id="big" href="big.xhtml" media-type="application/xhtml+xml"/>`
			members = append(members, limittest.Member{Name: "OEBPS/big.xhtml", Big: &big})
			inner = ampEPUB(manifest, `<itemref idref="c1"/>`, members...)
		}
		cases = append(cases, ampCase{name: "EPUB in EPUB, 7 deep", data: inner, stands: stands, opts: gofastcore.Options{Child: child}, limits: both})
	}

	// EPUBs and MHTML files nested in turn seven deep: an EPUB holds an
	// MHTML file, whose base64 part is the next EPUB. Each EPUB has its
	// share of 1600 MiB as a deflated XHTML document after the next level;
	// an MHTML file can hold no compressed data of its own.
	{
		const levels = 7
		var inner []byte
		var stands int64
		for k := levels - 1; k >= 0; k-- {
			if k%2 == 1 {
				inner = []byte(mhtOf("<p>level</p>", "Content-Type: application/epub+zip\r\nContent-Transfer-Encoding: base64\r\n"+
					"Content-Location: https://example.org/inner.epub\r\n\r\n"+ampBase64(inner)))
				continue
			}
			big := ampXHTML(ampNeed / (levels/2 + 1))
			stands += big.Len()
			manifest := `<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>`
			members := []limittest.Member{{Name: "OEBPS/c1.xhtml", Data: []byte(xhtml("T", "<p>level</p>"))}}
			if inner != nil {
				manifest += `<item id="in" href="inner.mht" media-type="multipart/related"/>`
				members = append(members, limittest.Member{Name: "OEBPS/inner.mht", Data: inner})
			}
			manifest += `<item id="big" href="big.xhtml" media-type="application/xhtml+xml"/>`
			members = append(members, limittest.Member{Name: "OEBPS/big.xhtml", Big: &big})
			inner = ampEPUB(manifest, `<itemref idref="c1"/>`, members...)
		}
		cases = append(cases, ampCase{name: "EPUB and MHTML in turn, 7 deep", data: inner, stands: stands, opts: gofastcore.Options{Child: child}, limits: both})
	}

	// iframes nested 200 deep, each in the srcdoc of the one before, past
	// the bound on nesting (Extractor.MaxDepth, 512 elements, three a
	// level): each srcdoc document is its iframe, then 80 KiB of
	// paragraphs. Every level decodes and parses the srcdoc of the next,
	// which holds all the levels below it, so that a page of 16 MiB stands
	// for the sum of them, 1600 MiB. A quote of level k is escaped once
	// for each srcdoc it is inside: "&" "amp;"×(k-2) "quot;".
	{
		const levels = 200
		n := int64(ampNeed)*2/(levels*(levels+1))/int64(len(ampPara)) + 1
		body := strings.Repeat(ampPara, int(n))
		quote := func(k int) string {
			if k == 1 {
				return `"`
			}
			return "&" + strings.Repeat("amp;", k-2) + "quot;"
		}
		var sb strings.Builder
		for k := 1; k < levels; k++ {
			sb.WriteString("<iframe srcdoc=" + quote(k))
		}
		sb.WriteString(body)
		for k := levels - 1; k >= 1; k-- {
			sb.WriteString(quote(k) + "></iframe>" + body)
		}
		stands := int64(len(body)) * levels * (levels + 1) / 2
		cases = append(cases, ampCase{name: "srcdoc in srcdoc, 200 deep", format: "html", data: []byte(sb.String()), stands: stands, limits: both})
	}

	// One image in an EPUB, 1 MiB deflated to a kilobyte, that a chapter
	// shows 1601 times: its data is asked for at each.
	{
		img := limittest.Zeros(1 << 20)
		n := ampNeed/img.Len() + 1
		page := xhtml("T", strings.Repeat(`<img src="i.png" alt=""/>`, int(n)))
		book := ampEPUB(`<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="i" href="i.png" media-type="image/png"/>`,
			`<itemref idref="c1"/>`,
			limittest.Member{Name: "OEBPS/c1.xhtml", Data: []byte(page)}, limittest.Member{Name: "OEBPS/i.png", Big: &img})
		cases = append(cases, ampCase{name: "EPUB image shown 1601 times", data: book, stands: n * img.Len(),
			opts: gofastcore.Options{Images: gofastcore.ImagesData}, limits: both})
	}

	// An MHTML page that shows its one image part, 1 MiB in base64, 1601
	// times. The part is decoded once, within the decode budget; each
	// image block carries its data, which the text budget counts.
	{
		data := bytes.Repeat([]byte("\x89PNG"), 1<<18)
		n := ampNeed/int64(len(data)) + 1
		page := strings.Repeat(`<img src="i.png" alt="">`, int(n))
		src := mhtOf(page, "Content-Type: image/png\r\nContent-Transfer-Encoding: base64\r\nContent-Location: https://example.org/i.png\r\n\r\n"+
			ampBase64(data))
		cases = append(cases, ampCase{name: "MHTML image shown 1601 times", format: "mht", data: []byte(src), stands: n * int64(len(data)),
			opts: gofastcore.Options{Images: gofastcore.ImagesData}, limits: []string{"text"}})
	}

	// A notebook whose Markdown cell shows its one attachment, 1 MiB in
	// base64, 1601 times.
	{
		data := bytes.Repeat([]byte("\x89PNG"), 1<<18)
		n := ampNeed/int64(len(data)) + 1
		c := mdCell("a", strings.Repeat("![](attachment:a.png)\n", int(n)))
		c["attachments"] = map[string]any{"a.png": map[string]any{"image/png": base64.StdEncoding.EncodeToString(data)}}
		cases = append(cases, ampCase{name: "notebook attachment shown 1601 times", format: "ipynb", data: []byte(nb(c)), stands: n * int64(len(data)),
			opts: gofastcore.Options{Images: gofastcore.ImagesData}, limits: both})
	}

	// Markdown with one link reference definition, its address 1 MiB long,
	// and 1601 links that use it, 256 to a paragraph, and then all in one
	// paragraph. Were the address written in the HTML at each use, a
	// paragraph of 256 links would be 256 MiB of HTML, and one of all 1601
	// would pass limittest.Abort, which stops the test binary.
	{
		dest := "https://example.org/" + strings.Repeat("a", 1<<20)
		n := ampNeed/int64(len(dest)) + 1
		for _, per := range []int64{256, n} {
			var sb strings.Builder
			sb.WriteString("[r]: " + dest + "\n")
			for i := int64(0); i < n; i++ {
				if i%per == 0 {
					sb.WriteString("\n\n")
				}
				sb.WriteString("[x][r] ")
			}
			src := sb.String() + "\n"
			name := "Markdown reference used 1601 times"
			if per == n {
				name += ", one paragraph"
			}
			// The HTML holds the address once (md.HTML.Values), so the
			// decode limit is not met: every use is read, each "x" under
			// a link span to the address (the uses next to each other in
			// a paragraph make one span). The text limit is met where
			// the spans' addresses, one a paragraph, reach it; under it,
			// every use is read.
			complete := func(doc *gofastcore.Document, err error, cut bool) error {
				if err != nil {
					return err
				}
				if ampLimitWarned(doc) {
					if cut {
						return doc.Validate()
					}
					return errors.New("limit warning: the address was written at each use")
				}
				xs := 0
				for _, b := range doc.Parts[0].Blocks {
					linked := make([]bool, len(b.Text))
					for _, sp := range b.Spans {
						if sp.Href == dest {
							for i := sp.Start; i < sp.End; i++ {
								linked[i] = true
							}
						}
					}
					for i := 0; i < len(b.Text); i++ {
						if b.Text[i] == 'x' {
							if !linked[i] {
								return errors.New("an x with no link span to the address")
							}
							xs++
						}
					}
				}
				if int64(xs) != n {
					return fmt.Errorf("%d uses read, want %d", xs, n)
				}
				return doc.Validate()
			}
			cases = append(cases, ampCase{name: name, format: "md", data: []byte(src), stands: n * int64(len(dest)),
				opts: gofastcore.Options{Spans: true}, limits: []string{"decoded"}, check: func(doc *gofastcore.Document, err error) error {
					return complete(doc, err, false)
				}})
			cases = append(cases, ampCase{name: name, format: "md", data: []byte(src), stands: n * int64(len(dest)),
				opts: gofastcore.Options{Spans: true}, limits: []string{"text"}, check: func(doc *gofastcore.Document, err error) error {
					return complete(doc, err, true)
				}})
		}
	}

	// A link, its address 1 MiB long, left open in a paragraph: the
	// formatting elements a paragraph closes are reopened in the next, as
	// browsers do, so that each of 1601 paragraphs is in a link to it.
	// With spans each paragraph's link span has the address; without
	// them, it is in no block, and nothing is cut.
	{
		dest := "https://example.org/" + strings.Repeat("a", 1<<20)
		n := ampNeed/int64(len(dest)) + 1
		src := `<p><a href="` + dest + `">x</p>` + strings.Repeat("<p>x</p>", int(n))
		cases = append(cases, ampCase{name: "link reopened in 1601 paragraphs, spans", format: "html", data: []byte(src), stands: n * int64(len(dest)),
			opts: gofastcore.Options{Spans: true}, limits: []string{"text"}})
		cases = append(cases, ampCase{name: "link reopened in 1601 paragraphs, no spans", format: "html", data: []byte(src), stands: n * int64(len(dest)),
			limits: []string{"text"}, check: func(doc *gofastcore.Document, err error) error {
				if err != nil {
					return err
				}
				return doc.Validate()
			}})
	}

	for _, c := range cases {
		t.Logf("%s: input %d bytes, stands for %d MiB", c.name, len(c.data), c.stands>>20)
		for _, which := range c.limits {
			limittest.Check(t, limittest.Case{Name: c.name + ", limit on " + which, Stands: c.stands, Run: func(limit int64) error {
				opts := c.opts
				opts.Limits = gofastcore.Limits{MaxDecodedBytes: limit}
				if which == "text" {
					// A case about the text limit sets the decode limit
					// too: MaxDecodedBytes is the documented bound on the
					// decompressed bytes held (a member, a child document,
					// a srcdoc document, an HTML tree held whole), and
					// MaxTextBytes the bound on the text kept.
					opts.Limits = gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}
				}
				doc, err := (&Extractor{Format: c.format}).Extract(context.Background(), bytes.NewReader(c.data), int64(len(c.data)), &opts)
				if c.check != nil {
					return c.check(doc, err)
				}
				if err != nil {
					return err
				}
				if !ampLimitWarned(doc) {
					return errors.New("no limit warning")
				}
				return doc.Validate()
			}})
		}
	}
}

// ampLimitWarned reports whether the document, or one embedded in it, has
// a limit warning.
func ampLimitWarned(doc *gofastcore.Document) bool {
	found := false
	doc.Walk(func(d *gofastcore.Document, _ int) bool {
		for _, w := range d.AllWarnings() {
			if w.Code == gofastcore.WarnLimitExceeded {
				found = true
			}
		}
		return !found
	})
	return found
}

// ampXHTML is an XHTML document of paragraphs that stands for at least n
// bytes.
func ampXHTML(n int64) limittest.Repeat {
	head, tail, _ := strings.Cut(xhtml("T", "\x00"), "\x00")
	return limittest.Repeat{Head: []byte(head), Body: []byte(ampPara), Tail: []byte(tail), Count: n/int64(len(ampPara)) + 1}
}

// ampEPUBMembers are the members of an EPUB 3 whose package has the
// manifest items and spine itemrefs given, and then the members given.
func ampEPUBMembers(manifest, spine string, members ...limittest.Member) []limittest.Member {
	opf := `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">` +
		`<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">x</dc:identifier><dc:title>Book</dc:title></metadata>` +
		`<manifest>` + manifest + `</manifest><spine>` + spine + `</spine></package>`
	return append([]limittest.Member{{Name: "mimetype", Data: []byte("application/epub+zip")},
		{Name: "META-INF/container.xml", Data: []byte(container)},
		{Name: "OEBPS/content.opf", Data: []byte(opf)}}, members...)
}

// ampEPUB is the EPUB ampEPUBMembers lists.
func ampEPUB(manifest, spine string, members ...limittest.Member) []byte {
	return limittest.Zip(ampEPUBMembers(manifest, spine, members...)...)
}

// ampCutZip is limittest.Zip with each large member's CRC-32 and sizes in
// a data descriptor after its data, not in its local header, and with no
// central directory: an archive cut off before its end.
func ampCutZip(members ...limittest.Member) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		if m.Big == nil {
			f, err := w.CreateHeader(&zip.FileHeader{Name: m.Name, Method: zip.Store})
			if err != nil {
				panic(err)
			}
			f.Write(m.Data)
			continue
		}
		data := m.Big.Deflate()
		f, err := w.CreateRaw(&zip.FileHeader{Name: m.Name, Method: zip.Deflate, Flags: 0x8, CRC32: m.Big.CRC32(),
			CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(m.Big.Len())})
		if err != nil {
			panic(err)
		}
		f.Write(data)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	// The end of central directory record, the last 22 bytes, gives
	// where the directory starts.
	z := b.Bytes()
	return z[:binary.LittleEndian.Uint32(z[len(z)-6:])]
}

// ampBase64 is b in base64, in lines of 76 characters.
func ampBase64(b []byte) string {
	s := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for len(s) > 76 {
		sb.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	sb.WriteString(s)
	return sb.String()
}
