package dom

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-html/internal/specdata"
)

// datTest is one test of an html5lib tree-construction .dat file.
type datTest struct {
	file     string
	num      int // 1-based, in the file
	data     string
	fragment string // the context element of a fragment test, or ""
	script   string // "on", "off" or "" (either)
	document string // the expected tree
}

func (d datTest) id() string { return fmt.Sprintf("%s:%d", d.file, d.num) }

// parseDat reads the tests of a .dat file as html5lib's own runner
// does: a section runs from its "#name" line to the next, and a test
// ends at a blank line followed by "#data" or the end of the file.
func parseDat(file, src string) []datTest {
	var tests []datTest
	lines := strings.Split(src, "\n")
	var cur map[string][]string
	section := ""
	flush := func() {
		if cur == nil {
			return
		}
		t := datTest{file: file, num: len(tests) + 1}
		t.data = strings.Join(cur["data"], "\n")
		if f := cur["document-fragment"]; len(f) > 0 {
			t.fragment = strings.TrimSpace(f[0])
		}
		if _, ok := cur["script-on"]; ok {
			t.script = "on"
		}
		if _, ok := cur["script-off"]; ok {
			t.script = "off"
		}
		doc := cur["document"]
		for len(doc) > 0 && doc[len(doc)-1] == "" {
			doc = doc[:len(doc)-1]
		}
		t.document = strings.Join(doc, "\n")
		tests = append(tests, t)
		cur = nil
	}
	known := map[string]bool{"data": true, "errors": true, "new-errors": true, "document-fragment": true,
		"script-on": true, "script-off": true, "document": true, "description": true}
	for i, l := range lines {
		// A test may start with its description.
		if (l == "#data" || l == "#description") && (i == 0 || lines[i-1] == "") {
			flush()
			cur = map[string][]string{}
			section = l[1:]
			cur[section] = nil
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(l, "#") && known[l[1:]] && section != "" {
			section = l[1:]
			if _, ok := cur[section]; !ok {
				cur[section] = nil // present, though it may stay empty
			}
			continue
		}
		cur[section] = append(cur[section], l)
	}
	flush()
	return tests
}

// svgTags and svgAttrs undo the lowercasing of the tokenizer for SVG
// and MathML names, as the HTML standard's tree construction adjusts
// them ("adjust SVG attributes", "adjust MathML attributes", and the
// SVG tag names of "any other start tag" in foreign content).
var svgTags = caseTable(`altGlyph altGlyphDef altGlyphItem animateColor animateMotion
	animateTransform clipPath feBlend feColorMatrix feComponentTransfer feComposite
	feConvolveMatrix feDiffuseLighting feDisplacementMap feDistantLight feDropShadow feFlood
	feFuncA feFuncB feFuncG feFuncR feGaussianBlur feImage feMerge feMergeNode feMorphology
	feOffset fePointLight feSpecularLighting feSpotLight feTile feTurbulence foreignObject
	glyphRef linearGradient radialGradient textPath`)

var svgAttrs = caseTable(`attributeName attributeType baseFrequency baseProfile calcMode
	clipPathUnits diffuseConstant edgeMode filterUnits glyphRef gradientTransform
	gradientUnits kernelMatrix kernelUnitLength keyPoints keySplines keyTimes lengthAdjust
	limitingConeAngle markerHeight markerUnits markerWidth maskContentUnits maskUnits
	numOctaves pathLength patternContentUnits patternTransform patternUnits pointsAtX
	pointsAtY pointsAtZ preserveAlpha preserveAspectRatio primitiveUnits refX refY
	repeatCount repeatDur requiredExtensions requiredFeatures specularConstant
	specularExponent spreadMethod startOffset stdDeviation stitchTiles surfaceScale
	systemLanguage tableValues targetX targetY textLength viewBox viewTarget
	xChannelSelector yChannelSelector zoomAndPan`)

func caseTable(names string) map[string]string {
	m := map[string]string{}
	for _, n := range strings.Fields(names) {
		m[strings.ToLower(n)] = n
	}
	return m
}

// foreignAttr is the standard's "adjust foreign attributes": the
// namespace prefix the test format writes before the local name.
var foreignAttr = map[string]string{
	"xlink:actuate": "xlink actuate", "xlink:arcrole": "xlink arcrole", "xlink:href": "xlink href",
	"xlink:role": "xlink role", "xlink:show": "xlink show", "xlink:title": "xlink title",
	"xlink:type": "xlink type", "xml:lang": "xml lang", "xml:space": "xml space",
	"xmlns": "xmlns xmlns", "xmlns:xlink": "xmlns xlink",
}

// serialize writes the tree in the format of the html5lib tests: one
// node a line, "| " and two spaces of indent a level, attributes sorted
// under their element. Adjacent text nodes are one, as in the DOM, where
// inserted text joins the text node before it; the builder may keep
// them apart when their display differs. A template's children are
// written under "content", the fragment the standard gives them.
func serialize(root *Node) string {
	var sb strings.Builder
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		for c := n.FirstChild; c != nil; c = c.Next {
			indent := "| " + strings.Repeat("  ", depth)
			switch c.Type {
			case TextNode:
				if c.Prev != nil && c.Prev.Type == TextNode {
					continue
				}
				text := c.Text
				for x := c.Next; x != nil && x.Type == TextNode; x = x.Next {
					text += x.Text
				}
				sb.WriteString(indent + `"` + text + `"` + "\n")
			case CommentNode:
				sb.WriteString(indent + "<!-- " + c.Text + " -->\n")
			case ElementNode:
				name := c.Name
				switch c.NS {
				case SVG:
					if v, ok := svgTags[name]; ok {
						name = v
					}
					name = "svg " + name
				case MathML:
					name = "math " + name
				}
				sb.WriteString(indent + "<" + name + ">\n")
				attrs := make([]string, 0, len(c.Attrs))
				for _, a := range c.Attrs {
					an := a.Name
					if c.NS != HTML {
						if v, ok := foreignAttr[an]; ok {
							an = v
						} else if v, ok := svgAttrs[an]; ok && c.NS == SVG {
							an = v
						} else if an == "definitionurl" && c.NS == MathML {
							an = "definitionURL"
						}
					}
					attrs = append(attrs, an+`="`+a.Value+`"`)
				}
				sort.Strings(attrs)
				for _, a := range attrs {
					sb.WriteString(indent + "  " + a + "\n")
				}
				d := depth + 1
				if c.NS == HTML && c.Name == "template" {
					sb.WriteString(indent + "  content\n")
					d++
				}
				walk(c, d)
			}
		}
	}
	walk(root, 0)
	return strings.TrimSuffix(sb.String(), "\n")
}

