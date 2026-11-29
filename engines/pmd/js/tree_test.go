package js

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

// portDifferences are the files of testdata/trees whose tree differs from
// PMD's even with RhinoQuirks; <name>.port.txt holds the port's tree.
var portDifferences = map[string]string{
	"comments":            "the region of a labeled loop (upstream bug)",
	"statements":          "the regions of labeled loops (upstream bug)",
	"pmd_decorators":      "a module with decorators, which Rhino does not parse",
	"pmd_jquery-selector": "a module, which Rhino does not parse",
	"pmd_templateStrings": "a function declaration without a name, which is not JavaScript",
}

func dumpTree(t *testing.T, source string, quirks bool) string {
	t.Helper()
	tree, err := Parse(source, Options{RhinoQuirks: quirks})
	if err != nil {
		return "ERROR " + err.Error() + "\n"
	}
	var sb strings.Builder
	if err := Dump(&sb, tree.Root); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// TestParse_builds_the_trees_of_pmd compares the trees of testdata/trees,
// built with RhinoQuirks, with PMD's (<name>.pmd.txt, written by
// internal/refdump/JsRefDump.java from code-analyzer 5.16.0's jars): node
// names, coordinates and attributes, JsDoc included. The sources are
// self-written (jsdoc.js has a JSDoc comment at each point where Rhino's
// parser hands one to a node), apart from the pmd_*.js files from PMD's
// pmd-javascript/src/test/resources/.../ecmascript/ast/testdata.
func TestParse_builds_the_trees_of_pmd(t *testing.T) {
	sources, err := filepath.Glob("testdata/trees/*.js")
	if err != nil || len(sources) < 10 {
		t.Fatalf("%d sources, %v", len(sources), err)
	}
	for _, src := range sources {
		name := strings.TrimSuffix(filepath.Base(src), ".js")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			wantFile := "testdata/trees/" + name + ".pmd.txt"
			if _, ok := portDifferences[name]; ok {
				wantFile = "testdata/trees/" + name + ".port.txt"
			}
			want, err := os.ReadFile(wantFile)
			if err != nil {
				t.Fatal(err)
			}
			if got := dumpTree(t, string(data), true); got != string(want) {
				t.Errorf("tree differs from %s:\n%s", wantFile, firstDifference(got, string(want)))
			}
		})
	}
}

func firstDifference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return fmt.Sprintf("line %d:\n got  %s\n want %s", i+1, a, b)
		}
	}
	return ""
}

