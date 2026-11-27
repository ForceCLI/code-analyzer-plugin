package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noAsyncPromiseExecutor ports no-async-promise-executor.
func noAsyncPromiseExecutor(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"NewExpression[callee.name='Promise'][arguments.0.async=true]": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			token := ctx.SourceCode.GetFirstToken(node.Arguments[0], linter.Filter(func(t *linter.Token) bool { return t.Value == "async" }))
			ctx.Report(linter.ReportDescriptor{Node: token, MessageID: "async"})
		},
	}
}

// noCaseDeclarations ports no-case-declarations.
func noCaseDeclarations(ctx *linter.RuleContext) linter.Listeners {
	isLexicalDeclaration := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FunctionDeclaration, *ast.ClassDeclaration:
			return true
		case *ast.VariableDeclaration:
			return n.Kind != "var"
		}
		return false
	}
	return linter.Listeners{
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			for _, statement := range node.Consequent {
				if !isLexicalDeclaration(statement) {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      statement,
					MessageID: "unexpected",
					Suggest: []linter.SuggestionDescriptor{{
						MessageID: "addBrackets",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(
								f.InsertTextBefore(node.Consequent[0], "{ "),
								f.InsertTextAfter(node.Consequent[len(node.Consequent)-1], " }"),
							)
						},
					}},
				})
			}
		},
	}
}

// noDeleteVar ports no-delete-var.
func noDeleteVar(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"UnaryExpression": func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			if node.Operator == "delete" && node.Argument.Type() == "Identifier" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected"})
			}
		},
	}
}

// noWith ports no-with.
func noWith(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"WithStatement": func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedWith"})
		},
	}
}

var octalLiteralPattern = regexp.MustCompile(`^0\d`)

// noOctal ports no-octal.
func noOctal(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if _, ok := node.Value.(float64); ok && octalLiteralPattern.MatchString(node.Raw) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noOctal"})
			}
		},
	}
}

// noEmptyPattern ports no-empty-pattern.
func noEmptyPattern(ctx *linter.RuleContext) linter.Listeners {
	allowObjectPatternsAsParameters, _ := ctx.ObjectOption(0)["allowObjectPatternsAsParameters"].(bool)
	return linter.Listeners{
		"ObjectPattern": func(n ast.Node) {
			node := n.(*ast.ObjectPattern)
			if len(node.Properties) > 0 {
				return
			}
			if allowObjectPatternsAsParameters {
				parent := node.GetParent()
				if astutils.IsFunction(parent) {
					return
				}
				if ap, ok := parent.(*ast.AssignmentPattern); ok && astutils.IsFunction(ap.GetParent()) {
					if obj, ok := ap.Right.(*ast.ObjectExpression); ok && len(obj.Properties) == 0 {
						return
					}
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"type": "object"}})
		},
		"ArrayPattern": func(n ast.Node) {
			node := n.(*ast.ArrayPattern)
			if len(node.Elements) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"type": "array"}})
			}
		},
	}
}

// noUselessCatch ports no-useless-catch.
func noUselessCatch(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CatchClause": func(n ast.Node) {
			node := n.(*ast.CatchClause)
			param, ok := node.Param.(*ast.Identifier)
			if !ok {
				return
			}
			body := node.Body.(*ast.BlockStatement).Body
			if len(body) == 0 {
				return
			}
			throw, ok := body[0].(*ast.ThrowStatement)
			if !ok || !astutils.IsSpecificID(throw.Argument, param.Name) {
				return
			}
			if node.GetParent().(*ast.TryStatement).Finalizer != nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unnecessaryCatchClause"})
			} else {
				ctx.Report(linter.ReportDescriptor{Node: node.GetParent(), MessageID: "unnecessaryCatch"})
			}
		},
	}
}

// noSparseArrays ports no-sparse-arrays.
func noSparseArrays(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"ArrayExpression": func(n ast.Node) {
			node := n.(*ast.ArrayExpression)
			hasHole := false
			for _, e := range node.Elements {
				if e == nil {
					hasHole = true
				}
			}
			if !hasHole {
				return
			}
			var commaToken *linter.Token
			for index, element := range node.Elements {
				if index == len(node.Elements)-1 && element != nil {
					return
				}
				var from linter.Ranged
				switch {
				case element != nil:
					from = element
				case commaToken != nil:
					from = commaToken
				default:
					from = sc.GetFirstToken(node)
				}
				commaToken = sc.GetTokenAfter(from, linter.Filter(astutils.IsCommaToken))
				if element != nil {
					continue
				}
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(commaToken.Loc), MessageID: "unexpectedSparseArray"})
			}
		},
	}
}

var (
	sentinelReturnThrow = regexp.MustCompile(`^(?:Program|(?:Function|Class)(?:Declaration|Expression)|ArrowFunctionExpression)$`)
	sentinelBreak       = regexp.MustCompile(`^(?:Program|(?:Function|Class)(?:Declaration|Expression)|ArrowFunctionExpression|DoWhileStatement|WhileStatement|ForOfStatement|ForInStatement|ForStatement|SwitchStatement)$`)
	sentinelContinue    = regexp.MustCompile(`^(?:Program|(?:Function|Class)(?:Declaration|Expression)|ArrowFunctionExpression|DoWhileStatement|WhileStatement|ForOfStatement|ForInStatement|ForStatement)$`)
)