// project rewrites a tree in the test format for the checked codes of
// a known difference: without the elements named in drop, at any depth,
// their content a level up for each (an attribute of a dropped element
// stays, as "@name attr" where the element stood), without the DOCTYPE
// line when doctype is set, with CR LF and CR read as LF when cr is set,
// and with text nodes that end up side by side written as one, as the
// DOM joins them.
func project(doc string, drop map[string]bool, doctype, cr bool) string {
	if cr {
		doc = strings.ReplaceAll(strings.ReplaceAll(doc, "\r\n", "\n"), "\r", "\n")
	}
	// Lines, with the continuation lines of a text joined to it.
	var lines []string
	for _, l := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(l, "| ") && len(lines) > 0 {
			lines[len(lines)-1] += "\n" + l
			continue
		}
		lines = append(lines, l)
	}
	var out []string
	var dropped []int // depths of the dropped elements open at this line
	attrsOf, attrsAt := "", -1
	textAt := -1 // depth of the text that out ends with, or -1
	for _, l := range lines {
		if !strings.HasPrefix(l, "| ") {
			out = append(out, l)
			textAt = -1
			continue
		}
		body := l[2:]
		d := 0
		for strings.HasPrefix(body[2*d:], "  ") {
			d++
		}
		rest := body[2*d:]
		for len(dropped) > 0 && d <= dropped[len(dropped)-1] {
			dropped = dropped[:len(dropped)-1]
		}
		if attrsAt >= 0 && d == attrsAt+1 && !strings.HasPrefix(rest, "<") && !strings.HasPrefix(rest, `"`) && rest != "content" {
			out = append(out, "| "+strings.Repeat("  ", attrsAt-len(dropped)+1)+"@"+attrsOf+" "+rest)
			textAt = -1
			continue
		}
		attrsAt = -1
		if doctype && strings.HasPrefix(rest, "<!DOCTYPE") {
			continue
		}
		if len(rest) > 2 && rest[0] == '<' && rest[len(rest)-1] == '>' && drop[rest[1:len(rest)-1]] {
			attrsOf, attrsAt = rest[1:len(rest)-1], d
			dropped = append(dropped, d)
			continue
		}
		depth := d - len(dropped)
		if strings.HasPrefix(rest, `"`) {
			if textAt == depth {
				last := out[len(out)-1]
				out[len(out)-1] = last[:len(last)-1] + rest[1:]
				continue
			}
			textAt = depth
		} else {
			textAt = -1
		}
		out = append(out, "| "+strings.Repeat("  ", depth)+rest)
	}
	return strings.Join(out, "\n")
}

