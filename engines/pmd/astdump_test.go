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

// TestGenerateASTOtherLanguages checks the errors PMD 7.26.0 reports in
// code-analyzer 5.16.0 for the languages whose tree it does not render;
// the messages were captured from "sf code-analyzer ast-dump".
func TestGenerateASTOtherLanguages(t *testing.T) {
	cases := []struct {
		language, name, content, want string
	}{
		{"javascript", "j.js", "var x = 1;\n", "Language not supported: javascript"},
		{"javascript", "bad.js", "var = ;\n", "Language not supported: javascript"},
		{"html", "h.html", "<html><body><p class=\"x\">hi</p></body></html>\n", "#document is not a valid XML name"},
		{"html", "empty.html", "", "#document is not a valid XML name"},
		{"html", "bad.html", "<p><<<>\n", "#document is not a valid XML name"},
		{"xml", "x.xml", "<?xml version=\"1.0\"?>\n<a b=\"c\"><d>text</d></a>\n", "XmlEncoding is not a valid XML name"},
		{"xml", "noprolog.xml", "<a/>", "XmlEncoding is not a valid XML name"},
		{"xml", "latin1.xml", "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n<a/>\n", "XmlEncoding is not a valid XML name"},
		{"xml", "dtd.xml", "<!DOCTYPE a [<!ENTITY e \"v\">]><a>&e;</a>", "XmlEncoding is not a valid XML name"},
		{"xml", "bom.xml", "\ufeff<?xml version=\"1.0\"?><a/>", "XmlEncoding is not a valid XML name"},
		{"xml", "namespaces.xml", "<a xmlns=\"u\" xmlns:x=\"v\"><x:b x:c=\"1\" xml:lang=\"en\"/></a>", "XmlEncoding is not a valid XML name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := GenerateAST(tc.language, writeFile(t, tc.name, tc.content))
			if root != nil || err == nil || err.Error() != tc.want {
				t.Errorf("root %v, error %v, want %q", root, err, tc.want)
			}
		})
	}
}

func TestGenerateASTMalformedXML(t *testing.T) {
	// PMD reports the JDK parser's SAXParseException; the port reports
	// encoding/xml's error with the same "Parse exception: " prefix.
	for name, content := range map[string]string{
		"mismatched.xml": "<a><b></a>\n",
		"empty.xml":      "",
		"tworoots.xml":   "<a/><b/>",
		"text.xml":       "<a/>text",
		"entity.xml":     "<a>&nbsp;</a>",
		"prefix.xml":     "<x:a/>",
		"attrprefix.xml": "<a y:b=\"1\"/>",
		"lateprolog.xml": "  <?xml version=\"1.0\"?><a/>",
		"dupattr.xml":    "<a b=\"1\" b=\"2\"/>",
		"control.xml":    "<a>\x01</a>",
		"unclosed.xml":   "<a><b/>",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := GenerateAST("xml", writeFile(t, name, content))
			if err == nil || !strings.HasPrefix(err.Error(), "Parse exception: XML syntax error") {
				t.Errorf("error %v", err)
			}
		})
	}
}

func TestGenerateASTVisualforceIsNotPorted(t *testing.T) {
	_, err := GenerateAST("visualforce", writeFile(t, "P.page", "<apex:page>\n</apex:page>\n"))
	var unsupported *UnsupportedLanguageError
	if !errors.As(err, &unsupported) || unsupported.Language != "visualforce" {
		t.Fatalf("error %v", err)
	}
	if !strings.Contains(err.Error(), "Visualforce") {
		t.Errorf("error %q does not name the language", err)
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
