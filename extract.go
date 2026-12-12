package gofasthtml

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
	"github.com/go-fast-docs/go-fast-html/internal/css"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/lexer"
	"github.com/go-fast-docs/go-fast-html/internal/md"
	"github.com/go-fast-docs/go-fast-html/internal/xmldecl"
)

// Defaults for the limits of gofastcore.Options.Limits, used where a limit
// is zero. A negative limit means no limit.
const (
	// DefaultMaxInputBytes bounds the size of the file. The whole file is
	// held in memory while it is read.
	DefaultMaxInputBytes = 256 << 20
	// DefaultMaxDecodedBytes bounds the bytes decoded: the text the input
	// becomes in UTF-8, iframe srcdoc documents, the images given inline
	// as data: URIs, and the text of data: addresses read as text (a
	// frame's HTML or JavaScript, a script).
	DefaultMaxDecodedBytes = 1 << 30
	// DefaultMaxDepth is how deeply elements are nested in the tree that
	// is read; see Extractor.MaxDepth.
	DefaultMaxDepth = dom.DefaultMaxDepth
)

// Warning codes specific to this library. Each states a fact about the
// file. The codes shared by all go-fast libraries are in gofastcore; this
// library raises these of them besides the ones about parts and limits
// (part.no_text, part.image_only, part.failed, limit.exceeded):
//
//	input.active_content      the page has scripts, event handler attributes
//	                          or javascript: addresses; their code is read
//	                          as data into the stored part (a link's with
//	                          text is its address), and nothing is run
//	                          (core's ActiveContentMessage)
//	input.external_reference  the page loads resources from elsewhere:
//	                          pictures, stylesheets, scripts, frames, a
//	                          refresh to another address, a form's target;
//	                          nothing is fetched. The message is core's
//	                          ExternalReferenceMessage, naming the kinds
//	                          found
//	text.unmapped_glyphs      bytes that are not valid in the encoding read,
//	                          or character references that name no
//	                          character (&#0;, a surrogate, a number past
//	                          U+10FFFF), are read as U+FFFD
//	text.control_characters_removed  control characters with no meaning
//	                          as text were removed from the text, counted
//	text.encoding_detected    the input declares no encoding and is not
//	                          UTF-8; it was read in the encoding its bytes
//	                          were recognised as
//	image.unsupported_encoding  image data was asked for and an inline
//	                          data: image could not be decoded, or an
//	                          EPUB's image could not be read
//	input.unread_content      MathML formulas with no TeX annotation, their
//	                          text read as plain text; resources given in a
//	                          data: address and not read (a frame's HTML
//	                          or JavaScript, and a script's, are read)
//	input.repaired            damage read past or repaired: an EPUB's zip
//	                          archive with no readable central directory,
//	                          read by its local headers; rows of CSV or TSV
//	                          with a quote outside RFC 4180's rules;
//	                          notebook values of a type not allowed; front
//	                          matter that is not YAML; a damaged MHTML file;
//	                          SubRip and WebVTT timings that do not parse,
//	                          text that is not a cue, a WebVTT file with
//	                          no signature; data: addresses read as text
//	                          whose base64 or percent encoding breaks its
//	                          rules
//	input.ambiguous           a member name occurs twice in an EPUB's
//	                          archive; the first is read
//	child.encrypted           an embedded document of an EPUB is encrypted
//	                          and was not opened
//
// The README's Warnings section says when each is raised.
//
// ErrEncodingUnknown is returned for text that declares no encoding, is
// not valid UTF-8, and whose bytes are not certainly one of the encodings
// recognised: read as windows-1252 it would not be text. Give the
// encoding with Extractor.Charset (the command's -charset). It wraps
// gofastcore.ErrUnsupported. The chapters of an EPUB are read as
// windows-1252 instead, with gofastcore.WarnTextEncodingDetected.
var ErrEncodingUnknown = fmt.Errorf("%w: the encoding of the text could not be determined: none is declared, it is not UTF-8, "+
	"and its bytes are not certainly windows-1252, windows-1251, Shift_JIS, GBK, Big5, EUC-KR or UTF-16; "+
	"give the encoding with Extractor.Charset (command: -charset)", gofastcore.ErrUnsupported)

// An embedded document handed to gofastcore.Options.ExtractChild may also
// carry child.not_extracted, child.unsupported or child.failed, which that
// function sets. The EPUB codes are in epub.go.
const (
	// WarnCharsetUnsupported: the document declares a character encoding
	// this library does not decode, and was read as windows-1252, so
	// letters outside ASCII may be wrong; or Extractor.Charset names one,
	// and it was ignored. An EPUB has one such warning for all its
	// chapters, with their number and the labels.
	WarnCharsetUnsupported = "html.charset_unsupported"
)

// Extractor extracts HTML and XHTML, Markdown, plain text, EPUB, comma-
// and tab-separated values, Jupyter notebooks, JSON and YAML, web pages
// saved as one file (MHTML) and subtitles (SubRip, WebVTT). The
// zero value is ready to use and safe for concurrent use.
type Extractor struct {
	// Format is the format to read the input as: "html", "xhtml" (HTML
	// written as XML, application/xhtml+xml: a self-closing tag such as
	// <script/> or <title/> closes the element, as in an EPUB's chapters),
	// "md", "txt", "epub", "csv", "tsv", "ipynb", "json", "yaml", "mht",
	// "srt" (SubRip) or "vtt" (WebVTT). Empty means to decide it with
	// Detect.
	Format string
	// MaxDepth bounds how deeply elements nest in the tree that is read.
	// Zero means DefaultMaxDepth.
	MaxDepth int
	// MaxArchiveMembers bounds the number of files in an EPUB's archive,
	// and the number of parts of an MHTML file.
	// Zero means DefaultMaxArchiveMembers; negative means no limit.
	MaxArchiveMembers int
	// Charset is the character encoding the input comes with from outside
	// it, as a label such as the charset parameter of a MIME Content-Type
	// gives it ("windows-1251", "shift_jis"): the transport-layer encoding
	// of the WHATWG encoding sniffing. It applies to HTML, Markdown, plain
	// text, CSV, TSV, JSON and YAML, and to the page of an MHTML file whose
	// part declares no charset; not to the chapters of an EPUB. A byte order mark
	// overrides it; it overrides a <meta> declaration and detection. A
	// label that names no encoding this library decodes is ignored, with
	// the warning html.charset_unsupported. Empty means none.
	Charset string
	// Delimiter separates the fields of csv and tsv input. A first line
	// "sep=X", Excel's declaration, overrides it. Zero means tab for tsv
	// and, for csv, the one of , ; tab | that splits the most of the
	// first rows into the same number of fields, more than one, else the
	// comma. A quote or a line end cannot be a delimiter; Extract returns
	// an error wrapping gofastcore.ErrUnsupported for one.
	Delimiter rune
	// Header says that the first row of csv or tsv input is a header row,
	// as RFC 4180's MIME parameter header=present declares; its table
	// then has HeaderRows 1. A header row is never inferred.
	Header bool
	// NoQuotes reads csv and tsv input with no quoting: fields are split
	// at the delimiter and rows at line ends only, and a quote is a
	// character like any other, as the IANA definition of
	// text/tab-separated-values has it. By default fields may be quoted
	// as RFC 4180 has them, in tsv too, as Excel, pandas and Python's
	// excel-tab dialect write and read them.
	NoQuotes bool
}

