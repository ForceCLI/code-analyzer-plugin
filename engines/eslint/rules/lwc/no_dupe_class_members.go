package lwc

import (
	"math/big"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noDupeClassMembers ports no-dupe-class-members, the deprecated copy of
// the core rule from before ESLint handled class fields.
//
// Upstream's getName returns the empty string for a private name, so
// private members with different names are reported as duplicates of each
// other and of a member named "". The port keeps private names apart from
// the other names and from each other; since a class cannot declare a
// private name twice, except as a getter and a setter, they give no
// reports.
func noDupeClassMembers(ctx *linter.RuleContext) linter.Listeners {
	type state struct{ init, get, set bool }
	type names map[string]*[2]state
	var stack []names
	getState := func(name string, isStatic bool) *state {
		m := stack[len(stack)-1]
		entry := m[name]
		if entry == nil {
			entry = &[2]state{}
			m[name] = entry
		}
		if isStatic {
			return &entry[1]
		}
		return &entry[0]
	}
	// key returns the map key and the reported name of a member key.
	key := func(n ast.Node) (string, string) {
		switch k := n.(type) {
		case *ast.Identifier:
			return k.Name, k.Name
		case *ast.Literal:
			name := jsvalue.ToString(literalValue(k))
			return name, name
		case *ast.PrivateIdentifier:
			return "#" + k.Name, "#" + k.Name
		}
		return "", ""
	}
	report := func(node ast.Node, name string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"name": name}})
	}
	return linter.Listeners{
		"Program":        func(ast.Node) { stack = nil },
		"ClassBody":      func(ast.Node) { stack = append(stack, names{}) },
		"ClassBody:exit": func(ast.Node) { stack = stack[:len(stack)-1] },
		"MethodDefinition": func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			if node.Computed {
				return
			}
			k, name := key(node.Key)
			s := getState(k, node.Static)
			var isDuplicate bool
			switch node.Kind {
			case "get":
				isDuplicate = s.init || s.get
				s.get = true
			case "set":
				isDuplicate = s.init || s.set
				s.set = true
			default:
				isDuplicate = s.init || s.get || s.set
				s.init = true
			}
			if isDuplicate {
				report(node, name)
			}
		},
		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if node.Computed {
				return
			}
			k, name := key(node.Key)
			s := getState(k, node.Static)
			isDuplicate := s.init || s.get || s.set
			s.init = true
			if isDuplicate {
				report(node, name)
			}
		},
	}
}

// literalValue is the value property of a Literal: a *jsvalue.RegExp for
// a regular expression and a *big.Int for a BigInt.
func literalValue(lit *ast.Literal) any {
	switch {
	case lit.Regex != nil:
		return &jsvalue.RegExp{Pattern: lit.Regex.Pattern, Flags: lit.Regex.Flags}
	case lit.Bigint != "":
		b, _ := new(big.Int).SetString(lit.Bigint, 10)
		return b
	}
	return lit.Value
}
