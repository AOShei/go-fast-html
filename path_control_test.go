package gofasthtml

import "testing"

// An EPUB member whose name holds a control character, C1 among them, or
// is not UTF-8, gives no place: go-fast-core's Validate allows neither
// in a string.
func TestPathControl(t *testing.T) {
	for _, c := range []struct {
		name string
		bad  bool
	}{
		{"OEBPS/images/fig1.svg", false},
		{"OEBPS/chapitre-été.xhtml", false},
		{"a\x01", true},
		{"a\x7f", true},
		{"a\u0080", true},
		{"a\u009f", true},
		{"a\xff", true},
	} {
		if got := controlIn(c.name); got != c.bad {
			t.Errorf("%q: %v, want %v", c.name, got, c.bad)
		}
	}
}
