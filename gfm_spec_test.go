package gofasthtml

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-html/internal/md"
	"github.com/go-fast-docs/go-fast-html/internal/specdata"
)

// gfmExample is one example of a cmark-gfm spec file.
type gfmExample struct {
	file       string
	num        int
	section    string
	markdown   string
	html       string
	extensions []string
}

// gfmExamples reads the examples of a cmark-gfm spec file as its runner
// (test/spec_tests.py) does: an example is a fence of 32 backticks
// followed by "example" and the extensions it needs, its Markdown, a
// line ".", its HTML and a closing fence; "→" stands for a tab; the
// section is the last heading before it. The runner skips the examples
// marked "disabled"; they are read here all the same.
func gfmExamples(file, src string) []gfmExample {
	fence := strings.Repeat("`", 32)
	var out []gfmExample
	var mdLines, htmlLines []string
	var ext []string
	state, section := 0, ""
	for _, line := range strings.SplitAfter(src, "\n") {
		l := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(l, fence+" example"):
			state = 1
			ext = strings.Fields(l[len(fence)+len(" example"):])
		case l == fence:
			state = 0
			out = append(out, gfmExample{file: file, num: len(out) + 1, section: section,
				markdown:   strings.ReplaceAll(strings.Join(mdLines, ""), "→", "\t"),
				html:       strings.ReplaceAll(strings.Join(htmlLines, ""), "→", "\t"),
				extensions: ext})
			mdLines, htmlLines = nil, nil
		case l == "." && state == 1:
			state = 2
		case state == 1:
			mdLines = append(mdLines, line)
		case state == 2:
			htmlLines = append(htmlLines, line)
		case state == 0 && isHeading(line):
			section = strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
	}
	return out
}

// isHeading matches the runner's re.match('#+ ', line).
func isHeading(line string) bool {
	i := 0
	for i < len(line) && line[i] == '#' {
		i++
	}
	return i > 0 && i < len(line) && line[i] == ' '
}

// TestGFMSpec renders the examples of the GFM spec (cmark-gfm's
// test/spec.txt) and of cmark-gfm's test/extensions.txt and compares
// the HTML with the spec's, both normalized as the CommonMark reference
// runner (normalize.py) normalizes HTML. An example of spec.txt runs with
// the extensions it names, as cmark-gfm's runner runs it: with none
// named, the CommonMark renderer (RenderSpec); with any, every extension
// this package reads (RenderSpecGFM: html reads them all in every
// document). extensions.txt runs with them all, as cmark-gfm runs it.
// Link addresses are percent-encoded as cmark-gfm encodes them; in
// extraction an address is kept as written.
//
// Examples that fail are in gfmKnown, each with why; the test fails when
// one of them passes or another fails.
func TestGFMSpec(t *testing.T) {
	var all []gfmExample
	for _, p := range []string{"gfm/spec.txt", "gfm/extensions.txt"} {
		all = append(all, gfmExamples(strings.TrimPrefix(p, "gfm/"), string(specdata.Read(t, p)))...)
	}
	// The CommonMark 0.31.2 examples by Markdown, to tell examples whose
	// expected HTML changed after GFM's base, CommonMark 0.29.
	var cm []struct{ Markdown, HTML string }
	if err := json.Unmarshal(specdata.Read(t, "commonmark/spec.json"), &cm); err != nil {
		t.Fatal(err)
	}
	cm031 := map[string]string{}
	for _, e := range cm {
		cm031[e.Markdown] = e.HTML
	}
	type tally struct{ pass, total int }
	sections := map[string]*tally{}
	var order []string
	passed := 0
	verbose := os.Getenv("GOFASTHTML_GFM_VERBOSE") != ""
	for _, ex := range all {
		key := ex.file + " " + ex.section
		s := sections[key]
		if s == nil {
			s = &tally{}
			sections[key] = s
			order = append(order, key)
		}
		s.total++
		d, err := md.Parse(context.Background(), ex.markdown)
		if err != nil {
			t.Fatal(err)
		}
		gfm := ex.file == "extensions.txt" || len(ex.extensions) > 0
		var h *md.HTML
		if gfm {
			h = d.RenderSpecGFM()
		} else {
			h = d.RenderSpec()
		}
		got := normalizeHTML(string(h.B))
		want := normalizeHTML(ex.html)
		ok := got == want
		if strings.TrimSpace(ex.html) == "<IGNORE>" {
			// The reference runner ignores the output (a test that the
			// renderer does not fail): so does this one.
			ok = true
		}
		if ok {
			s.pass++
			passed++
		}
		id := fmt.Sprintf("%s:%d", ex.file, ex.num)
		codes, known := gfmKnown[id]
		switch {
		case ok && known:
			t.Errorf("%s (%s) passes now; remove it from gfmKnown (%v)", id, ex.section, codes)
		case !ok && !known:
			t.Errorf("%s (%s, extensions %v) fails:\n%q\n got %q\nwant %q", id, ex.section, ex.extensions, ex.markdown, got, want)
		case !ok:
			// The checked codes: the expected HTML read for each must be
			// what is given.
			checked, w := true, want
			for _, c := range codes {
				switch c {
				case "cm031":
					cw, in := cm031[ex.markdown]
					if !in {
						t.Errorf("%s is listed as cm031, but CommonMark 0.31.2 has no such example", id)
					}
					w = normalizeHTML(cw)
				case "align":
					w = alignAttr.ReplaceAllString(w, "")
				case "footnotes":
					w = gfmFootnotes(w)
				case "tagfilter":
					got = normalizeHTML(tagFilter(string(h.B)))
				default:
					checked = false
				}
			}
			if checked && got != w {
				t.Errorf("%s (%s) is listed as %v, but differs otherwise:\n%q\n got %q\nwant %q", id, ex.section, codes, ex.markdown, got, w)
			}
			if verbose {
				t.Logf("%s (%s, known: %v):\n%q\n got %q\nwant %q", id, ex.section, codes, ex.markdown, got, want)
			}
		}
		for _, c := range codes {
			if gfmCodes[c] == "" {
				t.Errorf("%s: unknown code %q", id, c)
			}
		}
	}
	var lines []string
	for _, sec := range order {
		s := sections[sec]
		lines = append(lines, fmt.Sprintf("%-55s %3d/%3d", sec, s.pass, s.total))
	}
	t.Logf("GFM spec: %d of %d examples pass\n%s", passed, len(all), strings.Join(lines, "\n"))
}

