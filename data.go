package gofasthtml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-html/internal/jsonscan"
	"github.com/go-fast-docs/go-fast-html/internal/yaml"
)

// dataLine is one line of a JSON or YAML file.
type dataLine struct {
	text       []byte // without its line end, control characters dropped
	start, end int    // in the decoded text, its line end included
	blank      bool   // nothing but white space
	controls   int    // control characters dropped
}

// dataText reads a JSON or YAML file into one part of kind body: by its
// structure (jsonStructure, yamlStructure), or, when it is neither, as
// one code block whose language is the format: its text, verbatim but for
// control characters and line ends, from its first line with text to its
// last, never split by size.
func (e *Extractor) dataText(ctx context.Context, doc *gofastcore.Document, src []byte, format string, opts *gofastcore.Options,
	text *gofastcore.TextBudget, decode *gofastcore.DecodeBudget) (*gofastcore.Document, error) {
	part := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	t := &tally{}
	enc := charset.SniffText(src, e.Charset)
	if format == "json" && enc.Unknown {
		// JSON is UTF-8 (RFC 8259, 8.1): text whose encoding is not
		// certain is read as UTF-8, its invalid bytes U+FFFD.
		enc = charset.Result{Enc: charset.UTF8, From: charset.FromDetected}
	}
	if err := t.sniffed(&enc, false); err != nil {
		return nil, err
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
			gofastcore.DecodeLimitMessage(fmt.Sprintf("the rest of the input was not read (%d bytes)",
				int64(len(src))-m.Source(len(decoded)))))
	}

	// JSON and YAML are cut by their structure; text that is neither is
	// one block.
	var (
		s      *dSplitter
		synErr string
		deep   bool // nested deeper than the bound: one block
	)
	switch format {
	case "json":
		sp, se, err := e.jsonStructure(ctx, decoded, m, opts.Name, &part, text)
		if err != nil {
			return nil, err
		}
		s = sp
		switch {
		case se == nil:
		case se.Msg == jsonscan.ErrDepth:
			deep = true
		default:
			synErr = syntaxPlace(decoded, se.Offset) + ": " + se.Msg
		}
	case "yaml":
		sp, se, err := e.yamlStructure(ctx, decoded, m, &part, text)
		if err != nil {
			return nil, err
		}
		s = sp
		switch {
		case se == nil:
		case errors.Is(se, yaml.ErrDepth):
			deep = true
		default:
			synErr = syntaxPlace(decoded, se.Offset) + ": " + se.Msg
		}
	}
	if deep {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the nesting is deeper than %d; the file was read as text, one block", jsonscan.DefaultMaxDepth))
	}
	// Text cut by the decode budget was not read to its end: that it does
	// not end as JSON or YAML says nothing about the file.
	if synErr != "" && !cut {
		if doc.Metadata.Extra == nil {
			doc.Metadata.Extra = map[string]string{}
		}
		msg, n := cleanMeta(synErr) // the message may quote the input
		t.controls += n
		doc.Metadata.Extra[format+".syntax_error"] = msg
	}
	if s != nil {
		if s.spent {
			part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				textCutMessage(part.Kind)+" ("+count(dataLinesFrom(decoded, s.notRead()), "line", "lines")+" not read)")
		}
		if s.rawLines > 0 {
			// The lines are kept as written: nothing is left out, and
			// the message says where they are.
			paths := strings.Join(s.rawPaths, ", ")
			if more := s.rawLines - len(s.rawPaths); more > 0 {
				paths += fmt.Sprintf(" and %d more", more)
			}
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
				count(s.rawLines, "line is", "lines are")+" not JSON and "+map[bool]string{true: "is", false: "are"}[s.rawLines == 1]+
					" kept as written, a code block each ("+paths+")")
		}
		if format == "yaml" {
			// Characters YAML does not allow are read as those around
			// them are: as written, and said.
			if n := yaml.NotPrintable(decoded); n > 0 {
				part.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
					count(n, "character YAML does not allow is", "characters YAML does not allow are")+
						" in the file (control characters but tab and line breaks, U+FFFE, U+FFFF), read as the text around them")
			}
		}
		if s.controls > 0 {
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(s.controls, "the text"))
		}
		if len(part.Blocks) == 0 && !cut && !s.spent {
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "no text")
		}
		part.Finish()
		doc.Parts = append(doc.Parts, part)
		t.finish(doc)
		return doc, nil
	}

	// Text that is neither is one code block, verbatim but for control
	// characters and line ends, from its first line with text to its
	// last: go-fast does not split text by size. Where the text budget
	// ends, the block ends, at a line end when one fits.
	var (
		text0    []byte // the block's text
		keep     int    // its length up to the end of the last line with text
		start    = -1   // where the block begins in decoded
		end      int    // past the line end of its last line with text
		controls int    // dropped from the lines read
		spent    bool   // the text budget ran out
		pending  int    // controls of the blank lines after the last with text
	)
	room := text.Left() - gofastcore.BlockCost
	for pos, n := 0, 0; pos < len(decoded); n++ {
		if n&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		l, next := dataNextLine(decoded, pos)
		if start < 0 && l.blank {
			controls += l.controls // blank lines before the text are in no block
			pos = next
			continue
		}
		size := len(l.text)
		if start >= 0 {
			size++ // the line feed before it
		}
		if !l.blank && int64(len(text0)+size) > room {
			spent = true
			if start < 0 && room > 0 {
				// Not one line fits: the first is cut at a character
				// boundary of the input, its controls dropped after.
				raw := decoded[pos:next]
				cut := min(int(room), len(raw))
				for cut > 0 && cut < len(raw) && !utf8.RuneStart(raw[cut]) {
					cut--
				}
				n := 0
				if t := dropControls(nil, raw[:cut], &n); cut > 0 && len(bytes.TrimSpace(t)) > 0 {
					text0, keep, start, end = t, len(t), pos, pos+cut
					controls += n
				}
			}
			break
		}
		if start < 0 {
			start = pos
		} else {
			text0 = append(text0, '\n')
		}
		text0 = append(text0, l.text...)
		pos = next
		if l.blank {
			pending += l.controls
			continue
		}
		controls += pending + l.controls
		pending, keep, end = 0, len(text0), next
	}
	controls += pending
	emitted := 0
	if keep > 0 {
		text.Take(gofastcore.BlockCost + keep)
		off := m.Source(start)
		part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindCode, Text: string(text0[:keep]),
			Language: format,
			Loc:      gofastcore.Location{Offset: off, Length: m.Source(end) - off}})
		emitted = end
	}
	if spent {
		text.Exhaust()
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			textCutMessage(part.Kind)+" ("+count(dataLinesFrom(decoded, emitted), "line", "lines")+" not read)")
	}
	if controls > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(controls, "the text"))
	}
	if len(part.Blocks) == 0 && !cut && !spent {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "no text")
	}
	part.Finish()
	doc.Parts = append(doc.Parts, part)
	t.finish(doc)
	return doc, nil
}

