package gofasthtml

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// ownedChildren is a child extractor that records each name it is
// handed, with " not owned" after it where the bytes were not handed
// over for good (go-fast-core's OwnedBytes).
func ownedChildren(t *testing.T, got *[]string) gofastcore.ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		b, ok := gofastcore.BytesOf(r, size)
		if ok {
			read := make([]byte, size)
			if n, _ := r.ReadAt(read, 0); int64(n) != size || !bytes.Equal(read, b) {
				t.Errorf("%s: the bytes handed over are not what is read", name)
			}
		} else {
			name += " not owned"
		}
		*got = append(*got, name)
		return nil, gofastcore.ErrUnsupported
	}
}

// TestOwnedEPUB: an EPUB's members are read into buffers of their own,
// and handed over for good.
func TestOwnedEPUB(t *testing.T) {
	var got []string
	extractEPUB(t, sampleEPUB(t), &gofastcore.Options{Child: ownedChildren(t, &got)})
	if len(got) == 0 {
		t.Fatal("no children")
	}
	for _, name := range got {
		if strings.HasSuffix(name, " not owned") {
			t.Errorf("%s", name)
		}
	}
}

// TestOwnedMHTML: a part decoded from base64 or quoted-printable is
// handed over for good; one taken as it is, a slice of the input buffer,
// is not.
func TestOwnedMHTML(t *testing.T) {
	part := func(loc, cte, body string) string {
		return "------B----\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: " + cte +
			"\r\nContent-Location: https://example.org/" + loc + "\r\n\r\n" + body + "\r\n"
	}
	src := "From: <Saved by Blink>\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/related;\r\n\ttype=\"text/html\";\r\n\tboundary=\"----B----\"\r\n" +
		"\r\n\r\n" +
		"------B----\r\n" +
		"Content-Type: text/html\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n" +
		"Content-Location: https://example.org/page.html\r\n" +
		"\r\n" +
		"<html><body><p>The page.</p></body></html>\r\n" +
		part("b64", "base64", "JVBERi0xLjQgYSBkb2N1bWVudA==") +
		part("qp", "quoted-printable", "%PDF-1.4 a=20document") +
		part("7bit", "7bit", "%PDF-1.4 a document") +
		part("binary", "binary", "%PDF-1.4 a document") +
		part("other", "x-unknown", "%PDF-1.4 a document") +
		"------B------\r\n"
	var got []string
	extractMHT(t, src, &gofastcore.Options{Child: ownedChildren(t, &got)})
	want := []string{
		"https://example.org/b64",
		"https://example.org/qp",
		"https://example.org/7bit not owned",
		"https://example.org/binary not owned",
		"https://example.org/other not owned",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("children\n%q\nwant\n%q", got, want)
	}
}
