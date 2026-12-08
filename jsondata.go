package gofasthtml

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-html/internal/jsonscan"
)

// jsonLinesName reports whether a file's name says it holds JSON Lines.
func jsonLinesName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jsonl", ".ndjson", ".jsonlines":
		return true
	}
	return false
}

// rawRegion is a stretch of JSON Lines that is not JSON: from the start
// of the line a value began on to the end of the line of its error. deep:
// the error is the nesting bound.
type rawRegion struct {
	start, end, next int
	deep             bool
}

// jsonPlan is what a first reading of a JSON file found.
type jsonPlan struct {
	values  int // top-level values read in full
	members int // values one level down: the members of a top-level container
	// records counts the objects of scalars in runs of two or more among
	// the values (records[0]) and among the members (records[1]): a run
	// is a table, not a block each.
	records [2]int
	regions []rawRegion
	err     *jsonscan.Error // the first error
}

// planJSON reads src once without making anything: how many values, and
// where the text is not JSON. With lines, an error ends at its line and
// reading goes on at the next one.
//
// With oneLine (a file named as JSON Lines) a value must be on one line:
// a value whose error is past the end of the line it began on makes that
// line the region not read as JSON, and reading goes on at the next.
func planJSON(ctx context.Context, src []byte, lines, oneLine bool) (pl jsonPlan, err error) {
	sc := jsonscan.New(src)
	valueStart := -1
	// flat[d]: the object at depth d (0 or 1) being read holds only
	// scalars so far; run[d], how many such objects in a row end there.
	var flat [2]bool
	var run [2]int
	endValue := func(d int, record bool) {
		if record {
			run[d]++
			return
		}
		if run[d] >= 2 {
			pl.records[d] += run[d]
		}
		run[d] = 0
	}
	defer func() { // the runs at the end
		endValue(0, false)
		endValue(1, false)
	}()
	for n := 0; ; n++ {
		if n&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return pl, err
			}
		}
		tok, ok, err := sc.Next()
		if err != nil {
			je := err.(*jsonscan.Error)
			if pl.err == nil {
				pl.err = je
			}
			if !lines {
				return pl, nil
			}
			at := je.Offset
			if valueStart >= 0 {
				at = min(at, valueStart)
			}
			end, next := lineAt(src, je.Offset)
			if oneLine {
				// In JSON Lines a value is on one line: when the error is
				// past it, only that line is not JSON.
				if le, ln := lineAt(src, at); je.Offset >= le {
					end, next = le, ln
				}
			}
			pl.regions = append(pl.regions, rawRegion{start: lineStart(src, at), end: end, next: next,
				deep: je.Msg == jsonscan.ErrDepth})
			sc.Reset(next)
			valueStart = -1
			continue
		}
		if !ok {
			return pl, nil
		}
		if d := tok.Depth; d <= 2 {
			switch tok.Kind {
			case jsonscan.ObjectStart, jsonscan.ArrayStart:
				if d > 0 {
					flat[d-1] = false
				}
				if d < 2 {
					flat[d] = tok.Kind == jsonscan.ObjectStart
				}
			case jsonscan.ObjectEnd, jsonscan.ArrayEnd:
				if d < 2 {
					endValue(d, tok.Kind == jsonscan.ObjectEnd && flat[d])
				}
				if d == 0 {
					endValue(1, false) // the top-level container's members end
				}
			case jsonscan.Key:
			default:
				if d < 2 {
					endValue(d, false)
				}
			}
			if d == 1 {
				switch tok.Kind {
				case jsonscan.Key, jsonscan.ObjectEnd, jsonscan.ArrayEnd:
				default:
					pl.members++
				}
			}
		}
		if tok.Depth == 0 {
			switch tok.Kind {
			case jsonscan.ObjectStart, jsonscan.ArrayStart:
				valueStart = tok.Start
			case jsonscan.ObjectEnd, jsonscan.ArrayEnd:
				pl.values++
				valueStart = -1
			default:
				pl.values++
			}
		}
	}
}

