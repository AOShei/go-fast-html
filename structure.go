package gofasthtml

import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
)

// How JSON and YAML are cut by their structure. go-fast is not a text
// splitter or chunker (core's README, Series conventions): nothing is cut
// by size or count.
//
// Each member of a document's top-level value (an object's or mapping's
// members, an array's or sequence's items; each value of JSON Lines) is
// one code block, however long; a top-level scalar or empty container is
// one block. Each block is the text of its member as the file writes it,
// with the comments just before it and after it on its line, and
// Loc.Anchor is its path.
//
// Wherever it is, a run of two or more records in an array (objects whose
// members are all scalars, no key twice, in YAML with no anchor or tag)
// is a table: a header row of their keys and a row per record, a cell
// holding the value as written (a string in its quotes, its escapes
// decoded). A member that holds a run is cut around it, along its
// structure: its text before the run and after it are code blocks (paths
// of their first and last members), the run the table; a comment between
// two records ends the run.
const (
	// AttrPathEnd is the path of a block's last member when it holds
	// several: Loc.Anchor is the first's.
	AttrPathEnd = "path_end"
	// ExtraJSONSyntaxError and ExtraYAMLSyntaxError, in Metadata.Extra,
	// say where and why a JSON or YAML file is not JSON or YAML; it is
	// then one code block.
	ExtraJSONSyntaxError = "json.syntax_error"
	ExtraYAMLSyntaxError = "yaml.syntax_error"
)

// The events a reader of JSON or YAML gives the splitter.
type dEvKind uint8

const (
	evOpen   dEvKind = iota + 1 // a container begins
	evClose                     // the innermost container ends at end
	evScalar                    // a scalar from vstart to end
	evRaw                       // text that is no value (a line of JSON Lines that is not JSON), start to end
	evDocEnd                    // a document ends; text up to end is its own
)

// keyRef is a member's key: s when the reader decoded it, else the span
// of a JSON string to decode, or (text) of the key's text as written.
type keyRef struct {
	start, end int
	s          string
	set        bool // s holds the key
	text       bool // the input from start to end is the key (YAML)
}

// dEvent is one event.
type dEvent struct {
	kind   dEvKind
	obj    bool   // evOpen: an object or mapping
	props  bool   // evOpen: a YAML node with an anchor or a tag
	flow   bool   // evOpen: a YAML collection in flow style (a one-pair mapping in a flow sequence too)
	start  int    // the member's start: its key's for a member of an object
	end    int    // evClose, evScalar, evRaw, evDocEnd: the end
	key    keyRef // a member of an object
	hasKey bool
	cell   dCell // evScalar: the value
	// comment: the text between the event before and this one, in the
	// innermost object, holds a comment. An object with a comment is no
	// record: a row would not show it.
	comment bool
}

// dCell is a scalar value as a table cell: text when the reader made it,
// else the JSON token from vstart to vend (quoted a string).
type dCell struct {
	key          keyRef
	vstart, vend int
	text         string
	set          bool
	quoted       bool // a JSON string
}

// dUnit is a member of a container: a scalar, a container that fits in
// a block, or a raw piece of text.
type dUnit struct {
	start, end int
	key        keyRef
	hasKey     bool
	index      int
	record     bool
	inRun      bool // a record that begins a run with the one before or after it
	cells      []dCell
	// merged: u stands for members from it (which ends at firstEnd) to
	// the last, at lastStart, whose key and index are lastKey, lastHasKey
	// and lastIndex.
	merged     bool
	firstEnd   int
	lastStart  int
	lastKey    keyRef
	lastHasKey bool
	lastIndex  int
}

// merge makes u stand for the members from it to v, which follows it.
func (u *dUnit) merge(v dUnit) {
	last := v
	if v.merged {
		last = v.lastOf()
	}
	if !u.merged {
		u.merged, u.firstEnd = true, u.end
	}
	u.end = v.end
	u.lastStart, u.lastKey, u.lastHasKey, u.lastIndex = last.start, last.key, last.hasKey, last.index
}

// firstOf and lastOf are the first and last members u stands for.
func (u dUnit) firstOf() dUnit {
	f := u
	f.merged = false
	if u.merged {
		f.end = u.firstEnd
	}
	return f
}

func (u dUnit) lastOf() dUnit {
	return dUnit{start: u.lastStart, end: u.end, key: u.lastKey, hasKey: u.lastHasKey, index: u.lastIndex}
}

// dFrame is an open container.
type dFrame struct {
	obj     bool
	virtual bool // the sequence of values of JSON Lines
	flow    bool // a YAML collection in flow style
	unit    dUnit
	split   bool
	kids    []dUnit // the members closed while it is not split
	runSeen bool    // kids hold a run of records
	// slabMark and slabLen are the chunk of the slab of cells and its
	// length when the frame was opened.
	slabMark *dCell
	slabLen  int
	n        int  // members so far
	flat     bool // an object whose members so far are all scalars
	cells    []dCell
	// the start and end of the last member taken while split
	lastStart, last int
	path            string
	pathSet         bool
	// pathLong: the path is longer than maxPath; its members have none.
	pathLong bool

	group struct {
		first, last dUnit
		n           int
		start, end  int
	}
	run dRun
}

// dRun is a run of records in a split array, the table being made: one
// table however many rows (go-fast does not split by size).
type dRun struct {
	rows  []dRow   // the records: where each is; their cells are in vals
	vals  [][]dVal // each row's values, by column
	cols  []string
	colOf map[string]int
	start int
	end   int // the end of the last row
	// cost is what the table would take from the text budget, block
	// and header included; controls counts the control characters its
	// cells lost, counted when the table is made.
	cost     int
	controls int
	// slab holds the values of the rows, a chunk at a time rather than a
	// row at a time; vals are slices of it.
	slab []dVal
}

// takeVals returns room for n values of a row, from the slab: a new
// chunk when the one in use has no room, the old one kept by the rows in
// it.
func (r *dRun) takeVals(n int) []dVal {
	if n > cap(r.slab)-len(r.slab) {
		// Chunks double from 64 values to 4,096: a short run makes small
		// ones.
		r.slab = make([]dVal, 0, max(n, min(max(2*cap(r.slab), 64), 4096)))
	}
	k := len(r.slab)
	r.slab = r.slab[:k+n]
	return r.slab[k : k : k+n]
}

// dRow is a record of a run: all a table needs of it besides its values.
// Records are items of an array, so the index is their path's step.
type dRow struct {
	start, end, index int
}

// unit is the member r is.
func (r dRow) unit() dUnit { return dUnit{start: r.start, end: r.end, index: r.index} }

// dVal is a record's value as a table cell, in column col.
type dVal struct {
	col int
	v   string
}

