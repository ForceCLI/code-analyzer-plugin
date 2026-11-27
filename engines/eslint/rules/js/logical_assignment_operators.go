package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func laoIsUndefined(expression ast.Node, s *scope.Scope) bool {
	if astutils.IsSpecificID(expression, "undefined") {
		return astutils.IsReferenceToGlobalVariable(s, expression)
	}
	u, ok := expression.(*ast.UnaryExpression)
	if !ok || u.Operator != "void" {
		return false
	}
	lit, ok := u.Argument.(*ast.Literal)
	return ok && lit.Value == float64(0)
}

func laoIsReference(expression ast.Node) bool {
	if id, ok := expression.(*ast.Identifier); ok {
		return id.Name != "undefined"
	}
	return expression.Type() == "MemberExpression"
}

// referenceAndNullish returns the operand of a comparison that is a
// reference and the other operand.
func referenceAndNullish(b *ast.BinaryExpression) (reference, nullish ast.Node) {
	if laoIsReference(b.Left) {
		return b.Left, b.Right
	}
	return b.Right, b.Left
}

func isImplicitNullishComparison(expression ast.Node, s *scope.Scope) bool {
	b, ok := expression.(*ast.BinaryExpression)
	if !ok || b.Operator != "==" {
		return false
	}
	reference, nullish := referenceAndNullish(b)
	return laoIsReference(reference) && (astutils.IsNullLiteral(nullish) || laoIsUndefined(nullish, s))
}

func isDoubleComparison(expression ast.Node) (left, right *ast.BinaryExpression, ok bool) {
	l, isLogical := expression.(*ast.LogicalExpression)
	if !isLogical || l.Operator != "||" {
		return nil, nil, false
	}
	left, ok1 := l.Left.(*ast.BinaryExpression)
	right, ok2 := l.Right.(*ast.BinaryExpression)
	if !ok1 || !ok2 || left.Operator != "===" || right.Operator != "===" {
		return nil, nil, false
	}
	return left, right, true
}

func isExplicitNullishComparison(expression ast.Node, s *scope.Scope) bool {
	left, right, ok := isDoubleComparison(expression)
	if !ok {
		return false
	}
	leftReference, leftNullish := referenceAndNullish(left)
	rightReference, rightNullish := referenceAndNullish(right)
	return astutils.IsSameReference(leftReference, rightReference, false) &&
		((astutils.IsNullLiteral(leftNullish) && laoIsUndefined(rightNullish, s)) ||
			(laoIsUndefined(leftNullish, s) && astutils.IsNullLiteral(rightNullish)))
}

func isBooleanCast(expression ast.Node, s *scope.Scope) bool {
	call, ok := expression.(*ast.CallExpression)
	return ok && astutils.IsSpecificID(call.Callee, "Boolean") && len(call.Arguments) == 1 &&
		astutils.IsReferenceToGlobalVariable(s, call.Callee)
}

// getExistence returns the reference whose existence the test of an if
// statement checks and the logical operator of the check, or nil.
func getExistence(expression ast.Node, s *scope.Scope) (ast.Node, string) {
	base := expression
	isNegated := false
	if u, ok := expression.(*ast.UnaryExpression); ok && u.Operator == "!" {
		base, isNegated = u.Argument, true
	}
	operator := "&&"
	if isNegated {
		operator = "||"
	}
	if laoIsReference(base) {
		return base, operator
	}
	if u, ok := base.(*ast.UnaryExpression); ok && u.Operator == "!" && laoIsReference(u.Argument) {
		return u.Argument, "&&"
	}
	if isBooleanCast(base, s) {
		if arg := base.(*ast.CallExpression).Arguments[0]; laoIsReference(arg) {
			return arg, operator
		}
	}
	if isImplicitNullishComparison(expression, s) {
		b := expression.(*ast.BinaryExpression)
		if laoIsReference(b.Left) {
			return b.Left, "??"
		}
		return b.Right, "??"
	}
	if isExplicitNullishComparison(expression, s) {
		left := expression.(*ast.LogicalExpression).Left.(*ast.BinaryExpression)
		if laoIsReference(left.Left) {
			return left.Left, "??"
		}
		return left.Right, "??"
	}
	return nil, ""
}

func isInsideWithBlock(node ast.Node) bool {
	for ; node.Type() != "Program"; node = node.GetParent() {
		if w, ok := node.GetParent().(*ast.WithStatement); ok && w.Body == node {
			return true
		}
	}
	return false
}