var _ gofastcore.Extractor = (*Extractor)(nil)

var mimeTypes = map[string]string{"html": "text/html", "xhtml": "application/xhtml+xml", "md": "text/markdown", "txt": "text/plain", "epub": "application/epub+zip",
	"csv": "text/csv", "tsv": "text/tab-separated-values", "ipynb": "application/x-ipynb+json",
	"json": "application/json", "yaml": "application/yaml", "mht": "multipart/related",
	"srt": "application/x-subrip", "vtt": "text/vtt"}

// Formats lists the formats this library extracts.
func (e *Extractor) Formats() []string {
	return []string{"html", "xhtml", "md", "txt", "epub", "csv", "tsv", "ipynb", "json", "yaml", "mht",
		"srt", "vtt"}
}

// Detect decides the format of an input from its name, and failing that
// from its content: a name ending in .html, .htm or .shtml is HTML;
// .xhtml XHTML; .md, .markdown, .mdown, .mkd, .mkdn, .mdwn, .mdc (Cursor's
// rules), .qmd (Quarto) or .rmd (R Markdown) Markdown; .txt or
// .text plain text; .epub EPUB; .csv comma-separated values; .tsv or
// .tab tab-separated values; .ipynb a Jupyter notebook; .json, .jsonl,
// .ndjson, .jsonlines, .geojson or .jsonc JSON; .yaml or .yml YAML; .mht or .mhtml a web
// page saved as one file (MHTML); .srt SubRip; .vtt or .webvtt WebVTT. A
// file whose header is that of an MHTML file a browser saved (a
// Snapshot-Content-Location field, or From "<Saved by ...>", with a
// multipart/related Content-Type) is MHTML whatever its name. A zip archive
// whose first member is "mimetype" saying application/epub+zip is EPUB
// whatever its name, and a text that begins, after a byte order mark,
// with WEBVTT followed by a space, a tab, a line end or nothing is
// WebVTT; SubRip is not guessed from content.
// Without one of those, an input that begins with an XML declaration and
// whose first element is html (in any namespace prefix) is XHTML: the
// declaration makes it XML. Any other input that begins with
// markup (a document type declaration, an XML declaration, a comment, or
// an html, head or body tag), whose first element is svg (an SVG image,
// with or without an XML declaration or a namespace prefix), or that has
// a tag of a common HTML element in its first 4 KiB, is HTML, and any
// other plain text: Markdown, CSV, notebooks, JSON and YAML
// are not guessed from content, since reading plain text as Markdown or
// CSV would take characters out of it or split it where its author did
// not, and a text is JSON, YAML or a notebook only by its name.
func Detect(name string, src []byte) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv":
		return "csv"
	case ".tsv", ".tab":
		return "tsv"
	case ".html", ".htm", ".shtml":
		return "html"
	case ".xhtml":
		return "xhtml"
	case ".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mdwn", ".mdc", ".qmd", ".rmd":
		return "md"
	case ".txt", ".text":
		return "txt"
	case ".epub":
		return "epub"
	case ".ipynb":
		return "ipynb"
	case ".json", ".jsonl", ".ndjson", ".jsonlines", ".geojson", ".jsonc":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".mht", ".mhtml":
		return "mht"
	case ".srt":
		return "srt"
	case ".vtt", ".webvtt":
		return "vtt"
	}
	if bytes.HasPrefix(src, []byte("PK\x03\x04")) && len(src) >= 58 && string(src[30:58]) == "mimetypeapplication/epub+zip" {
		return "epub"
	}
	if isMHTML(src) {
		return "mht"
	}
	if isWebVTT(src) {
		return "vtt"
	}
	head := src[:min(len(src), 4096)]
	if bytes.HasPrefix(head, []byte{0xFF, 0xFE}) || bytes.HasPrefix(head, []byte{0xFE, 0xFF}) {
		head = bytes.ReplaceAll(head[2:], []byte{0}, nil)
	}
	head = bytes.ToLower(bytes.TrimLeft(bytes.TrimPrefix(head, []byte("\xEF\xBB\xBF")), " \t\r\n\f"))
	if xmlHTMLRoot(head) {
		return "xhtml"
	}
	// An SVG image (its first element svg, with or without the SVG
	// namespace) is markup whether or not it has an XML declaration.
	if string(firstElement(head)) == "svg" {
		return "html"
	}
	for _, p := range []string{"<!doctype", "<html", "<?xml", "<!--", "<head", "<body"} {
		if bytes.HasPrefix(head, []byte(p)) {
			return "html"
		}
	}
	for i := bytes.IndexByte(head, '<'); i >= 0; {
		j := i + 1
		if j < len(head) && head[j] == '/' {
			j++
		}
		k := j
		for k < len(head) && (head[k] >= 'a' && head[k] <= 'z' || head[k] >= '0' && head[k] <= '9') {
			k++
		}
		if k < len(head) && htmlTags[string(head[j:k])] && strings.IndexByte(" \t\r\n/>", head[k]) >= 0 {
			return "html"
		}
		n := bytes.IndexByte(head[i+1:], '<')
		if n < 0 {
			break
		}
		i += 1 + n
	}
	return "txt"
}

