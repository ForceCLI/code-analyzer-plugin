package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// requireAwait ports require-await.
func requireAwait(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type scopeInfo struct {
		upper    *scopeInfo
		hasAwait bool
	}
	var info *scopeInfo
	enter := func(ast.Node) { info = &scopeInfo{upper: info} }
	exit := func(node ast.Node) {
		async, generator := astutils.FunctionFlags(node)
		if !generator && async && !info.hasAwait && !astutils.IsEmptyFunction(node) {
			var withAsync ast.Node = node
			switch p := node.GetParent().(type) {
			case *ast.MethodDefinition:
				if p.Value == node {
					withAsync = p
				}
			case *ast.Property:
				if p.Method && p.Value == node {
					withAsync = p
				}
			}
			asyncToken := sc.GetFirstToken(withAsync, linter.Filter(func(t *linter.Token) bool { return t.Value == "async" }))
			asyncRange := ast.Range{asyncToken.Range[0], sc.GetTokenAfter(asyncToken, linter.IncludeComments()).Range[0]}
			// Removing async before ( or [ can join the code to the
			// previous statement.
			next := sc.GetTokenAfter(asyncToken)
			addSemicolon := next.Type == "Punctuator" && (next.Value == "[" || next.Value == "(") &&
				(withAsync.Type() == "MethodDefinition" || astutils.IsStartOfExpressionStatement(withAsync)) &&
				astutils.NeedsPrecedingSemicolon(sc, withAsync)
			name := astutils.GetFunctionNameWithKind(node)
			if name != "" {
				name = strings.ToUpper(name[:1]) + name[1:]
			}
			replacement := ""
			if addSemicolon {
				replacement = ";"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(node, sc)),
				MessageID: "missingAwait",
				Data:      map[string]any{"name": name},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "removeAsync",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(asyncRange, replacement))
					},
				}},
			})
		}
		info = info.upper
	}
	return linter.Listeners{
		"FunctionDeclaration":          enter,
		"FunctionExpression":           enter,
		"ArrowFunctionExpression":      enter,
		"FunctionDeclaration:exit":     exit,
		"FunctionExpression:exit":      exit,
		"ArrowFunctionExpression:exit": exit,
		"AwaitExpression": func(ast.Node) {
			if info != nil {
				info.hasAwait = true
			}
		},
		"ForOfStatement": func(n ast.Node) {
			if info != nil && n.(*ast.ForOfStatement).Await {
				info.hasAwait = true
			}
		},
		"VariableDeclaration": func(n ast.Node) {
			if info != nil && n.(*ast.VariableDeclaration).Kind == "await using" {
				info.hasAwait = true
			}
		},
	}
}
