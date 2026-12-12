package gofasthtml

import (
	"bytes"
	"io"
	"mime/quotedprintable"
	"strings"
	"testing"
)

// The Loc offsets of a quoted-printable MHTML page are offsets into the
// page as a decoder of the standard gives it (Go's mime/quotedprintable),
// which keeps the CRLF line breaks: the cited bytes are the block's.
func TestMHTMLQuotedPrintableLocations(t *testing.T) {
	body := "<html><head><title>Page</title></head><body>\r\n" +
		"<h1>Premi=C3=A8re partie</h1>\r\n" +
		"<p>Un caf=C3=A9 au lait,\r\n" +
		"s'il vous pla=C3=AEt.</p>  \r\n" +
		"<p>Une ligne tr=C3=A8s longue qui est coup=C3=A9e par une fin de l=\r\n" +
		"igne douce.</p>\r\n" +
		"<pre>a\r\nb</pre>\r\n" +
		"<p>Fin.</p></body></html>\r\n"
	src := "From: <Saved by Blink>\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/related; type=\"text/html\"; boundary=\"B\"\r\n" +
		"\r\n" +
		"--B\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n" +
		"Content-Location: https://example.org/page.html\r\n" +
		"\r\n" + body +
		"--B--\r\n"
	page, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	doc := extractMHT(t, src, nil)
	var texts []string
	for _, b := range doc.Parts[0].Blocks {
		texts = append(texts, b.Text)
		l := b.Loc
		if l.Length == 0 || l.Offset+l.Length > int64(len(page)) {
			t.Errorf("%q: loc %+v outside the page", b.Text, l)
			continue
		}
		cited := string(page[l.Offset : l.Offset+l.Length])
		first := strings.Fields(b.Text)[0]
		if !strings.Contains(cited, first) || !strings.HasPrefix(cited, "<") || !strings.HasSuffix(cited, ">") {
			t.Errorf("%q: cites %q", b.Text, cited)
		}
	}
	if got := strings.Join(texts, "|"); got != "Première partie|Un café au lait, s'il vous plaît.|Une ligne très longue qui est coupée par une fin de ligne douce.|a\nb|Fin." {
		t.Errorf("blocks %q", got)
	}
	if !bytes.Contains(page, []byte("\r\n")) {
		t.Fatal("the decoded page has no CRLF: the test tests nothing")
	}
}

func TestQuotedPrintableLineBreaks(t *testing.T) {
	for _, in := range []string{
		"a=3Db\r\nc \t\r\nd=\r\ne\n=C3=A9=\nf=zz=4\r\n\r\n",
		"no line end=41",
		"soft at the end=",
		"cr\ralone\r\n",
	} {
		want, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(in)))
		if got := quotedPrintable([]byte(in)); !bytes.Equal(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
