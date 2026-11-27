package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isSingleSuperCall(body []ast.Node) bool {
	if len(body) != 1 {
		return false
	}
	es, ok := body[0].(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	call, ok := es.Expression.(*ast.CallExpression)
	return ok && call.Callee.Type() == "Super"
}

func isValidIdentifierPair(param, arg ast.Node) bool {
	p, ok1 := param.(*ast.Identifier)
	a, ok2 := arg.(*ast.Identifier)
	return ok1 && ok2 && p.Name == a.Name
}

func isValidPair(param, arg ast.Node) bool {
	if isValidIdentifierPair(param, arg) {
		return true
	}
	rest, ok1 := param.(*ast.RestElement)
	spread, ok2 := arg.(*ast.SpreadElement)
	return ok1 && ok2 && isValidIdentifierPair(rest.Argument, spread.Argument)
}

func isRedundantSuperCall(body []ast.Node, params []ast.Node) bool {
	if !isSingleSuperCall(body) {
		return false
	}
	for _, p := range params {
		if t := p.Type(); t != "Identifier" && t != "RestElement" {
			return false
		}
	}
	args := body[0].(*ast.ExpressionStatement).Expression.(*ast.CallExpression).Arguments
	if len(args) == 1 {
		if s, ok := args[0].(*ast.SpreadElement); ok && astutils.IsSpecificID(s.Argument, "arguments") {
			return true
		}
	}
	if len(params) != len(args) {
		return false
	}
	for i := range params {
		if !isValidPair(params[i], args[i]) {
			return false
		}
	}
	return true
}

// noUselessConstructor ports no-useless-constructor.
func noUselessConstructor(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"MethodDefinition": func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			fn, ok := node.Value.(*ast.FunctionExpression)
			if node.Kind != "constructor" || !ok {
				return
			}
			for _, p := range fn.Params {
				if p.Type() == "TSParameterProperty" {
					return
				}
				if v, _ := p.Prop("decorators"); v != nil {
					if list, ok := v.([]ast.Node); ok && len(list) > 0 {
						return
					}
				}
			}
			superClass := propNodeOf(node.GetParent().GetParent(), "superClass")
			switch node.Accessibility {
			case "protected", "private":
				return
			case "public":
				if superClass != nil {
					return
				}
			}
			body, ok := fn.Body.(*ast.BlockStatement)
			if !ok {
				return
			}
			useless := len(body.Body) == 0
			if superClass != nil {
				useless = isRedundantSuperCall(body.Body, fn.Params)
			}
			if !useless {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "noUselessConstructor",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "removeConstructor",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						next := sc.GetTokenAfter(node)
						text := ""
						if next.Type == "Punctuator" && next.Value == "[" && astutils.NeedsPrecedingSemicolon(sc, node) {
							text = ";"
						}
						return linter.Fixes(f.ReplaceText(node, text))
					},
				}},
			})
		},
	}
}

var accessorOrMethodKind = regexp.MustCompile(`(?i)(?:g|s)etters|methods$`)

// emptyFunctionKind returns the kind of a function for no-empty-function's
// allow option.
func emptyFunctionKind(node ast.Node) string {
	if node.Type() == "ArrowFunctionExpression" {
		return "arrowFunctions"
	}
	kind := "functions"
	switch p := node.GetParent().(type) {
	case *ast.Property:
		switch p.Kind {
		case "get":
			return "getters"
		case "set":
			return "setters"
		}
		if p.Method {
			kind = "methods"
		}
	case *ast.MethodDefinition:
		switch p.Kind {
		case "get":
			return "getters"
		case "set":
			return "setters"
		case "constructor":
			return "constructors"
		}
		kind = "methods"
	}
	async, generator := astutils.FunctionFlags(node)
	switch {
	case generator:
		return "generator" + strings.ToUpper(kind[:1]) + kind[1:]
	case async:
		return "async" + strings.ToUpper(kind[:1]) + kind[1:]
	}
	return kind
}

// noEmptyFunction ports no-empty-function.
func noEmptyFunction(ctx *linter.RuleContext) linter.Listeners {
	allow := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	sc := ctx.SourceCode
	isAllowed := func(node ast.Node) bool {
		kind := emptyFunctionKind(node)
		if allow[kind] {
			return true
		}
		accessibility, _ := node.GetParent().Prop("accessibility")
		if kind == "constructors" {
			if (accessibility == "private" && allow["privateConstructors"]) || (accessibility == "protected" && allow["protectedConstructors"]) {
				return true
			}
			for _, p := range astutils.FunctionParams(node) {
				if p.Type() == "TSParameterProperty" {
					return true
				}
			}
		}
		if accessorOrMethodKind.MatchString(kind) {
			if v, _ := node.GetParent().Prop("decorators"); v != nil {
				if list, ok := v.([]ast.Node); ok && len(list) > 0 && allow["decoratedFunctions"] {
					return true
				}
			}
			if override, _ := node.GetParent().Prop("override"); override == true && allow["overrideMethods"] {
				return true
			}
		}
		return false
	}
	report := func(node ast.Node) {
		name := astutils.GetFunctionNameWithKind(node)
		body := astutils.FunctionBody(node)
		innerComments := sc.GetTokens(body, linter.IncludeComments(), linter.Filter(astutils.IsCommentToken))
		block, ok := body.(*ast.BlockStatement)
		if isAllowed(node) || !ok || len(block.Body) != 0 || len(innerComments) != 0 {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(body.GetLoc()),
			MessageID: "unexpected",
			Data:      map[string]any{"name": name},
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestComment",
				Data:      map[string]any{"name": name},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					r := body.GetRange()
					return linter.Fixes(f.ReplaceTextRange(ast.Range{r[0] + 1, r[1] - 1}, " /* empty */ "))
				},
			}},
		})
	}
	return linter.Listeners{"ArrowFunctionExpression": report, "FunctionDeclaration": report, "FunctionExpression": report}
}

// noEmptyStaticBlock ports no-empty-static-block.
func noEmptyStaticBlock(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"StaticBlock": func(n ast.Node) {
			node := n.(*ast.StaticBlock)
			if len(node.Body) != 0 {
				return
			}
			opening := sc.GetFirstToken(node, linter.Skip(1))
			closing := sc.GetLastToken(node)
			if len(sc.GetCommentsBefore(closing)) != 0 {
				return
			}
			end := closing.Loc.End
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: opening.Loc.Start, End: &end},
				MessageID: "unexpected",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestComment",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{opening.Range[1], closing.Range[0]}, " /* empty */ "))
					},
				}},
			})
		},
	}
}
