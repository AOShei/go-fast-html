package blocks

import "testing"

// TestDataBytes: base64 and percent encoding decoded, what breaks their
// rules reported as repaired, and at most the limit decoded.
func TestDataBytes(t *testing.T) {
	for _, c := range []struct {
		addr     string
		limit    int
		want     string
		repaired bool
		cut      bool
	}{
		{"data:;base64,aGVsbG8=", 100, "hello", false, false},
		{"data:;base64,aGVs bG8", 100, "hello", false, false},
		{"data:;base64,aGVsbG8==", 100, "hello", true, false},
		{"data:;base64,aGVs=bG8=", 100, "hello", true, false},
		{"data:;base64,aGVs-bG8=", 100, "hello", true, false},
		{"data:;base64,aGVsbG8hQ", 100, "hello!", true, false},
		{"data:;base64,aGVsbG8=", 2, "he", false, true},
		{"data:;base64,aGVsbG8=", 5, "hello", false, false},
		{"data:,a%20b%zz%4", 100, "a b%zz%4", true, false},
		{"data:,abc%41", 3, "abc", false, true},
		{"data:,abc%41", 4, "abcA", false, false},
	} {
		d, ok := parseData(c.addr)
		if !ok {
			t.Fatalf("%q: not parsed", c.addr)
		}
		got, repaired, cut := dataBytes(d, c.limit)
		if string(got) != c.want || repaired != c.repaired || cut != c.cut {
			t.Errorf("%q limit %d: %q repaired %v cut %v, want %q %v %v", c.addr, c.limit, got, repaired, cut, c.want, c.repaired, c.cut)
		}
	}
	d, _ := parseData(`data:Text/HTML ; Charset="koi8-u";BASE64,x`)
	if d.mime != "text/html" || d.charset != "koi8-u" || !d.base64 || d.body != "x" {
		t.Errorf("parsed %+v", d)
	}
	if _, ok := parseData("data:text/html"); ok {
		t.Error("no comma parsed")
	}
}
