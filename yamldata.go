package gofasthtml

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-html/internal/yaml"
)

// AttrDocument is the number of the YAML document (from 1) a block is
// in, in a file of several documents.
const AttrDocument = "document"

// maxKeyLabel bounds the text of a complex YAML key (a collection used as
// a key) written in a path.
const maxKeyLabel = 256

// yamlStructure reads decoded YAML into part by its structure, as
// jsonStructure does JSON. It returns no splitter, having made nothing,
// when the text is not YAML; the caller makes it one block.
func (e *Extractor) yamlStructure(ctx context.Context, src []byte, m *charset.Map,
	part *gofastcore.Part, text *gofastcore.TextBudget) (*dSplitter, *yaml.SyntaxError, error) {
	// A first reading: is it YAML, how many documents, and how many
	// members their top-level values have (a block for each, about).
	// A member of a mapping is a key and a value: two nodes.
	docs, members, nodes, depth := 0, 0, 0, 0
	var topMapping bool
	p := yaml.NewParser(src, yaml.Limits{})
	p.SkipValues() // only the structure is counted
	for n := 0; ; n++ {
		if n&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		ev, err := p.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			var se *yaml.SyntaxError
			if errors.As(err, &se) {
				return nil, se, nil
			}
			return nil, &yaml.SyntaxError{Msg: err.Error()}, nil
		}
		switch ev.Kind {
		case yaml.DocumentStart:
			docs++
		case yaml.MappingStart, yaml.SequenceStart:
			if depth == 0 {
				topMapping, nodes = ev.Kind == yaml.MappingStart, 0
			} else if depth == 1 {
				nodes++
			}
			depth++
		case yaml.MappingEnd, yaml.SequenceEnd:
			if depth--; depth == 0 {
				if topMapping {
					nodes /= 2
				}
				members += nodes
			}
		case yaml.Scalar, yaml.Alias:
			if depth == 1 {
				nodes++
			}
		}
	}
	reserveBlocks(part, text, members+docs+1)
	s := &dSplitter{ctx: ctx, src: src, m: m, format: "yaml", text: text, part: part, head: -1,
		comment: yamlComment}
	s.keyText = func(k keyRef) string {
		if k.set {
			return k.s
		}
		return string(src[k.start:k.end]) // a key as written (keyRef.text)
	}
	// A cell the reader did not make is a scalar as written: in its
	// quotes, or an alias.
	s.appendCell = func(dst []byte, c dCell) []byte { return append(dst, src[c.vstart:c.vend]...) }

	// The containers open: for a mapping, whether the next node is a key.
	type open struct {
		mapping bool
		atKey   bool
	}
	var (
		stack    []open
		keyStart int
		key      keyRef
		skip     int // the depth inside a complex key being skipped
		skipFrom int
		doc      int
		// gap is where the text after the last event begins; comment
		// says a comment was in it since the last event, in a mapping.
		gap     int
		comment bool
	)
	p = yaml.NewParser(src, yaml.Limits{})
	// Only keys and the cells of records use a scalar's value: one the
	// input holds as it is is read there when used, not made a string.
	p.VerbatimValues()
	for n := 0; ; n++ {
		if n&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		ev, err := p.Next()
		if err != nil {
			break // io.EOF: the first reading found no error
		}
		if skip > 0 {
			// Inside a key that is a collection: its text is the key.
			switch ev.Kind {
			case yaml.MappingStart, yaml.SequenceStart:
				skip++
			case yaml.MappingEnd, yaml.SequenceEnd:
				skip--
				if skip == 0 {
					key = keyRef{s: keyLabel(src[skipFrom:ev.End]), set: true}
				}
			}
			continue
		}
		at := ev.Start
		switch ev.Kind {
		case yaml.Scalar, yaml.MappingStart, yaml.SequenceStart:
			at = min(at, ev.PropStart)
		}
		if k := len(stack) - 1; k >= 0 && stack[k].mapping && at > gap && s.commentIn(gap, at) >= 0 {
			comment = true
		}
		gap = max(gap, ev.End)
		switch ev.Kind {
		case yaml.DocumentStart:
			// Comments before a "---" (or a directive) are the end of the
			// document before; those before an implicit document's content
			// are its own.
			if ev.Explicit {
				s.trailing(ev.Start)
			}
			comment = false
			doc++
			if docs > 1 {
				s.doc = strconv.Itoa(doc)
			}
			continue
		case yaml.StreamEnd:
			s.trailing(len(src))
			continue
		case yaml.StreamStart, yaml.DocumentEnd:
			continue
		}
		// A key of a mapping is not a member: it is remembered for its value.
		if k := len(stack) - 1; k >= 0 && stack[k].mapping && stack[k].atKey && ev.Kind != yaml.MappingEnd {
			stack[k].atKey = false
			keyStart = ev.PropStart
			switch ev.Kind {
			case yaml.MappingStart, yaml.SequenceStart:
				skip, skipFrom = 1, ev.PropStart
			case yaml.Alias:
				key = keyRef{s: "*" + ev.Value, set: true}
			default:
				if ev.Verbatim {
					vs, ve := ev.ValueAt()
					key = keyRef{start: vs, end: ve, text: true}
				} else {
					key = keyRef{s: ev.Value, set: true}
				}
			}
			continue
		}
		start, hasKey := ev.PropStart, false
		if k := len(stack) - 1; k >= 0 && stack[k].mapping {
			start, hasKey = keyStart, true
			stack[k].atKey = true
		}
		var dev dEvent
		switch ev.Kind {
		case yaml.MappingStart, yaml.SequenceStart:
			// A mapping with an anchor or a tag is not a record: a row
			// would not show them.
			dev = dEvent{kind: evOpen, obj: ev.Kind == yaml.MappingStart, start: start, props: ev.PropStart < ev.Start, flow: ev.Flow}
			stack = append(stack, open{mapping: ev.Kind == yaml.MappingStart, atKey: true})
		case yaml.MappingEnd, yaml.SequenceEnd:
			stack = stack[:len(stack)-1]
			if k := len(stack) - 1; k >= 0 && stack[k].mapping {
				stack[k].atKey = true
			}
			dev = dEvent{kind: evClose, end: ev.End}
			hasKey = false
		case yaml.Scalar, yaml.Alias:
			var cell dCell
			switch {
			case ev.Kind == yaml.Scalar && ev.PropStart < ev.Start:
				// The anchor and tag as written, before the value.
				cell = dCell{text: strings.TrimSpace(string(src[ev.PropStart:ev.Start])) + " " + yamlCell(src, ev), set: true}
			case ev.Kind == yaml.Alias || ev.Verbatim:
				// The cell is the scalar as written, made when a row is.
				cell = dCell{vstart: ev.Start, vend: ev.End}
			default:
				cell = dCell{text: yamlCell(src, ev), set: true}
			}
			dev = dEvent{kind: evScalar, start: start, end: ev.End, cell: cell}
		}
		if hasKey {
			dev.key, dev.hasKey = key, true
		}
		dev.comment, comment = comment, false
		if !s.event(dev) {
			break
		}
	}
	return s, nil, nil
}

// yamlCell writes a scalar as a table cell: a quoted one in its quotes,
// an alias as written.
func yamlCell(src []byte, ev yaml.Event) string {
	switch {
	case ev.Kind == yaml.Scalar && ev.Verbatim:
		return string(src[ev.Start:ev.End]) // in its quotes when quoted
	case ev.Kind == yaml.Alias:
		return "*" + ev.Value
	case ev.Style == yaml.SingleQuoted:
		return "'" + ev.Value + "'"
	case ev.Style == yaml.DoubleQuoted:
		return `"` + ev.Value + `"`
	}
	return ev.Value
}

// keyLabel writes a complex key's text on one line, bounded.
func keyLabel(b []byte) string {
	s := strings.Join(strings.Fields(string(b[:min(len(b), 4*maxKeyLabel)])), " ")
	if len(s) > maxKeyLabel {
		n := maxKeyLabel
		for n > 0 && s[n]&0xC0 == 0x80 {
			n--
		}
		s = s[:n]
	}
	return s
}

// yamlComment reports whether a line is only a comment.
func yamlComment(line []byte) bool {
	t := bytes.TrimLeft(line, " \t")
	return len(t) > 0 && t[0] == '#'
}