// dSplitter makes the blocks of one JSON or YAML file.
type dSplitter struct {
	ctx     context.Context
	src     []byte // the decoded text
	m       *charset.Map
	format  string
	comment func(line []byte) bool // a line that is only a comment
	keyText func(keyRef) string
	cols    []int // the columns of a record's cells, from fits for addRow
	// appendCell appends the text of a cell the reader did not make
	// (c.set false) to dst.
	appendCell func(dst []byte, c dCell) []byte
	text       *gofastcore.TextBudget
	part       *gofastcore.Part

	stack        []*dFrame
	free         []*dFrame
	firstUnsplit int
	lastEnd      int // the end of the last block made
	spent        bool
	controls     int
	// doc is the number of the YAML document being read, in a file of
	// several; empty otherwise.
	doc string
	// scanned is where trailing has looked for comments up to.
	scanned int
	// noComment: the text from lastEnd to it has no comment (gapComment).
	noComment int
	// head is where the text of the outermost container split since the
	// last block begins (its key, the comments above it): the next block
	// begins there, so that no line of the file is left out. -1 if none.
	head int
	// cellSlab holds the cells of records kept among a container's
	// members until it is known whether they are in a run.
	cellSlab []dCell
	// rawLines counts the lines of JSON Lines that are not JSON (not for
	// their nesting), rawPaths the paths of the first eight.
	rawLines int
	rawPaths []string
	// rowHint is the number of values of JSON Lines, room for the rows
	// of a run among them; 0 once used, or for other input.
	rowHint int
	// headAnchor is the path of the first member in the text from head,
	// when members of a container cut around a run come before it: the
	// block that begins at head has it, and its own as path_end.
	headAnchor string
	// pathBuf is where paths are made (joinPath).
	pathBuf []byte
	// rowBuf and cellEnds are where addRow makes the text of a record's
	// cells.
	rowBuf   []byte
	cellEnds []int
}

func (s *dSplitter) top() *dFrame {
	if len(s.stack) == 0 {
		return nil
	}
	return s.stack[len(s.stack)-1]
}

// event takes one event. It returns false when the text budget ran out.
func (s *dSplitter) event(ev dEvent) bool {
	if s.spent {
		return false
	}
	switch ev.kind {
	case evOpen:
		p := s.top()
		u := s.member(p, ev)
		if p != nil && p.obj {
			p.flat = false
		}
		f := s.newFrame()
		f.obj, f.unit, f.flat, f.flow = ev.obj, u, ev.obj && !ev.props, ev.flow
		f.slabMark, f.slabLen = s.slabID(), len(s.cellSlab)
		s.stack = append(s.stack, f)
		if p == nil {
			// The top-level value: a block for each of its members.
			s.becomeSplit(f, nil)
			s.firstUnsplit = 1
		}
	case evScalar, evRaw:
		p := s.top()
		u := s.member(p, ev)
		u.end = ev.end
		if p == nil {
			s.emit(nil, u, u)
			break
		}
		if ev.kind == evRaw || ev.comment {
			p.flat = false
		} else if p.obj && p.flat {
			if p.n > MaxCSVColumns {
				// Too wide for a row: no record, and its cells are not kept.
				p.flat, p.cells = false, p.cells[:0]
			} else {
				c := ev.cell
				c.key = ev.key
				p.cells = append(p.cells, c)
			}
		}
		s.add(p, u)
	case evClose:
		f := s.stack[len(s.stack)-1]
		f.unit.end = ev.end
		if ev.comment {
			f.flat = false
		}
		var p *dFrame
		if len(s.stack) > 1 {
			p = s.stack[len(s.stack)-2]
		}
		if !f.split && !f.obj && f.runSeen {
			// An array that holds a run of records: it and the members
			// it is in are cut around the run, which is a table.
			s.splitTo(len(s.stack) - 1)
		}
		// What f holds is made into blocks while f is open, so that
		// paths can be written.
		switch {
		case f.split && p == nil && f.n == 0:
			// An empty top-level container is a block.
			s.emit(nil, f.unit, f.unit)
		case f.split:
			s.closeSplit(f, ev.end)
		case p == s.stack[0] && s.format == "yaml" && f.n > 0 && !f.flow:
			// A member of the top level that is a YAML block collection:
			// the comment lines after it indented as far as its last
			// member are its own, as for a collection cut into blocks.
			if cs, ce := s.dedentComments(f, ev.end); cs >= 0 {
				f.unit.end = ce
			}
		}
		s.stack = s.stack[:len(s.stack)-1]
		s.firstUnsplit = min(s.firstUnsplit, len(s.stack))
		if f.slabMark != nil && f.slabMark == s.slabID() {
			// The cells kept for records inside f are not used once f is
			// closed: the slab is used again from where it was.
			clear(s.cellSlab[f.slabLen:])
			s.cellSlab = s.cellSlab[:f.slabLen]
		}
		if p != nil && !f.split {
			u := f.unit
			if f.obj && f.flat && f.n > 0 && f.n <= MaxCSVColumns && !p.obj && s.distinctKeys(f.cells) {
				u.record = true
				if p.split {
					// Taken now, into a row or not at all, before f is
					// released: no copy is needed.
					u.cells = f.cells[:len(f.cells):len(f.cells)]
				} else {
					u.cells = s.keepCells(f.cells)
				}
			}
			s.add(p, u)
		}
		s.release(f)
	case evDocEnd:
		s.trailing(ev.end)
	}
	return !s.spent
}

// member makes the unit of a new member of p.
func (s *dSplitter) member(p *dFrame, ev dEvent) dUnit {
	u := dUnit{start: ev.start, key: ev.key, hasKey: ev.hasKey}
	if p != nil {
		u.index = p.n
		p.n++
	}
	return u
}

func (s *dSplitter) newFrame() *dFrame {
	if n := len(s.free); n > 0 {
		f := s.free[n-1]
		s.free = s.free[:n-1]
		return f
	}
	return &dFrame{}
}

func (s *dSplitter) release(f *dFrame) {
	clear(f.run.vals)
	clear(f.run.slab)
	kids, cells, rows, vals, slab := f.kids[:0], f.cells[:0], f.run.rows[:0], f.run.vals[:0], f.run.slab[:0]
	if cap(kids) > 1024 {
		kids = nil
	}
	if cap(cells) > 1024 {
		cells = nil
	}
	if cap(rows) > 1024 {
		rows, vals = nil, nil
	}
	if cap(slab) > 4096 {
		slab = nil
	}
	*f = dFrame{kids: kids, cells: cells}
	f.run.rows, f.run.vals, f.run.slab = rows, vals, slab
	s.free = append(s.free, f)
}

// distinctKeys reports whether no key is in cells twice: an object with a
// key twice is not a record, as a row would show one of its values only.
func (s *dSplitter) distinctKeys(cells []dCell) bool {
	if len(cells) <= 16 {
		for i := range cells {
			for j := range i {
				if s.keyEq(cells[i].key, cells[j].key) {
					return false
				}
			}
		}
		return true
	}
	seen := make(map[string]struct{}, len(cells))
	for _, c := range cells {
		k := s.keyText(c.key)
		if _, ok := seen[k]; ok {
			return false
		}
		seen[k] = struct{}{}
	}
	return true
}

