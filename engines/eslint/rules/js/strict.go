package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func getUseStrictDirectives(statements []ast.Node) []ast.Node {
	var directives []ast.Node
	for _, s := range statements {
		es, ok := s.(*ast.ExpressionStatement)
		if !ok {
			break
		}
		lit, ok := es.Expression.(*ast.Literal)
		if !ok || lit.Value != any("use strict") {
			break
		}
		directives = append(directives, s)
	}
	return directives
}

func isSimpleParameterList(params []ast.Node) bool {
	for _, p := range params {
		if p.Type() != "Identifier" {
			return false
		}
	}
	return true
}

// strict ports strict.
func strict(ctx *linter.RuleContext) linter.Listeners {
	ecmaFeatures, _ := ctx.ParserOptions["ecmaFeatures"].(map[string]any)
	mode, _ := ctx.Option(0).(string)
	if v, _ := ecmaFeatures["impliedStrict"].(bool); v {
		mode = "implied"
	} else if mode == "safe" {
		globalReturn, _ := ecmaFeatures["globalReturn"].(bool)
		if globalReturn || ctx.LanguageOptions.SourceType == "commonjs" {
			mode = "global"
		} else {
			mode = "function"
		}
	}
	var scopes, classScopes []bool
	shouldFix := func(errorType string) bool {
		switch errorType {
		case "multiple", "unnecessary", "module", "implied", "unnecessaryInClasses":
			return true
		}
		return false
	}
	report := func(node ast.Node, messageID string, fix bool) {
		d := linter.ReportDescriptor{Node: node, MessageID: messageID}
		if fix {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.Remove(node)) }
		}
		ctx.Report(d)
	}
	reportFrom := func(nodes []ast.Node, start int, messageID string, fix bool) {
		for i := start; i < len(nodes); i++ {
			report(nodes[i], messageID, fix)
		}
	}
	enterFunctionInFunctionMode := func(node ast.Node, directives []ast.Node) {
		params := astutils.FunctionParams(node)
		isInClass := len(classScopes) > 0
		isParentGlobal := len(scopes) == 0 && len(classScopes) == 0
		isParentStrict := len(scopes) > 0 && scopes[len(scopes)-1]
		isStrict := len(directives) > 0
		if isStrict {
			switch {
			case !isSimpleParameterList(params):
				report(directives[0], "nonSimpleParameterList", false)
			case isParentStrict:
				report(directives[0], "unnecessary", true)
			case isInClass:
				report(directives[0], "unnecessaryInClasses", true)
			}
			reportFrom(directives, 1, "multiple", true)
		} else if isParentGlobal {
			if isSimpleParameterList(params) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "function"})
			} else {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "wrap", Data: map[string]any{"name": astutils.GetFunctionNameWithKind(node)}})
			}
		}
		scopes = append(scopes, isParentStrict || isStrict)
	}
	enterFunction := func(node ast.Node) {
		var directives []ast.Node
		if block, ok := astutils.FunctionBody(node).(*ast.BlockStatement); ok {
			directives = getUseStrictDirectives(block.Body)
		}
		if mode == "function" {
			enterFunctionInFunctionMode(node, directives)
		} else if len(directives) > 0 {
			if isSimpleParameterList(astutils.FunctionParams(node)) {
				reportFrom(directives, 0, mode, shouldFix(mode))
			} else {
				report(directives[0], "nonSimpleParameterList", false)
				reportFrom(directives, 1, "multiple", true)
			}
		}
	}
	listeners := linter.Listeners{
		"Program": func(n ast.Node) {
			node := n.(*ast.Program)
			directives := getUseStrictDirectives(node.Body)
			if node.SourceType == "module" {
				mode = "module"
			}
			if mode == "global" {
				if len(node.Body) > 0 && len(directives) == 0 {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "global"})
				}
				reportFrom(directives, 1, "multiple", true)
			} else {
				reportFrom(directives, 0, mode, shouldFix(mode))
			}
		},
		"FunctionDeclaration":     enterFunction,
		"FunctionExpression":      enterFunction,
		"ArrowFunctionExpression": enterFunction,
	}
	if mode == "function" {
		exit := func(ast.Node) {
			if len(scopes) > 0 {
				scopes = scopes[:len(scopes)-1]
			}
		}
		listeners["ClassBody"] = func(ast.Node) { classScopes = append(classScopes, true) }
		listeners["ClassBody:exit"] = func(ast.Node) { classScopes = classScopes[:len(classScopes)-1] }
		listeners["FunctionDeclaration:exit"] = exit
		listeners["FunctionExpression:exit"] = exit
		listeners["ArrowFunctionExpression:exit"] = exit
	}
	return listeners
}
