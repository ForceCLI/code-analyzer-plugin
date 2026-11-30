package typeinfo

import (
	"testing"

	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// typescript-estree converts a computed property name to the node of its
// expression and registers that node for the computed property name
// (prefer-readonly reports the name of a declaration through it).
func TestNodeMap_maps_a_computed_property_name_back_to_its_expression(t *testing.T) {
	code := "class A {\n  private [Symbol.iterator] = 7;\n  private [1] = 7;\n}\n"
	m := parseForPairing(t, map[string]string{"a.ts": code})["a.ts"]
	var keys []ast.Node
	ast.Walk(m.program, func(n ast.Node) bool {
		if p, ok := n.(*ast.PropertyDefinition); ok {
			keys = append(keys, p.Key)
		}
		return true
	}, nil)
	if len(keys) != 2 {
		t.Fatalf("%d property keys", len(keys))
	}
	for _, key := range keys {
		expression := m.esToTS[key]
		if expression == nil {
			t.Fatalf("key %s has no TypeScript node", key.Type())
		}
		name := expression.Parent
		if name.Kind != tsapi.KindComputedPropertyName {
			t.Fatalf("parent of the key's node is %v", name.Kind)
		}
		if got := m.tsToES[name]; got != key {
			t.Errorf("computed property name maps back to %v, want the key %s", got, key.Type())
		}
	}
}
