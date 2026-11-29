package pmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if err := root.DumpXML(&got); err != nil {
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

// TestGenerateASTDumps dumps files in both formats and compares the
// dumps with references. For HTML and XML, upstream always fails (bugs 2
// and 3 in PORT_NOTES.md); the references were written by a copy of PMD's
// XmlTreeRenderer that names nodes and attributes as treedump does and
// converted to JSON by code-analyzer's AstDumpAction with nodes without
// attributes and children listed (bug 5), with the path replaced by FILE.
func TestGenerateASTDumps(t *testing.T) {
	cases := []struct{ language, source, xml, json string }{
		{"html", "html/testdata/ast/Names.html", "html/testdata/ast/Names.html.ast.xml", "html/testdata/ast/Names.html.ast.json"},
		{"xml", "xml/testdata/ast/Package.xml", "xml/testdata/ast/Package.xml.ast.xml", "xml/testdata/ast/Package.xml.ast.json"},
	}
	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			file, err := filepath.Abs(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			root, err := GenerateAST(tc.language, file)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range []struct{ name, want string }{{"xml", tc.xml}, {"json", tc.json}} {
				var got strings.Builder
				if f.name == "xml" {
					err = root.DumpXML(&got)
				} else {
					err = root.DumpJSON(&got, file)
				}
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(f.want)
				if err != nil {
					t.Fatal(err)
				}
				if g := strings.ReplaceAll(got.String(), file, "FILE"); g != string(want) {
					t.Errorf("%s dump differs:\n%s", f.name, g)
				}
			}
		})
	}
}

// An empty HTML file has a document node without children.
func TestGenerateASTEmptyHTML(t *testing.T) {
	root, err := GenerateAST("html", writeFile(t, "empty.html", ""))
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	if err := root.DumpXML(&got); err != nil {
		t.Fatal(err)
	}
	if want := "<?xml version='1.0' encoding='UTF-8' ?>\n<document Image='' NodeName='#document' />\n"; got.String() != want {
		t.Errorf("got %q, want %q", got.String(), want)
	}
}

// The message of a malformed XML file is that of PMD's ParseException,
// as sf prints it (cmd/testdata/astdump/xml-malformed).
func TestGenerateASTXMLParseError(t *testing.T) {
	_, err := GenerateAST("xml", writeFile(t, "bad.xml", "<a><b></a>\n"))
	want := `Parse exception: org.xml.sax.SAXParseException; lineNumber: 1; columnNumber: 9; The element type "b" must be terminated by the matching end-tag "</b>".`
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

// TestGenerateASTJavaScript dumps js/testdata/ast/Literals.js in both
// formats. Literals.pmd.xml is PMD's dump (the wrapper's PmdAstDumper
// called with the language id "ecmascript"); Literals.xml differs from it
// in the scopes of a catch parameter and of an arrow function's parameter,
// which the port does not reproduce (upstream bug 24). Literals.json is
// code-analyzer's conversion of Literals.xml, with the path replaced by
// FILE.
func TestGenerateASTJavaScript(t *testing.T) {
	file, err := filepath.Abs(filepath.Join("js", "testdata", "ast", "Literals.js"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := GenerateAST("javascript", file)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"xml", "json"} {
		var got strings.Builder
		if format == "xml" {
			err = root.DumpXML(&got)
		} else {
			err = root.DumpJSON(&got, file)
		}
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("js", "testdata", "ast", "Literals."+format))
		if err != nil {
			t.Fatal(err)
		}
		if g := strings.ReplaceAll(got.String(), file, "FILE"); g != string(want) {
			t.Errorf("%s dump differs:\n%s", format, g)
		}
	}
}

// TestGenerateASTJavaScriptParseError checks the error for a file that
// skyfire cannot parse. PMD dumps the tree Rhino builds after syntax
// errors (upstream bug 17); the port reports the error as a run of the
// rules does.
func TestGenerateASTJavaScriptParseError(t *testing.T) {
	_, err := GenerateAST("javascript", writeFile(t, "bad.js", "var x = ;\n"))
	want := `Parse exception: SyntaxError at line 1, column 9: Unexpected ";"`
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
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
