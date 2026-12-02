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
