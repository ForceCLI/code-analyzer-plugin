package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func hasUselessComputedKey(node ast.Node) bool {
	var key ast.Node
	computed, static := false, false
	switch n := node.(type) {
	case *ast.Property:
		key, computed = n.Key, n.Computed
	case *ast.PropertyDefinition:
		key, computed, static = n.Key, n.Computed, n.Static
	case *ast.MethodDefinition:
		key, computed, static = n.Key, n.Computed, n.Static
	}
	lit, ok := key.(*ast.Literal)
	if !computed || !ok {
		return false
	}
	var value string
	switch v := lit.Value.(type) {
	case string:
		value = v
	case float64:
		value = ""
	default:
		return false
	}
	_, isString := lit.Value.(string)
	is := func(s string) bool { return isString && value == s }
	switch node.Type() {
	case "Property":
		if node.GetParent().Type() == "ObjectExpression" {
			return !is("__proto__")
		}
		return true
	case "PropertyDefinition":
		if static {
			return !is("constructor") && !is("prototype")
		}
		return !is("constructor")
	default:
		if static {
			return !is("prototype")
		}
		return !is("constructor")
	}
}

// noUselessComputedKey ports no-useless-computed-key.
func noUselessComputedKey(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	enforceForClassMembers := optionBool(ctx.ObjectOption(0), "enforceForClassMembers", true)
	check := func(node ast.Node) {
		if !hasUselessComputedKey(node) {
			return
		}
		key := propNodeOf(node, "key").(*ast.Literal)
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "unnecessarilyComputedProperty",
			Data:      map[string]any{"property": sc.GetText(key)},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				left := sc.GetTokenBefore(key, linter.Filter(astutils.IsOpeningBracketToken))
				right := sc.GetTokenAfter(key, linter.Filter(astutils.IsClosingBracketToken))
				if sc.CommentsExistBetween(left, right) {
					return nil
				}
				before := sc.GetTokenBefore(left)
				replacement := key.Raw
				if before.Range[1] == left.Range[0] && !astutils.CanTokensBeAdjacent(astutils.TokenOf(before), astutils.TokenOf(sc.GetFirstToken(key))) {
					replacement = " " + replacement
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{left.Range[0], right.Range[1]}, replacement))
			},
		})
	}
	listeners := linter.Listeners{"Property": check}
	if enforceForClassMembers {
		listeners["MethodDefinition"] = check
		listeners["PropertyDefinition"] = check
	}
	return listeners
}

// propNodeOf returns a node property of node, or nil.
func propNodeOf(node ast.Node, name string) ast.Node {
	v, _ := node.Prop(name)
	n, _ := v.(ast.Node)
	return n
}
