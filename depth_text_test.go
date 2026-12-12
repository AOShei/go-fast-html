package gofasthtml

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// allText is every text of a document: blocks, table cells, of every
// part.
func allText(doc *gofastcore.Document) string {
	var b strings.Builder
	for _, p := range doc.Parts {
		for _, blk := range p.Blocks {
			b.WriteString(blk.Text)
			b.WriteByte(' ')
			if blk.Table != nil {
				for _, r := range blk.Table.Rows {
					b.WriteString(strings.Join(r, " "))
					b.WriteByte(' ')
				}
			}
		}
	}
	return b.String()
}

// Past Extractor.MaxDepth the content of the elements at the limit is
// placed beside them: none of its text is lost, or read twice, in any
// element.
func TestDepthLimitKeepsText(t *testing.T) {
	wraps := []struct{ open, close string }{
		{"<table><tr><td>", "</td></tr></table>"},
		{"<table><tbody><tr><th>", "</th></tr></tbody></table>"},
		{"<ul><li>", "</li></ul>"},
		{"<ol><li>", "</li></ol>"},
		{"<dl><dt>t</dt><dd>", "</dd></dl>"},
		{"<div>", "</div>"},
		{"<blockquote>", "</blockquote>"},
		{"<details><summary>s</summary>", "</details>"},
		{"<figure><figcaption>c</figcaption>", "</figure>"},
		{"<p><b>", "</b></p>"},
		{"<section><h2>h</h2>", "</section>"},
		{"<table><caption>", "</caption></table>"},
		{"<ruby>", "<rt>r</rt></ruby>"},
		{"<label>", "</label>"},
		{"<pre>", "</pre>"},
		{"<button>", "</button>"},
		{"<select><option>", "</option></select>"},
		{"<fieldset><legend>", "</legend></fieldset>"},
		{"<table><tr><td><select><option>", "</option></select></td></tr></table>"},
		{"<select><optgroup label=g><option>", "</option></optgroup></select>"},
		{"<datalist><option>", "</option></datalist>"},
		{"<menu><li>", "</li></menu>"},
		{"<object data=x.swf>", "</object>"},
		{"<video src=v.mp4>", "</video>"},
		{"<math><mi>", "</mi></math>"},
		{"<svg><text>", "</text></svg>"},
		{"<a href=x>", "</a>"},
		{"<abbr title=t>", "</abbr>"},
		{"<table><tr><td><ul><li>", "</li></ul></td></tr></table>"},
		{"<table><thead><tr><th>", "</th></tr></thead></table>"},
		{"<table><tr><td><table><caption>", "</caption></table></td></tr></table>"},
		{"<span hidden>", "</span>"},
		{"<noscript>", "</noscript>"},
		{"<ruby><rb>", "</rb><rp>(</rp><rt>r</rt><rp>)</rp></ruby>"},
		{"<dl><dt>", "</dt><dd>d</dd></dl>"},
		{"<details><summary>", "</summary></details>"},
		{"<figure><figcaption>", "</figcaption></figure>"},
		{"<picture><source srcset=a.png>", "</picture>"},
		{"<table><tr><td colspan=2>", "</td><td>z</td></tr></table>"},
		{"<table><colgroup><col></colgroup><tfoot><tr><td>", "</td></tr></tfoot></table>"},
		{"<form><table><tr><td>", "</td></tr></table></form>"},
		{"<h1>", "</h1>"},
		{"<q>", "</q>"},
		{"<footer role=doc-footnote id=n>", "</footer>"},
		{"<aside epub:type=footnote id=f>", "</aside>"},
		{"<template>", "</template>"},
		{"<audio><track label=t>", "</audio>"},
		{"<output>", "</output>"},
		{"<iframe srcdoc='<p>s</p>'>", "</iframe>"},
	}
	for _, wr := range wraps {
		var src strings.Builder
		const levels = 8
		var words []string
		for i := range levels {
			w := fmt.Sprintf("w%dx", i)
			words = append(words, w)
			src.WriteString(wr.open + w + " ")
		}
		for range levels {
			src.WriteString(wr.close)
		}
		src.WriteString("<p>after</p>")
		for depth := 3; depth <= 3+levels*4; depth++ {
			e := &Extractor{Format: "html", MaxDepth: depth}
			doc, err := e.Extract(context.Background(), strings.NewReader(src.String()), int64(src.Len()), nil)
			if err != nil {
				t.Fatal(err)
			}
			got := allText(doc)
			for _, w := range append(words, "after") {
				if n := strings.Count(got, w); n != 1 {
					t.Errorf("%s depth %d: %q %d times: %q", wr.open, depth, w, n, got)
					break
				}
			}
		}
	}
}

// TestDepthLimitTableParts checks that past Extractor.MaxDepth what stood
// in a caption or a cell at the limit is that caption's or that cell's.
func TestDepthLimitTableParts(t *testing.T) {
	src := "<div><table><caption>cap <b>bold</b> more</caption><tr><td>a <i>it</i> b</td><td>c</td></tr></table></div>"
	for depth := 3; depth <= 8; depth++ {
		e := &Extractor{Format: "html", MaxDepth: depth}
		doc, err := e.Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := show(doc); got != `caption"cap bold more" table[["a it b" "c"]]` {
			t.Errorf("depth %d: %s", depth, got)
		}
	}
}