// keyRaw returns a key's bytes when they are its text, so that it is
// compared and looked up without being made a string: a YAML key as
// written (keyRef.text), a JSON key between its quotes when it has no
// escape in them; nil otherwise (a key with escapes, a key the reader
// made a string).
func (s *dSplitter) keyRaw(k keyRef) []byte {
	if k.text {
		return s.src[k.start:k.end:k.end]
	}
	if k.set || k.end-k.start < 2 {
		return nil
	}
	raw := s.src[k.start:k.end]
	if raw[0] != '"' || raw[len(raw)-1] != '"' || bytes.IndexByte(raw, '\\') >= 0 {
		return nil
	}
	return raw[1 : len(raw)-1]
}

// keyEq reports whether two keys have the same text.
func (s *dSplitter) keyEq(a, b keyRef) bool {
	ra, rb := s.keyRaw(a), s.keyRaw(b)
	switch {
	case ra != nil && rb != nil:
		return bytes.Equal(ra, rb)
	case a.set && b.set:
		return a.s == b.s
	case ra != nil && b.set:
		return string(ra) == b.s
	case a.set && rb != nil:
		return a.s == string(rb)
	}
	return s.keyText(a) == s.keyText(b)
}

// column returns the column of key k in colOf, if it has one; a key that
// is its bytes is looked up without a string made of it.
func (s *dSplitter) column(colOf map[string]int, k keyRef) (int, bool) {
	if raw := s.keyRaw(k); raw != nil {
		col, ok := colOf[string(raw)]
		return col, ok
	}
	if k.set {
		col, ok := colOf[k.s]
		return col, ok
	}
	col, ok := colOf[s.keyText(k)]
	return col, ok
}

// reserveBlocks makes room for n blocks in part, once: no more than the
// text budget can hold, each block taking BlockCost.
func reserveBlocks(part *gofastcore.Part, text *gofastcore.TextBudget, n int) {
	n = int(min(int64(n), max(text.Left(), 0)/gofastcore.BlockCost))
	if n > cap(part.Blocks)-len(part.Blocks) {
		part.Blocks = append(make([]gofastcore.Block, 0, len(part.Blocks)+n), part.Blocks...)
	}
}

// runRows counts the members of kids that are in a run of records.
func runRows(kids []dUnit) int {
	n := 0
	for i := range kids {
		if kids[i].inRun {
			n++
		}
	}
	return n
}

// pairRun reports whether the records a and b, one after the other in
// an array, begin a run: no comment between them, and no more than
// MaxCSVColumns keys in all. It does not depend on size.
func (s *dSplitter) pairRun(a, b *dUnit) bool {
	if s.comment != nil && s.commentIn(a.end, b.start) >= 0 {
		return false
	}
	n := len(a.cells)
	if n+len(b.cells) <= MaxCSVColumns {
		return true
	}
	for _, c := range b.cells {
		found := false
		for _, d := range a.cells {
			if s.keyEq(c.key, d.key) {
				found = true
				break
			}
		}
		if !found {
			n++
		}
	}
	return n <= MaxCSVColumns
}

// splitTo splits the open containers from the outermost not yet split to
// the one at depth i: their members are made into blocks one by one.
func (s *dSplitter) splitTo(i int) {
	for s.firstUnsplit <= i {
		f := s.stack[s.firstUnsplit]
		var p *dFrame
		if s.firstUnsplit > 0 {
			p = s.stack[s.firstUnsplit-1]
		}
		if !f.split {
			s.becomeSplit(f, p)
		}
		s.firstUnsplit++
	}
}

// becomeSplit splits f, a member of p (nil at the top): what p holds
// before f is made into blocks, and f's members so far are taken one by
// one.
func (s *dSplitter) becomeSplit(f, p *dFrame) {
	if p != nil {
		s.flushRun(p)
		if g := &p.group; g.n > 0 && p != s.stack[0] {
			// The members of p before f are not a block of their own:
			// with the text of f up to its first block, they are the
			// text before the run (a member of the top level, by
			// contrast, is a block of its own).
			start := max(s.extendStart(g.start), s.lastEnd)
			if s.head < 0 || start < s.head {
				s.head = start
			}
			if s.headAnchor == "" {
				s.headAnchor = s.path(p, g.first)
			}
			g.n = 0
		} else {
			s.flushGroup(p)
		}
	}
	f.split, f.flat = true, false
	if s.head < 0 && !f.virtual {
		s.head = max(s.extendStart(f.unit.start), s.lastEnd)
	}
	kids := f.kids
	f.kids = nil
	if n := runRows(kids); n > cap(f.run.rows) {
		// The records of the runs among them, known now: room made once.
		f.run.rows, f.run.vals = make([]dRow, 0, n), make([][]dVal, 0, n)
	}
	for _, u := range kids {
		if u.merged {
			// Members that were kept as one: the first, then the last,
			// make the same block as all of them.
			s.add(f, u.firstOf())
			s.add(f, u.lastOf())
			continue
		}
		s.add(f, u)
	}
	// The array is kept for the frame's next use (frames are reused):
	// emptied, so that it holds nothing the next member does not.
	clear(kids)
	f.kids = kids[:0]
}

// add takes the closed member u of p.
func (s *dSplitter) add(p *dFrame, u dUnit) {
	p.lastStart, p.last = u.start, u.end
	if !p.split {
		// Only a run of records is looked for, and a container is only
		// cut around one: members that are not in a run, one after
		// another, are kept as one, so that what is held is not every
		// member.
		n := len(p.kids)
		if u.record && n > 0 && p.kids[n-1].record && s.pairRun(&p.kids[n-1], &u) {
			p.kids[n-1].inRun, u.inRun = true, true
			p.runSeen = true
		}
		if !u.record && n > 0 && p.kids[n-1].record && !p.kids[n-1].inRun {
			// A record alone is a member like any other.
			p.kids[n-1].record, p.kids[n-1].cells = false, nil
			if n > 1 && !p.kids[n-2].record {
				p.kids[n-2].merge(p.kids[n-1])
				p.kids = p.kids[:n-1]
				n--
			}
		}
		if n > 0 && !u.record && !p.kids[n-1].record {
			p.kids[n-1].merge(u)
			return
		}
		p.kids = append(p.kids, u)
		return
	}
	r := &p.run
	if len(r.rows) > 0 && s.comment != nil && s.commentIn(r.end, u.start) >= 0 {
		// A comment between two records ends the run: a table holds
		// values only, and the comment is the text before the next one.
		s.flushRun(p)
	}
	if !p.obj && u.record && s.fits(p, u) {
		s.addRow(p, u)
		return
	}
	s.flushRun(p)
	u.cells = nil // a member like any other: its cells are not used
	s.addGroup(p, u)
}

