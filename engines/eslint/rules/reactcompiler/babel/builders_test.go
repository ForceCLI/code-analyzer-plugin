package babel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// decodeMarkers turns the markers of record-babel-types-cases.js
// ({"$undefined": true}, {"$number": "NaN"}) back into values.
func decodeMarkers(v any) any {
	switch v := v.(type) {
	case *Object:
		if len(v.Props) == 1 {
			switch v.Props[0].Key {
			case "$undefined":
				return Undefined
			case "$number":
				switch v.Props[0].Value {
				case "NaN":
					return nan()
				case "Infinity":
					return inf(1)
				case "-Infinity":
					return inf(-1)
				}
			}
		}
		for i := range v.Props {
			v.Props[i].Value = decodeMarkers(v.Props[i].Value)
		}
	case *Node:
		if v != nil {
			for i := range v.Props {
				v.Props[i].Value = decodeMarkers(v.Props[i].Value)
			}
		}
	case []any:
		for i := range v {
			v[i] = decodeMarkers(v[i])
		}
	case []*Node:
		for _, n := range v {
			decodeMarkers(n)
		}
	}
	return v
}

func nan() float64 {
	zero := 0.0
	return zero / zero
}

func inf(sign int) float64 {
	zero := 0.0
	return float64(sign) / zero
}

// parseValue reads a JSON value of the recordings with ParseJSON.
func parseValue(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	v, err := ParseJSON(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return decodeMarkers(v)
}

func tablesNamed(name string) *Types {
	if name == "Installed" {
		return Installed
	}
	return Bundled
}

type recordedError struct {
	Class   string `json:"class"`
	Message string `json:"message"`
}

func checkOutcome(t *testing.T, what string, node *Node, err error, wantErr *recordedError, wantJSON, wantSHA *string) {
	t.Helper()
	if wantErr != nil {
		te, ok := err.(*TypeError)
		if !ok {
			t.Errorf("%s: got %v (%v), want %s: %s", what, err, node != nil, wantErr.Class, wantErr.Message)
			return
		}
		if te.Class != wantErr.Class || te.Message != wantErr.Message {
			t.Errorf("%s:\n got  %s: %s\n want %s: %s", what, te.Class, te.Message, wantErr.Class, wantErr.Message)
		}
		return
	}
	if err != nil {
		t.Errorf("%s: unexpected error %v", what, err)
		return
	}
	got := JSON(node, false)
	if wantJSON != nil && got != *wantJSON {
		t.Errorf("%s:\n got  %s\n want %s", what, got, *wantJSON)
	}
	if wantSHA != nil {
		sum := sha256.Sum256([]byte(got))
		if hex.EncodeToString(sum[:]) != *wantSHA {
			t.Errorf("%s: the node differs from the recorded one: %s", what, truncated(node))
		}
	}
}

func TestBuild_gives_the_nodes_and_errors_of_the_babel_types_builders(t *testing.T) {
	data, err := os.ReadFile("testdata/types/builders.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Pools            map[string][]json.RawMessage `json:"pools"`
		TemplateElements []struct {
			Table string          `json:"table"`
			Raw   json.RawMessage `json:"raw"`
			JSON  *string         `json:"json"`
			Error *recordedError  `json:"error"`
		} `json:"templateElements"`
		Cases []struct {
			Table   string         `json:"table"`
			Builder string         `json:"builder"`
			Args    []int          `json:"args"`
			JSON    *string        `json:"json"`
			SHA256  *string        `json:"sha256"`
			Error   *recordedError `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		pool := file.Pools[c.Table]
		args := make([]any, len(c.Args))
		for i, a := range c.Args {
			// A fresh copy of each argument, as the recorder passes.
			args[i] = parseValue(t, pool[a])
		}
		node, err := tablesNamed(c.Table).Build(c.Builder, args...)
		checkOutcome(t, fmt.Sprintf("%s %s%v", c.Table, c.Builder, c.Args), node, err, c.Error, c.JSON, c.SHA256)
	}
	for _, c := range file.TemplateElements {
		raw := parseValue(t, c.Raw)
		node, err := tablesNamed(c.Table).Build("TemplateElement", NewObject("raw", raw))
		checkOutcome(t, fmt.Sprintf("%s templateElement({raw: %s})", c.Table, JSON(raw, false)), node, err, c.Error, c.JSON, nil)
	}
}

func TestBuild_wrappers_build_with_the_bundled_copy(t *testing.T) {
	id, err := Identifier("a")
	if err != nil || JSON(id, false) != `{"type":"Identifier","name":"a"}` {
		t.Fatalf("Identifier(a) = %s, %v", JSON(id, false), err)
	}
	m, err := MemberExpression(id, id)
	if err != nil || JSON(m, false) != `{"type":"MemberExpression","object":{"type":"Identifier","name":"a"},"property":{"type":"Identifier","name":"a"},"computed":false,"optional":null}` {
		t.Fatalf("MemberExpression = %s, %v", JSON(m, false), err)
	}
	if _, err := Identifier(1); err == nil || err.Error() != "Property name expected type of string but got number" {
		t.Fatalf("Identifier(1) error = %v", err)
	}
	for _, typ := range codegenBuilders {
		if !Bundled.HasBuilder(typ) {
			t.Errorf("the bundled copy has no builder for %s", typ)
		}
	}
}

func TestValidate_runs_the_hand_written_validators_as_babel_types_does(t *testing.T) {
	data, err := os.ReadFile("testdata/types/validate.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Pools map[string][]json.RawMessage `json:"pools"`
		Cases []struct {
			Table  string          `json:"table"`
			Node   json.RawMessage `json:"node"`
			Key    string          `json:"key"`
			Value  int             `json:"value"`
			Cooked json.RawMessage `json:"cooked"`
			Error  *recordedError  `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		node := parseValue(t, c.Node).(*Node)
		val := parseValue(t, file.Pools[c.Table][c.Value])
		what := fmt.Sprintf("%s validate(%s, %s, %s)", c.Table, string(c.Node), c.Key, string(file.Pools[c.Table][c.Value]))
		err := tablesNamed(c.Table).Validate(node, c.Key, val)
		if c.Error != nil {
			checkOutcome(t, what, nil, err, c.Error, nil, nil)
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", what, err)
			continue
		}
		var cooked any
		if o, ok := val.(*Object); ok {
			cooked, _ = o.Get("cooked")
		}
		if got := JSON(cooked, false); got != string(c.Cooked) {
			t.Errorf("%s: cooked %s, want %s", what, got, string(c.Cooked))
		}
	}
}

func TestValidate_has_every_custom_validator_of_both_copies(t *testing.T) {
	for _, tables := range []*Types{Installed, Bundled} {
		for _, name := range tables.customs {
			if !hasCustomValidator(name) {
				t.Errorf("%s: the custom validator %s is not ported", tables.name, name)
			}
		}
	}
}