var htmlTags = map[string]bool{}

func init() {
	for _, t := range strings.Fields("html head body title meta link script style div p br span a table tr td th " +
		"b i em strong u ul ol li h1 h2 h3 h4 h5 h6 img pre code blockquote form input section article nav header footer main") {
		htmlTags[t] = true
	}
}

// Extract reads a document with default settings. It is
// (&Extractor{}).Extract.
func Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).Extract(ctx, r, size, opts)
}

// ExtractFile opens the named file and extracts it with default settings.
func ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).ExtractFile(ctx, path, opts)
}

// ExtractFile opens the named file and extracts it. The file name is
// recorded as the document's source name unless opts.Name is set.
func (e *Extractor) ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	o := gofastcore.Options{}
	if opts != nil {
		o = *opts
	}
	if o.Name == "" {
		o.Name = path
	}
	return e.Extract(ctx, f, st.Size(), &o)
}

// Extract reads size bytes of one of the formats of Formats (HTML, XHTML,
// Markdown, plain text, EPUB, csv, tsv, a Jupyter notebook, JSON, YAML,
// MHTML, SubRip, WebVTT) from r, in the format e.Format names or Detect
// decides from Options.Name and the content, and returns the document.
// HTML, XHTML, Markdown and plain text are one part of kind body; an
// EPUB is a part of kind chapter for each chapter of its spine; an MHTML
// file is one part of kind body, its page, and its other parts are
// stored images and embedded documents; csv and tsv are one part of kind sheet, named by the
// file, whose rows are table blocks; a notebook is one part of kind body;
// JSON and YAML are one part of kind body of code blocks, their text as
// written; SubRip and WebVTT are one part of kind body, a paragraph per
// cue (see subtitles.go).
// With the whole document (Options.Parts unset), script and
// style text, hidden form values and an EPUB's images no chapter shows
// follow in a part of kind stored.
//
// An error wraps one of the gofastcore errors: ErrLimitExceeded when the
// input is larger than Limits.MaxInputBytes, an EPUB's archive has more
// members than MaxArchiveMembers, its container.xml or package document
// is larger than 16 MiB or the decode budget, or its encryption.xml is
// too large to be read in full; ErrNoPartsSelected when Options.Parts
// selects no part (part 1 of HTML, Markdown, plain text, csv, tsv or a
// notebook, a chapter of an EPUB); ErrMalformed when r cannot be read, an
// EPUB's archive, package document or encryption.xml cannot be read, or a
// notebook is not a JSON object with cells; ErrUnsupported for a Format
// this library does not have, an EPUB whose selected chapters are all
// encrypted, or a notebook of format version 1 or 2. An EPUB whose
// encryption.xml cannot be read in full
// has no chapter read, since any may be encrypted. Any input that can be
// read is a document of its format: tag soup is recovered from the way
// browsers recover from it.
func (e *Extractor) Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	doc, err := e.extract(ctx, r, size, opts)
	if doc != nil {
		// A shared code is raised once on a part or on the document (core's
		// README, Warnings).
		doc.Warnings = oneWarningPerCode(doc.Warnings)
		for i := range doc.Parts {
			doc.Parts[i].Warnings = oneWarningPerCode(doc.Parts[i].Warnings)
		}
	}
	return doc, err
}

// oneWarningPerCode makes the warnings with one code, but for
// limit.exceeded (one for each bound reached) and warnings.omitted, one
// warning where the first was: its messages joined with "; ", each said
// once, at the highest of their severities.
func oneWarningPerCode(ws []gofastcore.Warning) []gofastcore.Warning {
	out := ws[:0]
	for _, w := range ws {
		j := -1
		if w.Code != gofastcore.WarnLimitExceeded && w.Code != gofastcore.WarnWarningsOmitted {
			for k := range out {
				if out[k].Code == w.Code {
					j = k
					break
				}
			}
		}
		if j < 0 {
			out = append(out, w)
			continue
		}
		if !strings.Contains("; "+out[j].Message+"; ", "; "+w.Message+"; ") {
			out[j].Message += "; " + w.Message
		}
		out[j].Severity = max(out[j].Severity, w.Severity)
	}
	return out
}