// slabID identifies the chunk the slab of cells is in, nil before the first.
func (s *dSplitter) slabID() *dCell {
	if cap(s.cellSlab) == 0 {
		return nil
	}
	return &s.cellSlab[:1][0]
}

// keepCells copies cells into the slab of cells kept, which is made a
// chunk at a time rather than a record at a time.
func (s *dSplitter) keepCells(cells []dCell) []dCell {
	if len(cells) > cap(s.cellSlab)-len(s.cellSlab) {
		// Chunks double from 64 cells to 4,096: a small file makes
		// small ones.
		s.cellSlab = make([]dCell, 0, max(len(cells), min(max(2*cap(s.cellSlab), 64), 4096)))
	}
	n := len(s.cellSlab)
	s.cellSlab = append(s.cellSlab, cells...)
	return s.cellSlab[n:len(s.cellSlab):len(s.cellSlab)]
}

// fits reports whether the record u can join p's run without taking it
// past MaxCSVColumns columns.
// The column of each of u's cells, -1 for a new one, is left in s.cols
// for addRow.
func (s *dSplitter) fits(p *dFrame, u dUnit) bool {
	n := len(p.run.cols)
	s.cols = s.cols[:0]
	for _, c := range u.cells {
		col, ok := s.column(p.run.colOf, c.key)
		if !ok {
			col = -1
			n++
		}
		s.cols = append(s.cols, col)
	}
	return n <= MaxCSVColumns
}

// addGroup adds u to the members of p to be made into a block. A member
// of the top-level value is a block of its own; in a container cut around
// a run of records, the members between runs are one block.
func (s *dSplitter) addGroup(p *dFrame, u dUnit) {
	g := &p.group
	if len(s.stack) > 0 && p == s.stack[0] {
		s.flushGroup(p)
	}
	if g.n == 0 {
		g.first, g.start = u, u.start
	}
	g.last, g.end = u, u.end
	g.n++
}

func (s *dSplitter) flushGroup(p *dFrame) {
	g := &p.group
	if g.n == 0 {
		return
	}
	first, last := g.first, g.last
	g.n = 0
	first.start, last.end = g.start, g.end
	s.emit(p, first, last)
}

// emit makes a block of the text from first's start to last's end,
// members of p (nil for a top-level value, whose path is empty).
func (s *dSplitter) emit(p *dFrame, first, last dUnit) {
	// After a cut by the text budget nothing more is made.
	if s.spent {
		return
	}
	start, end := s.extendStart(first.start), s.extendEnd(last.end)
	ha := s.headAnchor
	start = s.gapComment(s.headed(max(start, s.lastEnd)))
	if start >= end {
		return
	}
	anchor, pathEnd := "", ""
	var anchorB []byte // the path, when it is to be made with the text
	if p != nil {
		if first.start != last.start || first.index != last.index {
			pathEnd = s.path(p, last)
		}
		if ha == "" {
			anchor, anchorB = s.pathBytes(p, first)
		} else {
			anchor = s.path(p, first)
		}
	}
	if ha != "" {
		if pathEnd == "" {
			pathEnd = anchor
		}
		anchor = ha
	}
	s.blockAt(start, end, anchor, anchorB, pathEnd)
}

// block makes a code block of the text from start to end.
func (s *dSplitter) block(start, end int, anchor, pathEnd string) {
	s.blockAt(start, end, anchor, nil, pathEnd)
}

// blockAt is block, the path given as anchorB when it is not a string
// yet: the path and the text are made one string.
func (s *dSplitter) blockAt(start, end int, anchor string, anchorB []byte, pathEnd string) {
	var text string
	if len(anchorB) > 0 {
		all := cleanCodeAfter(anchorB, s.src[start:end], &s.controls)
		anchor, text = all[:len(anchorB)], all[len(anchorB):]
	} else {
		text = s.clean(s.src[start:end])
	}
	if strings.TrimSpace(text) == "" {
		s.lastEnd = end // nothing but control characters and white space
		return
	}
	if left := s.text.Left(); int64(gofastcore.BlockCost+len(text)) > left {
		// The text budget ends inside the block: it is cut there, at a
		// line end when there is one, and nothing more is read.
		room := int(left) - gofastcore.BlockCost
		s.spent = true
		if room <= 0 {
			s.text.Exhaust()
			return
		}
		// The cut is found in the text, and its place in the input
		// from it: the text's line ends are "\n" and its control
		// characters are gone, the input's are as written.
		cut := room
		for cut > 0 && text[cut]&0xC0 == 0x80 {
			cut--
		}
		if nl := strings.LastIndexByte(text[:cut], '\n'); nl > 0 {
			cut = nl
		}
		end = start + codeLen(s.src[start:end], cut)
		text = strings.TrimRight(text[:cut], "\n")
		s.text.Take(gofastcore.BlockCost + len(text))
		s.text.Exhaust()
		if strings.TrimSpace(text) == "" {
			return
		}
	} else {
		s.text.Take(gofastcore.BlockCost + len(text))
	}
	off := s.m.Source(start)
	b := gofastcore.Block{Kind: gofastcore.KindCode, Text: text,
		Language: s.format,
		Loc:      gofastcore.Location{Offset: off, Length: s.m.Source(end) - off}}
	if s.doc != "" {
		setAttr(&b, AttrDocument, s.doc)
	}
	b.Loc.Anchor = anchor
	if pathEnd != "" {
		setAttr(&b, AttrPathEnd, pathEnd)
	}
	s.part.Blocks = append(s.part.Blocks, b)
	s.lastEnd = end
}

// gapComment returns where the first comment in the text between the
// last block's end and start begins, if there is one; else start. Text
// there is in no block: only a comment may be, and it is kept.
func (s *dSplitter) gapComment(start int) int {
	if s.comment == nil {
		return start
	}
	// What was looked at before, with no comment in it, is not looked at
	// again: with no block made since, every look would start at lastEnd.
	from := max(s.lastEnd, s.noComment)
	if i := s.commentIn(from, start); i >= 0 {
		return i
	}
	s.noComment = max(s.noComment, start)
	return start
}

// commentIn returns the offset of the first comment between from and to,
// text that is no value, or -1.
func (s *dSplitter) commentIn(from, to int) int {
	src := s.src
	switch s.format {
	case "json":
		// "//" or "/*". The text between two tokens is short: a loop over
		// it costs less than a call to look for the byte.
		for i := from; i+1 < to; i++ {
			if src[i] == '/' && (src[i+1] == '/' || src[i+1] == '*') {
				return i
			}
		}
	case "yaml":
		// "#" at the start or after white space.
		for i := from; i < to; i++ {
			if src[i] == '#' && (i == 0 || src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\n' || src[i-1] == '\r') {
				return i
			}
		}
	}
	return -1
}

