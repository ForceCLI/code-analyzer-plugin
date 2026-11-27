package apex

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The files in testdata/ast are Apex sources with the dumps PMD 7.26.0
// produces for them: NAME.xml with the default XML renderer settings (what
// "sf code-analyzer ast-dump --format xml" prints, less its final newline)
// and NAME.pos.xml with renderCommonAttributes, which adds the coordinates.
// In MapEntryNode images the JVM identity hash codes are replaced by 0.
func sourceFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pattern := range []string{"testdata/ast/*.cls", "testdata/ast/*.trigger"} {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, m...)
	}
	if len(out) == 0 {
		t.Fatal("no test sources found")
	}
	return out
}

func parseFile(t *testing.T, path string) *Node {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := Parse(string(src), path)
	if err != nil {
		t.Fatalf("Parse(%s): %v", path, err)
	}
	return root
}

// The files in testdata/rejected parse in PMD but not in Salesforce, so the
// port rejects them. pmd_ConvertCurrencyInSoqlAndSosl.cls, from PMD's tests,
// puts an alias after TOLABEL, CONVERTCURRENCY and FORMAT in SOSL field
// lists; the Apex compiler reports "Expecting ')' but was: '<alias>'".
func TestParseRejectsWhatSalesforceRejects(t *testing.T) {
	paths, err := filepath.Glob("testdata/rejected/*.cls")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no test sources found")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Parse(string(src), path); err == nil {
				t.Errorf("Parse(%s) succeeded; Salesforce rejects this source", path)
			}
		})
	}
}

func TestDumpXMLMatchesPMD(t *testing.T) {
	for _, path := range sourceFiles(t) {
		base := strings.TrimSuffix(path, filepath.Ext(path))
		t.Run(filepath.Base(base), func(t *testing.T) {
			root := parseFile(t, path)
			for _, c := range []struct {
				suffix string
				opts   DumpOptions
			}{
				{".xml", DumpOptions{}},
				{".pos.xml", DumpOptions{CommonAttributes: true}},
			} {
				want, err := os.ReadFile(base + c.suffix)
				if err != nil {
					t.Fatal(err)
				}
				var got bytes.Buffer
				if err := DumpXML(&got, root, c.opts); err != nil {
					t.Fatal(err)
				}
				if got.String() != string(want) {
					t.Errorf("%s differs from PMD's dump:\n%s", c.suffix, firstDifference(string(want), got.String()))
				}
			}
		})
	}
}

func firstDifference(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return "line " + strconv.Itoa(i+1) + ":\nwant: " + w + "\ngot:  " + g
		}
	}
	return ""
}