// jsonStructure reads decoded JSON into part by its structure. It
// returns no splitter, having made nothing, when the text is not JSON:
// one value with a syntax error (returned), or no value; the caller reads
// it as one block.
// A file named as JSON Lines, or holding several values, is a sequence
// of values whose lines that are not JSON are blocks as written.
func (e *Extractor) jsonStructure(ctx context.Context, src []byte, m *charset.Map, name string,
	part *gofastcore.Part, text *gofastcore.TextBudget) (*dSplitter, *jsonscan.Error, error) {
	lines := jsonLinesName(name)
	pl, err := planJSON(ctx, src, lines, lines)
	if err != nil {
		return nil, nil, err
	}
	if !lines {
		if pl.err != nil {
			// Several values one after another: JSON Lines in a .json.
			if pl.values < 2 {
				return nil, pl.err, nil
			}
			lines = true
			if pl, err = planJSON(ctx, src, true, false); err != nil {
				return nil, nil, err
			}
		} else if pl.values > 1 {
			lines = true
		}
	}
	if pl.values == 0 && (!lines || len(pl.regions) == 0) {
		return nil, pl.err, nil
	}
	s := &dSplitter{ctx: ctx, src: src, m: m, format: "json", text: text, part: part, head: -1,
		comment: jsonComment}
	s.keyText = func(k keyRef) string {
		if k.set {
			return k.s
		}
		v, err := jsonscan.Unquote(src[k.start:k.end])
		if err != nil {
			return string(src[k.start:k.end])
		}
		return v
	}
	s.appendCell = func(dst []byte, c dCell) []byte {
		raw := src[c.vstart:c.vend]
		if c.quoted && bytes.IndexByte(raw, '\\') >= 0 {
			// A string with escapes: in its quotes, its escapes decoded.
			n := len(dst)
			if d, err := jsonscan.AppendUnquote(append(dst, '"'), raw); err == nil {
				return append(d, '"')
			}
			dst = dst[:n]
		}
		// Anything else is as written: a string without escapes is its
		// value in its quotes.
		return append(dst, raw...)
	}
	// About a block for each member of the top level (each value of
	// JSON Lines): room made once, no more than the text budget can hold.
	if lines {
		reserveBlocks(part, text, pl.values-pl.records[0]+len(pl.regions)+1)
	} else {
		reserveBlocks(part, text, pl.members-pl.records[1]+1)
	}
	if lines {
		s.openVirtual()
		s.rowHint = pl.values
	}
	sc := jsonscan.New(src)
	var (
		objs   []bool // the open containers: true for an object
		key    keyRef
		hasKey bool
		ri     int
		// deep counts the lines kept as written for their nesting, from
		// the first at deepAt.
		deep, deepAt int
		// gap is where the text after the last token begins; comment
		// says a comment was in it since the last event, in an object.
		gap     int
		comment bool
	)
	for n := 0; ; n++ {
		if n&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		tok, ok, err := sc.Next()
		if lines && len(objs) == 0 && ri < len(pl.regions) {
			// A line that is not JSON: as written.
			r := pl.regions[ri]
			if err != nil || !ok || tok.Start >= r.start {
				ri++
				if !r.deep {
					// Counted, with its path, in input.repaired.
					if len(s.rawPaths) < 8 && len(s.stack) > 0 {
						s.rawPaths = append(s.rawPaths, "["+strconv.Itoa(s.stack[0].n)+"]")
					}
					s.rawLines++
				}
				if !s.event(dEvent{kind: evRaw, start: r.start, end: r.end}) {
					break
				}
				if r.deep {
					if deep == 0 {
						deepAt = r.start
					}
					deep++
				}
				sc.Reset(r.next)
				gap, comment = r.next, false
				continue
			}
		}
		if err != nil || !ok {
			break
		}
		start := tok.Start
		inObj := len(objs) > 0 && objs[len(objs)-1]
		if inObj && start > gap && s.commentIn(gap, start) >= 0 {
			comment = true
		}
		gap = tok.End
		member := func() dEvent {
			ev := dEvent{start: start}
			if inObj && hasKey {
				ev.start, ev.key, ev.hasKey = key.start, key, true
				hasKey = false
			}
			return ev
		}
		var ev dEvent
		switch tok.Kind {
		case jsonscan.Key:
			key, hasKey = keyRef{start: tok.Start, end: tok.End}, true
			continue
		case jsonscan.ObjectStart, jsonscan.ArrayStart:
			ev = member()
			ev.kind, ev.obj = evOpen, tok.Kind == jsonscan.ObjectStart
			objs = append(objs, ev.obj)
		case jsonscan.ObjectEnd, jsonscan.ArrayEnd:
			objs = objs[:len(objs)-1]
			ev = dEvent{kind: evClose, end: tok.End}
		default:
			ev = member()
			ev.kind, ev.end = evScalar, tok.End
			ev.cell = dCell{vstart: tok.Start, vend: tok.End, quoted: tok.Kind == jsonscan.String}
		}
		ev.comment, comment = comment, false
		if !s.event(ev) {
			break
		}
	}
	if lines {
		s.closeVirtual(len(src))
	}
	if deep > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%s nested deeper than %d: kept as written, not read by structure (the first at %s)",
				count(deep, "value", "values"), jsonscan.DefaultMaxDepth, syntaxPlace(src, deepAt)))
	}
	s.event(dEvent{kind: evDocEnd, end: len(src)})
	return s, nil, nil
}

// jsonComment reports whether a line is only a comment (JSON with
// comments): it begins, after white space, with "//", "/*" or "*".
func jsonComment(line []byte) bool {
	t := bytes.TrimLeft(line, " \t")
	return bytes.HasPrefix(t, []byte("//")) || bytes.HasPrefix(t, []byte("/*")) || bytes.HasPrefix(t, []byte("*"))
}

// syntaxPlace writes where an offset of src is: "line L, column C", the
// column in characters from 1.
func syntaxPlace(src []byte, off int) string {
	off = min(off, len(src))
	line, ls := 1, 0
	for i := 0; i < off; i++ {
		if src[i] == '\n' || src[i] == '\r' && (i+1 >= len(src) || src[i+1] != '\n') {
			line++
			ls = i + 1
		}
	}
	return fmt.Sprintf("line %d, column %d", line, utf8.RuneCount(src[ls:off])+1)
}