func (e *Extractor) extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts == nil {
		opts = &gofastcore.Options{}
	}
	if size < 0 {
		return nil, fmt.Errorf("gofasthtml: negative size: %w", gofastcore.ErrMalformed)
	}
	if size > gofastcore.ResolveLimit(opts.Limits.MaxInputBytes, DefaultMaxInputBytes) {
		return nil, fmt.Errorf("gofasthtml: input of %d bytes is larger than the limit: %w", size, gofastcore.ErrLimitExceeded)
	}
	src := inputBuffer(size)
	if n, err := r.ReadAt(src, 0); n < len(src) {
		releaseInput(src)
		if err == nil || errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("gofasthtml: reading input: %v: %w", err, gofastcore.ErrMalformed)
	}

	format := e.Format
	if format == "" {
		format = Detect(opts.Name, src)
	}
	switch format {
	case "html", "xhtml", "md", "txt", "csv", "tsv", "json", "yaml", "ipynb", "srt", "vtt":
		// What these keep of the input is copied (TestInputReused), so
		// its buffer goes to the next input. An EPUB's or an MHTML file's
		// is not reused.
		defer releaseInput(src)
		var free func()
		src, free = protect(src)
		defer free()
	}
	mime, known := mimeTypes[format]
	if !known {
		return nil, fmt.Errorf("gofasthtml: format %q: %w", format, gofastcore.ErrUnsupported)
	}
	if (format == "csv" || format == "tsv") && e.Delimiter != 0 && !usableDelimiter(e.Delimiter) {
		return nil, fmt.Errorf("gofasthtml: delimiter %q: %w", e.Delimiter, gofastcore.ErrUnsupported)
	}
	if format != "epub" && (!opts.Parts.Contains(1) || opts.Parts.Last != 0 && opts.Parts.First > opts.Parts.Last) {
		return nil, fmt.Errorf("gofasthtml: a document has one part: %w", gofastcore.ErrNoPartsSelected)
	}

	ctx, text := gofastcore.WithTextBudget(ctx, opts.Limits)
	defer text.Close()
	ctx, decode := gofastcore.WithDecodeBudget(ctx, opts.Limits, DefaultMaxDecodedBytes)
	defer decode.Close()

	doc := gofastcore.New(format)
	doc.Source = gofastcore.Source{Format: format, Name: opts.Name, MIME: mime, Size: size}
	if format == "epub" {
		return e.epub(ctx, doc, src, opts, text, decode)
	}
	if format == "csv" || format == "tsv" {
		return e.csv(ctx, doc, src, format, opts, text, decode)
	}
	if format == "mht" {
		return e.mhtml(ctx, doc, src, opts, text, decode)
	}
	if format == "ipynb" {
		return e.notebook(ctx, doc, src, opts, text, decode)
	}
	if format == "json" || format == "yaml" {
		return e.dataText(ctx, doc, src, format, opts, text, decode)
	}
	if format == "srt" || format == "vtt" {
		return e.subtitles(ctx, doc, src, format, opts, text, decode)
	}
	part := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	t := &tally{}
	var fm frontMatter
	pc := pageConfig{opts: opts, text: text, decode: decode, charset: e.Charset, frontMatter: &fm}
	if format == "xhtml" {
		// Read as HTML is, but for its self-closing tags, as an EPUB's
		// chapters and MHTML's XHTML parts are.
		format, pc.xhtml = "html", true
	}
	res, err := e.page(ctx, src, format, pc, &part, t)
	if err != nil {
		return nil, err
	}
	if res != nil {
		doc.Metadata = res.Meta
	}
	if fm.lang != "" {
		cut, listLeft := applyFrontMatter(&doc.Metadata, fm, &t.controls)
		if cut > 0 {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("%s of the front matter cut or left out in the metadata (whole in its block): values cut at %d bytes, values whose key path is longer than %d bytes left out", count(cut, "value", "values"), MaxMetaValue, maxFrontMatterKey))
		}
		if listLeft > 0 {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("%s of the front matter left out of the metadata past %d (whole in its block)", count(listLeft, "author or keyword", "authors and keywords"), blocks.MaxMetaList))
		}
		// What was read past in the front matter: one warning, a code
		// being raised once on the document.
		var repaired []string
		if fm.notYAML != "" {
			repaired = append(repaired, "the front matter is not YAML ("+fm.notYAML+"); its values were read line by line as key: value")
		}
		if fm.notPrintable > 0 {
			repaired = append(repaired, "the front matter has "+count(fm.notPrintable, "character", "characters")+
				" YAML does not allow (control characters but tab and line breaks, U+FFFE, U+FFFF), read as the text around them")
		}
		if fm.notTOML > 0 {
			repaired = append(repaired, "the TOML front matter has "+count(fm.notTOML, "string", "strings")+" not valid in TOML (an escape TOML does not have, or a quote not escaped); each is in the metadata as written between its quotes")
		}
		if len(repaired) > 0 {
			doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired, strings.Join(repaired, "; "))
		}
		if fm.valuesCut {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("the front matter has more than %d values; those past it are in its block only, not in the metadata", maxFrontMatterKeys))
		}
	}
	doc.Parts = append(doc.Parts, part)
	if len(t.stored) > 0 && opts.Parts == (gofastcore.PartRange{}) {
		stored := gofastcore.Part{Kind: gofastcore.PartStored, Number: 2, Blocks: t.stored}
		stored.Finish()
		doc.Parts = append(doc.Parts, stored)
	}
	t.finish(doc)
	return doc, nil
}

// tally collects what the pages of a document found that concerns the
// document as a whole.
type tally struct {
	active        blocks.Acts
	external      blocks.Refs
	meta          metaCuts
	charsets      []string           // declared encodings not decoded, each once
	charsetCount  map[string]int     // how many pages declare each
	transport     string             // Extractor.Charset, when not decoded
	controls      int                // control characters dropped from document-level text: metadata, outline
	detected      []string           // encodings recognised from the bytes, each once
	detectedCount map[string]int     // how many pages were read in each
	stored        []gofastcore.Block // for the stored part
}

// sniffed records what the encoding sniffing of a page found, and
// returns ErrEncodingUnknown when nothing was certain, unless the page is
// a chapter of an EPUB, which is then read as windows-1252.
func (t *tally) sniffed(enc *charset.Result, chapter bool) error {
	if enc.Transport != "" {
		t.transport = blocksLabel(enc.Transport)
	}
	if enc.Unknown && !chapter {
		return ErrEncodingUnknown
	}
	if enc.Guessed || enc.Unknown {
		label := enc.Enc.String()
		if enc.Unknown {
			label += " (not determined)"
		}
		if t.detectedCount[label] == 0 {
			if t.detectedCount == nil {
				t.detectedCount = map[string]int{}
			}
			t.detected = append(t.detected, label)
		}
		t.detectedCount[label]++
	}
	return nil
}

// finish adds the document's warnings.
func (t *tally) finish(doc *gofastcore.Document) {
	if t.controls > 0 {
		doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(t.controls, "the document's metadata and outline"))
	}
	if len(t.detected) == 1 && t.detectedCount[t.detected[0]] == 1 {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextEncodingDetected,
			fmt.Sprintf("no encoding is declared and the text is not UTF-8; it was read as %s, recognised from its bytes; "+
				"if that is wrong, give the encoding with Extractor.Charset (command: -charset)", t.detected[0]))
	} else if len(t.detected) > 0 {
		pages := 0
		var list []string
		for _, c := range t.detected {
			pages += t.detectedCount[c]
			list = append(list, fmt.Sprintf("%s in %d", c, t.detectedCount[c]))
		}
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextEncodingDetected,
			fmt.Sprintf("%d chapters declare no encoding and are not UTF-8; they were read as %s, recognised from their bytes",
				pages, strings.Join(list, ", ")))
	}
	if t.transport != "" {
		doc.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			fmt.Sprintf("the encoding %q was given with the input and is not decoded; it was ignored", t.transport))
	}
	if len(t.charsets) == 1 && t.charsetCount[t.charsets[0]] == 1 {
		doc.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			fmt.Sprintf("the document declares the encoding %q, which is not decoded; it was read as windows-1252", t.charsets[0]))
	} else if len(t.charsets) > 0 {
		// One warning for the document, however many chapters declare
		// encodings: each label once, with the number of chapters.
		pages := 0
		var list []string
		for i, c := range t.charsets {
			pages += t.charsetCount[c]
			if i < 8 {
				list = append(list, fmt.Sprintf("%q in %d", c, t.charsetCount[c]))
			}
		}
		if n := len(t.charsets) - len(list); n > 0 {
			list = append(list, fmt.Sprintf("and %d more", n))
		}
		doc.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			fmt.Sprintf("%d chapters declare an encoding that is not decoded (%s); they were read as windows-1252", pages, strings.Join(list, ", ")))
	}
	if msg := gofastcore.ActiveContentMessage(t.active.Items()); msg != "" {
		doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputActiveContent, msg)
	}
	if n := t.external.Total(); n > 0 {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference,
			gofastcore.ExternalReferenceMessage(n, t.external.Detail()))
	}
	t.meta.warn(doc)
}