// labelName returns the name of the label of a labeled, break or continue
// statement, or "".
func labelName(node ast.Node) string {
	var label ast.Node
	switch n := node.(type) {
	case *ast.LabeledStatement:
		label = n.Label
	case *ast.BreakStatement:
		label = n.Label
	case *ast.ContinueStatement:
		label = n.Label
	}
	if id, ok := label.(*ast.Identifier); ok {
		return id.Name
	}
	return ""
}

// noUnsafeFinally ports no-unsafe-finally.
func noUnsafeFinally(ctx *linter.RuleContext) linter.Listeners {
	isFinallyBlock := func(node ast.Node) bool {
		try, ok := node.GetParent().(*ast.TryStatement)
		return ok && try.Finalizer == node
	}
	isInFinallyBlock := func(node ast.Node, label string) bool {
		labelInside := false
		sentinel := sentinelReturnThrow
		if b, ok := node.(*ast.BreakStatement); ok && b.Label == nil {
			sentinel = sentinelBreak
		} else if node.Type() == "ContinueStatement" {
			sentinel = sentinelContinue
		}
		for current := node; current != nil && !sentinel.MatchString(current.Type()); current = current.GetParent() {
			if parentLabel := labelName(current.GetParent()); parentLabel != "" && label != "" && parentLabel == label {
				labelInside = true
			}
			if isFinallyBlock(current) {
				return !(label != "" && labelInside)
			}
		}
		return false
	}
	check := func(node ast.Node) {
		if isInFinallyBlock(node, labelName(node)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsafeUsage", Data: map[string]any{"nodeType": node.Type()}})
		}
	}
	return linter.Listeners{
		"ReturnStatement":   check,
		"ThrowStatement":    check,
		"BreakStatement":    check,
		"ContinueStatement": check,
	}
}

// requireYield ports require-yield.
func requireYield(ctx *linter.RuleContext) linter.Listeners {
	var stack []int
	begin := func(node ast.Node) {
		if _, generator := astutils.FunctionFlags(node); generator {
			stack = append(stack, 0)
		}
	}
	end := func(node ast.Node) {
		if _, generator := astutils.FunctionFlags(node); !generator {
			return
		}
		count := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if count == 0 && len(astutils.FunctionBody(node).(*ast.BlockStatement).Body) > 0 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingYield"})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":      begin,
		"FunctionDeclaration:exit": end,
		"FunctionExpression":       begin,
		"FunctionExpression:exit":  end,
		"YieldExpression": func(ast.Node) {
			if len(stack) > 0 {
				stack[len(stack)-1]++
			}
		},
	}
}

// reportModifyingReferences reports each reference that writes a variable
// after its initialization.
func reportModifyingReferences(ctx *linter.RuleContext, variable *scope.Variable, messageID string, withName bool) {
	for _, ref := range astutils.GetModifyingReferences(variable.References) {
		d := linter.ReportDescriptor{Node: ref.Identifier, MessageID: messageID}
		if withName {
			d.Data = map[string]any{"name": ref.Name()}
		}
		ctx.Report(d)
	}
}

// noClassAssign ports no-class-assign.
func noClassAssign(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		for _, v := range ctx.SourceCode.GetDeclaredVariables(node) {
			reportModifyingReferences(ctx, v, "class", true)
		}
	}
	return linter.Listeners{"ClassDeclaration": check, "ClassExpression": check}
}

// noConstAssign ports no-const-assign.
func noConstAssign(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"VariableDeclaration": func(n ast.Node) {
			switch n.(*ast.VariableDeclaration).Kind {
			case "const", "using", "await using":
				for _, v := range ctx.SourceCode.GetDeclaredVariables(n) {
					reportModifyingReferences(ctx, v, "const", true)
				}
			}
		},
	}
}

// noExAssign ports no-ex-assign.
func noExAssign(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CatchClause": func(n ast.Node) {
			for _, v := range ctx.SourceCode.GetDeclaredVariables(n) {
				reportModifyingReferences(ctx, v, "unexpected", false)
			}
		},
	}
}

// noFuncAssign ports no-func-assign.
func noFuncAssign(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		for _, v := range ctx.SourceCode.GetDeclaredVariables(node) {
			if v.Defs[0].Type == scope.DefFunctionName {
				reportModifyingReferences(ctx, v, "isAFunction", true)
			}
		}
	}
	return linter.Listeners{"FunctionDeclaration": check, "FunctionExpression": check}
}

// noGlobalAssign ports no-global-assign.
func noGlobalAssign(ctx *linter.RuleContext) linter.Listeners {
	exceptions := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptions[s] = true
			}
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			for _, v := range ctx.SourceCode.GetScope(node).Variables {
				if v.Writeable == nil || *v.Writeable || exceptions[v.Name] {
					continue
				}
				for i, ref := range v.References {
					if !ref.Init && ref.IsWrite() && (i == 0 || v.References[i-1].Identifier != ref.Identifier) {
						ctx.Report(linter.ReportDescriptor{Node: ref.Identifier, MessageID: "globalShouldNotBeModified", Data: map[string]any{"name": ref.Name()}})
					}
				}
			}
		},
	}
}
