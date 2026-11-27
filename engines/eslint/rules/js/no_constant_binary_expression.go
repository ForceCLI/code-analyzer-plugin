package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var numericOrStringBinaryOperators = map[string]bool{"+": true, "-": true, "*": true, "/": true, "%": true, "|": true, "^": true, "&": true, "**": true, "<<": true, ">>": true, ">>>": true}

func isGlobalUndefined(s *scope.Scope, node ast.Node) bool {
	return astutils.IsSpecificID(node, "undefined") && astutils.IsReferenceToGlobalVariable(s, node)
}

func isNullOrUndefinedInScope(s *scope.Scope, node ast.Node) bool {
	if astutils.IsNullLiteral(node) || isGlobalUndefined(s, node) {
		return true
	}
	u, ok := node.(*ast.UnaryExpression)
	return ok && u.Operator == "void"
}

// globalCalleeName returns the name of a call's callee when it is an
// identifier that refers to a global variable.
func globalCalleeName(s *scope.Scope, callee ast.Node) string {
	id, ok := callee.(*ast.Identifier)
	if !ok || !astutils.IsReferenceToGlobalVariable(s, id) {
		return ""
	}
	return id.Name
}

func lastExpression(n *ast.SequenceExpression) ast.Node { return n.Expressions[len(n.Expressions)-1] }

func hasConstantNullishness(s *scope.Scope, node ast.Node, nonNullish bool) bool {
	if nonNullish && isNullOrUndefinedInScope(s, node) {
		return false
	}
	switch n := node.(type) {
	case *ast.ObjectExpression, *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.ClassExpression,
		*ast.NewExpression, *ast.Literal, *ast.TemplateLiteral, *ast.UpdateExpression, *ast.BinaryExpression:
		return true
	case *ast.CallExpression:
		if _, ok := n.Callee.(*ast.Identifier); !ok {
			return false
		}
		switch globalCalleeName(s, n.Callee) {
		case "Boolean", "String", "Number":
			return true
		}
		return false
	case *ast.LogicalExpression:
		return n.Operator == "??" && hasConstantNullishness(s, n.Right, true)
	case *ast.AssignmentExpression:
		if n.Operator == "=" {
			return hasConstantNullishness(s, n.Right, nonNullish)
		}
		// Logical assignments can return their left operand; other
		// assignment operators return numbers or strings.
		return !astutils.IsLogicalAssignmentOperator(n.Operator)
	case *ast.UnaryExpression:
		return true
	case *ast.SequenceExpression:
		return hasConstantNullishness(s, lastExpression(n), nonNullish)
	case *ast.Identifier:
		return isGlobalUndefined(s, n)
	}
	return false
}

func isStaticBoolean(s *scope.Scope, node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Literal:
		_, ok := n.Value.(bool)
		return ok
	case *ast.CallExpression:
		return globalCalleeName(s, n.Callee) == "Boolean" && (len(n.Arguments) == 0 || astutils.IsConstant(s, n.Arguments[0], true))
	case *ast.UnaryExpression:
		return n.Operator == "!" && astutils.IsConstant(s, n.Argument, true)
	}
	return false
}

func hasConstantLooseBooleanComparison(s *scope.Scope, node ast.Node) bool {
	switch n := node.(type) {
	case *ast.ObjectExpression, *ast.ClassExpression, *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.Literal:
		return true
	case *ast.ArrayExpression:
		// [] and arrays of two or more elements never convert to 0 or 1.
		nonSpread := 0
		for _, e := range n.Elements {
			if e != nil && e.Type() != "SpreadElement" {
				nonSpread++
			}
		}
		return len(n.Elements) == 0 || nonSpread > 1
	case *ast.UnaryExpression:
		if n.Operator == "void" || n.Operator == "typeof" {
			return true
		}
		if n.Operator == "!" {
			return astutils.IsConstant(s, n.Argument, true)
		}
		return false
	case *ast.CallExpression:
		if globalCalleeName(s, n.Callee) == "Boolean" {
			return len(n.Arguments) == 0 || astutils.IsConstant(s, n.Arguments[0], true)
		}
		return false
	case *ast.Identifier:
		return isGlobalUndefined(s, n)
	case *ast.TemplateLiteral:
		return len(n.Expressions) == 0
	case *ast.AssignmentExpression:
		if n.Operator == "=" {
			return hasConstantLooseBooleanComparison(s, n.Right)
		}
		return false
	case *ast.SequenceExpression:
		return hasConstantLooseBooleanComparison(s, lastExpression(n))
	}
	return false
}

