package yaml

import (
	"io"
	"testing"
)

// TestSkipValues: with SkipValues the events and errors are those
// without it, but for scalars' Value, which is empty.
func TestSkipValues(t *testing.T) {
	inputs := append([]string{}, inlineSeeds...)
	inputs = append(inputs, "a: [1, 2\n", "- x\n y: z\n", "\"unclosed\n", "a: *undefined\n")
	for _, c := range loadSuite(t) {
		inputs = append(inputs, string(c.in))
	}
	for _, in := range inputs {
		full, skip := NewParser([]byte(in), Limits{}), NewParser([]byte(in), Limits{})
		skip.SkipValues()
		for {
			ev, err := full.Next()
			sv, serr := skip.Next()
			if (err == nil) != (serr == nil) || err != nil && err.Error() != serr.Error() {
				t.Fatalf("%q: error %v, with SkipValues %v", in, err, serr)
			}
			if err != nil {
				break
			}
			if ev.Kind == Scalar {
				if sv.Value != "" {
					t.Fatalf("%q: scalar value %q with SkipValues", in, sv.Value)
				}
				sv.Value = ev.Value
			}
			if ev != sv {
				t.Fatalf("%q: event %+v, with SkipValues %+v", in, ev, sv)
			}
			if err == io.EOF {
				break
			}
		}
	}
}

// TestVerbatimValues: with VerbatimValues the events and errors are those
// without it, but for the Value of Verbatim scalars, which is empty; and
// a Verbatim scalar's value is the input at ValueAt.
func TestVerbatimValues(t *testing.T) {
	inputs := append([]string{}, inlineSeeds...)
	inputs = append(inputs, "a: [1, 2\n", "- x\n y: z\n", "\"unclosed\n", "a: *undefined\n",
		"a b:  c\td  \nx: 'p q'\ny: \"r s\" \nz: 'it''s'\nw: \"e\\n\"\nv: \"f\n  g\"\nu: h\n  i\n",
		"{a b: c d, 'e f': \"g h\" }\n", "- \t x y \t\n- 'a\tb'\n", "k: v # c\nl: w#x\n", "a:\r\n  b c\r\nd: 'e'\r\n")
	suite := loadSuite(t)
	for _, c := range suite {
		inputs = append(inputs, string(c.in))
	}
	verbatim := 0
	for _, in := range inputs {
		verbatim += checkVerbatim(t, []byte(in))
	}
	if verbatim < 40 || len(suite) > 0 && verbatim < 1000 {
		t.Errorf("%d verbatim scalars", verbatim)
	}
}

// checkVerbatim compares the events of src with VerbatimValues and
// without, and returns the number of Verbatim scalars.
func checkVerbatim(t *testing.T, src []byte) int {
	t.Helper()
	full, lazy := NewParser(src, Limits{MaxDepth: 64}), NewParser(src, Limits{MaxDepth: 64})
	lazy.VerbatimValues()
	n := 0
	for {
		ev, err := full.Next()
		lv, lerr := lazy.Next()
		if (err == nil) != (lerr == nil) || err != nil && err.Error() != lerr.Error() {
			t.Fatalf("%q: error %v, with VerbatimValues %v", src, err, lerr)
		}
		if err != nil {
			return n
		}
		if ev.Kind == Scalar && ev.Verbatim {
			n++
			if lv.Value != "" {
				t.Fatalf("%q: verbatim value %q with VerbatimValues", src, lv.Value)
			}
			if s, e := ev.ValueAt(); string(src[s:e]) != ev.Value {
				t.Fatalf("%q: verbatim value %q, %q at %d:%d", src, ev.Value, src[s:e], s, e)
			}
			lv.Value = ev.Value
		}
		if ev != lv {
			t.Fatalf("%q: event %+v, with VerbatimValues %+v", src, ev, lv)
		}
	}
}