// onlyPunct reports whether b holds only white space, commas and
// brackets.
func onlyPunct(b []byte) bool {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n', ',', '[', ']', '{', '}':
		default:
			return false
		}
	}
	return true
}

// headed returns where a block that would begin at start begins: at
// the head of the containers split before it, if any.
func (s *dSplitter) headed(start int) int {
	if s.head >= 0 {
		start = min(start, s.head)
		s.head = -1
	}
	s.headAnchor = ""
	return start
}

// addRow adds the record u to p's run. The run is one table however long
// (go-fast does not split by size); its values are taken out of u as it
// is added, so that what is held is about what the table will be. When
// the table would take more than the text budget has left, it is made
// now, cut where the budget ends.
func (s *dSplitter) addRow(p *dFrame, u dUnit) {
	r := &p.run
	if len(r.rows) == 0 {
		r.start = u.start
		r.cost = gofastcore.BlockCost
		if r.colOf == nil {
			r.colOf = map[string]int{}
		}
	}
	vals := r.takeVals(len(u.cells))
	size := 0
	// The text of the cells the reader did not make is made in rowBuf,
	// cell after cell, and the row's cells are slices of one string.
	buf, ends := s.rowBuf[:0], s.cellEnds[:0]
	for i, c := range u.cells {
		// The column fits found for the cell: a key new then is new
		// still, as a record has no key twice.
		col := s.cols[i]
		if col < 0 {
			k := s.keyText(c.key)
			// A new column: a header cell, and a cell in each row so far.
			col = len(r.cols)
			r.colOf[k] = col
			r.cols = append(r.cols, k)
			r.cost += gofastcore.CellCost*(len(r.rows)+1) + len(k)
		}
		if c.set {
			v := cleanCell(c.text, &r.controls)
			vals = append(vals, dVal{col, v})
			ends = append(ends, -1)
			size += len(v)
			continue
		}
		n := len(buf)
		buf = s.appendCell(buf, c)
		if !cellAsIs(buf[n:]) {
			v := cleanCell(string(buf[n:]), &r.controls)
			buf = append(buf[:n], v...)
		}
		vals = append(vals, dVal{col: col})
		ends = append(ends, len(buf))
		size += len(buf) - n
	}
	if len(buf) > 0 {
		text, start := string(buf), 0
		for i, e := range ends {
			if e >= 0 {
				vals[i].v, start = text[start:e], e
			}
		}
	}
	if cap(buf) > 1<<20 {
		buf = nil // one long record does not keep its buffer
	}
	s.rowBuf, s.cellEnds = buf, ends
	u.cells = nil
	if len(r.rows) == 1024 && s.rowHint > cap(r.rows) && p == s.stack[0] {
		// A long run of JSON Lines: room for all the values, counted
		// before, made once rather than grown.
		r.rows = append(make([]dRow, 0, s.rowHint), r.rows...)
		r.vals = append(make([][]dVal, 0, s.rowHint), r.vals...)
		s.rowHint = 0
	}
	r.rows = append(r.rows, dRow{u.start, u.end, u.index})
	r.vals = append(r.vals, vals)
	r.cost += gofastcore.CellCost*len(r.cols) + size
	r.end = u.end
	if len(r.rows) == 2 {
		// A run of two records is a table: what is before it is made
		// first. (A lone record joins the members around it.)
		s.flushGroup(p)
	}
	if len(r.rows) >= 2 && int64(r.cost) > s.text.Left() {
		s.table(p)
	}
}

// rowPaths gives each location of locs the path of its row of rows,
// records of p, as path makes it: p's path and [index], empty when longer
// than maxPath. The paths are slices of one string, made at its length.
func (s *dSplitter) rowPaths(p *dFrame, rows []dRow, locs []gofastcore.Location) {
	fp := s.framePath(p)
	if p.pathLong || len(rows) == 0 {
		return
	}
	size := 0
	for _, u := range rows {
		if n := len(fp) + 2 + decimalLen(u.index); n <= maxPath {
			size += n
		}
	}
	var b strings.Builder
	b.Grow(size)
	var num [20]byte
	for _, u := range rows {
		if len(fp)+2+decimalLen(u.index) <= maxPath {
			b.WriteString(fp)
			b.WriteByte('[')
			b.Write(strconv.AppendInt(num[:0], int64(u.index), 10))
			b.WriteByte(']')
		}
	}
	text, start := b.String(), 0
	for i, u := range rows {
		if n := len(fp) + 2 + decimalLen(u.index); n <= maxPath {
			locs[i].Anchor, start = text[start:start+n], start+n
		}
	}
}

// decimalLen returns the number of digits of i, not negative, in base 10.
func decimalLen(i int) int {
	n := 1
	for ; i >= 10; i /= 10 {
		n++
	}
	return n
}

// closeSplit makes the last blocks of the split container f, which ends
// at end. A comment after its last member (before its closing bracket,
// or its dedent) joins the last group when that is still to be made and
// has room; else it is a block of its own, at f's path.
func (s *dSplitter) closeSplit(f *dFrame, end int) {
	cs, ce := -1, -1
	if s.comment != nil && f.n > 0 {
		if cs = s.commentIn(f.last, end); cs >= 0 {
			// To the end of the comment's last line before end.
			ce = end
			for ce > cs && onlyPunct(s.src[ce-1:ce]) {
				ce--
			}
			// A line comment runs to its line's end, brackets and all.
			ls := ce
			for ls > cs && s.src[ls-1] != '\n' && s.src[ls-1] != '\r' {
				ls--
			}
			if i := s.commentIn(ls, ce); i >= 0 && (s.format == "yaml" || s.src[i+1] == '/') {
				le, _ := lineAt(s.src, i)
				ce = min(le, end)
			}
		} else if s.format == "yaml" && !f.flow {
			cs, ce = s.dedentComments(f, end)
		}
	}
	g := &f.group
	if cs >= 0 && len(f.run.rows) == 0 && g.n > 0 {
		g.end = ce
		cs = -1
	}
	s.flushRun(f)
	s.flushGroup(f)
	if cs >= 0 && !s.spent {
		if start := max(cs, s.lastEnd); start < ce {
			s.block(start, ce, s.framePath(f), "")
		}
	}
}

