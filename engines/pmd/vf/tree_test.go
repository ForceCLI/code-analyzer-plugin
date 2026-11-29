package vf

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// portDifferences are the files of testdata whose tree the port builds
// differently from PMD on purpose; <file>.port.txt holds the port's
// output and <file>.pmd.txt PMD's.
var portDifferences = map[string]string{
	"metadata/Resolution/c1/pages/p.page":           "upstream bug 46: a field file without a full name stands for the field its name names",
	"metadata/Resolution/c7/pages/p.page":           "upstream bug 45: a controller attribute without text names no class",
	"metadata/Resolution/sfdx/pages/emptyctrl.page": "upstream bug 45: a controller attribute without text names no class",
	"metadata/Resolution/c3/pages/p.page":           "the expected tokens of an Apex syntax error come from apexfmt's grammar",
}

// dumpFile writes what internal/refdump/VfRefDump.java writes in its tree
// mode for a file: the tree with its data types, or the error.
func dumpFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	root, err := Parse(NormalizeText(strings.ToValidUTF8(string(data), "\uFFFD")))
	if err == nil {
		err = ResolveTypes(root, path, TypeOptions{})
	}
	if err != nil {
		b.WriteString("ERROR " + dumpEscaper.Replace(err.(FileError).ProcessingError(path)) + "\n")
		return b.String()
	}
	DumpTree(&b, root)
	return b.String()
}

// TestTrees_match_PMD compares the tree of each .page and .component of
// testdata (self-written sources in trees, the sources of PMD's parser
// tests in trees/pmd_*, and the pages of PMD's type resolution tests and
// of self-written projects in metadata) with PMD's
// (<file>.pmd.txt, written by internal/refdump/VfRefDump.java with the
// PMD jars of code-analyzer 5.16.0, the testdata folder written {DIR}).
func TestTrees_match_PMD(t *testing.T) {
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || (!strings.HasSuffix(path, ".page") && !strings.HasSuffix(path, ".component")) {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		count++
		t.Run(rel, func(t *testing.T) {
			got := strings.ReplaceAll(dumpFile(t, path), dir, "{DIR}")
			wantFile := path + ".pmd.txt"
			if _, ok := portDifferences[rel]; ok {
				wantFile = path + ".port.txt"
			}
			want, err := os.ReadFile(wantFile)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("the tree differs from %s:\n%s", wantFile, got)
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 100 {
		t.Errorf("%d files", count)
	}
}
