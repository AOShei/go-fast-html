package gofasthtml

import (
	"fmt"
	"strings"
	"testing"
)

// TestReviewStructLongLineQuadratic: minified JSON (one line) once cost
// time and memory quadratic in its length: for every block, extendEnd
// scanned to the end of the line and extendStart back to its start. Each
// member of the top-level value is a block (go-fast is not a chunker), so
// a line of 100,000 small members is 100,000 blocks, and what is
// allocated is about the blocks: it must grow with the length, not its
// square, and stay under 2 KB a block.
func TestReviewStructLongLineQuadratic(t *testing.T) {
	alloc := func(size int) (uint64, int) {
		var b strings.Builder
		b.WriteString("{")
		for i := 0; b.Len() < size; i++ {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `"%d":1`, i)
		}
		b.WriteString("}")
		src := b.String()
		return reviewAlloc(t, "min.json", src), strings.Count(src, ":")
	}
	n1, m1 := alloc(1 << 20)
	n2, m2 := alloc(2 << 20)
	if n2 > 5*n1/2 || n1/uint64(m1) > 2048 || n2/uint64(m2) > 2048 {
		t.Errorf("minified JSON: 1 MiB allocates %d MB (%d a member), 2 MiB %d MB (%d a member)", n1>>20, n1/uint64(m1), n2>>20, n2/uint64(m2))
	}
}

// TestReviewStructDeepPathMemory: framePath caches every open
// container's full path, each a new string, though paths over maxPath
// are never used: 500 levels of 1,000-byte keys (500 KB) allocate about
// 124 MB, quadratic in the depth.
func TestReviewStructDeepPathMemory(t *testing.T) {
	var b strings.Builder
	for i := range 500 {
		fmt.Fprintf(&b, `{"%04d%s":`, i, strings.Repeat("k", 996))
	}
	b.WriteString(`"` + strings.Repeat("x", 5000) + `"`)
	b.WriteString(strings.Repeat("}", 500))
	src := b.String()
	if n := reviewAlloc(t, "deep.json", src); n > 24*uint64(len(src)) {
		t.Errorf("%d bytes of nested JSON allocate %d MB", len(src), n>>20)
	}
}

// TestReviewFrontMatterDeepPathMemory: yamlFrontMatter builds each
// value's whole key path (o.path + "." + key) with no bound, though only
// maxFrontMatterKey bytes of it are kept: 60 levels of 1,000-byte keys
// and 256 values under them hold 256 paths of 60 KB each.
func TestReviewFrontMatterDeepPathMemory(t *testing.T) {
	var b strings.Builder
	b.WriteString("---\n")
	for i := range 60 {
		fmt.Fprintf(&b, "%sk%03d%s:\n", strings.Repeat(" ", i), i, strings.Repeat("k", 996))
	}
	for i := range 256 {
		fmt.Fprintf(&b, "%sv%d: 1\n", strings.Repeat(" ", 60), i)
	}
	b.WriteString("---\nBody\n")
	src := b.String()
	if n := reviewAlloc(t, "deep.md", src); n > 24*uint64(len(src)) {
		t.Errorf("%d bytes of front matter allocate %d MB", len(src), n>>20)
	}
}

// TestReviewFrontMatterLooseQuadratic: looseFrontMatter appends each line
// under a key to its value with cur.items[0] += " " + t, copying the
// value every time: quadratic in the number of lines.
func TestReviewFrontMatterLooseQuadratic(t *testing.T) {
	// "Use when: x" is not YAML, so the front matter is read line by line.
	src := "---\ndescription: Use when: x\n" + strings.Repeat("  more text\n", 8000) + "---\nBody\n"
	if n := reviewAlloc(t, "loose.md", src); n > 64*uint64(len(src)) {
		t.Errorf("%d bytes of front matter allocate %d MB", len(src), n>>20)
	}
}

// TestReviewStructNestedMemberMemory: a member of the top level is one
// block however long, and the members inside it that are not records are
// not each held while it is read (only a run of records is looked for):
// what is allocated stays a small multiple of the input.
func TestReviewStructNestedMemberMemory(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"data": [`)
	for i := 0; b.Len() < 4<<20; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `[%d,{"k":%d}],{"k":%d}`, i, i, i)
	}
	b.WriteString(`], "n": 1}`)
	src := b.String()
	// Records alone, between other members, are not held either.
	if n := reviewAlloc(t, "nested.json", src); n > 8*uint64(len(src)) {
		t.Errorf("%d bytes in one member allocate %d MB", len(src), n>>20)
	}
}
