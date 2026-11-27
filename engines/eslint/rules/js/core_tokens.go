package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// testOf returns the test of an if, loop or conditional expression node.
func testOf(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.IfStatement:
		return n.Test
	case *ast.WhileStatement:
		return n.Test
	case *ast.DoWhileStatement:
		return n.Test
	case *ast.ForStatement:
		return n.Test
	case *ast.ConditionalExpression:
		return n.Test
	}
	return nil
}

// noCondAssign ports no-cond-assign.
func noCondAssign(ctx *linter.RuleContext) linter.Listeners {
	prohibitAssign, _ := ctx.Option(0).(string)
	sc := ctx.SourceCode
	descriptions := map[string]string{
		"DoWhileStatement": "a 'do...while' statement",
		"ForStatement":     "a 'for' statement",
		"IfStatement":      "an 'if' statement",
		"WhileStatement":   "a 'while' statement",
	}
	isConditionalTestExpression := func(node ast.Node) bool {
		parent := node.GetParent()
		return parent != nil && testOf(parent) != nil && testOf(parent) == node
	}
	findConditionalAncestor := func(node ast.Node) ast.Node {
		for current := node; current != nil && !astutils.IsFunction(current); current = current.GetParent() {
			if isConditionalTestExpression(current) {
				return current.GetParent()
			}
		}
		return nil
	}
	isParenthesisedTwice := func(node ast.Node) bool {
		previous := sc.GetTokenBefore(node, linter.Skip(1))
		next := sc.GetTokenAfter(node, linter.Skip(1))
		return astutils.IsParenthesised(sc, node) &&
			previous != nil && astutils.IsOpeningParenToken(previous) && previous.Range[1] <= node.GetRange()[0] &&
			next != nil && astutils.IsClosingParenToken(next) && next.Range[0] >= node.GetRange()[1]
	}
	testForAssign := func(node ast.Node) {
		test := testOf(node)
		if test == nil || test.Type() != "AssignmentExpression" {
			return
		}
		var missing bool
		if node.Type() == "ForStatement" {
			missing = !astutils.IsParenthesised(sc, test)
		} else {
			missing = !isParenthesisedTwice(test)
		}
		if missing {
			ctx.Report(linter.ReportDescriptor{Node: test, MessageID: "missing"})
		}
	}
	if prohibitAssign == "always" {
		return linter.Listeners{
			"AssignmentExpression": func(node ast.Node) {
				ancestor := findConditionalAncestor(node)
				if ancestor == nil {
					return
				}
				description, ok := descriptions[ancestor.Type()]
				if !ok {
					description = ancestor.Type()
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"type": description}})
			},
		}
	}
	return linter.Listeners{
		"DoWhileStatement":      testForAssign,
		"ForStatement":          testForAssign,
		"IfStatement":           testForAssign,
		"WhileStatement":        testForAssign,
		"ConditionalExpression": testForAssign,
	}
}

// noUnsafeNegation ports no-unsafe-negation.
func noUnsafeNegation(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	enforceForOrderingRelations, _ := ctx.ObjectOption(0)["enforceForOrderingRelations"].(bool)
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			operator := node.Operator
			inOrInstanceOf := operator == "in" || operator == "instanceof"
			ordering := operator == "<" || operator == ">" || operator == ">=" || operator == "<="
			left, ok := node.Left.(*ast.UnaryExpression)
			if !(inOrInstanceOf || (enforceForOrderingRelations && ordering)) || !ok || left.Operator != "!" || astutils.IsParenthesised(sc, left) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(left.GetLoc()),
				MessageID: "unexpected",
				Data:      map[string]any{"operator": operator},
				Suggest: []linter.SuggestionDescriptor{
					{
						MessageID: "suggestNegatedExpression",
						Data:      map[string]any{"operator": operator},
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							negationToken := sc.GetFirstToken(left)
							fixRange := ast.Range{negationToken.Range[1], node.GetRange()[1]}
							return linter.Fixes(f.ReplaceTextRange(fixRange, "("+sc.Slice(fixRange[0], fixRange[1])+")"))
						},
					},
					{
						MessageID: "suggestParenthesisedNegation",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.ReplaceText(left, "("+sc.GetText(left)+")"))
						},
					},
				},
			})
		},
	}
}

