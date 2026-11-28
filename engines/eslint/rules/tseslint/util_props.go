package tseslint

import (
	"unicode/utf16"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// boolPropOK returns a node's boolean property and whether the node has the
// property, which distinguishes false from undefined.
func boolPropOK(node ast.Node, name string) (value, ok bool) {
	v, has := node.Prop(name)
	if !has {
		return false, false
	}
	b, isBool := v.(bool)
	return b, isBool
}

// stringProp returns a node's string property, or "".
func stringProp(node ast.Node, name string) string {
	if node == nil {
		return ""
	}
	v, _ := node.Prop(name)
	s, _ := v.(string)
	return s
}

// nodeProp returns a node's child node property, or nil.
func nodeProp(node ast.Node, name string) ast.Node {
	if node == nil {
		return nil
	}
	v, _ := node.Prop(name)
	n, _ := v.(ast.Node)
	return n
}

// nodesProp returns a node's list of child nodes.
func nodesProp(node ast.Node, name string) []ast.Node {
	if node == nil {
		return nil
	}
	v, _ := node.Prop(name)
	list, _ := v.([]ast.Node)
	return list
}

func utf16Units(s string) []uint16 { return utf16.Encode([]rune(s)) }

func utf16String(u []uint16) string { return string(utf16.Decode(u)) }