// metaCuts counts what the bounds on a page's metadata cut.
type metaCuts struct {
	values, authors, keywords, names int
	lang                             bool
}

func (m *metaCuts) add(r *blocks.Result) {
	m.values += r.MetaCut
	m.authors += r.AuthorsLeftOut
	m.keywords += r.KeywordsLeftOut
	m.names += r.MetaNamesLeftOut
	m.lang = m.lang || r.LangLeftOut
}

// warn adds a limit.exceeded to the document for each bound reached.
func (m *metaCuts) warn(doc *gofastcore.Document) {
	if m.values > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(m.values, "metadata value is", "metadata values are")+fmt.Sprintf(" longer than %d KiB and cut there", blocks.MaxMeta>>10))
	}
	if m.authors > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the page declares more than %d authors; %s left out", blocks.MaxMetaList, count(m.authors, "was", "were")))
	}
	if m.keywords > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the page has more than %d keyword declarations; %s left out", blocks.MaxMetaList, count(m.keywords, "was", "were")))
	}
	if m.names > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("meta elements of more than %d names, or with a name longer than %d bytes: %s left out of the metadata", blocks.MaxMetaList, blocks.MaxMetaName-len(blocks.ExtraMetaPrefix), count(m.names, "was", "were")))
	}
	if m.lang {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the html element's lang is longer than %d bytes and was left out", blocks.MaxLang))
	}
}

// pageConfig is what reading one page needs besides its bytes.
type pageConfig struct {
	opts   *gofastcore.Options
	text   *gofastcore.TextBudget
	decode *gofastcore.DecodeBudget
	// xhtml reads self-closing tags as XML does (EPUB content, MHTML's
	// XHTML parts, the xhtml format).
	xhtml bool
	// values are the attribute values the HTML a Markdown text became
	// gives apart (md.HTML.Values).
	values []md.Value
	// image resolves an image address, as for EPUB, where images are in
	// the archive.
	image    func(src string) (blocks.ImageRef, bool)
	internal func(ref string) bool
	// path and link: the page's member in its container, and how a link
	// is written with the member it names (blocks.Config).
	path string
	link func(ref string) string
	// charset is the caller's transport-layer encoding label.
	charset string
	// chapter: the page is a chapter of an EPUB.
	chapter bool
	// pageTargets and pageStart: where the publication's page list says
	// the pages of an EPUB chapter begin (blocks.Config).
	pageTargets map[string]string
	pageStart   string
	// notebook: the pages are the cells of a notebook.
	notebook bool
	// frontMatter, when set, receives the front matter of a Markdown
	// text, whose block page puts first in the part.
	frontMatter *frontMatter
	// noDataElsewhere counts the images whose data image reported
	// missing for a reason warned of elsewhere (a limit, encryption),
	// which image.unsupported_encoding leaves out.
	noDataElsewhere func() int
}

// page reads one document, an HTML page, Markdown or plain text, or a
// chapter of an EPUB, into part, and calls Finish on it. What
// concerns the whole document goes to t. It returns the result of the
// walk, nil for plain text.
func (e *Extractor) page(ctx context.Context, src []byte, format string, pc pageConfig, part *gofastcore.Part, t *tally) (*blocks.Result, error) {
	text, decode := pc.text, pc.decode
	enc := charset.SniffText(src, pc.charset)
	if format == "html" {
		enc = charset.SniffHTML(src, pc.charset)
		if pc.xhtml && enc.From != charset.FromBOM && enc.From != charset.FromTransport {
			// XHTML is XML: after a byte order mark and the caller's
			// label, its XML declaration names its encoding, before a
			// <meta> declaration and the bytes.
			if label, ok := xmldecl.Encoding(src); ok {
				enc = xmldecl.Declared(label, enc.Transport)
			}
		}
	}
	if err := t.sniffed(&enc, pc.chapter); err != nil {
		return nil, err
	}
	if enc.Unsupported {
		label := blocksLabel(enc.Declared)
		if t.charsetCount[label] == 0 {
			if t.charsetCount == nil {
				t.charsetCount = map[string]int{}
			}
			t.charsets = append(t.charsets, label)
		}
		t.charsetCount[label]++
	}
	decoded, m, invalid, cut := charset.Decode(src, enc, max(decode.Left(), 0))
	decoded, free := protect(decoded)
	defer free()
	decode.Take(int64(len(decoded)))
	if invalid > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			invalidMessage(invalid, enc.Enc.String()))
	}
	if cut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("the rest of the input was not read"))
	}

	if format == "txt" {
		spent := plainText(ctx, decoded, m.Source, text, part)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if spent {
			part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.TextLimitMessage("the body is cut off there"))
		}
		cut = cut || spent
		if len(part.Blocks) == 0 && !cut {
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "no text")
		}
		part.Finish()
		return nil, nil
	}

	page, source := decoded, m.Source
	var fm frontMatter
	mdReplaced := 0 // character references the Markdown read as U+FFFD
	if format == "md" {
		mdText := decoded
		if pc.frontMatter != nil {
			var ok bool
			if fm, ok = findFrontMatter(decoded); ok {
				// The Markdown is read with the front matter's lines blank,
				// so that offsets stay those of the text.
				mdText = bytes.Clone(decoded)
				for i := fm.start; i < fm.end; i++ {
					if mdText[i] != '\n' && mdText[i] != '\r' {
						mdText[i] = ' '
					}
				}
				*pc.frontMatter = fm
			}
		}
		d, err := md.Parse(ctx, string(mdText))
		if err != nil {
			return nil, err
		}
		// The HTML the Markdown becomes counts as decoded bytes.
		// The renderer stops at the limit between two pieces of inline
		// content, so that the last piece written can go past it.
		h := d.Render(int(min(max(decode.Left(), 0), math.MaxInt32)))
		took := decode.Take(int64(len(h.B)))
		if !cut {
			switch {
			case h.Cut:
				cut = true
				part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.DecodeLimitMessage("while the Markdown was rendered; the rest was not read"))
			case !took:
				cut = true
				part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.DecodeLimitMessage("by the HTML the Markdown became"))
			}
		}
		page = h.B
		source = func(i int) int64 { return m.Source(h.Source(i)) }
		mdReplaced = h.Replaced
		pc.values = h.Values
	}

	var fmBlock []gofastcore.Block
	if fm.lang != "" {
		b := frontMatterBlock(decoded, fm, m.Source, &t.controls)
		if strings.TrimSpace(b.Text) != "" && text.Take(gofastcore.BlockCost+len(b.Text)) {
			fmBlock = append(fmBlock, b)
		}
	}
	w, err := e.walk(ctx, page, source, pc)
	if err != nil {
		return nil, err
	}
	w.replaced += mdReplaced
	part.Blocks = w.res.Blocks
	if len(fmBlock) > 0 {
		part.Blocks = append(fmBlock, part.Blocks...)
	}
	e.report(part, w, cut, pc, t)
	return w.res, nil
}