var regexFlagMatcher = regexp.MustCompile(`^[gimsuy]+$`)

// noUnexpectedMultiline ports no-unexpected-multiline.
func noUnexpectedMultiline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	checkForBreakAfter := func(node ast.Node, messageID string) {
		openParen := sc.GetTokenAfter(node, linter.Filter(astutils.Not(astutils.IsClosingParenToken)))
		nodeExpressionEnd := sc.GetTokenBefore(openParen)
		if openParen.Loc.Start.Line != nodeExpressionEnd.Loc.End.Line {
			ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(openParen.Loc), MessageID: messageID})
		}
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if !node.Computed || node.Optional {
				return
			}
			checkForBreakAfter(node.Object, "property")
		},
		"TaggedTemplateExpression": func(n ast.Node) {
			node := n.(*ast.TaggedTemplateExpression)
			quasi := node.Quasi
			tokenBefore := sc.GetTokenBefore(quasi)
			if tokenBefore.Loc.End.Line != quasi.GetLoc().Start.Line {
				start := quasi.GetLoc().Start
				end := ast.Position{Line: start.Line, Column: start.Column + 1}
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: &linter.ReportLoc{Start: start, End: &end}, MessageID: "taggedTemplate"})
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if len(node.Arguments) == 0 || node.Optional {
				return
			}
			checkForBreakAfter(node.Callee, "function")
		},
		"BinaryExpression[operator='/'] > BinaryExpression[operator='/'].left": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			secondSlash := sc.GetTokenAfter(node, linter.Filter(func(t *linter.Token) bool { return t.Value == "/" }))
			tokenAfterOperator := sc.GetTokenAfter(secondSlash)
			if tokenAfterOperator.Type == "Identifier" && regexFlagMatcher.MatchString(tokenAfterOperator.Value) && secondSlash.Range[1] == tokenAfterOperator.Range[0] {
				checkForBreakAfter(node.Left, "division")
			}
		},
	}
}

// noUnusedLabels ports no-unused-labels.
func noUnusedLabels(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type scopeInfo struct {
		label string
		used  bool
		upper *scopeInfo
	}
	var info *scopeInfo
	isFixable := func(node *ast.LabeledStatement) bool {
		// A comment between the label and the statement would be lost.
		if sc.GetTokenAfter(node.Label, linter.IncludeComments()) != sc.GetTokenBefore(node.Body, linter.IncludeComments()) {
			return false
		}
		ancestor := node.GetParent()
		for ancestor.Type() == "LabeledStatement" {
			ancestor = ancestor.GetParent()
		}
		if ancestor.Type() == "Program" || (ancestor.Type() == "BlockStatement" && astutils.IsFunction(ancestor.GetParent())) {
			// Without the label, the statement could become a directive.
			if body, ok := node.Body.(*ast.ExpressionStatement); ok {
				if lit, ok := body.Expression.(*ast.Literal); ok {
					if _, isString := lit.Value.(string); isString {
						return false
					}
				}
				if astutils.IsStaticTemplateLiteral(body.Expression) {
					return false
				}
			}
		}
		return true
	}
	markAsUsed := func(node ast.Node) {
		label := labelName(node)
		if label == "" {
			return
		}
		for i := info; i != nil; i = i.upper {
			if i.label == label {
				i.used = true
				break
			}
		}
	}
	return linter.Listeners{
		"LabeledStatement": func(n ast.Node) {
			info = &scopeInfo{label: labelName(n), upper: info}
		},
		"LabeledStatement:exit": func(n ast.Node) {
			node := n.(*ast.LabeledStatement)
			if !info.used {
				d := linter.ReportDescriptor{Node: node.Label, MessageID: "unused", Data: map[string]any{"name": labelName(node)}}
				if isFixable(node) {
					d.Fix = func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.RemoveRange(ast.Range{node.GetRange()[0], node.Body.GetRange()[0]}))
					}
				}
				ctx.Report(d)
			}
			info = info.upper
		},
		"BreakStatement":    markAsUsed,
		"ContinueStatement": markAsUsed,
	}
}