// checkedCodes are the codes of a known difference that the test checks:
// once the trees are projected for every such code an example lists,
// they must be equal. Each is a choice of the builder, which keeps
// nothing it does not need to read the text of a page.
var checkedCodes = map[string]string{
	"doctype": "the DOCTYPE is not kept in the tree (the builder reads no DOCTYPE)",
	"implied": "html, head and body are elements of the tree only where a tag opens them; the standard creates them when no tag does, and puts what belongs in the head or body there",
	"tbody":   "a tbody is an element of the tree only where a tag opens it; the standard creates one for rows outside any",
	"cr":      "line ends are kept as written in the tree (CR LF, CR); the standard reads them as LF before parsing, and html's text reads all three as line ends",
}

// uncheckedCodes are the codes of the known differences the test does
// not check, but that each such example still differs.
var uncheckedCodes = map[string]string{
	"fragment":      "a fragment test (innerHTML in a context element): the builder parses whole documents only, and html never parses a fragment",
	"scripting":     "a test of the parse with scripting on: html runs no script and reads noscript with scripting off, as its content (README, Tree)",
	"frameset":      "a frameset document: the builder builds no frameset (frameset and frame tags are ignored, and nothing replaces the body); a frameset holds no text, its frames are other documents",
	"template":      "a template's content: the standard parses it with insertion modes of its own (a table part in a template is kept, and so on); the builder reads it as an element's content, which html marks hidden (README, template)",
	"adoption":      "misnested formatting elements: the builder's adoption agency algorithm is simplified (README, Tree): when a block opened inside the formatting element, the element is taken off the stack and not split and moved, so the block and its text stay where they stand",
	"pi":            "a processing instruction (<?...>): read as a bogus comment, which html stores as a markup comment; these tests expect a processing-instruction node",
	"nul":           "U+0000 is kept in the tree where the standard drops it or reads it as U+FFFD; html removes it from text when it makes blocks, counted in text.control_characters_removed (README)",
	"quirks":        "a document in quirks mode (the builder reads no DOCTYPE, so it always follows the no-quirks rules): there <table> does not close an open p",
	"head":          "content the standard moves to the head or the html element (head elements after </head>, comments and white space after </body> or </html>) stays where it stands",
	"attrs":         "attributes of a second html or body tag are not added to the first element, as the standard adds them; the tag is ignored",
	"noscript":      "noscript in the head, with scripting off: the builder keeps what follows in it; the standard closes it at the first thing the head cannot hold",
	"select":        "selectedcontent: the standard copies the selected option's content into it; html reads each text once, where it stands",
	"whitespace":    "white space reopens no formatting element a block closed; the standard reopens them for any text, white space too",
	"sections":      "an end tag of a table section the standard creates (tbody) ends the cell and row there; with no such element in the tree, the builder ignores it",
	"blockend":      "the end tag of a block (div, ul, blockquote and the others of its list in the standard) closes the formatting elements open inside it, not a p, li or other element; the standard closes them all. Following it changes the text of real pages",
	"endp":          "</p> with no p open is ignored; the standard reads it as an empty paragraph. Following it changes the text of real pages",
	"form":          "a form in a form, or in a table, is an element of its own; the standard keeps one form element pointer, ignores a form in a form and makes a form in a table empty. Following it changes the text of real pages",
	"selectnest":    "a select, input or textarea in a select and an hr in an option do not close the select or option as the standard closes them. Following it changes the text of real pages",
	"colgroup":      "content other than col does not close a column group, and a col outside one implies none, as the standard has them. Following it changes the text of real pages",
	"beforehead":    "white space before the head is kept as text of the document; the standard drops it. Following it changes the source locations of real pages",
	"selectintable": "a table tag does not close a select open in a table, as the standard's \"in select in table\" rules close it. Following it changes the text of real pages",
	"noahsark":      "formatting elements are reopened up to the bound of 64 when they are equal by name and attributes; the standard keeps three equal ones at most (Noah's Ark clause), and the builder compares attributes with where they stand in the source, so none are equal. Following it changes the spans and warnings of real files",
	"comment":       "a comment still open at the end of the input keeps its trailing dashes; the standard leaves them out. Following it changes the text of a real page's comment",
	"modes":         "the standard's insertion mode (here, in table, kept while in an SVG foreignObject in the table) decides where the tag goes; the builder has no insertion modes and decides from the open elements",
}

