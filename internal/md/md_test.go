package md

import (
	"context"
	"math"
	"strings"
	"testing"
)

func render(t *testing.T, src string) string {
	t.Helper()
	d, err := Parse(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	h := d.Render(math.MaxInt)
	// Compare without the line breaks between blocks, with the values
	// given apart written in.
	return strings.ReplaceAll(string(expand(t, h)), "\n", "")
}

// expand returns the HTML of h with its Values written in, escaped, as
// the HTML written in full has them.
func expand(t *testing.T, h *HTML) []byte {
	t.Helper()
	var out []byte
	last := 0
	for _, v := range h.Values {
		if v.At < last || v.At+len(valueMark) > len(h.B) || string(h.B[v.At:v.At+len(valueMark)]) != valueMark {
			t.Fatalf("value %+v not at a mark in %q", v, h.B)
		}
		out = append(out, h.B[last:v.At]...)
		r := &renderer{o: &HTML{}}
		r.esc(v.Value, true)
		out = append(out, r.o.B...)
		last = v.At + len(valueMark)
	}
	return append(out, h.B[last:]...)
}

// Cases from the CommonMark 0.31 spec and GFM, rendered without line
// breaks.
func TestRender(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"# Foo\n## Bar ##\n#Baz", "<h1>Foo</h1><h2>Bar</h2><p>#Baz</p>"},
		{"Foo\n===\nBar\n---", "<h1>Foo</h1><h2>Bar</h2>"},
		{"a\nb\n\nc", "<p>ab</p><p>c</p>"},
		{"***\n- - -", "<hr /><hr />"},
		{"> a\n> b\nc", "<blockquote><p>abc</p></blockquote>"},
		{"- a\n- b\n\n- c", "<ul><li><p>a</p></li><li><p>b</p></li><li><p>c</p></li></ul>"},
		{"- a\n  - b\n- c", "<ul><li>a<ul><li>b</li></ul></li><li>c</li></ul>"},
		{"3. a\n4. b", `<ol start="3"><li>a</li><li>b</li></ol>`},
		{"- a\n* b", "<ul><li>a</li></ul><ul><li>b</li></ul>"},
		{"```go\nx := 1\n\n```", `<pre><code class="language-go">x := 1</code></pre>`},
		{"    code\n      more", "<pre><code>code  more</code></pre>"},
		{"~~~\n<b>\n~~~", "<pre><code>&lt;b&gt;</code></pre>"},
		{"<div hidden>\n*x*\n</div>\n\n*y*", "<div hidden>*x*</div><p><em>y</em></p>"},
		{"<!-- c -->\nx", "<!-- c --><p>x</p>"},
		{"*a* **b** _c_ __d__ ***e***", "<p><em>a</em> <strong>b</strong> <em>c</em> <strong>d</strong> <em><strong>e</strong></em></p>"},
		{"foo_bar_ *a **b** c*", "<p>foo_bar_ <em>a <strong>b</strong> c</em></p>"},
		{"`a ` b` ``c``", "<p><code>a </code> b` <code>c</code></p>"},
		{"[a](/u \"t\") ![i](/p.png)", `<p><a href="/u" title="t">a</a> <img src="/p.png" alt="i" /></p>`},
		{"[x][r] [r]\n\n[r]: /dest", `<p><a href="/dest">x</a> <a href="/dest">r</a></p>`},
		{"<http://a.b/c> <me@x.org>", `<p><a href="http://a.b/c">http://a.b/c</a> <a href="mailto:me@x.org">me@x.org</a></p>`},
		{"a  \nb\\\nc", "<p>a<br />b<br />c</p>"},
		{"a <span style=\"display:none\">b</span> &amp; &copy; &#65; \\*", `<p>a <span style="display:none">b</span> &amp; ` + "\u00a9" + ` A *</p>`},
		{"| a | b |\n|---|:-:|\n| 1 | 2 \\| 3 |", "<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td>2 | 3</td></tr></tbody></table>"},
		{"[a [b](/1)](/2)", `<p>[a <a href="/1">b</a>](/2)</p>`},
		{"-\t\tx", "<ul><li><pre><code>  x</code></pre></li></ul>"},
		{"- \tx", "<ul><li>x</li></ul>"},
		{"1. a\n\n   b\n2. c", "<ol><li><p>a</p><p>b</p></li><li><p>c</p></li></ol>"},
		{"- a\n\n  b", "<ul><li><p>a</p><p>b</p></li></ul>"},
		{"[r]: /d \"t\"\n[r]", `<p><a href="/d" title="t">r</a></p>`},
		{"> - a\n>\n> b", "<blockquote><ul><li>a</li></ul><p>b</p></blockquote>"},
	} {
		if got := render(t, c.in); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// Cases from the GFM spec's extensions.
func TestGFM(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"~~Hi~~ Hello, ~there~ world!", "<p><del>Hi</del> Hello, <del>there</del> world!</p>"},
		{"This ~~has a\n\nnew paragraph~~.", "<p>This ~~has a</p><p>new paragraph~~.</p>"},
		{"This will ~~~not~~~ strike.", "<p>This will ~~~not~~~ strike.</p>"},
		{"~~a~ b~", "<p>~~a~ b~</p>"},
		{"- [ ] foo\n- [x] bar", `<ul><li><input type="checkbox" disabled="" /> foo</li><li><input type="checkbox" checked="" disabled="" /> bar</li></ul>`},
		{"- [x]foo\n- [y] z", "<ul><li>[x]foo</li><li>[y] z</li></ul>"},
		{"www.commonmark.org", `<p><a href="http://www.commonmark.org">www.commonmark.org</a></p>`},
		{"Visit www.commonmark.org/help for more information.", `<p>Visit <a href="http://www.commonmark.org/help">www.commonmark.org/help</a> for more information.</p>`},
		{"Visit www.commonmark.org.", `<p>Visit <a href="http://www.commonmark.org">www.commonmark.org</a>.</p>`},
		{"www.google.com/search?q=Markup+(business))", `<p><a href="http://www.google.com/search?q=Markup+(business)">www.google.com/search?q=Markup+(business)</a>)</p>`},
		{"www.commonmark.org/he<lp", `<p><a href="http://www.commonmark.org/he">www.commonmark.org/he</a>&lt;lp</p>`},
		{"www.google.com/search?q=commonmark&hl;", `<p><a href="http://www.google.com/search?q=commonmark">www.google.com/search?q=commonmark</a>&amp;hl;</p>`},
		{"(https://a.b/c_d) *http://x.y*", `<p>(<a href="https://a.b/c_d">https://a.b/c_d</a>) <em><a href="http://x.y">http://x.y</a></em></p>`},
		{"www.a_b.c_d nowww.x.y wwwx", "<p>www.a_b.c_d nowww.x.y wwwx</p>"},
		{"`www.x.y` <http://a.b>", `<p><code>www.x.y</code> <a href="http://a.b">http://a.b</a></p>`},
		// Found by the GFM spec's own examples (gfm_spec_test.go).
		{"Anonymous FTP is available at ftp://foo.bar.baz.", `<p>Anonymous FTP is available at <a href="ftp://foo.bar.baz">ftp://foo.bar.baz</a>.</p>`},
		{"foo@bar.baz hello@mail+xyz.example isn't valid, but hello+xyz@mail.example is.", `<p><a href="mailto:foo@bar.baz">foo@bar.baz</a> hello@mail+xyz.example isn't valid, but <a href="mailto:hello+xyz@mail.example">hello+xyz@mail.example</a> is.</p>`},
		{"a.b-c_d@a.b\n\na.b-c_d@a.b.\n\na.b-c_d@a.b-\n\na.b-c_d@a.b_", `<p><a href="mailto:a.b-c_d@a.b">a.b-c_d@a.b</a></p><p><a href="mailto:a.b-c_d@a.b">a.b-c_d@a.b</a>.</p><p>a.b-c_d@a.b-</p><p>a.b-c_d@a.b_</p>`},
		{"`a@b.c` [x@y.z](/u) <me@x.org>", `<p><code>a@b.c</code> <a href="/u">x@y.z</a> <a href="mailto:me@x.org">me@x.org</a></p>`},
		{"text\n| a |\n| - |\n| b |", "<p>text</p><table><thead><tr><th>a</th></tr></thead><tbody><tr><td>b</td></tr></tbody></table>"},
		{"Hi![^1]\n\n[^1]: n", `<p>Hi!<sup><a href="#fn-1" role="doc-noteref">1</a></sup></p><section role="doc-endnotes"><div role="doc-endnote" id="fn-1"><p>n</p></div></section>`},
	} {
		if got := render(t, c.in); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// A table that interrupts a paragraph: each is traced to its own lines.
func TestSourceMapTableAfterParagraph(t *testing.T) {
	src := "> one\n> two\n> | a |\n> | - |\n> | b |\n"
	d, _ := Parse(context.Background(), src)
	h := d.Render(math.MaxInt)
	html := string(h.B)
	for _, c := range []struct{ html, src string }{
		{"<p>one\ntwo</p>", "one\n> two"},
		{"<tr><th>a</th></tr>", "| a |"},
		{"<tr><td>b</td></tr>", "| b |"},
	} {
		i := strings.Index(html, c.html)
		if i < 0 {
			t.Fatalf("%q not in %q", c.html, html)
		}
		if s, e := h.Source(i), h.Source(i+len(c.html)); s < 0 || e > len(src) || s > e || src[s:e] != c.src {
			t.Errorf("%q maps to [%d,%d), want %q", c.html, s, e, c.src)
		}
	}
}

func TestSourceMap(t *testing.T) {
	src := "# Head\n\npara one\nline two\n\n<div>\n<p id=x>raw</p>\n</div>\n"
	d, _ := Parse(context.Background(), src)
	h := d.Render(math.MaxInt)
	html := string(h.B)
	at := func(sub string) (int, int) {
		i := strings.Index(html, sub)
		return h.Source(i), h.Source(i + len(sub))
	}
	if s, e := at("<h1>Head</h1>"); src[s:e] != "# Head" {
		t.Errorf("heading maps to %q", src[s:e])
	}
	if s, e := at("<p>para one\nline two</p>"); src[s:e] != "para one\nline two" {
		t.Errorf("paragraph maps to %q", src[s:e])
	}
	if s, e := at("<p id=x>raw</p>"); src[s:e] != "<p id=x>raw</p>" {
		t.Errorf("raw HTML maps to %q", src[s:e])
	}
}

func TestDeep(t *testing.T) {
	src := strings.Repeat("> ", 1000) + "x\n" + strings.Repeat("- ", 1000) + "y\n" +
		strings.Repeat("*a ", 20000) + strings.Repeat("[", 20000) + strings.Repeat("`", 3000)
	d, err := Parse(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	d.Render(math.MaxInt)
}

// Run with -fuzzminimizetime=2s: see FuzzExtract in the root package.
func FuzzMarkdown(f *testing.F) {
	for _, s := range []string{
		"# a\n\n- b\n  - c\n\n> d *e* **f**\n", "```\nx\n```\n", "[a]: /b\n[a] ![c](d)",
		"| a |\n|---|\n| b |", "<div>\nx\n</div>", "a  \nb\\\nc <x@y.z> `c`", "1. a\n\n   b\n2) c",
		"> a <span\n> title=\"t\">b</span> ![i](j 'k')\n", "- [x] ![a](b)\n\n\t<b\nc>d</b>", "[r]: /u\n  'T'\nx ![a][r]\n===\n",
		"| a | b |\n|---|---|\n| ![x](y) \\| <i title=\"z\">t</i> | c |\n", "# h ![a](b \"c\") #\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := Parse(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		h := d.Render(1 << 20)
		// The map's stretches are in order and do not overlap, and say
		// places in the source.
		for i, sg := range h.segs {
			if sg.h > sg.hEnd || i > 0 && sg.h < h.segs[i-1].hEnd || sg.hEnd > len(h.B) {
				t.Fatalf("segment %d %+v after %+v", i, sg, h.segs[max(i-1, 0)])
			}
			if sg.m < 0 || sg.m > len(s) || sg.mEnd < 0 || sg.mEnd > len(s) || sg.linear && sg.mEnd-sg.m != sg.hEnd-sg.h {
				t.Fatalf("segment %d %+v outside %d", i, sg, len(s))
			}
		}
		prev := -1
		for i := 0; i <= len(h.B); i += 7 {
			m := h.Source(i)
			if m < 0 || m > len(s) {
				t.Fatalf("Source(%d) = %d outside %d", i, m, len(s))
			}
			_ = prev
			prev = m
		}
		// The values given apart are in order, each at its mark.
		expand(t, h)
	})
}

// TestRenderCutInParagraph: the renderer stops at its limit within a
// paragraph, not only between blocks, and closes what is open there. A
// link reference's address is written at each link that uses it, so that
// what a paragraph writes is not bounded by its source.
func TestRenderCutInParagraph(t *testing.T) {
	dest := "/" + strings.Repeat("a", 1000)
	src := "[r]: " + dest + "\n\n*x" + strings.Repeat(" [y][r]", 1000) + "*\n\nnext\n"
	d, err := Parse(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 10000
	h := d.Render(limit)
	if !h.Cut {
		t.Fatal("not cut")
	}
	// The limit is checked before each piece of inline content: what is
	// written past it is the last piece, a link's start tag, and the
	// tags closing what is open.
	if len(h.B) > limit+len(`<a href="`+dest+`">`)+len("</a></em></p>\n") {
		t.Fatalf("%d bytes written under a limit of %d", len(h.B), limit)
	}
	got := strings.ReplaceAll(string(h.B), "\n", "")
	if !strings.HasPrefix(got, "<p><em>x ") || !strings.HasSuffix(got, "</em></p>") || strings.Contains(got, "next") {
		t.Fatalf("cut as %q ... %q", got[:20], got[len(got)-40:])
	}
	if strings.Count(got, "<a ") != strings.Count(got, "</a>") {
		t.Fatal("a link left open")
	}
}
