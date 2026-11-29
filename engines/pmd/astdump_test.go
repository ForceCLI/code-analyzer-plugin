package pmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGenerateASTApex(t *testing.T) {
	file, err := filepath.Abs(filepath.Join("apex", "testdata", "ast", "Comments.cls"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := GenerateAST("apex", file)
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	if err := apex.DumpXML(&got, root, apex.DumpOptions{}); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("apex", "testdata", "ast", "Comments.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("dump differs from PMD's:\n%s", got.String())
	}
}

func TestGenerateASTApexParseError(t *testing.T) {
	file := writeFile(t, "Bad.cls", "public class B {\n  void m( {\n}\n")
	_, err := GenerateAST("apex", file)
	if err == nil {
		t.Fatal("no error")
	}
	// PMD wraps Summit's exception; the list of expected tokens comes from
	// apexfmt's grammar and differs from apex-parser's.
	prefix := "Parse exception: com.google.summit.SummitAST$ParseException: Failed to parse " + file + ":\nSyntax error at 2:10: mismatched input '{' expecting {"
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Errorf("error %q, want prefix %q", err, prefix)
	}
	if !strings.Contains(err.Error(), "\nSyntax error at 4:0: extraneous input '<EOF>' expecting {") {
		t.Errorf("error %q lacks the second syntax error", err)
	}
}

// TestGenerateASTUnportedLanguages checks that the languages whose PMD
// tree the port does not build give an error that names the language, for
// any content.  Upstream's errors for html, xml and javascript are bugs
// that the port does not reproduce (see PORT_NOTES.md).
func TestGenerateASTUnportedLanguages(t *testing.T) {
	cases := []struct {
		language, name, content, want string
	}{
		{"visualforce", "P.page", "<apex:page>\n</apex:page>\n", "This port of Code Analyzer cannot dump the AST of Visualforce files: it has no parser that builds PMD's Visualforce tree."},
		{"html", "h.html", "<html><body><p class=\"x\">hi</p></body></html>\n", "This port of Code Analyzer cannot dump the AST of HTML files: it does not render PMD's HTML tree yet."},
		{"html", "empty.html", "", "This port of Code Analyzer cannot dump the AST of HTML files: it does not render PMD's HTML tree yet."},
		{"xml", "x.xml", "<?xml version=\"1.0\"?>\n<a b=\"c\"><d>text</d></a>\n", "This port of Code Analyzer cannot dump the AST of XML files: it does not render PMD's XML tree yet."},
		{"xml", "bad.xml", "<a><b></a>\n", "This port of Code Analyzer cannot dump the AST of XML files: it does not render PMD's XML tree yet."},
		{"javascript", "j.js", "var x = 1;\n", "This port of Code Analyzer cannot dump the AST of JavaScript files: it does not render PMD's JavaScript tree yet."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := GenerateAST(tc.language, writeFile(t, tc.name, tc.content))
			var unsupported *UnsupportedLanguageError
			if root != nil || !errors.As(err, &unsupported) || unsupported.Language != tc.language || err.Error() != tc.want {
				t.Errorf("root %v, error %v, want %q", root, err, tc.want)
			}
		})
	}
}

func TestGenerateASTUnknownLanguage(t *testing.T) {
	_, err := GenerateAST("python", writeFile(t, "a.py", "print(1)\n"))
	if err == nil || err.Error() != "Language not supported: python" {
		t.Errorf("error %v", err)
	}
}

func TestGenerateASTMissingFile(t *testing.T) {
	if _, err := GenerateAST("apex", filepath.Join(t.TempDir(), "nope.cls")); err == nil {
		t.Error("no error")
	}
}

// TestDecodeUTF8 checks the replacement of malformed UTF-8 against the
// string literals PMD read from files with these bytes in
// "sf code-analyzer ast-dump".
func TestDecodeUTF8(t *testing.T) {
	const r = "�"
	cases := []struct{ in, want string }{
		{"plain é 😀", "plain é 😀"},
		{"a\xc3(b\xe2\x82'", "a" + r + "(b" + r + "'"},
		{"\xff\xfe", r + r},
		{"x\xed\xa0\x80y", "x" + r + "y"},
		{"x\xf0\x9f\x98y", "x" + r + "y"},
		{"x\xc0\xafy", "x" + r + r + "y"},
		{"x\xf4\x90\x80\x80y", "x" + r + r + r + r + "y"},
		{"x\x80\x80y", "x" + r + r + "y"},
		{"x\xe0\x80y", "x" + r + r + "y"},
		{"x\xf0\x9fy\xe2'", "x" + r + "y" + r + "'"},
	}
	for _, tc := range cases {
		if got := decodeUTF8([]byte(tc.in)); got != tc.want {
			t.Errorf("decodeUTF8(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
