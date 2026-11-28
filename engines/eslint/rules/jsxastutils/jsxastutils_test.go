package jsxastutils

import (
	"encoding/json"
	"math"
	"math/big"
	"os"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

type recordedCase struct {
	Code     string            `json:"code"`
	Parser   string            `json:"parser"`
	Fatal    bool              `json:"fatal"`
	Elements []recordedElement `json:"elements"`
}

type recordedElement struct {
	ElementType string                    `json:"elementType"`
	Attributes  []recordedAttribute       `json:"attributes"`
	Lookups     map[string]recordedLookup `json:"lookups"`
}

type recordedAttribute struct {
	Spread  bool            `json:"spread"`
	Name    string          `json:"name"`
	Value   json.RawMessage `json:"value"`
	Literal json.RawMessage `json:"literal"`
	String  *string         `json:"string"`
	TypeOf  string          `json:"typeOf"`
}

type recordedLookup struct {
	Found         bool            `json:"found"`
	Value         json.RawMessage `json:"value"`
	CaseSensitive bool            `json:"caseSensitive"`
	Has           bool            `json:"has"`
	HasLoose      bool            `json:"hasLoose"`
}

// serialize gives a value the form generate/extract-jsx-ast-utils-cases.js
// records.
func serialize(v any) any {
	switch x := v.(type) {
	case jsvalue.UndefinedType:
		return map[string]any{"undefined": true}
	case nil, bool, string:
		return x
	case float64:
		switch {
		case math.IsNaN(x):
			return map[string]any{"number": "NaN"}
		case math.IsInf(x, 1):
			return map[string]any{"number": "Infinity"}
		case math.IsInf(x, -1):
			return map[string]any{"number": "-Infinity"}
		case x == 0 && math.Signbit(x):
			return map[string]any{"number": "-0"}
		}
		return x
	case *big.Int:
		return map[string]any{"bigint": x.String()}
	case Builtin:
		return map[string]any{"builtin": string(x)}
	case *Function:
		return map[string]any{"function": true}
	case *jsvalue.RegExp:
		return map[string]any{"regexp": ToString(x)}
	case *Array:
		out := []any{}
		for _, e := range x.Elements {
			out = append(out, serialize(e))
		}
		return map[string]any{"array": out}
	case *Object:
		out := []any{}
		for _, k := range x.Keys() {
			out = append(out, []any{k, serialize(x.values[k])})
		}
		return map[string]any{"object": out}
	}
	return map[string]any{"unknown": true}
}

func canonical(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func roundTrip(v any) any {
	data, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(data, &out)
	return out
}

// TestValues_match_jsx_ast_utils compares elementType, propName,
// getPropValue, getLiteralPropValue, getProp and hasProp with what the
// installed jsx-ast-utils 3.3.5 gives on the snippets of its tests and of
// generate/extract-jsx-ast-utils-cases.js, parsed as .jsx and .tsx files.
func TestValues_match_jsx_ast_utils(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []recordedCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Parser+" "+c.Code, func(t *testing.T) {
			options := estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"}
			if c.Parser == "typescript" {
				options = estree.Options{JSX: true, TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"}
			}
			program, err := estree.Parse(c.Code, options)
			if c.Fatal {
				if err == nil {
					t.Errorf("upstream fails to parse; skyfire parses")
				}
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			var elements []ast.Node
			ast.Walk(program, func(n ast.Node) bool {
				switch n.(type) {
				case *ast.JSXOpeningElement, *ast.JSXOpeningFragment:
					elements = append(elements, n)
				}
				return true
			}, nil)
			if len(elements) != len(c.Elements) {
				t.Fatalf("got %d elements, want %d", len(elements), len(c.Elements))
			}
			for i, want := range c.Elements {
				el := elements[i]
				if got := ElementType(el); got != want.ElementType {
					t.Errorf("elementType = %q, want %q", got, want.ElementType)
				}
				opening, ok := el.(*ast.JSXOpeningElement)
				if !ok {
					continue
				}
				for j, wa := range want.Attributes {
					attr := opening.Attributes[j]
					if wa.Spread {
						continue
					}
					if got := PropName(attr); got != wa.Name {
						t.Errorf("propName = %q, want %q", got, wa.Name)
					}
					value := GetPropValue(attr)
					if got, w := roundTrip(serialize(value)), canonical(t, wa.Value); !reflect.DeepEqual(got, w) {
						t.Errorf("%s: getPropValue = %v, want %v", wa.Name, got, w)
					}
					if got, w := roundTrip(serialize(GetLiteralPropValue(attr))), canonical(t, wa.Literal); !reflect.DeepEqual(got, w) {
						t.Errorf("%s: getLiteralPropValue = %v, want %v", wa.Name, got, w)
					}
					if wa.String != nil && ToString(value) != *wa.String {
						t.Errorf("%s: String(getPropValue) = %q, want %q", wa.Name, ToString(value), *wa.String)
					}
					if got := TypeOf(value); got != wa.TypeOf {
						t.Errorf("%s: typeof getPropValue = %q, want %q", wa.Name, got, wa.TypeOf)
					}
				}
				for name, wl := range want.Lookups {
					prop := GetProp(opening.Attributes, name, DefaultGetPropOptions)
					if (prop != nil) != wl.Found {
						t.Errorf("getProp(%q) found = %v, want %v", name, prop != nil, wl.Found)
					}
					if prop != nil {
						if got, w := roundTrip(serialize(GetPropValue(prop))), canonical(t, wl.Value); !reflect.DeepEqual(got, w) {
							t.Errorf("getPropValue(getProp(%q)) = %v, want %v", name, got, w)
						}
					}
					if got := GetProp(opening.Attributes, name, GetPropOptions{}) != nil; got != wl.CaseSensitive {
						t.Errorf("getProp(%q, ignoreCase false) found = %v, want %v", name, got, wl.CaseSensitive)
					}
					if got := HasProp(opening.Attributes, name, DefaultHasPropOptions); got != wl.Has {
						t.Errorf("hasProp(%q) = %v, want %v", name, got, wl.Has)
					}
					if got := HasProp(opening.Attributes, name, HasPropOptions{IgnoreCase: true}); got != wl.HasLoose {
						t.Errorf("hasProp(%q, spreadStrict false) = %v, want %v", name, got, wl.HasLoose)
					}
				}
			}
		})
	}
}

func TestEventHandlers_lists_handlers_in_upstream_order(t *testing.T) {
	if len(EventHandlers) != 69 || EventHandlers[0] != "onCopy" || EventHandlers[len(EventHandlers)-1] != "onTransitionEnd" {
		t.Errorf("EventHandlers = %v", EventHandlers)
	}
}