// walked is what reading an HTML page into blocks found: the result of
// the walk, the bounds of the tree builder reached, and whether elements
// were nested deeper than the limit.
type walked struct {
	res  *blocks.Result
	caps dom.Caps
	// flattened counts the elements at the depth limit, whose content
	// was read side by side.
	flattened int
	// replaced counts the character references to no character read as
	// U+FFFD, in the page and the Markdown it was made of; those in
	// iframe srcdoc documents and HTML documents in data: addresses are
	// in res.FrameReplaced.
	replaced int
	// left ends the warning that the text budget cut the part off, as
	// with the number of a notebook's cells not read.
	left string
}

// walk reads an HTML page, or the HTML a Markdown text became, into
// blocks. source maps its offsets to the input's; nil gives none.
func (e *Extractor) walk(ctx context.Context, page []byte, source func(int) int64, pc pageConfig) (walked, error) {
	opts := pc.opts
	tree, err := dom.Parse(ctx, page, dom.Options{MaxDepth: e.MaxDepth, XHTML: pc.xhtml, Given: given(pc.values, pc.text)})
	if err != nil {
		return walked{}, err
	}
	// The result of the walk shares no memory with the tree (blocks'
	// TestNoAliasOfPage), which is given back for the next page.
	defer tree.Release()
	res, err := blocks.Walk(ctx, tree.Root, blocks.Config{
		Spans: opts.Spans, Images: opts.Images, Budget: pc.text, Decode: pc.decode, Source: source, Image: pc.image, Internal: pc.internal, Path: pc.path, Link: pc.link,
		PageTargets: pc.pageTargets, PageStart: pc.pageStart, MaxDepth: e.MaxDepth, Values: pc.values,
	})
	if err != nil {
		return walked{}, err
	}
	// A value written into text (lexer.Given) that the text budget
	// refused ended the page there.
	res.Cut = res.Cut || tree.Cut
	return walked{res: res, caps: tree.Caps, flattened: tree.Flattened, replaced: tree.Replaced}, nil
}

// given is what the HTML a Markdown text became holds apart (values) for
// the parser, whose text takes the values it writes in from text; nil
// for none.
func given(values []md.Value, text *gofastcore.TextBudget) *lexer.Given {
	if len(values) == 0 {
		return nil
	}
	marks := make([]int, len(values))
	for i, v := range values {
		marks[i] = v.At
	}
	return &lexer.Given{
		Marks: marks,
		Value: func(at int) string {
			i, _ := slices.BinarySearchFunc(values, at, func(v md.Value, at int) int { return cmp.Compare(v.At, at) })
			return values[i].Value
		},
		Take: text.Take,
	}
}

