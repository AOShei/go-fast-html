package gofasthtml

import (
	"bytes"
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestCleanCodeLeavesInput: cleanCode writes nothing into the text it is
// given. It wrote its result over its input when a line had no control
// character: "a\r\nb\r\nc" became "a\nb\nc\nc", and a block cut by the
// text budget then found its cut, and its location, in the rewritten
// bytes.
func TestCleanCodeLeavesInput(t *testing.T) {
	for _, s := range []string{"a\r\nb\r\nc", "a\rb\rc", "a\nb\x01\nc", "a\x7Fb\nc\u0085d\r\ne", "\r\n\r\nx\r\n"} {
		b := []byte(s)
		n := 0
		got := cleanCode(b, &n)
		if string(b) != s {
			t.Errorf("%q: the input became %q", s, b)
		}
		if strings.ContainsAny(got, "\r\x01\x7F") || strings.Contains(got, "\u0085") {
			t.Errorf("%q: %q", s, got)
		}
	}
}

// codeCutCases are JSON, YAML and text with code blocks of several lines,
// written with each kind of line end and with control characters.
func codeCutCases() []struct{ name, src string } {
	json := `{
  "title": "Lines of text",
  "list": [
    "one",
    "two",
    "three",
    "four"
  ],
  // a comment
  "nested": {"a": 1,
    "b": [1, 2,
      3]},
  "last": "x"
}
`
	yaml := `title: Lines of text
list:
  - one
  - two
  - three
text: |
  first line
  second line
  third line
# a comment
nested:
  a: 1
  b: [1, 2,
      3]
last: x
`
	jsonl := "{\"a\": 1, \"b\": \"x\"}\n{\"a\": 2,\n \"b\": \"y\"}\nnot json\n{\"a\": 3}\n"
	text := "first line\nsecond line\n\nthird line\nfourth line\n"
	var cases []struct{ name, src string }
	for _, c := range []struct{ name, src string }{{"a.json", json}, {"a.yaml", yaml}, {"a.jsonl", jsonl}, {"a.json", text}} {
		for _, nl := range []string{"\n", "\r\n", "\r"} {
			s := strings.ReplaceAll(c.src, "\n", nl)
			cases = append(cases, struct{ name, src string }{c.name, s})
			// Control characters, which the text leaves out: in a
			// line, at its end and as a line of their own.
			ctl := strings.Replace(s, "two", "t\x01wo\x7F", 1)
			ctl = strings.Replace(ctl, "second line", "second\u0085 line\x02", 1)
			ctl = strings.Replace(ctl, `"x"`, "\"x\"\x03", 1)
			ctl = strings.Replace(ctl, "title", "ti\x1Btle", 1)
			cases = append(cases, struct{ name, src string }{c.name, ctl})
		}
	}
	return cases
}

var notReadRe = regexp.MustCompile(`\((\d+) lines? not read\)`)

// TestCodeLocationAtEveryCut cuts JSON, YAML and text written with "\n",
// "\r\n" and "\r" line ends, and with control characters, by the text
// budget at every point: the location of each code block is the input
// its text is made of, and the lines said not read are those after the
// last block.
func TestCodeLocationAtEveryCut(t *testing.T) {
	for _, c := range codeCutCases() {
		src := []byte(c.src)
		full := dataDoc(t, c.name, c.src, nil)
		top := int64(len(full.Parts[0].Blocks)*gofastcore.BlockCost + len(src) + 1)
		cuts := 0
		for budget := int64(gofastcore.BlockCost); budget <= top; budget++ {
			opts := &gofastcore.Options{}
			opts.Limits.MaxTextBytes = budget
			doc := dataDoc(t, c.name, c.src, opts)
			end := int64(0)
			for i, b := range doc.Parts[0].Blocks {
				l := b.Loc
				if l.Offset < end || l.Offset+l.Length > int64(len(src)) {
					t.Fatalf("%s %q, budget %d: block %d, %v at %d+%d after %d", c.name, c.src, budget, i, b.Kind, l.Offset, l.Length, end)
				}
				end = l.Offset + l.Length
				n := 0
				if b.Kind == gofastcore.KindTable {
					checkRows(t, src, b)
				} else if got := cleanCode(src[l.Offset:end], &n); got != b.Text {
					t.Fatalf("%s %q, budget %d: block %d at %d+%d is %q in the input, its text %q", c.name, c.src, budget, i, l.Offset, l.Length, got, b.Text)
				}
			}
			for _, w := range doc.Parts[0].Warnings {
				m := notReadRe.FindStringSubmatch(w.Message)
				if m == nil {
					continue
				}
				cuts++
				from := int(end)
				if from > 0 && from < len(src) && src[from-1] != '\n' && src[from-1] != '\r' && (src[from] == '\n' || src[from] == '\r') {
					_, from = lineAt(src, from) // the line end of the last block's last line
				}
				if want := strconv.Itoa(dataLinesFrom(src, from)); m[1] != want {
					t.Fatalf("%s %q, budget %d: %q; %s lines after the last block", c.name, c.src, budget, w.Message, want)
				}
			}
		}
		if cuts == 0 {
			t.Errorf("%s %q: never cut", c.name, c.src)
		}
	}
}

// TestCodeLocationOtherFormats: the code of Markdown (fences and front
// matter) and of HTML (pre), and CSV cells, written with each kind of line
// end and with control characters, are located where the input holds
// them, at every text budget. They are not cut: a block is whole or left
// out. (In the tests, on Linux, the input is in memory that faults on a
// write.)
func TestCodeLocationOtherFormats(t *testing.T) {
	md := "---\ntitle: T\ntags: [a, b]\n---\n# H\n\n```go\nline one\nline\x01 two\n\nline three\n```\n\ntext\n\n    indented\n    code\n"
	html := "<p>x</p><pre>line one\nline\x01 two\n\nline\u0085 three\n</pre><p>y</p><pre>\nsecond\n</pre>"
	csv := "a,b\n1,\"x\ny\x01\nz\"\n2,w\n"
	for _, c := range []struct{ name, src string }{{"a.md", md}, {"a.html", html}, {"a.csv", csv}} {
		for _, nl := range []string{"\n", "\r\n", "\r"} {
			s := strings.ReplaceAll(c.src, "\n", nl)
			src := []byte(s)
			for budget := int64(0); budget <= int64(4*gofastcore.BlockCost+len(s)); budget += 7 {
				opts := &gofastcore.Options{Name: c.name}
				opts.Limits.MaxTextBytes = budget
				doc, err := (&Extractor{}).Extract(context.Background(), bytes.NewReader(src), int64(len(src)), opts)
				if err != nil {
					t.Fatal(err)
				}
				if err := doc.Validate(); err != nil {
					t.Fatalf("Validate: %v", err)
				}
				for i, b := range doc.Parts[0].Blocks {
					l := b.Loc
					if l.Offset < 0 || l.Offset+l.Length > int64(len(src)) {
						t.Fatalf("%s %q, budget %d: block %d at %d+%d", c.name, s, budget, i, l.Offset, l.Length)
					}
					at := src[l.Offset : l.Offset+l.Length]
					n := 0
					switch b.Kind {
					case gofastcore.KindCode:
						if !linesIn(cleanCode(at, &n), b.Text) {
							t.Fatalf("%s %q, budget %d: block %d at %d+%d is %q, its text %q", c.name, s, budget, i, l.Offset, l.Length, at, b.Text)
						}
					case gofastcore.KindTable:
						checkRows(t, src, b)
					}
				}
			}
		}
	}
}

// linesIn reports whether the lines of text are in at, in order, each
// whole but for the indentation and markup around it.
func linesIn(at, text string) bool {
	for _, line := range strings.Split(text, "\n") {
		i := strings.Index(at, line)
		if i < 0 {
			return false
		}
		at = at[i+len(line):]
	}
	return true
}

// checkRows checks that each row of a table is located where the input
// holds its cells.
func checkRows(t *testing.T, src []byte, b gofastcore.Block) {
	t.Helper()
	for r, rl := range b.Table.RowLocs {
		n := 0
		row := cleanCode(src[rl.Offset:rl.Offset+rl.Length], &n)
		if r == 0 && rl.Length == 0 {
			continue // a header made of the keys
		}
		if !linesIn(row, strings.Join(b.Table.Rows[r], "\n")) {
			t.Fatalf("%q: row %d at %d+%d is %q, its cells %q", src, r, rl.Offset, rl.Length, row, b.Table.Rows[r])
		}
	}
}
