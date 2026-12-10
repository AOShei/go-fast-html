package gofasthtml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestInputReused: the memory of one extraction (its input buffer, its
// tree's nodes and attributes) is reused by the next. A document must keep
// nothing of it: each document is extracted, then many others that reuse
// the memory, and its JSON must be as it was.
func TestInputReused(t *testing.T) {
	defer poisonReleased.Store(poisonReleased.Load())
	page := func(i int) string {
		return fmt.Sprintf(`<html lang="en-%d"><head><title>T%d</title><meta name="author" content="Author %d">
<meta name="keywords" content="k%d"><style>p { color: red }</style><script>var x%d = 1;</script></head>
<body><h1 id="top%d">Heading %d</h1><p title="tip %d" aria-label="label %d">Text %d <a href="/link/%d" name="n%d">link %d</a>
<img src="/img/%d.png" alt="alt %d" width="10" height="20"> <img src="data:image/gif;base64,R0lGODlhAQABAAAAACw="> <b>bold %d</b></p><!-- comment %d -->
<pre class="language-go%d"><code>code %d</code></pre><ul><li>one %d<li><input type="checkbox" checked> two %d</ul>
<table><tr><th>h%d<td><a href="/c%d">c%d</a></table><form><input type="hidden" name="f%d" value="v%d">
<select name="s%d"><option>o%d<option label="l%d"></select><textarea name="t%d">ta%d</textarea></form></body></html>`,
			i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i, i)
	}
	inputs := map[string]func(i int) string{
		"html": page,
		"md": func(i int) string {
			return fmt.Sprintf("# Title %d\n\nText [link %d](/l/%d) ![alt %d](/i%d.png)\n\n```go\ncode %d\n```\n", i, i, i, i, i, i)
		},
		"txt":  func(i int) string { return fmt.Sprintf("Plain text %d\n\nsecond paragraph %d\n", i, i) },
		"csv":  func(i int) string { return fmt.Sprintf("name,value\nrow%d,%d\nother%d,x%d\n", i, i, i, i) },
		"json": func(i int) string { return fmt.Sprintf("{\"key%d\": \"value %d\"}\n", i, i) },
		"yaml": func(i int) string { return fmt.Sprintf("key%d: value %d\n---\nother: %d\n", i, i, i) },
		"ipynb": func(i int) string {
			return fmt.Sprintf(`{"nbformat":4,"nbformat_minor":5,"metadata":{"title":"N%d"},"cells":[{"cell_type":"markdown","id":"c%d","metadata":{},"source":"# Cell %d [l](/x%d)"},{"cell_type":"code","id":"d%d","metadata":{},"source":"print(%d)","outputs":[],"execution_count":1}]}`, i, i, i, i, i, i)
		},
	}
	extract := func(format, src string, spans bool) string {
		doc, err := (&Extractor{Format: format}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Spans: spans})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		b, _ := json.Marshal(doc)
		return string(b)
	}
	for format, gen := range inputs {
		for _, spans := range []bool{false, true} {
			src := gen(1)
			// Read before anything reuses the memory, the document is as it
			// should be; with the buffer overwritten as it is given back,
			// it must not change.
			poisonReleased.Store(false)
			want := extract(format, src, spans)
			poisonReleased.Store(true)
			if got := extract(format, src, spans); got != want {
				t.Errorf("%s (spans %v): the document shares the memory given back:\n%s\n%s", format, spans, want, got)
			}
			doc, err := (&Extractor{Format: format}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Spans: spans})
			if err != nil {
				t.Fatal(err)
			}
			before, _ := json.Marshal(doc)
			// Others of every format and of many sizes reuse the memory.
			for i := 2; i < 200; i++ {
				for f, g := range inputs {
					s := g(i)
					if i%7 == 0 && f != "ipynb" {
						s = strings.Repeat(s, 50) // larger inputs, other buffer sizes
					}
					extract(f, s, spans)
				}
			}
			after, _ := json.Marshal(doc)
			if !bytes.Equal(before, after) {
				t.Errorf("%s (spans %v): the document changed when its memory was reused:\n%s\n%s", format, spans, before, after)
			}
			if again := extract(format, src, spans); again != string(before) {
				t.Errorf("%s: a second extraction differs", format)
			}
		}
	}
}

// TestInputReusedConcurrently: extractions on many goroutines share the
// pools; each gives what it gives alone.
func TestInputReusedConcurrently(t *testing.T) {
	gen := func(i int) string {
		return fmt.Sprintf(`<p title="t%d">Text %d <a href="/l%d">l</a></p><script>var v%d</script><ul><li>%d</ul>`, i, i, i, i, i) +
			strings.Repeat(fmt.Sprintf("<p>more %d</p>", i), i%50)
	}
	want := make([]string, 64)
	for i := range want {
		s := gen(i)
		doc, err := Extract(context.Background(), strings.NewReader(s), int64(len(s)), &gofastcore.Options{Name: "a.html", Spans: true})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(doc)
		want[i] = string(b)
	}
	errs := make(chan string, 8)
	for g := range 8 {
		go func() {
			defer func() { errs <- "" }()
			for k := range 400 {
				i := (g*31 + k) % len(want)
				s := gen(i)
				doc, err := Extract(context.Background(), strings.NewReader(s), int64(len(s)), &gofastcore.Options{Name: "a.html", Spans: true})
				if err != nil {
					errs <- err.Error()
					return
				}
				if b, _ := json.Marshal(doc); string(b) != want[i] {
					errs <- fmt.Sprintf("page %d differs", i)
					return
				}
			}
		}()
	}
	for range 8 {
		if e := <-errs; e != "" {
			t.Error(e)
		}
	}
}

// TestRetainedAfterLargePage: a large page's tree does not stay alive
// after it, in the pools. A pool keeps what is put in it until the second
// collection after, so the live heap is read after one: on this page of
// 9 MiB, past the largest pooled input buffer, whose tree takes far more
// than the 8 MiB of nodes and 8 MiB of attributes a document may give
// back, 165 MiB were held before the bound; now what is left is what the
// runtime holds of its own.
func TestRetainedAfterLargePage(t *testing.T) {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=en><head><title>T</title></head><body>\n")
	for i := 0; b.Len() < 9<<20; i++ {
		fmt.Fprintf(&b, `<div class="c%d"><h2 id="h%d">Heading %d</h2><p title="t%d">Some text %d <a href="/l/%d">link</a> <b>bold</b> and <i>it</i>.</p><ul><li>one<li>two</ul></div>`+"\n", i%7, i, i, i, i, i)
	}
	b.WriteString("</body></html>")
	src := b.String()
	var ms runtime.MemStats
	runtime.GC()
	runtime.GC() // the pools emptied of what earlier tests left
	runtime.ReadMemStats(&ms)
	before := ms.HeapAlloc
	doc, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Name: "a.html"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(doc.Parts[0].Blocks); n < 100_000 {
		t.Fatalf("%d blocks: the page is not as large as meant", n)
	}
	doc = nil
	runtime.GC()
	runtime.ReadMemStats(&ms)
	runtime.KeepAlive(src)
	const bound = 4 << 20
	retained := int64(ms.HeapAlloc) - int64(before)
	if retained > bound {
		t.Errorf("%.1f MiB live after the page and a collection; at most %d MiB expected", float64(retained)/(1<<20), bound>>20)
	}
	t.Logf("%.2f MiB live after the page and a collection", float64(retained)/(1<<20))
}
