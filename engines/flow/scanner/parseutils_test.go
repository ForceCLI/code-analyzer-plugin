package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// pythonExpectations holds results of the upstream Python functions,
// computed with code-analyzer-core e2ac4f9 and stored in testdata.
type pythonExpectations struct {
	Expressions [][]any `json:"expressions"`
	Cycles      [][]any `json:"cycles"`
	IDs         [][]any `json:"ids"`
	Labels      [][]any `json:"labels"`
	Elements    [][]any `json:"elements"`
}

func loadPythonExpectations(t *testing.T) pythonExpectations {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "python_unit_expectations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var e pythonExpectations
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func stringList(v any) []string {
	out := []string{}
	if v == nil {
		return nil
	}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestParseExpressionMatchesPython(t *testing.T) {
	for _, c := range loadPythonExpectations(t).Expressions {
		expr := c[0].(string)
		want := stringList(c[1])
		got := ParseExpression(expr)
		sort.Strings(got)
		if len(got) == 0 {
			got = []string{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseExpression(%q) = %v, want %v", expr, got, want)
		}
	}
}

func TestFindCyclesMatchesPython(t *testing.T) {
	for _, c := range loadPythonExpectations(t).Cycles {
		target := c[0].(string)
		history := stringList(c[1])
		count, cycle := findCycles(target, history)
		if count != int(c[2].(float64)) || !reflect.DeepEqual(cycle, stringList(c[3])) {
			t.Errorf("findCycles(%q, %v) = %d, %v; want %v, %v", target, history, count, cycle, c[2], c[3])
		}
	}
}

func TestIsValidSalesforceIDMatchesPython(t *testing.T) {
	for _, c := range loadPythonExpectations(t).IDs {
		if got := isValidSalesforceID(c[0].(string)); got != c[1].(bool) {
			t.Errorf("isValidSalesforceID(%q) = %v", c[0], got)
		}
	}
}

func TestCopyPatternsMatchPython(t *testing.T) {
	for _, c := range loadPythonExpectations(t).Labels {
		s := c[0].(string)
		if copyNamePattern.MatchString(s) != c[1].(bool) || copyLabelPattern.MatchString(s) != c[2].(bool) {
			t.Errorf("%q: name %v label %v", s, copyNamePattern.MatchString(s), copyLabelPattern.MatchString(s))
		}
	}
}

// The line numbers and serialized text of elements match ElementTree with
// the LineNumberingParser of custom_parser.py.
func TestParsedElementsMatchElementTree(t *testing.T) {
	root, err := ParseFile(filepath.Join("testdata", "xmlsample.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var got [][]any
	for _, e := range root.Iter() {
		switch GetTag(e) {
		case "recordCreates", "value", "start", "fields", "textTemplates", "name":
			got = append(got, []any{GetTag(e), float64(e.Line), ToString(e)})
		}
	}
	want := loadPythonExpectations(t).Elements
	if len(got) != len(want) {
		t.Fatalf("got %d elements, want %d", len(got), len(want))
	}
	for i := range got {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("element %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

const utf8Flow = `<?xml version="1.0" encoding="UTF-8"?>
<Flow xmlns="http://soap.sforce.com/2006/04/metadata"><description>smart ”quote</description><start></start></Flow>`

// Transcribed from tests/test_parse_utils.py.  The cp1252 locale case does
// not apply: Go reads bytes, independent of a locale.
func TestQuickValidateReadsUTF8Flows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.flow")
	if err := os.WriteFile(path, []byte(utf8Flow), 0o644); err != nil {
		t.Fatal(err)
	}
	if valid, ok := QuickValidate(path); !valid || !ok {
		t.Fatalf("got %v, %v", valid, ok)
	}
}

func TestQuickValidateMissingFileReturnsNone(t *testing.T) {
	if valid, ok := QuickValidate(filepath.Join(t.TempDir(), "missing.flow")); valid || ok {
		t.Fatalf("got %v, %v", valid, ok)
	}
}

func TestQuickValidateRejectsLegacyAndStartlessFlows(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]bool{
		"<Flow><start/></Flow>":                                         false,
		"<Flow><start></start></Flow>":                                  true,
		"<Flow><startElementReference>a</startElementReference></Flow>": true,
		"<Flow><start></start><connectors></connectors></Flow>":         false,
		"<Flow><start></start>\x81\x9d</Flow>":                          false,
		"<Flow><start></start>\xe9</Flow>":                              true,
	}
	i := 0
	for content, want := range cases {
		i++
		path := filepath.Join(dir, "f"+string(rune('a'+i))+".flow")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if valid, _ := QuickValidate(path); valid != want {
			t.Errorf("%q: got %v", content, valid)
		}
	}
}

func TestResolverUsesProjectNamespace(t *testing.T) {
	base, err := filepath.Abs(filepath.Join("..", "testdata", "synthetic", "nested", "force-app", "main", "default", "flows"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "Root_Flow.flow-meta.xml")
	mid := filepath.Join(base, "Mid_Flow.flow-meta.xml")
	leaf := filepath.Join(base, "Leaf_Flow.flow-meta.xml")
	r := NewResolver([]string{root, mid, leaf})
	if got, ok := r.SubflowPath("myns__Mid_Flow", root); !ok || got != mid {
		t.Errorf("namespaced lookup: %q %v", got, ok)
	}
	if got, ok := r.SubflowPath("Leaf_Flow", mid); !ok || got != leaf {
		t.Errorf("local lookup: %q %v", got, ok)
	}
	if _, ok := r.SubflowPath("other__Leaf_Flow", mid); ok {
		t.Error("found a flow in another namespace")
	}
}

func TestGetLocalLabel(t *testing.T) {
	cases := map[string]string{"A_B.flow": "A_B", "Name-meta.flow-meta.xml": "Name", "Plain": "Plain", "x-y.flow": "x"}
	for in, want := range cases {
		if got := getLocalLabel(in); got != want {
			t.Errorf("getLocalLabel(%q) = %q", in, got)
		}
	}
}
