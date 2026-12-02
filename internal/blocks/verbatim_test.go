package blocks

import (
	"math/rand/v2"
	"testing"
)

// verbatimAsIsBytes is verbatimAsIs a byte at a time, as it was written
// first: what the eight-byte reading must agree with.
func verbatimAsIsBytes(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 && c != '\n' && c != '\t' || c == 0x7F || c == 0xC2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9F {
			return false
		}
	}
	return true
}

// TestVerbatimAsIs: verbatimAsIs agrees with the byte-at-a-time reading
// on every byte value at every place of a word, and on random text of
// the bytes around the edges of what it looks for.
func TestVerbatimAsIs(t *testing.T) {
	base := []byte("function f(a) {\n\treturn a + 1; // ok\n}")
	for c := 0; c < 256; c++ {
		for i := range 24 {
			b := append([]byte(nil), base[:24]...)
			b[i] = byte(c)
			for _, next := range []byte{0x7F, 0x80, 0x9F, 0xA0, 'x'} {
				if i+1 < len(b) {
					b[i+1] = next
				}
				for n := i; n <= len(b); n++ {
					if s := string(b[:n]); verbatimAsIs(s) != verbatimAsIsBytes(s) {
						t.Fatalf("%q: %v, byte at a time %v", s, verbatimAsIs(s), verbatimAsIsBytes(s))
					}
				}
			}
		}
	}
	edge := []byte{0x00, 0x08, '\t', '\n', 0x0B, '\r', 0x1F, ' ', 'a', 0x7E, 0x7F, 0x80, 0x9F, 0xA0, 0xC1, 0xC2, 0xC3, 0xE0, 0xFF}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200000 {
		b := make([]byte, r.IntN(40))
		for i := range b {
			if r.IntN(4) == 0 {
				b[i] = edge[r.IntN(len(edge))]
			} else {
				b[i] = 'a' + byte(r.IntN(26))
			}
		}
		if s := string(b); verbatimAsIs(s) != verbatimAsIsBytes(s) {
			t.Fatalf("%q: %v, byte at a time %v", s, verbatimAsIs(s), verbatimAsIsBytes(s))
		}
	}
}

func BenchmarkVerbatimAsIs(b *testing.B) {
	line := "  var x = document.getElementById(\"main\");\n\tif (x) { x.className = 'on'; }\n"
	s := ""
	for len(s) < 64<<10 {
		s += line
	}
	b.SetBytes(int64(len(s)))
	for b.Loop() {
		if !verbatimAsIs(s) {
			b.Fatal("not as is")
		}
	}
}