// dataNextLine reads the line at pos: it ends at LF, CR LF or a lone CR.
// It returns the line and where the next begins.
func dataNextLine(b []byte, pos int) (dataLine, int) {
	i := pos
	for i < len(b) && b[i] != '\n' && b[i] != '\r' {
		i++
	}
	next := i
	switch {
	case i+1 < len(b) && b[i] == '\r' && b[i+1] == '\n':
		next = i + 2
	case i < len(b):
		next = i + 1
	}
	controls := 0
	text := dropControls(nil, b[pos:i], &controls)
	return dataLine{text: text, start: pos, end: next, blank: len(bytes.TrimSpace(text)) == 0, controls: controls}, next
}

// dropControls appends src to dst without its control characters other
// than tab: verbatim otherwise, as code is. src is valid UTF-8, a line
// without its end. The characters dropped are counted in *controls.
func dropControls(dst, src []byte, controls *int) []byte {
	from := 0
	for i := 0; i < len(src); {
		c := src[i]
		n := 0
		switch {
		case c < 0x20 && c != '\t', c == 0x7F:
			n = 1
		case c == 0xC2 && i+1 < len(src) && src[i+1] >= 0x80 && src[i+1] <= 0x9F: // C1 controls
			n = 2
		}
		if n == 0 {
			i++
			continue
		}
		*controls++
		dst = append(dst, src[from:i]...)
		i += n
		from = i
	}
	if from == 0 && dst == nil {
		return src // nothing dropped: the line as it is
	}
	return append(dst, src[from:]...)
}

// dataLinesFrom counts the lines of b from pos to the end: every line,
// blank or not, a last one without a line end included.
func dataLinesFrom(b []byte, pos int) int {
	n := 0
	for pos < len(b) {
		_, pos = dataNextLine(b, pos)
		n++
	}
	return n
}