func getLeftmostOperand(sc *linter.SourceCode, node *ast.LogicalExpression) ast.Node {
	left := node.Left
	for {
		l, ok := left.(*ast.LogicalExpression)
		if !ok || l.Operator != node.Operator {
			return left
		}
		// a ||= (b || c) is not the same as a = a || b || c.
		if astutils.IsParenthesised(sc, l) {
			return l
		}
		left = l.Left
	}
}

// logicalAssignmentOperators ports logical-assignment-operators.
func logicalAssignmentOperators(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode := "always"
	if ctx.Option(0) == "never" {
		mode = "never"
	}
	checkIf := false
	if mode == "always" && len(ctx.Options) > 1 {
		checkIf, _ = ctx.ObjectOption(1)["enforceForIfStatements"].(bool)
	}
	isStrict := sc.GetScope(sc.AST).IsStrict
	cannotBeGetter := func(node ast.Node) bool {
		return node.Type() == "Identifier" && (isStrict || !isInsideWithBlock(node))
	}
	accessesSingleProperty := func(node ast.Node) bool {
		if !isStrict && isInsideWithBlock(node) {
			return node.Type() == "Identifier"
		}
		m, ok := node.(*ast.MemberExpression)
		if !ok {
			return false
		}
		switch m.Object.Type() {
		case "Identifier", "Super", "ThisExpression":
		default:
			return false
		}
		return !m.Computed || (m.Property.Type() != "MemberExpression" && m.Property.Type() != "ChainExpression")
	}
	report := func(descriptor linter.ReportDescriptor, suggestion linter.SuggestionDescriptor, shouldBeFixed bool) {
		if shouldBeFixed {
			descriptor.Fix = suggestion.Fix
		} else {
			descriptor.Suggest = []linter.SuggestionDescriptor{suggestion}
		}
		ctx.Report(descriptor)
	}
	getOperatorToken := func(left, right ast.Node, operator string) *linter.Token {
		return sc.GetFirstTokenBetween(left, right, linter.Filter(func(t *linter.Token) bool { return t.Value == operator }))
	}
	assignmentOperatorToken := func(a *ast.AssignmentExpression) *linter.Token {
		return getOperatorToken(a.Left, a.Right, a.Operator)
	}

	if mode == "never" {
		return linter.Listeners{
			"AssignmentExpression": func(n ast.Node) {
				assignment := n.(*ast.AssignmentExpression)
				if !astutils.IsLogicalAssignmentOperator(assignment.Operator) {
					return
				}
				descriptor := linter.ReportDescriptor{MessageID: "unexpected", Node: assignment, Data: map[string]any{"operator": assignment.Operator}}
				suggestion := linter.SuggestionDescriptor{
					MessageID: "separate",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if len(sc.GetCommentsInside(assignment)) > 0 {
							return nil
						}
						operatorToken := assignmentOperatorToken(assignment)
						operator := assignment.Operator[:len(assignment.Operator)-1]
						fixes := linter.Fixes(
							f.ReplaceText(operatorToken, "="),
							f.InsertTextAfter(operatorToken, " "+sc.GetText(assignment.Left)+" "+operator),
						)
						logicalPrecedence := astutils.GetPrecedence(&ast.LogicalExpression{Operator: operator})
						precedence := astutils.GetPrecedence(assignment.Right) <= logicalPrecedence
						mixed := assignment.Operator == "??=" && astutils.IsLogicalExpression(assignment.Right)
						if !astutils.IsParenthesised(sc, assignment.Right) && (precedence || mixed) {
							fixes = append(fixes, f.InsertTextBefore(assignment.Right, "("), f.InsertTextAfter(assignment.Right, ")"))
						}
						return fixes
					},
				}
				report(descriptor, suggestion, cannotBeGetter(assignment.Left))
			},
		}
	}

	listeners := linter.Listeners{
		"AssignmentExpression[operator='='][right.type='LogicalExpression']": func(n ast.Node) {
			assignment := n.(*ast.AssignmentExpression)
			right := assignment.Right.(*ast.LogicalExpression)
			leftOperand := getLeftmostOperand(sc, right)
			if !astutils.IsSameReference(assignment.Left, leftOperand, false) {
				return
			}
			data := map[string]any{"operator": right.Operator + "="}
			descriptor := linter.ReportDescriptor{MessageID: "assignment", Node: assignment, Data: data}
			suggestion := linter.SuggestionDescriptor{
				MessageID: "useLogicalOperator",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(sc.GetCommentsInside(assignment)) > 0 {
						return nil
					}
					fixes := linter.Fixes(f.InsertTextBefore(assignmentOperatorToken(assignment), right.Operator))
					logical := leftOperand.GetParent().(*ast.LogicalExpression)
					logicalOperatorToken := getOperatorToken(logical.Left, logical.Right, logical.Operator)
					firstRightOperandToken := sc.GetTokenAfter(logicalOperatorToken)
					return append(fixes, f.RemoveRange(ast.Range{logical.GetRange()[0], firstRightOperandToken.Range[0]}))
				},
			}
			report(descriptor, suggestion, cannotBeGetter(assignment.Left))
		},
		`LogicalExpression[right.type="AssignmentExpression"][right.operator="="]`: func(n ast.Node) {
			logical := n.(*ast.LogicalExpression)
			right := logical.Right.(*ast.AssignmentExpression)
			if !laoIsReference(logical.Left) || !astutils.IsSameReference(logical.Left, right.Left, false) {
				return
			}
			data := map[string]any{"operator": logical.Operator + "="}
			descriptor := linter.ReportDescriptor{MessageID: "logical", Node: logical, Data: data}
			suggestion := linter.SuggestionDescriptor{
				MessageID: "convertLogical",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(sc.GetCommentsInside(logical)) > 0 {
						return nil
					}
					var fixes []linter.Fix
					parent := logical.GetParent()
					parentPrecedence := astutils.GetPrecedence(parent)
					requiresOuterParenthesis := parent.Type() != "ExpressionStatement" && (parentPrecedence == -1 || 1 < parentPrecedence)
					if !astutils.IsParenthesised(sc, logical) && requiresOuterParenthesis {
						fixes = append(fixes, f.InsertTextBefore(logical, "("), f.InsertTextAfter(logical, ")"))
					}
					return append(fixes,
						f.RemoveRange(ast.Range{logical.GetRange()[0], right.GetRange()[0]}),
						f.RemoveRange(ast.Range{right.GetRange()[1], logical.GetRange()[1]}),
						f.InsertTextBefore(assignmentOperatorToken(right), logical.Operator),
					)
				},
			}
			report(descriptor, suggestion, cannotBeGetter(logical.Left) || accessesSingleProperty(logical.Left))
		},
	}
	if checkIf {
		listeners["IfStatement[alternate=null]"] = func(n ast.Node) {
			ifNode := n.(*ast.IfStatement)
			body := ifNode.Consequent
			block, hasBody := ifNode.Consequent.(*ast.BlockStatement)
			if hasBody {
				if len(block.Body) != 1 {
					return
				}
				body = block.Body[0]
			}
			reference, operator := getExistence(ifNode.Test, sc.GetScope(ifNode))
			statement, ok := body.(*ast.ExpressionStatement)
			if !ok || reference == nil {
				return
			}
			assignment, ok := statement.Expression.(*ast.AssignmentExpression)
			if !ok || assignment.Operator != "=" || !astutils.IsSameReference(reference, assignment.Left, false) {
				return
			}
			data := map[string]any{"operator": operator + "="}
			descriptor := linter.ReportDescriptor{MessageID: "if", Node: ifNode, Data: data}
			suggestion := linter.SuggestionDescriptor{
				MessageID: "convertIf",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(sc.GetCommentsInside(ifNode)) > 0 {
						return nil
					}
					firstBodyToken := sc.GetFirstToken(body)
					prevToken := sc.GetTokenBefore(ifNode)
					if prevToken != nil && prevToken.Value != ";" && prevToken.Value != "{" &&
						firstBodyToken.Type != "Identifier" && firstBodyToken.Type != "Keyword" {
						return nil
					}
					fixes := linter.Fixes(
						f.InsertTextBefore(assignmentOperatorToken(assignment), operator),
						f.RemoveRange(ast.Range{ifNode.GetRange()[0], body.GetRange()[0]}),
						f.RemoveRange(ast.Range{body.GetRange()[1], ifNode.GetRange()[1]}),
					)
					if nextToken := sc.GetTokenAfter(assignment); hasBody && nextToken != nil && nextToken.Value != ";" {
						fixes = append(fixes, f.InsertTextAfter(ifNode, ";"))
					}
					return fixes
				},
			}
			shouldBeFixed := cannotBeGetter(reference) || (ifNode.Test.Type() != "LogicalExpression" && accessesSingleProperty(reference))
			report(descriptor, suggestion, shouldBeFixed)
		}
	}
	return listeners
}