func TestDumpXMLTrailingNewline(t *testing.T) {
	root := parseFile(t, "testdata/ast/DocComment.cls")
	var plain, cli bytes.Buffer
	if err := DumpXML(&plain, root, DumpOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := DumpXML(&cli, root, DumpOptions{TrailingNewline: true}); err != nil {
		t.Fatal(err)
	}
	if cli.String() != plain.String()+"\n" {
		t.Error("TrailingNewline should add one newline")
	}
	if !strings.HasPrefix(plain.String(), "<?xml version='1.0' encoding='UTF-8' ?>\n<ApexFile ") {
		t.Errorf("unexpected start: %q", plain.String()[:60])
	}
}

// The JSON references were produced by "sf code-analyzer ast-dump --format
// json" (code-analyzer 5.16.0) with the file path replaced by FILE.
func TestDumpJSONMatchesCodeAnalyzer(t *testing.T) {
	for _, name := range []string{"AllKinds", "Literals2"} {
		t.Run(name, func(t *testing.T) {
			root := parseFile(t, "testdata/ast/"+name+".cls")
			want, err := os.ReadFile("testdata/ast/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := DumpJSON(&got, root, "FILE"); err != nil {
				t.Fatal(err)
			}
			if got.String() != string(want) {
				t.Errorf("JSON differs:\n%s", firstDifference(string(want), got.String()))
			}
		})
	}
}

func TestParseRejectsWhatPMDRejects(t *testing.T) {
	cases := map[string]string{
		"syntax error":                     "public class A { void m() { Integer i = 0 } }",
		"modulo operator":                  "public class A { void m() { Integer x = 5 % 2; } }",
		"modulo assignment":                "public class A { void m() { Integer x = 5; x %= 2; } }",
		"text block":                       "public class A { void m() { String s = '''\nabc'''; } }",
		"DML keyword as method name":       "public class A { void delete() {} }",
		"void as identifier":               "public class A { void m() { Object void = 1; } }",
		"do without block":                 "public class A { void m() { Integer x; do x++; while (x < 3); } }",
		"two array dimensions":             "public class A { void m() { Object o = new Integer[][]{}; } }",
		"array without initializer":        "public class A { void m() { Object o = new Integer[]; } }",
		"SOQL SET OPTIONS":                 "public class A { void m() { List<Account> a = [SELECT Id FROM Account SET OPTIONS :o]; } }",
		"SOSL WITH HIGHLIGHT":              "public class A { void m() { List<List<SObject>> r = [FIND 'x' RETURNING Account WITH HIGHLIGHT]; } }",
		"HAVING after ROLLUP":              "public class A { void m() { List<AggregateResult> r = [SELECT Name n, COUNT(Id) FROM Account GROUP BY ROLLUP(Name) HAVING COUNT(Id) > 1]; } }",
		"two getters":                      "public class A { Integer p { get; get; } }",
		"integer literal out of range":     "public class A { Integer x = 2147483648; }",
		"void.class":                       "public class A { Type m() { return void.class; } }",
		"parenthesized when literal":       "public class A { void m(Integer x) { switch on x { when (5) { } when else { } } } }",
		"two signs on a long when literal": "public class A { void m(Long x) { switch on x { when - -5L { } when else { } } } }",
		"SOQL FORMULA function":            "public class A { void m() { List<Account> a = [SELECT Id FROM Account WHERE FORMULA('x') = 1]; } }",
		"void as SOQL alias":               "public class A { void m() { List<AggregateResult> a = [SELECT COUNT(Id) void FROM Account]; } }",
		"SOSL field list starting with toLabel and more fields": "public class A { void m() { List<List<SObject>> r = [FIND 'x' RETURNING Account(toLabel(Name), Id)]; } }",
		"ALL ROWS after FOR VIEW":                               "public class A { void m() { List<Account> a = [SELECT Id FROM Account FOR VIEW ALL ROWS]; } }",
		"ALL ROWS after UPDATE TRACKING":                        "public class A { void m() { List<Account> a = [SELECT Id FROM Account UPDATE TRACKING ALL ROWS]; } }",
		"AND between data category selections":                  "public class A { void m() { List<SObject> a = [SELECT Id FROM KnowledgeArticleVersion WITH DATA CATEGORY Geography__c AT usa__c AND Product__c ABOVE All__c]; } }",
		"parenthesized data category list":                      "public class A { void m() { List<SObject> a = [SELECT Id FROM KnowledgeArticleVersion WITH DATA CATEGORY Geography__c AT (usa__c, uk__c)]; } }",
		"constructor in trigger body":                           "trigger T on Account (before insert) { public T() {} }",
		"unterminated class":                                    "public class A {",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(src, "A.cls"); err == nil {
				t.Errorf("expected a parse error")
			}
		})
	}
}

func TestSuppressionComments(t *testing.T) {
	root := parseFile(t, "testdata/ast/Comments.cls")
	got := root.SuppressionComments()
	want := []SuppressionComment{
		{Line: 5, Column: 20, Message: ""},
		{Line: 16, Column: 3, Message: "spaced message"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("comment %d: got %+v, want %+v", i, got[i], want[i])
		}
	}

	src := "public class A {\n\tInteger x; // CUSTOM reason\n\tInteger y; // NOPMD\n}\n"
	root, err := ParseWithOptions(src, "A.cls", ParseOptions{SuppressMarker: "CUSTOM"})
	if err != nil {
		t.Fatal(err)
	}
	got = root.SuppressionComments()
	if len(got) != 1 || got[0] != (SuppressionComment{Line: 2, Column: 13, Message: "reason"}) {
		t.Errorf("custom marker: got %+v", got)
	}
}

func TestCoordinatesOfCRLFSource(t *testing.T) {
	root := parseFile(t, "testdata/ast/Crlf.cls")
	var method *Node
	root.Walk(func(n *Node) bool {
		if n.Kind == "Method" {
			method = n
		}
		return true
	})
	if method == nil {
		t.Fatal("no method")
	}
	// The method declaration starts at "void" (the modifiers belong to the
	// member declaration rule) and ends after its closing brace.
	if method.BeginLine != 4 || method.BeginColumn != 9 || method.EndLine != 6 || method.EndColumn != 3 {
		t.Errorf("method at %d:%d-%d:%d", method.BeginLine, method.BeginColumn, method.EndLine, method.EndColumn)
	}
	if v, _ := method.Attribute("BeginLine"); v != "4" {
		t.Errorf("BeginLine attribute = %q", v)
	}
}

func TestAttributeTypes(t *testing.T) {
	root := parseFile(t, "testdata/ast/AllKinds.cls")
	class := root.Children[0]
	for _, a := range class.Attributes() {
		switch a.Name {
		case "InterfaceNames":
			if a.Type != AttrList || len(a.List) != 2 || a.List[1] != "Database.Batchable" {
				t.Errorf("InterfaceNames = %+v", a)
			}
		case "Nested":
			if a.Type != AttrBoolean || a.Value != "false" {
				t.Errorf("Nested = %+v", a)
			}
		case "BeginLine":
			if a.Type != AttrInt || a.Value != "5" {
				t.Errorf("BeginLine = %+v", a)
			}
		}
	}
}
