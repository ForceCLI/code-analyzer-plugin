package babel

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type walkEntry struct {
	node, parent, grandparent *Node
}

// walkInstalled lists the nodes below root in the order in which a walk by
// the VISITOR_KEYS of Installed visits them, as the recorder numbers them.
func walkInstalled(root *Node) []walkEntry {
	var order []walkEntry
	var walk func(node, parent, grandparent *Node)
	walk = func(node, parent, grandparent *Node) {
		order = append(order, walkEntry{node, parent, grandparent})
		for _, key := range Installed.VisitorKeys(node.Type) {
			switch v := prop(node, key).(type) {
			case []*Node:
				for _, c := range v {
					if c != nil {
						walk(c, node, parent)
					}
				}
			case *Node:
				if v != nil {
					walk(v, node, parent)
				}
			}
		}
	}
	walk(root, nil, nil)
	return order
}

func TestHelpers_classify_identifiers_as_babel_types_does(t *testing.T) {
	data, err := os.ReadFile("testdata/types/helpers.json")
	if err != nil {
		t.Fatal(err)
	}
	var programs []struct {
		Code  string          `json:"code"`
		AST   json.RawMessage `json:"ast"`
		Nodes []struct {
			Type                    string          `json:"type"`
			Referenced              *bool           `json:"referenced"`
			Binding                 *bool           `json:"binding"`
			Scope                   *bool           `json:"scope"`
			BindingIdentifiers      orderedIndexMap `json:"bindingIdentifiers"`
			OuterBindingIdentifiers orderedIndexMap `json:"outerBindingIdentifiers"`
			NewBindingIdentifiers   orderedIndexMap `json:"newBindingIdentifiers"`
			BlockScoped             bool            `json:"blockScoped"`
			Let                     bool            `json:"let"`
			Var                     bool            `json:"var"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(data, &programs); err != nil {
		t.Fatal(err)
	}
	for _, p := range programs {
		root := parseValue(t, p.AST).(*Node)
		order := walkInstalled(root)
		if len(order) != len(p.Nodes) {
			t.Fatalf("%s: %d nodes, want %d", p.Code, len(order), len(p.Nodes))
		}
		index := map[*Node]int{}
		for i, e := range order {
			index[e.node] = i
		}
		ids := func(b *BindingIdentifiers) orderedIndexMap {
			var m orderedIndexMap
			for _, name := range b.Names {
				var list []int
				for _, id := range b.Ids[name] {
					i, ok := index[id]
					if !ok {
						i = -1
					}
					list = append(list, i)
				}
				m = append(m, indexEntry{name, list})
			}
			return m
		}
		for i, e := range order {
			want := p.Nodes[i]
			at := func(what string) string { return p.Code + ": node " + e.node.Type + " #" + itoa(i) + " " + what }
			if e.parent != nil {
				if got := IsReferenced(e.node, e.parent, e.grandparent); got != *want.Referenced {
					t.Errorf("%s = %v", at("isReferenced"), got)
				}
				if got := Installed.IsBinding(e.node, e.parent, e.grandparent); got != *want.Binding {
					t.Errorf("%s = %v", at("isBinding"), got)
				}
				if got := Installed.IsScope(e.node, e.parent); got != *want.Scope {
					t.Errorf("%s = %v", at("isScope"), got)
				}
			}
			if got := ids(Installed.GetBindingIdentifiers(e.node, false, false)); !reflect.DeepEqual(got, want.BindingIdentifiers) {
				t.Errorf("%s = %v, want %v", at("getBindingIdentifiers"), got, want.BindingIdentifiers)
			}
			outer := Installed.GetBindingIdentifiers(e.node, true, false)
			if got := lastOnly(ids(outer)); !reflect.DeepEqual(got, want.OuterBindingIdentifiers) {
				t.Errorf("%s = %v, want %v", at("getOuterBindingIdentifiers"), got, want.OuterBindingIdentifiers)
			}
			newIds := Installed.GetBindingIdentifiers(e.node, false, true)
			if got := lastOnly(ids(newIds)); !reflect.DeepEqual(got, want.NewBindingIdentifiers) {
				t.Errorf("%s = %v, want %v", at("getBindingIdentifiers(newBindingsOnly)"), got, want.NewBindingIdentifiers)
			}
			if got := Installed.IsBlockScoped(e.node); got != want.BlockScoped {
				t.Errorf("%s = %v", at("isBlockScoped"), got)
			}
			if got := Installed.IsLet(e.node); got != want.Let {
				t.Errorf("%s = %v", at("isLet"), got)
			}
			if got := Installed.IsVar(e.node); got != want.Var {
				t.Errorf("%s = %v", at("isVar"), got)
			}
		}
	}
}

type indexEntry struct {
	name string
	ids  []int
}

// orderedIndexMap is a JSON object of names to lists of node indices, in
// key order.
type orderedIndexMap []indexEntry

func (m *orderedIndexMap) UnmarshalJSON(data []byte) error {
	v, err := ParseJSON(string(data))
	if err != nil {
		return err
	}
	*m = nil
	for _, p := range v.(*Object).Props {
		var ids []int
		switch list := p.Value.(type) {
		case []any:
			for _, x := range list {
				ids = append(ids, int(x.(float64)))
			}
		}
		*m = append(*m, indexEntry{p.Key, ids})
	}
	return nil
}

// lastOnly keeps the last identifier of each name, as getBindingIdentifiers
// without duplicates does.
func lastOnly(m orderedIndexMap) orderedIndexMap {
	var out orderedIndexMap
	for _, e := range m {
		out = append(out, indexEntry{e.name, e.ids[len(e.ids)-1:]})
	}
	return out
}

func itoa(i int) string {
	return NumberToString(float64(i))
}
