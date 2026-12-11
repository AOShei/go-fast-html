// Package xmldecl decides the character encoding of an XML document as
// XML 1.0 (appendix F) and the XHTML parsers of browsers do: a byte order
// mark, else UTF-16 by a first '<' with a zero byte beside it, else the
// encoding its XML declaration names, else UTF-8. It serves the members
// of an EPUB that are XML (container.xml, the package document, the NCX,
// the navigation document, encryption.xml) and the encoding sniffing of
// XHTML pages, whose declaration names their encoding.
package xmldecl

import (
	"bytes"
	"math"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// Encoding returns the label the encoding declaration of b's XML
// declaration gives, as written but held to 64 bytes, and whether b
// begins with an XML declaration ("<?xml" and white space, up to "?>")
// that has one. A byte order mark before it is the caller's to skip.
func Encoding(b []byte) (string, bool) {
	if len(b) < 6 || !bytes.HasPrefix(b, []byte("<?xml")) || !space(b[5]) {
		return "", false
	}
	end := bytes.Index(b, []byte("?>"))
	if end < 0 {
		return "", false
	}
	d := b[5:end]
	for {
		i := 0
		for i < len(d) && space(d[i]) {
			i++
		}
		n := i
		for n < len(d) && (d[n] >= 'a' && d[n] <= 'z' || d[n] >= 'A' && d[n] <= 'Z') {
			n++
		}
		if n == i {
			return "", false
		}
		name := string(d[i:n])
		for n < len(d) && space(d[n]) {
			n++
		}
		if n == len(d) || d[n] != '=' {
			return "", false
		}
		n++
		for n < len(d) && space(d[n]) {
			n++
		}
		if n == len(d) || d[n] != '"' && d[n] != '\'' {
			return "", false
		}
		q := d[n]
		v := bytes.IndexByte(d[n+1:], q)
		if v < 0 {
			return "", false
		}
		value := d[n+1 : n+1+v]
		if name == "encoding" {
			if len(value) > 64 {
				value = value[:64]
			}
			return string(value), len(value) > 0
		}
		d = d[n+2+v:]
	}
}

func space(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// Declared is the result of sniffing for a page whose XML declaration
// names label, transport being the label of the caller that was not
// decoded and ignored (charset.Result.Transport): the encoding it names,
// with From charset.FromMeta and the label as Declared, lowercased. A
// label that names no encoding decoded here is Unsupported and read as
// windows-1252, as a <meta> declaration's is; UTF-16 named in a
// declaration that reads as ASCII is a mislabel, read as UTF-8 as the
// HTML standard reads such a <meta>.
func Declared(label, transport string) charset.Result {
	r := charset.Result{From: charset.FromMeta, Declared: string(bytes.ToLower(bytes.TrimSpace([]byte(label)))), Transport: transport}
	enc, ok := charset.Lookup(label)
	switch {
	case !ok:
		r.Enc, r.Unsupported = charset.Windows1252, true
	case enc == charset.UTF16LE || enc == charset.UTF16BE:
		r.Enc = charset.UTF8
	default:
		r.Enc = enc
	}
	return r
}

// Text is an XML document decoded to UTF-8.
type Text struct {
	// B is the text. It holds no byte order mark.
	B []byte
	// Enc is the encoding it was read in.
	Enc charset.Encoding
	// Invalid counts the byte sequences not valid in Enc, and Disallowed
	// the characters XML does not allow in a document (the controls but
	// tab and the line ends, U+FFFE, U+FFFF; counted only when Decode was
	// asked to), each read as U+FFFD.
	Invalid, Disallowed int
	// Unsupported is the label of a declared encoding not decoded here,
	// lowercased; the document was then read as UTF-8.
	Unsupported string
}

// Decode decodes the XML document b to UTF-8: in the encoding its byte
// order mark, else its first character, else its declaration names, else
// UTF-8. What is not valid in that encoding is read as U+FFFD and
// counted; with xml, so is what XML does not allow, so that an XML decoder
// (encoding/xml, which stops at either) reads the whole document.
func Decode(b []byte, xml bool) Text {
	r := Sniff(b)
	t := Text{Enc: r.Enc}
	if r.Unsupported {
		t.Unsupported = r.Declared
		r.Enc, r.Unsupported = charset.UTF8, false
		t.Enc = charset.UTF8
	}
	out, _, invalid, _ := charset.Decode(b, r, math.MaxInt64)
	t.B, t.Invalid = out, invalid
	if xml {
		t.B, t.Disallowed = allowed(out)
	}
	return t
}

// Sniff decides the encoding of the XML document b, as Decode reads it.
func Sniff(b []byte) charset.Result {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return charset.Result{Enc: charset.UTF8, From: charset.FromBOM, BOM: 3}
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return charset.Result{Enc: charset.UTF16BE, From: charset.FromBOM, BOM: 2}
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return charset.Result{Enc: charset.UTF16LE, From: charset.FromBOM, BOM: 2}
	case len(b) >= 2 && b[0] == '<' && b[1] == 0:
		return charset.Result{Enc: charset.UTF16LE, From: charset.FromDetected}
	case len(b) >= 2 && b[0] == 0 && b[1] == '<':
		return charset.Result{Enc: charset.UTF16BE, From: charset.FromDetected}
	}
	if label, ok := Encoding(b); ok {
		return Declared(label, "")
	}
	return charset.Result{Enc: charset.UTF8, From: charset.FromDetected}
}

// allowed replaces the characters XML does not allow in b, valid UTF-8,
// with U+FFFD in a copy, and counts them; it returns b itself when there
// are none.
func allowed(b []byte) ([]byte, int) {
	first := -1
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if !xmlChar(r) {
			first = i
			break
		}
		i += n
	}
	if first < 0 {
		return b, 0
	}
	out := append(make([]byte, 0, len(b)+16), b[:first]...)
	count := 0
	for i := first; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if xmlChar(r) {
			out = append(out, b[i:i+n]...)
		} else {
			out = utf8.AppendRune(out, utf8.RuneError)
			count++
		}
		i += n
	}
	return out, count
}

// xmlChar reports whether XML 1.0 allows r in a document (its Char
// production). U+FFFD, which stands for what could not be decoded, is
// allowed.
func xmlChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}