// nodes returns "Kind begin-end" for each node of the kinds, and for a
// Name its identifier and whether it is local.
func nodes(t *testing.T, source string, quirks bool, kinds ...string) []string {
	t.Helper()
	tree, err := Parse(source, Options{RhinoQuirks: quirks})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, k := range kinds {
			if n.Kind != k {
				continue
			}
			s := fmt.Sprintf("%s %d:%d-%d:%d", n.Kind, n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn)
			if n.BadLocation {
				s = n.Kind + " LOCERR"
			}
			if n.Kind == "Name" {
				s += fmt.Sprintf(" %s local=%t", n.Identifier, n.Local())
			}
			out = append(out, s)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(tree.Root)
	return out
}

func expectNodes(t *testing.T, source string, quirks bool, want []string, kinds ...string) {
	t.Helper()
	got := nodes(t, source, quirks, kinds...)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("source %q quirks=%t:\n%s\nwant\n%s", source, quirks, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The regions Rhino gives some nodes are upstream bugs the port does not
// reproduce; RhinoQuirks reproduces them.
func TestParse_gives_nodes_their_regions_where_rhino_does_not(t *testing.T) {
	cases := []struct {
		name, source string
		kinds        []string
		rhino, port  []string
	}{
		{"unary expression", "x = -a;", []string{"UnaryExpression"},
			[]string{"UnaryExpression 1:6-1:7"}, []string{"UnaryExpression 1:5-1:7"}},
		{"throw without semicolon", "throw new Error(a)\n", []string{"ThrowStatement"},
			[]string{"ThrowStatement 1:1-1:13"}, []string{"ThrowStatement 1:1-1:19"}},
		{"concise arrow function", "f(x => x);", []string{"FunctionNode", "Block"},
			[]string{"FunctionNode 1:3-1:10", "Block 1:8-1:10"}, []string{"FunctionNode 1:3-1:9", "Block 1:8-1:9"}},
		{"do loop without semicolon", "do a(); while (a)\n", []string{"DoLoop"},
			[]string{"DoLoop 1:1-1:8"}, []string{"DoLoop 1:1-1:18"}},
		{"switch case", "switch (a) {\n case 1:\n case 2: b();\n}", []string{"SwitchCase"},
			[]string{"SwitchCase 2:2-3:14", "SwitchCase 3:2-3:14"}, []string{"SwitchCase 2:2-2:9", "SwitchCase 3:2-3:14"}},
		{"catch block", "try {} catch (e) { a(); }", []string{"Scope"},
			[]string{"Scope 1:5-1:7", "Scope 1:8-1:15"}, []string{"Scope 1:5-1:7", "Scope 1:18-1:26"}},
		{"tagged template", "x = tag`a`;", []string{"TaggedTemplateLiteral", "Assignment"},
			[]string{"Assignment 1:1-1:1", "TaggedTemplateLiteral LOCERR"}, []string{"Assignment 1:1-1:11", "TaggedTemplateLiteral 1:5-1:11"}},
		{"generator", "function* g() {}", []string{"FunctionNode"},
			[]string{"FunctionNode 1:9-1:17"}, []string{"FunctionNode 1:1-1:17"}},
		{"line comment at the end of the file", "a;\n// end", []string{"Comment", "AstRoot"},
			[]string{"AstRoot 1:1-2:6", "Comment 2:1-2:6"}, []string{"AstRoot 1:1-2:7", "Comment 2:1-2:7"}},
		{"variable after a comment", "var a,\n  // b\n  b;", []string{"VariableInitializer"},
			[]string{"VariableInitializer 1:5-1:6", "VariableInitializer 2:3-2:7"}, []string{"VariableInitializer 1:5-1:6", "VariableInitializer 3:3-3:4"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectNodes(t, c.source, true, c.rhino, c.kinds...)
			expectNodes(t, c.source, false, c.port, c.kinds...)
		})
	}
}

// Rhino does not give an arrow function a parent scope, does not define
// the catch parameter and does not define the names of a destructuring
// declaration, so such names are global for it (upstream bugs).
func TestParse_resolves_names_where_rhino_does_not(t *testing.T) {
	source := `function f(o) {
	var g = (x) => { var y; y = x; };
	try {} catch (e) { e = 1; }
	var { p } = o;
	p = 2;
}`
	names := []string{"1:10-1:11 f", "1:12-1:13 o", "2:6-2:7 g", "2:11-2:12 x", "2:23-2:24 y", "2:26-2:27 y", "2:30-2:31 x",
		"3:16-3:17 e", "3:21-3:22 e", "4:8-4:9 p", "4:8-4:9 p", "4:14-4:15 o", "5:2-5:3 p"}
	rhinoLocal := []bool{false, true, true, false, false, false, false, false, false, false, false, true, false}
	var rhino, port []string
	for i, n := range names {
		rhino = append(rhino, fmt.Sprintf("Name %s local=%t", n, rhinoLocal[i]))
		port = append(port, fmt.Sprintf("Name %s local=%t", n, i != 0))
	}
	expectNodes(t, source, true, rhino, "Name")
	expectNodes(t, source, false, port, "Name")
}

// Rhino 1.7.15 parses none of these constructs; the port maps each to the
// nearest Rhino node (PORT_NOTES.md, "Modern syntax").
func TestParse_maps_modern_syntax_to_rhino_nodes(t *testing.T) {
	cases := []struct {
		name, source string
		kinds        []string
		want         []string
	}{
		{"class", "class A extends B {\n  @api x = 1;\n  static #y;\n  m(a) { return a; }\n  get g() { return 1; }\n  static { init(); }\n}",
			[]string{"FunctionNode", "Block", "ObjectProperty", "ExpressionStatement", "Name"},
			[]string{"FunctionNode 1:1-7:2", "Name 1:7-1:8 A local=false", "Name 1:17-1:18 B local=false", "Block 1:19-7:2",
				"ExpressionStatement 2:4-2:7", "Name 2:4-2:7 api local=false", "ObjectProperty 2:8-2:14", "Name 2:8-2:9 x local=false",
				"ObjectProperty 3:3-3:13", "Name 3:10-3:12 #y local=false",
				"FunctionNode 4:3-4:21", "Name 4:3-4:4 m local=false", "Name 4:5-4:6 a local=true", "Block 4:8-4:21", "Name 4:17-4:18 a local=true",
				"FunctionNode 5:3-5:24", "Name 5:7-5:8 g local=false", "Block 5:11-5:24",
				"FunctionNode 6:3-6:21", "Block 6:10-6:21", "ExpressionStatement 6:12-6:19", "Name 6:12-6:16 init local=false"}},
		{"module", "import a, { b as c } from 'm';\nimport 'side';\nexport const d = 1;\nexport { d as e };\nexport default function f() {}\nd = a;",
			[]string{"VariableDeclaration", "VariableInitializer", "FunctionNode", "Name"},
			[]string{"VariableDeclaration 1:1-1:31", "VariableInitializer 1:8-1:9", "Name 1:8-1:9 a local=true",
				"VariableInitializer 1:18-1:19", "Name 1:18-1:19 c local=true", "VariableDeclaration 2:1-2:15",
				"VariableDeclaration 3:8-3:20", "VariableInitializer 3:14-3:19", "Name 3:14-3:15 d local=true",
				"FunctionNode 5:16-5:31", "Name 5:25-5:26 f local=true", "Name 6:1-6:2 d local=true", "Name 6:5-6:6 a local=true"}},
		{"spread, rest, await and optional chaining", "async function f(...r) { const x = [...r, { ...o }]; await a?.b?.(x); }",
			[]string{"UnaryExpression", "ObjectProperty", "PropertyGet", "FunctionCall", "FunctionNode"},
			[]string{"FunctionNode 1:1-1:72", "UnaryExpression 1:37-1:41", "ObjectProperty 1:45-1:49", "UnaryExpression 1:45-1:49",
				"UnaryExpression 1:54-1:69", "FunctionCall 1:60-1:69", "PropertyGet 1:60-1:64"}},
		{"default parameters and nullish coalescing", "function f(a = 1, { b } = {}) { return a ?? b; }",
			[]string{"Assignment", "InfixExpression"},
			[]string{"Assignment 1:12-1:17", "Assignment 1:19-1:29", "InfixExpression 1:40-1:46"}},
		{"jsx", "x = <a href={u}>t {v}</a>;", []string{"XmlLiteral", "XmlString", "XmlExpression"},
			[]string{"XmlLiteral 1:5-1:26", "XmlString 1:5-1:13", "XmlExpression 1:13-1:16", "XmlString 1:16-1:19",
				"XmlExpression 1:19-1:22", "XmlString 1:22-1:26"}},
		{"for of with const", "for (const x of y) { x; }", []string{"ForInLoop", "VariableDeclaration"},
			[]string{"ForInLoop 1:1-1:26", "VariableDeclaration 1:6-1:13"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectNodes(t, c.source, false, c.want, c.kinds...)
		})
	}
}

// The names a module defines at its top level are not global; those of a
// script are, as in Rhino.
func TestParse_makes_the_top_level_names_of_a_module_local(t *testing.T) {
	expectNodes(t, "var a = 1;\na = 2;", false, []string{"Name 1:5-1:6 a local=false", "Name 2:1-2:2 a local=false"}, "Name")
	expectNodes(t, "export var a = 1;\na = 2;", false, []string{"Name 1:12-1:13 a local=true", "Name 2:1-2:2 a local=true"}, "Name")
}

func TestParse_reports_skyfires_syntax_error(t *testing.T) {
	_, err := Parse("var = 1;", Options{})
	var pe *ParseError
	if !errors.As(err, &pe) || err.Error() != `SyntaxError at line 1, column 5: Expected identifier but found "="` {
		t.Errorf("err = %v", err)
	}
	// A script that is not a valid module is parsed as a script.
	if _, err := Parse("with (a) { b; }", Options{}); err != nil {
		t.Errorf("err = %v", err)
	}
}

// Rhino measures a Name by its identifier and writes the radix prefix of a
// number in lower case; NormalizedImage and Inaccurate follow
// ASTNumberLiteral, but convert any value (PMD's Integer.parseInt fails
// for a hexadecimal value above 2^31-1, an upstream bug).
func TestParse_gives_number_literals_pmds_attributes(t *testing.T) {
	tree, err := Parse("x = [0X1F, 1_000, 0x1FFFFFFFF, 9007199254740993, 1e400, .5];", Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	tree.Root.Descendants(func(n *Node) {
		if n.Kind == "NumberLiteral" {
			norm, inaccurate := n.numberInfo()
			got = append(got, fmt.Sprintf("%s %s %t", n.Value, norm, inaccurate))
		}
	})
	want := []string{"0x1F 31.0 false", "1_000 1000.0 false", "0x1FFFFFFFF 8589934591.0 false",
		"9007199254740993 9007199254740993.0 true", "1e400 1E400 true", ".5 .5 false"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// ConsistentReturn looks at the returns of each function, not those of
// nested functions.
func TestConsistentReturn_reports_functions_that_mix_returns(t *testing.T) {
	tree, err := Parse("function a(x) { if (x) return 1; return; }\nfunction b() { return 1; function c() { return; } }\nvar d = () => 1;", Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := ConsistentReturn(tree.Root)
	if len(got) != 1 || got[0].BeginLine != 1 {
		t.Errorf("got %v", got)
	}
}

// TestTreeDump_writes_pmds_xml_dump compares the XML dump of
// testdata/ast/Literals.js, built with RhinoQuirks, with PMD's
// (Literals.pmd.xml, written by PMD's XmlTreeRenderer through
// code-analyzer's PmdAstDumper with the language id "ecmascript").
func TestTreeDump_writes_pmds_xml_dump(t *testing.T) {
	data, err := os.ReadFile("testdata/ast/Literals.js")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/ast/Literals.pmd.xml")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Parse(string(data), Options{RhinoQuirks: true})
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	if err := treedump.WriteXML(&got, TreeDump(tree.Root), treedump.XMLOptions{}); err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("dump differs:\n%s", firstDifference(got.String(), string(want)))
	}
}

// The JSDoc comment pending when Rhino's parser creates a function goes to
// the function; the port applies the same rule to the syntax Rhino does
// not parse, such as class methods.
func TestParse_gives_class_methods_their_jsdoc(t *testing.T) {
	tree, err := Parse("class A {\n\t/** m */\n\tm(/** p */ p) { return p; }\n\t/** f */\n\tf = 1;\n}\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	tree.Root.Descendants(func(n *Node) {
		if n.hasJsDoc {
			got = append(got, n.Kind+" "+n.JsDoc)
		}
	})
	want := []string{"FunctionNode /** m */", "Name /** p */"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The parentheses around the only parameter of a function are those of
// the parameter list, also for a destructuring pattern: Rhino's
// arrowFunction unwraps the ParenthesizedExpression it parsed.
func TestParse_leaves_the_parentheses_of_a_destructured_parameter_out(t *testing.T) {
	tree, err := Parse("f(({a}) => a);\nf(([b]) => b);\nfunction g({c}) {}\nf(({d})[0]);\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	tree.Root.Descendants(func(n *Node) {
		if n.Kind == "ParenthesizedExpression" {
			got = append(got, n.BeginLine)
		}
	})
	if len(got) != 1 || got[0] != 4 {
		t.Errorf("ParenthesizedExpression on lines %v, want [4]", got)
	}
}