// noInnerDeclarations ports no-inner-declarations.
func noInnerDeclarations(ctx *linter.RuleContext) linter.Listeners {
	both := ctx.Option(0) == "both"
	blockScopedFunctions, _ := ctx.ObjectOption(1)["blockScopedFunctions"].(string)
	sc := ctx.SourceCode
	ecmaVersion := ctx.LanguageOptions.EcmaVersion
	validParent := map[string]bool{"Program": true, "StaticBlock": true, "ExportNamedDeclaration": true, "ExportDefaultDeclaration": true}
	allowedBodyDescription := func(node ast.Node) string {
		for parent := node.GetParent(); parent != nil; parent = parent.GetParent() {
			if parent.Type() == "StaticBlock" {
				return "class static block body"
			}
			if astutils.IsFunction(parent) {
				return "function body"
			}
		}
		return "program"
	}
	check := func(node ast.Node) {
		parent := node.GetParent()
		if parent.Type() == "BlockStatement" && astutils.IsFunction(parent.GetParent()) {
			return
		}
		if validParent[parent.Type()] {
			return
		}
		kind := "variable"
		if node.Type() == "FunctionDeclaration" {
			kind = "function"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "moveDeclToRoot", Data: map[string]any{"type": kind, "body": allowedBodyDescription(node)}})
	}
	return linter.Listeners{
		"FunctionDeclaration": func(node ast.Node) {
			isInStrictCode := sc.GetScope(node).Upper.IsStrict
			if blockScopedFunctions == "allow" && ecmaVersion >= 2015 && isInStrictCode {
				return
			}
			check(node)
		},
		"VariableDeclaration": func(node ast.Node) {
			if both && node.(*ast.VariableDeclaration).Kind == "var" {
				check(node)
			}
		},
	}
}

func isAfterOptional(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.MemberExpression:
		return n.Optional || isAfterOptional(n.Object)
	case *ast.CallExpression:
		return n.Optional || isAfterOptional(n.Callee)
	}
	return false
}

// noPrototypeBuiltins ports no-prototype-builtins.
func noPrototypeBuiltins(ctx *linter.RuleContext) linter.Listeners {
	disallowed := map[string]bool{"hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true}
	sc := ctx.SourceCode
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
			if !ok {
				return
			}
			propName, ok := astutils.GetStaticPropertyName(callee)
			if !ok || !disallowed[propName] {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "prototypeBuildIn",
				Loc:       linter.LocOf(callee.Property.GetLoc()),
				Data:      map[string]any{"prop": propName},
				Node:      node,
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "callObjectPrototype",
					Data:      map[string]any{"prop": propName},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						// The fix would change the result when the call
						// is short-circuited by optional chaining.
						if isAfterOptional(node) || node.Callee.Type() == "ChainExpression" {
							return nil
						}
						objectVariable := astutils.GetVariableByName(sc.GetScope(node), "Object")
						if objectVariable == nil || objectVariable.Scope.Type != "global" || len(objectVariable.Defs) > 0 {
							return nil
						}
						objectText := sc.GetText(callee.Object)
						if astutils.GetPrecedence(callee.Object) <= 0 {
							objectText = "(" + objectText + ")"
						}
						openParenToken := sc.GetTokenAfter(node.Callee, linter.Filter(astutils.IsOpeningParenToken))
						delim := ", "
						if len(node.Arguments) == 0 {
							delim = ""
						}
						return linter.Fixes(
							f.ReplaceText(callee, "Object.prototype."+propName+".call"),
							f.InsertTextAfter(openParenToken, objectText+delim),
						)
					},
				}},
			})
		},
	}
}
