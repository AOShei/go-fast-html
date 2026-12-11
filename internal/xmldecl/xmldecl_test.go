package xmldecl

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core/charset"
)

func TestEncoding(t *testing.T) {
	for _, c := range []struct {
		in    string
		label string
		ok    bool
	}{
		{`<?xml version="1.0" encoding="ISO-8859-1"?><a/>`, "ISO-8859-1", true},
		{`<?xml version='1.0' encoding='windows-1251' standalone='yes'?>`, "windows-1251", true},
		{"<?xml\n version = \"1.0\"\tencoding = \"utf-16\" ?>", "utf-16", true},
		{`<?xml version="1.0"?><a/>`, "", false},
		{`<?xml version="1.0" encoding=""?>`, "", false},
		{`<?xml-stylesheet href="a.css"?>`, "", false},
		{` <?xml version="1.0" encoding="koi8-r"?>`, "", false},
		{`<?xml version="1.0" encoding="koi8-r"`, "", false},
		{`<?xml version=1.0 encoding="koi8-r"?>`, "", false},
		{`<html>`, "", false},
	} {
		label, ok := Encoding([]byte(c.in))
		if label != c.label || ok != c.ok {
			t.Errorf("%q: %q %v, want %q %v", c.in, label, ok, c.label, c.ok)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, c := range []struct {
		in, out             string
		enc                 charset.Encoding
		invalid, disallowed int
		unsupported         string
	}{
		{"<a>\xe9t\xe9</a>", "<a>�t�</a>", charset.UTF8, 2, 0, ""},
		{"<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><a>\xe9t\xe9</a>", "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><a>été</a>", charset.Windows1252, 0, 0, ""},
		{"\xff\xfe<\x00a\x00/\x00>\x00", "<a/>", charset.UTF16LE, 0, 0, ""},
		{"\x00<\x00a\x00/\x00>", "<a/>", charset.UTF16BE, 0, 0, ""},
		{"\xef\xbb\xbf<a>\x01\x00</a>", "<a>��</a>", charset.UTF8, 0, 2, ""},
		{"<?xml version=\"1.0\" encoding=\"utf-16\"?><a/>", "<?xml version=\"1.0\" encoding=\"utf-16\"?><a/>", charset.UTF8, 0, 0, ""},
		{"<?xml version=\"1.0\" encoding=\"X-Nope\"?><a>\xe9</a>", "<?xml version=\"1.0\" encoding=\"X-Nope\"?><a>�</a>", charset.UTF8, 1, 0, "x-nope"},
	} {
		got := Decode([]byte(c.in), true)
		if string(got.B) != c.out || got.Enc != c.enc || got.Invalid != c.invalid || got.Disallowed != c.disallowed || got.Unsupported != c.unsupported {
			t.Errorf("%q: %+v (%q)", c.in, got, got.B)
		}
	}
	if got := Decode([]byte("<a>\x01</a>"), false); string(got.B) != "<a>\x01</a>" || got.Disallowed != 0 {
		t.Errorf("not xml: %+v", got)
	}
}