// report adds to part, whose blocks are set, the warnings of what the
// walks of its pages found, and calls Finish on it. cut says that the
// input was cut off before the walk, which was warned of. What concerns
// the whole document goes to t.
func (e *Extractor) report(part *gofastcore.Part, w walked, cut bool, pc pageConfig, t *tally) {
	opts, res := pc.opts, w.res
	if n := w.flattened + res.FrameFlattened; n > 0 {
		// A bound that cuts the structure: limit.exceeded (core's README,
		// Bounded input), naming what was flattened.
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("elements are nested deeper than the limit (Extractor.MaxDepth, %d) or more than %d are open at once: the content of %s at the limit was placed beside it, not inside; the text is all there, with its display reasons, but not the nesting below the limit",
				e.maxDepth(), dom.DefaultMaxStack, count(n, "element", "elements")))
	}
	if res.FrameDepth {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			"an iframe srcdoc document is nested at the depth limit and was not read")
	}
	if res.FrameDecode && !cut {
		cut = true
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("in an iframe srcdoc document; the rest of it was not read"))
	}
	if n := res.DataFrameDepth; n > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(n, "HTML document in a data: address of a frame, embed or object is nested at the depth limit and was not read",
				"HTML documents in data: addresses of frames, embeds or objects are nested at the depth limit and were not read"))
	}
	if n := res.DataCut; n > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(n, "data: address read as text (an HTML document, code) was cut there; the rest of it was not read",
				"data: addresses read as text (HTML documents, code) were cut there; the rest of each was not read")))
	}
	if msg := dataRepairedMessage(res); msg != "" {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, msg)
	}
	if n := res.DataInvalid; n > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			count(n, "byte sequence", "byte sequences")+" in the text read from data: addresses "+
				map[bool]string{true: "is", false: "are"}[n == 1]+" not valid in the encoding read and "+
				map[bool]string{true: "is", false: "are"}[n == 1]+" read as U+FFFD")
	}
	if l := res.DataCharsetIgnored; l.N > 0 {
		part.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			count(l.N, "data: address names in its charset parameter an encoding", "data: addresses name in their charset parameter an encoding")+
				" that is not decoded ("+quotedLabels(l)+"); it was ignored")
	}
	if l := res.DataCharsetUnsupported; l.N > 0 {
		part.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			count(l.N, "HTML document in a data: address declares an encoding", "HTML documents in data: addresses declare an encoding")+
				" that is not decoded ("+quotedLabels(l)+"); "+map[bool]string{true: "it was", false: "they were"}[l.N == 1]+" read as windows-1252")
	}
	if l := res.DataEncodingGuessed; l.N > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextEncodingDetected,
			count(l.N, "data: address read as text declares no encoding and is not UTF-8; it was",
				"data: addresses read as text declare no encoding and are not UTF-8; they were")+
				" read as "+labelList(l, false)+", recognised from the bytes")
	}
	caps := w.caps
	caps.Add(res.FrameCaps)
	builderCaps(part, caps)
	if n := w.replaced + res.FrameReplaced; n > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			replacedMessage(n))
	}
	if res.Cut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			textCutMessage(part.Kind)+w.left)
	}
	t.active.Add(&res.Active)
	t.external.Add(&res.External)
	if !pc.chapter && !pc.notebook {
		// An EPUB chapter's metadata is not the document's: only its
		// title is used, as the chapter's name. A notebook's is in its
		// JSON, not in the HTML of its cells.
		t.meta.add(res)
	}
	if res.AnchorsLeftOut > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(res.AnchorsLeftOut, "element has an id", "elements have an id")+fmt.Sprintf(" (or an a its name) longer than %d bytes, not used as Loc.Anchor", blocks.MaxAnchor))
	}
	if res.PageLabelsLeftOut > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(res.PageLabelsLeftOut, "page-break marker has a label", "page-break markers have a label")+fmt.Sprintf(" longer than %d bytes, not used as Loc.PageLabel: the blocks on those pages have none", blocks.MaxPageLabel))
	}
	if res.AnchorSpansLeftOut > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(res.AnchorSpansLeftOut, "id inside a block has", "ids inside a block have")+fmt.Sprintf(" no anchor span: %d were open, or waiting for text, at once", blocks.MaxOpenAnchors))
	}
	if res.Controls > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(res.Controls, "the text"))
	}
	// Worded as go-fast-xml words MathML it reads as plain text. What the
	// page gives in a data: address and is not read is counted too.
	unread := append([]gofastcore.Unread{
		{N: res.MathML, One: "MathML formula (its text kept as plain text)", Many: "MathML formulas (their text kept as plain text)"},
	}, res.Inline.Unread()...)
	if msg := gofastcore.UnreadContentMessage(unread); msg != "" {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
	}
	if res.LanguagesLeftOut > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			count(res.LanguagesLeftOut, "code block declares a language", "code blocks declare a language")+fmt.Sprintf(" longer than %d bytes, left out", blocks.MaxLang))
	}
	t.stored = append(t.stored, res.Stored...)
	if n := res.ImageBudget; n > 0 {
		msg := gofastcore.DecodeLimitMessage("1 data: image was not decoded and has no ID or data")
		if n > 1 {
			msg = gofastcore.DecodeLimitMessage(fmt.Sprintf("%d data: images were not decoded and have no ID or data", n))
		}
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg)
	}
	noData := res.ImageData
	if pc.noDataElsewhere != nil {
		noData -= pc.noDataElsewhere()
	}
	if noData > 0 && opts.Images == gofastcore.ImagesData {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnImageUnsupportedEncoding,
			fmt.Sprintf("%d images could not be decoded or read; their blocks have no data", noData))
	}
	if !res.Cut && !cut {
		hasText := false
		for i := range part.Blocks {
			if part.Blocks[i].Kind != gofastcore.KindImage || part.Blocks[i].Text != "" {
				hasText = true
				break
			}
		}
		switch {
		case hasText:
		case res.Images > 0:
			part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, fmt.Sprintf("%d images, no text", res.Images))
		default:
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "no text and no images")
		}
	}
	part.Finish()
}

// dataRepairedMessage is the input.repaired message for the data:
// addresses read as text whose encoding breaks its rules, "" for none.
func dataRepairedMessage(res *blocks.Result) string {
	var parts []string
	if n := res.DataBase64Repaired; n > 0 {
		parts = append(parts, count(n, "data: address has base64 that breaks its rules", "data: addresses have base64 that breaks its rules")+
			" (a character outside its alphabet, padding out of place, or a length base64 cannot have); what could not be read as base64 was left out")
	}
	if n := res.DataPercentRepaired; n > 0 {
		parts = append(parts, count(n, "percent-encoded data: address has", "percent-encoded data: addresses have")+
			" a % not followed by two hexadecimal digits, kept as written")
	}
	return strings.Join(parts, "; ")
}

// quotedLabels lists the labels of l quoted: "koi8-u", "x".
func quotedLabels(l blocks.Labels) string {
	return labelList(l, true)
}

// labelList lists the labels of l, quoted or not, saying when there are
// more than it lists.
func labelList(l blocks.Labels, quoted bool) string {
	list := make([]string, len(l.List))
	for i, s := range l.List {
		s = blocksLabel(s)
		if quoted {
			s = fmt.Sprintf("%q", s)
		}
		list[i] = s
	}
	out := strings.Join(list, ", ")
	if l.More {
		out += fmt.Sprintf(" and others (only the first %d listed)", blocks.MaxLabels)
	}
	return out
}

// textCutMessage is the message of the warning that the text budget cut
// a part of kind k off, worded as every go-fast library words it.
func textCutMessage(k gofastcore.PartKind) string {
	return gofastcore.TextLimitMessage("the " + k.String() + " is cut off there")
}

// count says n of a thing: "1 image", "2 images".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// invalidMessage is the text.unmapped_glyphs message for n byte sequences
// that are not valid in the encoding enc, each read as U+FFFD.
func invalidMessage(n int, enc string) string {
	if enc == "utf-8" {
		enc = "UTF-8" // as the series writes it; other encodings keep their label
	}
	return count(n, "byte sequence is", "byte sequences are") + " not valid " + enc + " and " +
		map[bool]string{true: "is", false: "are"}[n == 1] + " read as U+FFFD"
}