// dedentComments returns the comment lines after the YAML block
// collection f, which ends at end, that are indented at least as far as
// its last member's line: they are its own, not the next member's. -1
// when there are none.
func (s *dSplitter) dedentComments(f *dFrame, end int) (cs, ce int) {
	ind := 0
	for i := lineStart(s.src, f.lastStart); i < f.lastStart && s.src[i] == ' '; i++ {
		ind++
	}
	pos := max(end, s.lastEnd)
	cs, ce = -1, -1
	if pos > 0 && pos < len(s.src) && s.src[pos-1] != '\n' && s.src[pos-1] != '\r' {
		// The rest of end's line is extendEnd's, but for a row of a
		// table, which holds values only.
		le, next := lineAt(s.src, pos)
		if len(f.run.rows) > 0 {
			if i := s.commentIn(pos, le); i >= 0 {
				cs, ce = i, le
			}
		}
		pos = next
	}
	for pos < len(s.src) {
		// Only the start of a line is looked at before it is taken.
		i := pos
		for i < len(s.src) && (s.src[i] == ' ' || s.src[i] == '\t') {
			i++
		}
		le, next := 0, 0
		switch {
		case i == len(s.src) || s.src[i] == '\n' || s.src[i] == '\r':
			_, next = lineAt(s.src, i)
		case s.src[i] == '#' && i-pos >= ind:
			le, next = lineAt(s.src, i)
			if cs < 0 {
				cs = pos
			}
			ce = le
		default:
			return cs, ce
		}
		pos = next
	}
	return cs, ce
}

// flushRun ends p's run: a lone record is a member like any other.
func (s *dSplitter) flushRun(p *dFrame) {
	r := &p.run
	switch {
	case len(r.rows) == 1:
		u := r.rows[0].unit()
		s.resetRun(r)
		s.addGroup(p, u)
		return
	case len(r.rows) > 0:
		s.table(p)
	}
	s.resetRun(r)
}

// resetRun empties r, keeping its slices: the values in the slab's chunk
// are made into the table, so it is used again from its start.
func (s *dSplitter) resetRun(r *dRun) {
	clear(r.vals)
	clear(r.slab)
	*r = dRun{rows: r.rows[:0], vals: r.vals[:0], slab: r.slab[:0]}
}

// table makes a table of the rows of p's run: one block however many,
// cut where the text budget ends.
func (s *dSplitter) table(p *dFrame) {
	r := &p.run
	if s.spent || len(r.rows) == 0 {
		return
	}
	// The text before the first row that is in no block (the key of the
	// container, the comments above) is a code block of its own: a table
	// holds values only.
	ha := s.headAnchor
	start := s.gapComment(s.headed(max(s.extendStart(r.rows[0].start), s.lastEnd)))
	if pre := s.rowLine(r.rows[0].start); start < pre && !onlyPunct(s.src[start:pre]) {
		if ha != "" {
			s.block(start, pre, ha, s.framePath(p))
		} else {
			s.block(start, pre, s.framePath(p), "")
		}
		if s.spent {
			return
		}
		start = r.rows[0].start
	}
	width := len(r.cols)
	t := &gofastcore.Table{HeaderRows: 1, Rows: make([][]string, 0, len(r.rows)+1),
		RowLocs: make([]gofastcore.Location, 0, len(r.rows)+1)}
	// The header and every row are slices of one array of cells.
	cells := make([]string, width*(len(r.rows)+1))
	header := cells[:width:width]
	size := 0
	for i, k := range r.cols {
		header[i] = gofastcore.ExpandLigatures(s.clean([]byte(k)))
		size += len(header[i])
	}
	if !s.text.Take(gofastcore.BlockCost + gofastcore.CellCost*width + size) {
		s.spent = true
		return
	}
	t.Rows = append(t.Rows, header)
	t.RowLocs = append(t.RowLocs, gofastcore.Location{})
	end := r.rows[len(r.rows)-1].end
	s.controls += r.controls // counted for every row: a row cut off by the budget, too, as before
	for i, u := range r.rows {
		u := u.unit()
		row := cells[(i+1)*width : (i+2)*width : (i+2)*width]
		size := 0
		for _, c := range r.vals[i] {
			row[c.col] = c.v
			size += len(c.v)
		}
		if !s.text.Take(gofastcore.CellCost*width + size) {
			s.spent = true
			break
		}
		t.Rows = append(t.Rows, row)
		off := s.m.Source(u.start)
		t.RowLocs = append(t.RowLocs, gofastcore.Location{Offset: off, Length: s.m.Source(u.end) - off})
		end = u.end
	}
	s.rowPaths(p, r.rows[:len(t.Rows)-1], t.RowLocs[1:])
	if len(t.Rows) > 1 {
		off := s.m.Source(start)
		// The table's paths are those of its first and last rows.
		b := gofastcore.Block{Kind: gofastcore.KindTable, Table: t,
			Attrs: map[string]string{},
			Loc:   gofastcore.Location{Offset: off, Length: s.m.Source(end) - off, Anchor: t.RowLocs[1].Anchor}}
		if len(t.Rows) > 2 {
			b.Attrs[AttrPathEnd] = t.RowLocs[len(t.Rows)-1].Anchor
		}
		if s.doc != "" {
			b.Attrs[AttrDocument] = s.doc
		}
		s.part.Blocks = append(s.part.Blocks, b)
		s.lastEnd = end
	}
	s.resetRun(r)
}

// trailing makes a block of the comments after the last block, up to
// end: from the first to the end of the last, with what is between them
// (closing brackets, a YAML "..."), as written.
func (s *dSplitter) trailing(end int) {
	if s.spent || s.comment == nil {
		return
	}
	// What was looked at before, with no block made since, is not looked
	// at again.
	pos := max(s.lastEnd, s.scanned)
	s.scanned = max(s.scanned, end)
	first, last := -1, -1
	for pos < end {
		i := s.commentIn(pos, end)
		if i < 0 {
			break
		}
		if first < 0 {
			first = i
		}
		last = s.commentEnd(i, end)
		pos = last
	}
	if first >= 0 {
		s.emit(nil, dUnit{start: first, end: last}, dUnit{start: first, end: last})
	}
}

// commentEnd returns the end of the comment at i, not past end: a block
// comment's "*/", else the end of its line.
func (s *dSplitter) commentEnd(i, end int) int {
	if s.format == "json" && s.src[i+1] == '*' {
		if j := bytes.Index(s.src[i+2:end], []byte("*/")); j >= 0 {
			return i + 2 + j + 2
		}
		return end
	}
	le, _ := lineAt(s.src, i)
	return min(le, end)
}

// notRead returns where the text not made into blocks begins: after the
// last block, at the next line when the last block ended at a line end.
func (s *dSplitter) notRead() int {
	from := s.lastEnd
	if from < len(s.src) && (s.src[from] == '\n' || s.src[from] == '\r') {
		_, from = lineAt(s.src, from)
	}
	return from
}

// lineAt returns the end of the line at pos (before its line end) and the
// start of the next line.
func lineAt(b []byte, pos int) (end, next int) {
	i := pos
	for i < len(b) && b[i] != '\n' && b[i] != '\r' {
		i++
	}
	switch {
	case i+1 < len(b) && b[i] == '\r' && b[i+1] == '\n':
		return i, i + 2
	case i < len(b):
		return i, i + 1
	}
	return i, i
}

func isBlank(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' {
			return false
		}
	}
	return true
}