// gfmCodes say why an example is in gfmKnown. The test checks cm031,
// align, footnotes and tagfilter: once the expected HTML (or, for
// tagfilter, what is given) is read for each code an example lists, the
// two are equal.
var gfmCodes = map[string]string{
	"cm031":     "changed since CommonMark 0.29, on which the GFM spec is built: what is given is CommonMark 0.31.2's HTML for the example, which this package follows",
	"align":     "a column's alignment (:-:) is not written: go-fast-core's table cells have no alignment, and the HTML is only read to extract the text",
	"footnotes": "footnotes are written as DPUB-ARIA endnotes (a doc-noteref link to fn-N, a section of doc-endnote elements, no links back), which html's HTML reader reads as footnote blocks; cmark-gfm writes a section with a list and links back",
	"tagfilter": "the disallowed raw HTML filter is not applied (README): raw HTML is read as a page's is",
	"unused":    "a footnote definition nothing refers to is kept, at the end, as html keeps every definition (README); cmark-gfm leaves it out",
	"cmark-gfm": "cmark-gfm's own autolinks beyond the GFM spec (mailto: and xmpp: addresses, an address after a quote); html links what the spec describes: an extended autolink at the start of a line, after white space or after one of * _ ~ (",
}

var alignAttr = regexp.MustCompile(` align="(left|center|right)"`)

// gfmFootnotes rewrites cmark-gfm's footnote markup (normalized) in the
// form this package writes it: references link to fn-N, numbered in
// the order of the definitions in the section; the links back are left
// out; the section's list items are doc-endnote elements.
func gfmFootnotes(h string) string {
	num := map[string]string{}
	for i, m := range fnItem.FindAllStringSubmatch(h, -1) {
		num[m[1]] = strconv.Itoa(i + 1)
	}
	h = fnRef.ReplaceAllStringFunc(h, func(m string) string {
		sm := fnRef.FindStringSubmatch(m)
		return `<sup><a href="#fn-` + num[sm[1]] + `" role="doc-noteref">` + sm[2] + `</a></sup>`
	})
	h = fnBack.ReplaceAllString(h, "")
	h = fnItem.ReplaceAllStringFunc(h, func(m string) string {
		return `<div id="fn-` + num[fnItem.FindStringSubmatch(m)[1]] + `" role="doc-endnote">`
	})
	if i := strings.Index(h, `<section class="footnotes" data-footnotes=""><ol>`); i >= 0 {
		sec := h[i:]
		sec = strings.Replace(sec, `<section class="footnotes" data-footnotes=""><ol>`, `<section role="doc-endnotes">`, 1)
		sec = strings.ReplaceAll(sec, "</li>", "</div>")
		sec = strings.Replace(sec, "</ol></section>", "</section>", 1)
		h = h[:i] + sec
	}
	return h
}

var (
	fnRef  = regexp.MustCompile(`<sup class="footnote-ref"><a data-footnote-ref="" href="#fn-([^"]*)" id="[^"]*">([0-9]+)</a></sup>`)
	fnBack = regexp.MustCompile(` ?<a aria-label="[^"]*" class="footnote-backref"[^>]*>↩(<sup class="footnote-ref">[0-9]+</sup>)?</a>`)
	fnItem = regexp.MustCompile(`<li id="fn-([^"]*)">`)
)

// tagFilter applies GFM's disallowed raw HTML filter to rendered HTML:
// the < of these tags is written &lt;.
func tagFilter(h string) string {
	return filtered.ReplaceAllStringFunc(h, func(m string) string { return "&lt;" + m[1:] })
}

var filtered = regexp.MustCompile(`(?i)</?(title|textarea|style|xmp|iframe|noembed|noframes|script|plaintext)\b`)

// gfmKnown lists the GFM spec examples that fail, by file and number,
// with the codes of gfmCodes that say why.
var gfmKnown = map[string][]string{
	"spec.txt:199":      {"align"},
	"spec.txt:398":      {"cm031"},
	"spec.txt:426":      {"cm031"},
	"spec.txt:434":      {"cm031"},
	"spec.txt:435":      {"cm031"},
	"spec.txt:436":      {"cm031"},
	"spec.txt:473":      {"cm031"},
	"spec.txt:474":      {"cm031"},
	"spec.txt:475":      {"cm031"},
	"spec.txt:477":      {"cm031"},
	"spec.txt:652":      {"tagfilter"},
	"extensions.txt:6":  {"align"},
	"extensions.txt:19": {"cmark-gfm"},
	"extensions.txt:22": {"tagfilter"},
	"extensions.txt:23": {"footnotes", "unused"},
	"extensions.txt:24": {"footnotes"},
	"extensions.txt:25": {"footnotes"},
}
