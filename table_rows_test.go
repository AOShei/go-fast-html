package gofasthtml

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// tableOf returns the first table of a document.
func tableOf(t *testing.T, doc *gofastcore.Document) *gofastcore.Block {
	t.Helper()
	for _, p := range doc.Parts {
		for i, b := range p.Blocks {
			if b.Kind == gofastcore.KindTable {
				return &p.Blocks[i]
			}
		}
	}
	t.Fatal("no table")
	return nil
}

// rowsAre checks that each row's place is exactly the given text of src.
func rowsAre(t *testing.T, name, src string, tb *gofastcore.Block, want ...string) {
	t.Helper()
	locs := tb.Table.RowLocs
	if len(locs) != len(tb.Table.Rows) || len(locs) != len(want) {
		t.Fatalf("%s: %d row places for %d rows: %+v", name, len(locs), len(tb.Table.Rows), locs)
	}
	for i, l := range locs {
		if got := src[l.Offset : l.Offset+l.Length]; got != want[i] {
			t.Errorf("%s: row %d at %q, want %q", name, i, got, want[i])
		}
	}
}

// A Markdown table's rows each stand for their line, the delimiter row
// left out; inside a block quote, past its marker; after link reference
// definitions, past them.
func TestMarkdownTableRows(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"plain", "Intro.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n\nAfter.\n",
			[]string{"| a | b |", "| 1 | 2 |", "| 3 | 4 |"}},
		{"quoted", "> | a | b |\n> |---|---|\n> | 1 | 2 |\n",
			[]string{"| a | b |", "| 1 | 2 |"}},
		{"after definitions", "[x]: https://example.org\n| a | b |\n|---|---|\n| 1 | 2 |\n",
			[]string{"| a | b |", "| 1 | 2 |"}},
		{"header only", "| a | b |\n|---|---|\n", []string{"| a | b |"}},
	} {
		doc := extractAs(t, "md", c.src, nil)
		tb := tableOf(t, doc)
		rowsAre(t, c.name, c.src, tb, c.want...)
		// The table begins at its first row and ends at or past its last.
		l, rows := tb.Loc, tb.Table.RowLocs
		if l.Offset != rows[0].Offset || l.Offset+l.Length < rows[len(rows)-1].Offset+rows[len(rows)-1].Length {
			t.Errorf("%s: table at %q", c.name, c.src[l.Offset:l.Offset+l.Length])
		}
	}
}

// An HTML table's rows each stand for their tr element, with its id; a
// row the parser implies spans its cells.
func TestHTMLTableRows(t *testing.T) {
	src := `<table><thead><tr id="h"><th>a</th><th>b</th></tr></thead>` +
		`<tbody><tr><td>1</td><td>2</td></tr><tr id="r2"><td>3</td><td>4</td></tr></tbody></table>`
	tb := tableOf(t, extract(t, src, nil))
	rowsAre(t, "written", src, tb, `<tr id="h"><th>a</th><th>b</th></tr>`, `<tr><td>1</td><td>2</td></tr>`, `<tr id="r2"><td>3</td><td>4</td></tr>`)
	if a := tb.Table.RowLocs; a[0].Anchor != "h" || a[1].Anchor != "" || a[2].Anchor != "r2" {
		t.Errorf("anchors %+v", a)
	}
	implied := `<table><td>1</td><td>2</td></table>`
	tb = tableOf(t, extract(t, implied, nil))
	rowsAre(t, "implied", implied, tb, `<td>1</td><td>2</td>`)
}