func hasConstantStrictBooleanComparison(s *scope.Scope, node ast.Node) bool {
	switch n := node.(type) {
	case *ast.ObjectExpression, *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.ClassExpression,
		*ast.NewExpression, *ast.TemplateLiteral, *ast.Literal, *ast.UpdateExpression:
		return true
	case *ast.BinaryExpression:
		return numericOrStringBinaryOperators[n.Operator]
	case *ast.UnaryExpression:
		switch n.Operator {
		case "delete":
			return false
		case "!":
			return astutils.IsConstant(s, n.Argument, true)
		}
		return true
	case *ast.SequenceExpression:
		return hasConstantStrictBooleanComparison(s, lastExpression(n))
	case *ast.Identifier:
		return isGlobalUndefined(s, n)
	case *ast.AssignmentExpression:
		if n.Operator == "=" {
			return hasConstantStrictBooleanComparison(s, n.Right)
		}
		return !astutils.IsLogicalAssignmentOperator(n.Operator)
	case *ast.CallExpression:
		if _, ok := n.Callee.(*ast.Identifier); !ok {
			return false
		}
		switch globalCalleeName(s, n.Callee) {
		case "String", "Number":
			return true
		case "Boolean":
			return len(n.Arguments) == 0 || astutils.IsConstant(s, n.Arguments[0], true)
		}
		return false
	}
	return false
}

func isAlwaysNew(s *scope.Scope, node ast.Node) bool {
	switch n := node.(type) {
	case *ast.ObjectExpression, *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.ClassExpression:
		return true
	case *ast.NewExpression:
		id, ok := n.Callee.(*ast.Identifier)
		if !ok {
			return false
		}
		_, builtin := astutils.EcmascriptGlobals[id.Name]
		return builtin && astutils.IsReferenceToGlobalVariable(s, id)
	case *ast.Literal:
		return n.Regex != nil
	case *ast.SequenceExpression:
		return isAlwaysNew(s, lastExpression(n))
	case *ast.AssignmentExpression:
		return n.Operator == "=" && isAlwaysNew(s, n.Right)
	case *ast.ConditionalExpression:
		return isAlwaysNew(s, n.Consequent) && isAlwaysNew(s, n.Alternate)
	}
	return false
}

func findBinaryExpressionConstantOperand(s *scope.Scope, a, b ast.Node, operator string) ast.Node {
	switch operator {
	case "==", "!=":
		if (isNullOrUndefinedInScope(s, a) && hasConstantNullishness(s, b, false)) || (isStaticBoolean(s, a) && hasConstantLooseBooleanComparison(s, b)) {
			return b
		}
	case "===", "!==":
		if (isNullOrUndefinedInScope(s, a) && hasConstantNullishness(s, b, false)) || (isStaticBoolean(s, a) && hasConstantStrictBooleanComparison(s, b)) {
			return b
		}
	}
	return nil
}

// noConstantBinaryExpression ports no-constant-binary-expression.
func noConstantBinaryExpression(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"LogicalExpression": func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			s := sc.GetScope(node)
			if (node.Operator == "&&" || node.Operator == "||") && astutils.IsConstant(s, node.Left, true) {
				ctx.Report(linter.ReportDescriptor{Node: node.Left, MessageID: "constantShortCircuit", Data: map[string]any{"property": "truthiness", "operator": node.Operator}})
			} else if node.Operator == "??" && hasConstantNullishness(s, node.Left, false) {
				ctx.Report(linter.ReportDescriptor{Node: node.Left, MessageID: "constantShortCircuit", Data: map[string]any{"property": "nullishness", "operator": node.Operator}})
			}
		},
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			s := sc.GetScope(node)
			left, right, operator := node.Left, node.Right, node.Operator
			if operand := findBinaryExpressionConstantOperand(s, left, right, operator); operand != nil {
				ctx.Report(linter.ReportDescriptor{Node: operand, MessageID: "constantBinaryOperand", Data: map[string]any{"operator": operator, "otherSide": "left"}})
			} else if operand := findBinaryExpressionConstantOperand(s, right, left, operator); operand != nil {
				ctx.Report(linter.ReportDescriptor{Node: operand, MessageID: "constantBinaryOperand", Data: map[string]any{"operator": operator, "otherSide": "right"}})
			} else if operator == "===" || operator == "!==" {
				if isAlwaysNew(s, left) {
					ctx.Report(linter.ReportDescriptor{Node: left, MessageID: "alwaysNew"})
				} else if isAlwaysNew(s, right) {
					ctx.Report(linter.ReportDescriptor{Node: right, MessageID: "alwaysNew"})
				}
			} else if operator == "==" || operator == "!=" {
				// Loose equality can convert a new object, so only two new
				// objects are certainly unequal.
				if isAlwaysNew(s, left) && isAlwaysNew(s, right) {
					ctx.Report(linter.ReportDescriptor{Node: left, MessageID: "bothAlwaysNew"})
				}
			}
		},
	}
}
