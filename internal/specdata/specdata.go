// Package specdata gives the tests of this module the conformance test
// data they read from outside the repository: the files that
// testdata/spec-data.tsv lists, each pinned by address and SHA-256, which
// testdata/fetch-spec-data.sh downloads. Only tests import it.
//
// The data is looked for in $GOFASTHTML_SPECDATA, else in
// ../.testdata/spec-data beside the repository. A test that needs it is
// skipped when it is absent, unless $GOFASTHTML_SPECDATA_REQUIRED is set
// (as in CI, which fetches it), and fails when a file's hash is not the
// one listed.
package specdata

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// root returns the directory of the module, found from the working
// directory of the test (its package's directory).
func root(tb testing.TB) string {
	tb.Helper()
	d, err := os.Getwd()
	if err != nil {
		tb.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			tb.Fatal("specdata: go.mod not found above the working directory")
		}
		d = up
	}
}

// manifest returns the listed paths and their hashes.
func manifest(tb testing.TB) map[string]string {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(root(tb), "testdata", "spec-data.tsv"))
	if err != nil {
		tb.Fatal(err)
	}
	m := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			tb.Fatalf("specdata: malformed manifest line %q", line)
		}
		m[f[0]] = f[1]
	}
	return m
}

// Dir returns the directory the data is looked for in.
func Dir(tb testing.TB) string {
	tb.Helper()
	if d := os.Getenv("GOFASTHTML_SPECDATA"); d != "" {
		return d
	}
	return filepath.Join(root(tb), "..", ".testdata", "spec-data")
}

// Paths returns the listed paths below prefix (such as "html5lib/"), in
// order.
func Paths(tb testing.TB, prefix string) []string {
	tb.Helper()
	var ps []string
	for p := range manifest(tb) {
		if strings.HasPrefix(p, prefix) {
			ps = append(ps, p)
		}
	}
	sort.Strings(ps)
	return ps
}

// Read returns the listed file path, after checking its hash. The test
// is skipped when the file is absent, unless the data is required.
func Read(tb testing.TB, path string) []byte {
	tb.Helper()
	want, ok := manifest(tb)[path]
	if !ok {
		tb.Fatalf("specdata: %s is not in testdata/spec-data.tsv", path)
	}
	full := filepath.Join(Dir(tb), filepath.FromSlash(path))
	raw, err := os.ReadFile(full)
	if err != nil {
		if os.Getenv("GOFASTHTML_SPECDATA_REQUIRED") != "" {
			tb.Fatalf("specdata: %v (run testdata/fetch-spec-data.sh)", err)
		}
		tb.Skipf("specdata: %v (run testdata/fetch-spec-data.sh)", err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != want {
		tb.Fatalf("specdata: %s has SHA-256 %s, the manifest lists %s: fetch it again", full, got, want)
	}
	return raw
}
