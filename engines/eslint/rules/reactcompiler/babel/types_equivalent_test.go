package babel

import (
	"encoding/json"
	"os"
	"testing"
)

func TestIsNodesEquivalent_compares_nodes_as_babel_types_does(t *testing.T) {
	data, err := os.ReadFile("testdata/types/equivalent.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Sources []string          `json:"sources"`
		Nodes   []json.RawMessage `json:"nodes"`
		Results [][]bool          `json:"results"`
		Extra   []struct {
			A      json.RawMessage `json:"a"`
			B      json.RawMessage `json:"b"`
			Result bool            `json:"result"`
		} `json:"extra"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for i := range file.Nodes {
		for j := range file.Nodes {
			// Each comparison gets new objects, as in the recorder.
			a, b := parseValue(t, file.Nodes[i]), parseValue(t, file.Nodes[j])
			if got := IsNodesEquivalent(a, b); got != file.Results[i][j] {
				t.Errorf("isNodesEquivalent(%s, %s) = %v, want %v", file.Sources[i], file.Sources[j], got, file.Results[i][j])
			}
		}
	}
	for _, c := range file.Extra {
		a, b := parseValue(t, c.A), parseValue(t, c.B)
		if got := IsNodesEquivalent(a, b); got != c.Result {
			t.Errorf("isNodesEquivalent(%s, %s) = %v, want %v", c.A, c.B, got, c.Result)
		}
	}
}

func TestIsNodesEquivalent_tells_a_missing_field_from_a_null_one(t *testing.T) {
	a := &Node{Type: "Identifier", Props: []Prop{{"name", "a"}, {"optional", nil}}}
	b := &Node{Type: "Identifier", Props: []Prop{{"name", "a"}}}
	if IsNodesEquivalent(a, b) {
		t.Error("an Identifier with optional: null is equivalent to one without optional")
	}
	c := &Node{Type: "Identifier", Props: []Prop{{"name", "a"}}}
	if !IsNodesEquivalent(b, c) {
		t.Error("two Identifiers with the same name are not equivalent")
	}
}

// isNodesEquivalent([], []) throws a TypeError in JavaScript: both values
// are objects with an undefined type, and Object.keys(NODE_FIELDS[undefined]
// || undefined) is Object.keys(undefined). The compiler compares only
// nodes; the port answers false instead of throwing.
func TestIsNodesEquivalent_answers_false_for_two_values_that_are_not_nodes(t *testing.T) {
	if IsNodesEquivalent([]*Node{}, []*Node{}) {
		t.Error("two arrays are equivalent")
	}
	if IsNodesEquivalent(&Object{}, &Object{}) {
		t.Error("two plain objects are equivalent")
	}
}