// TestHTML5Lib builds the tree of every html5lib tree-construction test
// (the html5lib-tests data, now kept in web-platform-tests) and compares
// it with the test's expected tree, written in the tests' own format.
// The examples that differ are listed in testdata/html5lib-known.txt,
// each with the codes that say why; the test fails when one passes or
// another fails, and checks the codes of checkedCodes.
func TestHTML5Lib(t *testing.T) {
	paths := specdata.Paths(t, "html5lib/")
	if len(paths) == 0 {
		t.Fatal("no html5lib files in the manifest")
	}
	var all []datTest
	for _, p := range paths {
		raw := specdata.Read(t, p)
		all = append(all, parseDat(strings.TrimPrefix(p, "html5lib/"), string(raw))...)
	}
	known := readKnown(t)
	seen := map[string]bool{}
	survey := os.Getenv("GOFASTHTML_HTML5LIB_SURVEY")
	var out strings.Builder
	pass := 0
	byCode := map[string]int{}
	for _, dt := range all {
		id := dt.id()
		seen[id] = true
		d, err := Parse(context.Background(), []byte(dt.data), Options{})
		if err != nil {
			t.Fatal(err)
		}
		got := serialize(d.Root)
		d.Release()
		codes, listed := known[id]
		if got == dt.document {
			pass++
			if listed {
				t.Errorf("%s passes now; remove it from testdata/html5lib-known.txt (%v)", id, codes)
			}
			continue
		}
		if survey != "" {
			fmt.Fprintf(&out, "=== %s %s frag=%q script=%q\n#data\n%s\n#want\n%s\n#got\n%s\n\n", explain(got, dt.document), id, dt.fragment, dt.script, dt.data, dt.document, got)
		}
		if !listed {
			t.Errorf("%s fails:\n%q\n--- got\n%s\n--- want\n%s", id, dt.data, got, dt.document)
			continue
		}
		checked := true
		for _, c := range codes {
			byCode[c]++
			if _, ok := checkedCodes[c]; !ok {
				checked = false
			}
		}
		if checked {
			drop := map[string]bool{}
			has := func(c string) bool { return slices.Contains(codes, c) }
			if has("implied") {
				drop["html"], drop["head"], drop["body"] = true, true, true
			}
			if has("tbody") {
				drop["tbody"] = true
			}
			g := project(got, drop, has("doctype"), has("cr"))
			w := project(dt.document, drop, has("doctype"), has("cr"))
			if g != w {
				t.Errorf("%s is listed as %v, but differs otherwise:\n%q\n--- got\n%s\n--- want\n%s", id, codes, dt.data, g, w)
			}
		}
	}
	for id := range known {
		if !seen[id] {
			t.Errorf("testdata/html5lib-known.txt lists %s, which is not a test", id)
		}
	}
	if survey != "" {
		if err := os.WriteFile(survey, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var counts []string
	for c, n := range byCode {
		counts = append(counts, fmt.Sprintf("%s %d", c, n))
	}
	sort.Strings(counts)
	t.Logf("html5lib: %d of %d tests pass; known differences by code (an example may have several): %s", pass, len(all), strings.Join(counts, ", "))
}

// explain returns the smallest set of checked codes whose projection
// makes got and want equal, or "-": what a survey proposes to list.
func explain(got, want string) string {
	names := []string{"doctype", "implied", "tbody", "cr"}
	best := ""
	for mask := 1; mask < 1<<len(names); mask++ {
		var set []string
		drop := map[string]bool{}
		for i, n := range names {
			if mask&(1<<i) != 0 {
				set = append(set, n)
			}
		}
		has := func(c string) bool { return slices.Contains(set, c) }
		if has("implied") {
			drop["html"], drop["head"], drop["body"] = true, true, true
		}
		if has("tbody") {
			drop["tbody"] = true
		}
		if project(got, drop, has("doctype"), has("cr")) == project(want, drop, has("doctype"), has("cr")) {
			if best == "" || len(set) < strings.Count(best, ",")+1 {
				best = strings.Join(set, ",")
			}
		}
	}
	if best == "" {
		return "-"
	}
	return best
}

// readKnown reads testdata/html5lib-known.txt: lines "file:number code
// [code...]", "#" comments.
func readKnown(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "html5lib-known.txt"))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string][]string{}
	for n, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			t.Fatalf("html5lib-known.txt:%d: no code: %q", n+1, line)
		}
		if _, dup := m[f[0]]; dup {
			t.Fatalf("html5lib-known.txt:%d: %s listed twice", n+1, f[0])
		}
		for _, c := range f[1:] {
			_, a := checkedCodes[c]
			_, b := uncheckedCodes[c]
			if !a && !b {
				t.Fatalf("html5lib-known.txt:%d: unknown code %q", n+1, c)
			}
		}
		m[f[0]] = f[1:]
	}
	return m
}
