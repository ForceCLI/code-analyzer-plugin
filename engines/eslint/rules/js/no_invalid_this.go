package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noInvalidThis ports no-invalid-this.
func noInvalidThis(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	capIsConstructor := jsTruthy(optionProperty(ctx.ObjectOption(0), "capIsConstructor"))
	type frame struct {
		init, valid bool
		node        ast.Node
	}
	var stack []*frame
	// Whether this is valid in a function is computed when the function
	// first uses this.
	current := func() *frame {
		f := stack[len(stack)-1]
		if !f.init {
			f.init = true
			f.valid = !astutils.IsDefaultThisBinding(f.node, sc, capIsConstructor)
		}
		return f
	}
	hasLexicalThis := func(cp *codepath.CodePath, node ast.Node) bool {
		return cp.Origin == codepath.OriginFunction && node.Type() == "ArrowFunctionExpression"
	}
	return linter.Listeners{
		"onCodePathStart": func(cp *codepath.CodePath, node ast.Node) {
			if hasLexicalThis(cp, node) {
				return
			}
			if cp.Origin == codepath.OriginProgram {
				s := sc.GetScope(node)
				features, _ := ctx.ParserOptions["ecmaFeatures"].(map[string]any)
				globalReturn := jsTruthy(optionProperty(features, "globalReturn"))
				isModule := node.(*ast.Program).SourceType == "module"
				strictGlobalReturn := globalReturn && len(s.ChildScopes) > 0 && s.ChildScopes[0].IsStrict
				stack = append(stack, &frame{init: true, node: node, valid: !(isModule || strictGlobalReturn)})
				return
			}
			// this of a function outside strict mode is the global object,
			// which is valid.
			stack = append(stack, &frame{init: !sc.GetScope(node).IsStrict, node: node, valid: true})
		},
		"onCodePathEnd": func(cp *codepath.CodePath, node ast.Node) {
			if hasLexicalThis(cp, node) {
				return
			}
			stack = stack[:len(stack)-1]
		},
		"AccessorProperty > *.value": func(node ast.Node) {
			stack = append(stack, &frame{init: true, node: node, valid: true})
		},
		"AccessorProperty:exit": func(ast.Node) { stack = stack[:len(stack)-1] },
		"ThisExpression": func(node ast.Node) {
			if ap, ok := node.GetParent().(*ast.AccessorProperty); ok && ap.Value == node {
				return
			}
			if len(stack) == 0 {
				return
			}
			if f := current(); !f.valid {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedThis"})
			}
		},
	}
}
