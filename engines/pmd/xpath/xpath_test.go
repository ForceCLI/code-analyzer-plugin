package xpath

import (
	"regexp"
	"strings"
	"sync"
	"testing"
)

// node is a syntax tree node for the tests.
type node struct {
	kind  Kind
	name  string
	text  string
	attrs []Attribute
	kids  []*node
	line  int
}

type tree struct{}

func (tree) Children(n *node) []*node { return n.kids }
func (tree) Info(n *node) Info {
	return Info{Kind: n.kind, Name: n.name, Text: n.text, Attributes: n.attrs,
		BeginLine: n.line, BeginColumn: 1, EndLine: n.line, EndColumn: 10}
}

func el(name string, line int, attrs []Attribute, kids ...*node) *node {
	return &node{kind: Element, name: name, attrs: attrs, kids: kids, line: line}
}

func attr(name string, typ Type, value string) Attribute {
	return Attribute{Name: name, Type: typ, Value: value}
}

// testTree is
//
//	Root
//	  Block CurlyBrace=false Line=2 Image="a" Null=(null) Names=[X, Y]
//	        Args=[String, Map<String, Integer>]
//	    "text" <!--comment-->
//	  Block CurlyBrace=true Line=3 Image="b" Names=[] Ratio=0.5
func testTree() *node {
	return el("Root", 1, nil,
		el("Block", 2, []Attribute{
			attr("CurlyBrace", Boolean, "false"),
			attr("Line", Integer, "2"),
			attr("Image", String, "a"),
			attr("Null", Untyped, ""),
			{Name: "Names", Type: List, Value: "[X, Y]", Items: []string{"X", "Y"}},
			{Name: "Args", Type: List, Value: "[String, Map<String, Integer>]",
				Items: []string{"String", "Map<String, Integer>"}},
		},
			&node{kind: Text, text: "text", line: 2},
			&node{kind: Comment, text: "comment", line: 2},
		),
		el("Block", 3, []Attribute{
			attr("CurlyBrace", Boolean, "true"),
			attr("Line", Integer, "3"),
			attr("Image", String, "b"),
			{Name: "Names", Type: List, Value: "[]"},
			attr("Ratio", Double, "0.5"),
		}),
	)
}

func strs(t *testing.T, d *Document[*node], expr string, props map[string]any) ([]string, error) {
	t.Helper()
	q, err := Compile(expr, props)
	if err != nil {
		t.Fatalf("compile %s: %v", expr, err)
	}
	return Strings(q, d)
}

