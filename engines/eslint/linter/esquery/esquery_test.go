package esquery

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// esqueryCase is a call recorded from esquery's tests by
// generate/extract-esquery-cases.sh.
type esqueryCase struct {
	Test     string          `json:"test"`
	Kind     string          `json:"kind"`
	Code     string          `json:"code"`
	Selector *string         `json:"selector"`
	Result   json.RawMessage `json:"result"`
	Error    *string         `json:"error"`
}

func loadCases(t *testing.T) []esqueryCase {
	data, err := os.ReadFile("testdata/esquery_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []esqueryCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// selectorJSON converts a parsed selector to the shape of esquery's
// parser output.
func selectorJSON(s *Selector) any {
	if s == nil {
		return nil
	}
	m := map[string]any{"type": s.Type}
	switch s.Type {
	case TypeWildcard, TypeIdentifier:
		m["value"] = s.Value
	case TypeField, TypeClass:
		m["name"] = s.Name
	case TypeAttribute:
		m["name"] = s.Name
		if s.Operator != "" {
			m["operator"] = s.Operator
			switch s.AttrValue.Type {
			case "literal":
				m["value"] = map[string]any{"type": "literal", "value": s.AttrValue.Literal}
			case "regexp":
				m["value"] = map[string]any{"type": "regexp", "value": map[string]any{"regexp": s.AttrValue.Source, "flags": s.AttrValue.Regexp.Flags()}}
			case "type":
				m["value"] = map[string]any{"type": "type", "value": s.AttrValue.TypeName}
			}
		}
	case TypeNthChild, TypeNthLastChild:
		m["index"] = map[string]any{"type": "literal", "value": float64(s.Index)}
	}
	if s.Selectors != nil {
		var list []any
		for _, sub := range s.Selectors {
			list = append(list, selectorJSON(sub))
		}
		m["selectors"] = list
	}
	if s.Left != nil {
		m["left"] = selectorJSON(s.Left)
	}
	if s.Right != nil {
		m["right"] = selectorJSON(s.Right)
	}
	if s.Subject {
		m["subject"] = true
	}
	return m
}

func TestParse_matches_esquery_parser_tests(t *testing.T) {
	for i, c := range loadCases(t) {
		if c.Kind != "parse" {
			continue
		}
		t.Run(strconv.Itoa(i)+" "+*c.Selector, func(t *testing.T) {
			got, err := Parse(*c.Selector)
			if c.Error != nil {
				if err == nil {
					t.Errorf("no error; esquery: %s", *c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("error %v", err)
			}
			gotJSON, _ := json.Marshal(selectorJSON(got))
			var want any
			json.Unmarshal(c.Result, &want)
			wantJSON, _ := json.Marshal(want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("\n got %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}

// paths returns the property path of every node below root, such as
// "body.0.expression", as the extraction script writes them.
func paths(root ast.Node) map[ast.Node]string {
	result := map[ast.Node]string{root: ""}
	var walk func(n ast.Node, prefix string)
	walk = func(n ast.Node, prefix string) {
		for _, key := range ast.TSESTreeVisitorKeys[n.Type()] {
			v, _ := n.Prop(key)
			switch v := v.(type) {
			case ast.Node:
				if v != nil && !jsvalue.IsNullish(v) {
					p := prefix + key
					result[v] = p
					walk(v, p+".")
				}
			case []ast.Node:
				for i, c := range v {
					if c != nil {
						p := prefix + key + "." + strconv.Itoa(i)
						result[c] = p
						walk(c, p+".")
					}
				}
			}
		}
	}
	walk(root, "")
	return result
}

func TestMatch_matches_esquery_query_tests(t *testing.T) {
	programs := map[string]*ast.Program{}
	for i, c := range loadCases(t) {
		if c.Kind != "query" || c.Selector == nil {
			continue
		}
		t.Run(strconv.Itoa(i)+" "+c.Test+" "+*c.Selector, func(t *testing.T) {
			program := programs[c.Code]
			if program == nil {
				var err error
				program, err = estree.Parse(c.Code, estree.Options{SourceType: "script", Flavor: estree.FlavorESTree})
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				programs[c.Code] = program
			}
			selector, err := Parse(*c.Selector)
			if c.Error != nil {
				if err == nil {
					t.Errorf("no error; esquery: %s", *c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse selector: %v", err)
			}
			nodePaths := paths(program)
			got := []string{}
			for _, n := range Match(program, selector, nil) {
				got = append(got, nodePaths[n])
			}
			var want []string
			json.Unmarshal(c.Result, &want)
			if want == nil {
				want = []string{}
			}
			if !slices.Equal(got, want) {
				t.Errorf("code %q\n got %q\nwant %q", c.Code, got, want)
			}
		})
	}
}