// lineStart returns the start of the line pos is on.
func lineStart(b []byte, pos int) int {
	for pos > 0 && b[pos-1] != '\n' && b[pos-1] != '\r' {
		pos--
	}
	return pos
}

// extendStart moves a member's start back to the start of its line when
// only white space (and, in YAML, the "-" of sequence entries) is before
// it there, and then over the comment lines just above it, blank lines
// between them included; never before the last block's end.
func (s *dSplitter) extendStart(pos int) int {
	// Back over the white space before pos only: a long line is not
	// looked at again for each member on it.
	ls := s.rowLine(pos)
	if ls == pos && pos > 0 && s.src[pos-1] != '\n' && s.src[pos-1] != '\r' {
		return pos
	}
	if ls < s.lastEnd {
		return pos
	}
	start := ls
	for at := ls; at > s.lastEnd; {
		end := at - 1 // the line end before at
		if end > 0 && s.src[end] == '\n' && s.src[end-1] == '\r' {
			end--
		}
		prev := lineStartAbove(s.src, end, s.lastEnd)
		if prev < 0 {
			break
		}
		line := s.src[prev:end]
		switch {
		case s.comment != nil && s.comment(line):
			start = prev
		case isBlank(line):
		default:
			return start
		}
		at = prev
	}
	return start
}

// extendEnd moves a member's end to the end of its line when the rest of
// the line is a comment, after white space, commas and closing brackets.
func (s *dSplitter) extendEnd(pos int) int {
	if s.comment == nil {
		return pos
	}
	// Only the bytes up to the first other one are looked at, so that a
	// long line is not read again for each member on it.
	i := pos
	for i < len(s.src) {
		c := s.src[i]
		if c == ' ' || c == '\t' || c == ',' || c == ']' || c == '}' {
			i++
			continue
		}
		break
	}
	if i >= len(s.src) {
		return pos
	}
	switch {
	case s.format == "yaml" && s.src[i] == '#',
		s.format == "json" && i+1 < len(s.src) && s.src[i] == '/' && s.src[i+1] == '/':
		end, _ := lineAt(s.src, i)
		return end
	case s.format == "json" && i+1 < len(s.src) && s.src[i] == '/' && s.src[i+1] == '*':
		// A block comment: the end of the line when nothing follows it
		// there, or when it runs on past the line.
		j := bytes.Index(s.src[i+2:], []byte("*/"))
		if j < 0 {
			end, _ := lineAt(s.src, i)
			return end
		}
		close := i + 2 + j + 2
		if k := bytes.IndexAny(s.src[i:close], "\r\n"); k >= 0 {
			return i + k
		}
		for close < len(s.src) && (s.src[close] == ' ' || s.src[close] == '\t') {
			close++
		}
		if close == len(s.src) || s.src[close] == '\n' || s.src[close] == '\r' {
			return close
		}
	}
	return pos
}

// rowLine returns the start of pos's line when only white space (and, in
// YAML, the "-" of sequence entries) is before pos there; else pos.
func (s *dSplitter) rowLine(pos int) int {
	ls := pos
	for ls > 0 && s.src[ls-1] != '\n' && s.src[ls-1] != '\r' {
		c := s.src[ls-1]
		if c == ' ' || c == '\t' || s.format == "yaml" && c == '-' && ls < len(s.src) && (s.src[ls] == ' ' || s.src[ls] == '\t') {
			ls--
			continue
		}
		return pos
	}
	return ls
}

// lineStartAbove returns the start of the line that ends at pos, or -1
// when it begins before floor (which is not looked past).
func lineStartAbove(b []byte, pos, floor int) int {
	for pos > 0 && b[pos-1] != '\n' && b[pos-1] != '\r' {
		if pos <= floor {
			return -1
		}
		pos--
	}
	return pos
}

// clean returns the text of a block, as cleanCode.
func (s *dSplitter) clean(b []byte) string { return cleanCode(b, &s.controls) }

// cleanCode returns text as a code block holds it: line ends made "\n",
// control characters other than tab dropped (counted in *controls), line
// ends at its end left out.
func cleanCode(b []byte, controls *int) string { return cleanCodeAfter(nil, b, controls) }

// cleanCodeAfter returns prefix followed by the text cleanCode makes of
// b, in one string: a block's path and its text are one allocation.
func cleanCodeAfter(prefix, b []byte, controls *int) string {
	if codeAsIs(b) {
		// No carriage return and no control character: the text is b, but
		// for the line ends at its end, made a string once.
		end := len(b)
		for end > 0 && b[end-1] == '\n' {
			end--
		}
		if len(prefix) == 0 {
			return string(b[:end])
		}
		var out strings.Builder
		out.Grow(len(prefix) + end)
		out.Write(prefix)
		out.Write(b[:end])
		return out.String()
	}
	return cleanLines(prefix, b, controls)
}

// cleanLines returns prefix followed by b with its line ends made "\n" and its control
// characters other than tab dropped (counted in *controls), line ends at
// its end left out. The text is made in memory of its own: b is the
// input, which the locations of the blocks are found in, and is never
// written. What is between the line ends and control characters is
// copied as it is.
func cleanLines(prefix, b []byte, controls *int) string {
	var out strings.Builder
	out.Grow(len(prefix) + len(b))
	out.Write(prefix)
	from := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c >= 0x20 && c != 0x7F && c != 0xC2 || c == '\t' || c == '\n' {
			i++
			continue
		}
		if c == '\r' {
			out.Write(b[from:i])
			if i+1 < len(b) && b[i+1] == '\n' {
				from, i = i+1, i+2 // "\r\n": the "\n" is kept
				continue
			}
			out.WriteByte('\n')
			i++
			from = i
			continue
		}
		n := controlLen(b, i)
		if n == 0 {
			i++
			continue
		}
		*controls++
		out.Write(b[from:i])
		i += n
		from = i
	}
	out.Write(b[from:])
	all := out.String()
	return all[:len(prefix)+len(strings.TrimRight(all[len(prefix):], "\n"))]
}

// controlLen returns the length of the control character at b[i] that
// code leaves out (any but tab and line feed; C1 controls are two bytes),
// or 0.
func controlLen(b []byte, i int) int {
	switch c := b[i]; {
	case c < 0x20 && c != '\t' && c != '\n', c == 0x7F:
		return 1
	case c == 0xC2 && i+1 < len(b) && b[i+1] >= 0x80 && b[i+1] <= 0x9F:
		return 2
	}
	return 0
}

// codeLen returns the length of the start of b that cleanCode makes the
// first n bytes of its text (n at a character boundary): its line ends
// "\n" there, its control characters dropped. Control characters right
// after the n bytes, on their line, are in it.
func codeLen(b []byte, n int) int {
	got := 0
	for pos := 0; pos < len(b); {
		end, next := lineAt(b, pos)
		for i := pos; i < end; {
			if w := controlLen(b[:end], i); w > 0 {
				i += w
				continue
			}
			if got == n {
				return i
			}
			got++
			i++
		}
		if got == n {
			return end
		}
		got++ // the line end, "\n" in the text
		pos = next
	}
	return len(b)
}