func TestTypedValues(t *testing.T) {
	d := Build[*node](tree{}, testTree(), "Foo.cls")
	cases := []struct {
		expr string
		want string
	}{
		{`//Block[@CurlyBrace = false()]/@Line`, "2"},
		{`//Block[@CurlyBrace eq true()]/@Line`, "3"},
		{`//Block[@Line > 2]/@Image`, "b"},
		{`//Block[@Line eq 2]/@Image`, "a"},
		{`sum(//Block/@Line)`, "5"},
		{`//Block[@Ratio < 1]/@Image`, "b"},
		{`data(//Block[1]/@Null) instance of xs:untypedAtomic`, "true"},
		{`//Block[@Null = '']/@Image`, "a"},
		{`count(data(//Block[1]/@Names))`, "2"},
		{`count(data(//Block[2]/@Names))`, "0"},
		{`//Block[@Names = 'Y']/@Image`, "a"},
		// A List attribute's string value is PMD's: the List's toString().
		{`string(//Block[1]/@Names)`, "[X, Y]"},
		{`count(//Block[1]/@Names)`, "1"},
		// Items containing spaces stay one item each.
		{`count(data(//Block[1]/@Args))`, "2"},
		{`//Block[@Args = 'Map<String, Integer>']/@Image`, "a"},
		{`//Block[@Args = 'Map<String,']/@Image`, ""},
		{`data(//Block[1]/@Args) instance of xs:string+`, "true"},
		{`distinct-values(//Block/@CurlyBrace)`, "false true"},
		{`string(//Block[1])`, "text"},
		{`//comment()`, "comment"},
		{`name(.)`, "Root"},
		{`pmd:fileName()`, "Foo.cls"},
		{`pmd:startLine(//Block[2])`, "3"},
		{`pmd:endColumn(//Block[2])`, "10"},
	}
	for _, c := range cases {
		got, err := strs(t, d, c.expr, nil)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
	// Comparing typed values of different types is an error, as in Saxon.
	for _, expr := range []string{
		`//Block[@CurlyBrace = 'false']`,
		`//Block[@Line = '2']`,
		`pmd:startLine(1)`,
		`$undeclared`,
	} {
		if got, err := strs(t, d, expr, nil); err == nil {
			t.Errorf("%s = %q, want an error", expr, got)
		}
	}
}

func TestProperties(t *testing.T) {
	d := Build[*node](tree{}, testTree(), "Foo.cls")
	props := map[string]any{
		"strict":  true,
		"max":     2,
		"regex":   regexp.MustCompile(`^[ab]$`),
		"names":   []string{"a", "c"},
		"nothing": nil,
		"ratio":   0.5,
	}
	cases := []struct {
		expr string
		want string
	}{
		{`//Block[$strict and @Line <= $max]/@Image`, "a"},
		{`//Block[matches(@Image, $regex)]/@Line`, "2 3"},
		{`//Block[@Image = $names]/@Line`, "2"},
		{`count($names)`, "2"},
		{`$nothing instance of xs:untypedAtomic`, "true"},
		{`//Block[@Ratio = $ratio]/@Image`, "b"},
	}
	for _, c := range cases {
		got, err := strs(t, d, c.expr, props)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
	if _, err := Compile(`$x`, map[string]any{"x": struct{}{}}); err == nil {
		t.Error("unsupported property type accepted")
	}
}

func TestXPath31(t *testing.T) {
	d := Build[*node](tree{}, testTree(), "Foo.cls")
	cases := []struct {
		expr string
		want string
	}{
		{`if (//Block[2]) then 'y' else 'n'`, "y"},
		{`for $b in //Block return $b/@Line + 1`, "3 4"},
		{`let $b := //Block return count($b)`, "2"},
		{`some $b in //Block satisfies data($b/@CurlyBrace)`, "true"},
		{`every $b in //Block satisfies data($b/@CurlyBrace)`, "false"},
		{`'a' || 'b'`, "ab"},
		{`//Block ! string(@Image)`, "a b"},
		{`//Block => count()`, "2"},
		{`xs:integer('5') + 1`, "6"},
		{`exists(//Block) and empty(//Missing)`, "true"},
		{`lower-case(//Block[1]/@Image) = ('x', 'a')`, "true"},
		{`map { 'k': 1 }?k`, "1"},
		{`array { 1, 2 }(2)`, "2"},
		{`string-join(tokenize('a,b', ','), '+')`, "a+b"},
		{`replace('abc', 'b', '$0$0')`, "abbc"},
		{`matches('aa', '^(a)\1$')`, "true"},
		// A backreference to a group of variable width, as Saxon evaluates it.
		{`matches('aaaa', '^(a*)\1$')`, "true"},
		{`matches('aaa', '^(a*)\1$')`, "false"},
		{`math:pi() > 3`, "true"},
	}
	for _, c := range cases {
		got, err := strs(t, d, c.expr, nil)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
	// XPath regular expressions do not have Java's inline flags.
	if _, err := strs(t, d, `matches('A', '(?i)a')`, nil); err == nil {
		t.Error("(?i) accepted")
	}
}

func TestSelect(t *testing.T) {
	root := testTree()
	d := Build[*node](tree{}, root, "Foo.cls")
	blocks := root.kids
	cases := []struct {
		expr string
		want []*node
	}{
		// Duplicates are removed and the result is in document order.
		{`(//Block[2], //Block, //Block[1])`, blocks},
		{`//Block[2] | //Block[1]`, blocks},
		// The document node stands for the root node.
		{`/`, []*node{root}},
		{`.`, []*node{root}},
		{`//text()`, []*node{blocks[0].kids[0]}},
		{`//Missing`, nil},
	}
	for _, c := range cases {
		q, err := Compile(c.expr, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Select(q, d)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %d nodes, want %d", c.expr, len(got), len(c.want))
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: node %d is %s, want %s", c.expr, i, got[i].name, c.want[i].name)
			}
		}
	}
	for _, expr := range []string{`//Block/@Line`, `1`, `//Block/string(@Image)`} {
		q, err := Compile(expr, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Select(q, d); err == nil {
			t.Errorf("%s: no error for a non-node result", expr)
		}
	}
}

func TestConcurrentSelect(t *testing.T) {
	d := Build[*node](tree{}, testTree(), "Foo.cls")
	q, err := Compile(`//Block[@CurlyBrace = $curly and matches(@Image, '^[a-z]$')]`, map[string]any{"curly": false})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				got, err := Select(q, d)
				if err != nil || len(got) != 1 || got[0].line != 2 {
					t.Errorf("Select = %v, %v", got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