// replacedMessage is the text.unmapped_glyphs message for n character
// references to no character, each read as U+FFFD.
func replacedMessage(n int) string {
	return count(n, "character reference names", "character references name") + " no character (&#0;, a surrogate or a number past U+10FFFF) and " +
		map[bool]string{true: "is", false: "are"}[n == 1] + " read as U+FFFD"
}

// builderCaps warns of the bounds of the tree builder that were reached,
// once each in the part.
func builderCaps(part *gofastcore.Part, c dom.Caps) {
	if c.Formatting {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("more than %d formatting elements (a, b, i, font and the like) were open at once; the earliest were dropped from the list of those reopened after a block, so text after a block that closed them does not have their spans, anchors or the display they declare", dom.MaxFormatting))
	}
	if c.Clones {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			"the bound on formatting elements reopened after blocks (a quarter of the input's size plus 4096) was reached; past it they apply to what follows but are not put in the tree, so that text does not have their spans or anchors")
	}
	if c.Styles > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%s longer than %d KiB; the declarations past %d KiB were not read", count(c.Styles, "style attribute is", "style attributes are"), css.MaxLen>>10, css.MaxLen>>10))
	}
}

// blocksLabel makes a declared encoding label safe to quote.
func blocksLabel(s string) string {
	out := []rune{}
	for _, r := range s {
		if r < 0x20 || r == 0x7F || r >= 0x80 && r < 0xA0 {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// controlsMessage says that n control characters were removed from what.
func controlsMessage(n int, what string) string {
	return count(n, "control character", "control characters") + " with no meaning as text " +
		map[bool]string{true: "was", false: "were"}[n == 1] + " removed from " + what
}

// Input buffers are reused from one document to the next, in classes of
// powers of two from 64 KiB to 8 MiB; a larger input has a buffer of its
// own. Go empties the pools as it collects garbage, so what they hold is
// bounded by what the workers use at once.
const (
	minInputClass = 16 // 64 KiB
	maxInputClass = 23 // 8 MiB
)

var inputPools [maxInputClass + 1]sync.Pool

func inputClass(size int64) int {
	c := minInputClass
	for c <= maxInputClass && int64(1)<<c < size {
		c++
	}
	return c
}

// inputBuffer returns a buffer of size bytes, from a pool when there is
// one of its class.
func inputBuffer(size int64) []byte {
	c := inputClass(size)
	if c > maxInputClass {
		return make([]byte, size)
	}
	if p, ok := inputPools[c].Get().(*[]byte); ok {
		return (*p)[:size]
	}
	return make([]byte, size, int64(1)<<c)
}

// poisonReleased, set by the tests, overwrites each buffer releaseInput
// is given, so that a document still sharing its memory changes at once
// and in every test, not only when another document happens to reuse it.
var poisonReleased atomic.Bool

// protectInput, set by the tests, gives a copy of b in memory that
// faults on a write, and the function that frees it: nothing may write
// into the text being read, whose bytes the locations of what follows are
// found in.
var protectInput func(b []byte) (ro []byte, free func())

// protect gives b as protectInput does, when the tests set it; else b.
func protect(b []byte) ([]byte, func()) {
	if protectInput == nil {
		return b, func() {}
	}
	return protectInput(b)
}

// releaseInput gives a buffer of inputBuffer back: nothing may use it
// after.
func releaseInput(b []byte) {
	if poisonReleased.Load() {
		for i := range b[:cap(b)] {
			b[:cap(b)][i] = 0xFF
		}
	}
	c := inputClass(int64(cap(b)))
	if c > maxInputClass || int64(cap(b)) != int64(1)<<c {
		return
	}
	b = b[:cap(b)]
	inputPools[c].Put(&b)
}

// maxDepth is the bound on element nesting: Extractor.MaxDepth, or
// DefaultMaxDepth.
func (e *Extractor) maxDepth() int {
	if e.MaxDepth > 0 {
		return e.MaxDepth
	}
	return DefaultMaxDepth
}

// xmlHTMLRoot reports whether head (lowercase, white space and byte order
// mark taken off the front) begins with an XML declaration and its first
// element, after comments, processing instructions and a document type
// declaration, is html, with or without a namespace prefix.
func xmlHTMLRoot(head []byte) bool {
	if len(head) < 6 || !bytes.HasPrefix(head, []byte("<?xml")) || strings.IndexByte(" \t\r\n?", head[5]) < 0 {
		return false
	}
	return string(firstElement(head)) == "html"
}

// firstElement returns the name of the first element in head (lowercase,
// white space and byte order mark taken off the front), after comments,
// processing instructions, an XML declaration and a document type
// declaration, without its namespace prefix; nil if head begins with
// anything else (text).
func firstElement(head []byte) []byte {
	for {
		head = bytes.TrimLeft(head, " \t\r\n\f")
		switch {
		case bytes.HasPrefix(head, []byte("<?")):
			i := bytes.Index(head, []byte("?>"))
			if i < 0 {
				return nil
			}
			head = head[i+2:]
		case bytes.HasPrefix(head, []byte("<!--")):
			i := bytes.Index(head[4:], []byte("-->"))
			if i < 0 {
				return nil
			}
			head = head[4+i+3:]
		case bytes.HasPrefix(head, []byte("<!doctype")):
			// An internal subset may hold '>': it ends at "]".
			end := bytes.IndexByte(head, '>')
			if open := bytes.IndexByte(head, '['); open >= 0 && (end < 0 || open < end) {
				close := bytes.IndexByte(head[open:], ']')
				if close < 0 {
					return nil
				}
				end = bytes.IndexByte(head[open+close:], '>')
				if end >= 0 {
					end += open + close
				}
			}
			if end < 0 {
				return nil
			}
			head = head[end+1:]
		case bytes.HasPrefix(head, []byte("<")):
			name := head[1:]
			n := 0
			for n < len(name) && strings.IndexByte(" \t\r\n\f/>", name[n]) < 0 {
				n++
			}
			name = name[:n]
			if i := bytes.IndexByte(name, ':'); i >= 0 {
				name = name[i+1:]
			}
			return name
		default:
			return nil
		}
	}
}