// codeAsIs reports whether b holds no carriage return and no control
// character other than tab and line feed: what cleanCode keeps of it is
// all of it, but for line ends at its end.
func codeAsIs(b []byte) bool {
	for i, c := range b {
		if c < 0x20 && c != '\t' && c != '\n' || c == 0x7F || c == 0xC2 && i+1 < len(b) && b[i+1] >= 0x80 && b[i+1] <= 0x9F {
			return false
		}
	}
	return true
}

// cleanCell drops a cell's control characters other than tab and line
// feed, counted in *controls.
func cleanCell(v string, controls *int) string {
	v = gofastcore.ExpandLigatures(v)
	if !hasControl(v) {
		return v
	}
	parts := strings.Split(v, "\n")
	for i, p := range parts {
		parts[i] = string(dropControls(nil, []byte(p), controls))
	}
	return strings.Join(parts, "\n")
}

// cellAsIs reports whether cleanCell leaves the text b as it is: no
// control character but tab and line feed, and no ligature.
func cellAsIs(b []byte) bool {
	for i, c := range b {
		if c < 0x20 && c != '\t' && c != '\n' || c == 0x7F || c == 0xC2 && i+1 < len(b) && b[i+1] >= 0x80 && b[i+1] <= 0x9F ||
			c == 0xEF && i+2 < len(b) && b[i+1] == 0xAC && b[i+2] >= 0x80 && b[i+2] <= 0x86 {
			return false
		}
	}
	return true
}

func hasControl(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c < 0x20 && c != '\t' && c != '\n' || c == 0x7F || c == 0xC2 && i+1 < len(v) && v[i+1] >= 0x80 && v[i+1] <= 0x9F {
			return true
		}
	}
	return false
}

// maxPath bounds a path used as Loc.Anchor: a longer one is left out, as
// an HTML id over 1,024 bytes is.
const maxPath = 1024

// path returns the path of u, a member of p; empty when it is longer than
// maxPath.
func (s *dSplitter) path(p *dFrame, u dUnit) string {
	path, b := s.pathBytes(p, u)
	if b != nil {
		path = string(b)
	}
	return path
}

// pathBytes returns the path of u, a member of p, as path does, but
// made a string only when it is one already (a key the reader made):
// else its bytes, in s.pathBuf until the next path is made.
func (s *dSplitter) pathBytes(p *dFrame, u dUnit) (string, []byte) {
	fp := s.framePath(p)
	if p.pathLong {
		return "", nil
	}
	path, b, _ := s.joinPathBytes(fp, p, u)
	return path, b
}

// framePath returns the path of the open container f; empty, and
// f.pathLong set, when it is longer than maxPath: no longer path is built
// below it.
func (s *dSplitter) framePath(f *dFrame) string {
	if f.pathSet {
		return f.path
	}
	for i, g := range s.stack {
		if g != f {
			continue
		}
		if i > 0 {
			p := s.stack[i-1]
			pp := s.framePath(p)
			if p.pathLong {
				f.pathLong = true
			} else if path, ok := s.joinPath(pp, p, f.unit); !ok {
				f.pathLong = true
			} else {
				f.path = path
			}
		}
		f.pathSet = true
		return f.path
	}
	return ""
}

// joinPath returns fp, the path of p, followed by u's step; ok is false,
// and the path empty, when it is longer than maxPath. The path is made in
// s.pathBuf and copied once.
func (s *dSplitter) joinPath(fp string, p *dFrame, u dUnit) (path string, ok bool) {
	path, b, ok := s.joinPathBytes(fp, p, u)
	if b != nil {
		path = string(b)
	}
	return path, ok
}

// joinPathBytes is joinPath, but for a path that is not a string the
// reader made it returns its bytes, in s.pathBuf, not a string.
func (s *dSplitter) joinPathBytes(fp string, p *dFrame, u dUnit) (path string, b []byte, ok bool) {
	if fp == "" && p.obj && u.hasKey && u.key.set && plainKey(u.key.s) {
		// A key the reader made a string, alone: the path is that string.
		if len(u.key.s) > maxPath {
			return "", nil, false
		}
		return u.key.s, nil, true
	}
	b, ok = s.appendSegment(append(s.pathBuf[:0], fp...), p, u, fp == "")
	s.pathBuf = b
	if !ok || len(b) > maxPath {
		return "", nil, false
	}
	return "", b, true
}

// appendSegment appends u's step in a path to b: key (.key after another
// step, not first), ["odd key"] or [index]. ok is false when the key is
// longer than a path may be.
func (s *dSplitter) appendSegment(b []byte, p *dFrame, u dUnit, first bool) (_ []byte, ok bool) {
	if !p.obj || !u.hasKey {
		b = append(b, '[')
		b = strconv.AppendInt(b, int64(u.index), 10)
		return append(b, ']'), true
	}
	if raw := s.keyRaw(u.key); raw != nil {
		// A JSON key without escapes is its bytes: no string is made of it.
		if len(raw) > maxPath {
			return b, false
		}
		if plainKey(raw) {
			if !first {
				b = append(b, '.')
			}
			return append(b, raw...), true
		}
		b = append(b, '[')
		b = strconv.AppendQuote(b, string(raw))
		return append(b, ']'), true
	}
	k := s.keyText(u.key)
	if len(k) > maxPath {
		return b, false
	}
	if plainKey(k) {
		if !first {
			b = append(b, '.')
		}
		return append(b, k...), true
	}
	b = append(b, '[')
	b = strconv.AppendQuote(b, k)
	return append(b, ']'), true
}

// openVirtual begins the sequence of the values of JSON Lines, split from
// the start: each value is a member, its path [n].
func (s *dSplitter) openVirtual() {
	f := s.newFrame()
	f.virtual, f.split, f.pathSet = true, true, true
	s.stack = append(s.stack, f)
	s.firstUnsplit = len(s.stack)
}

// closeVirtual ends it at end.
func (s *dSplitter) closeVirtual(end int) {
	if len(s.stack) == 0 {
		return
	}
	f := s.stack[0]
	s.flushRun(f)
	s.flushGroup(f)
	s.stack = s.stack[:0]
	s.firstUnsplit = 0
	s.release(f)
}

// plainKey reports whether a key can be written after a dot: ASCII
// letters, '_' and '$', and after the first also digits and '-'.
func plainKey[K ~string | ~[]byte](k K) bool {
	if len(k) == 0 {
		return false
	}
	for i := 0; i < len(k); i++ {
		switch c := k[i]; {
		case c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '-'):
		default:
			return false
		}
	}
	return true
}
