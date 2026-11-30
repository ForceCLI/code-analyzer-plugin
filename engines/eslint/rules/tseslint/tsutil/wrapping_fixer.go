package tsutil

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// WrappingFixer holds the parameters of getWrappingFixer.
type WrappingFixer struct {
	// Node is the node to replace.
	Node ast.Node
	// InnerNodes are the nodes whose code Wrap receives; Node when empty.
	InnerNodes []ast.Node
	// Wrap builds the replacement from the code of the inner nodes; with
	// no Wrap the codes are joined.
	Wrap func(codes ...string) string
}

var startsWithWrappingPunctuator = regexp.MustCompile("^[`(\\[]")

// GetWrappingFixer is getWrappingFixer: a fix that replaces Node with the
// code of the inner nodes, parenthesized where their precedence needs
// it, wrapped by Wrap.
func GetWrappingFixer(sc *linter.SourceCode, params WrappingFixer) func(*linter.RuleFixer) []linter.Fix {
	node := params.Node
	innerNodes := params.InnerNodes
	if len(innerNodes) == 0 {
		innerNodes = []ast.Node{node}
	}
	return func(f *linter.RuleFixer) []linter.Fix {
		codes := make([]string, len(innerNodes))
		for i, inner := range innerNodes {
			code := sc.GetText(inner)
			if !IsStrongPrecedenceNode(inner) || isObjectExpressionInOneLineReturn(node, inner) {
				code = "(" + code + ")"
			}
			codes[i] = code
		}
		if params.Wrap == nil {
			text := ""
			for _, c := range codes {
				text += c
			}
			return linter.Fixes(f.ReplaceText(node, text))
		}
		code := params.Wrap(codes...)
		if IsWeakPrecedenceParent(node) && !IsParenthesized(node, sc) {
			code = "(" + code + ")"
		}
		if startsWithWrappingPunctuator.MatchString(code) && isMissingSemicolonBefore(node, sc) {
			code = ";" + code
		}
		return linter.Fixes(f.ReplaceText(node, code))
	}
}

// IsStrongPrecedenceNode is isStrongPrecedenceNode: whether a node keeps
// its precedence wherever it is moved.
func IsStrongPrecedenceNode(node ast.Node) bool {
	switch node.(type) {
	case *ast.Literal, *ast.Identifier, *ast.TSTypeReference, *ast.TSTypeOperator, *ast.ArrayExpression, *ast.ObjectExpression,
		*ast.MemberExpression, *ast.CallExpression, *ast.NewExpression, *ast.TaggedTemplateExpression, *ast.TSInstantiationExpression:
		return true
	}
	return false
}

// IsWeakPrecedenceParent is isWeakPrecedenceParent: whether the parent of
// a node could have another precedence if the node changes.
func IsWeakPrecedenceParent(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case nil:
		return false
	case *ast.UpdateExpression, *ast.UnaryExpression, *ast.BinaryExpression, *ast.LogicalExpression, *ast.ConditionalExpression, *ast.AwaitExpression:
		return true
	case *ast.MemberExpression:
		return parent.Object == node
	case *ast.CallExpression:
		return parent.Callee == node
	case *ast.NewExpression:
		return parent.Callee == node
	case *ast.TaggedTemplateExpression:
		return parent.Tag == node
	}
	return false
}

// isMissingSemicolonBefore reports whether a node is at the start of an
// expression statement after a statement that does not end with a
// semicolon.
func isMissingSemicolonBefore(node ast.Node, sc *linter.SourceCode) bool {
	for {
		parent := node.GetParent()
		if statement, ok := parent.(*ast.ExpressionStatement); ok {
			var body []ast.Node
			switch block := statement.GetParent().(type) {
			case *ast.Program:
				body = block.Body
			case *ast.BlockStatement:
				body = block.Body
			}
			for i, s := range body {
				if s == ast.Node(statement) {
					if i > 0 && sc.GetLastToken(body[i-1]).Value != ";" {
						return true
					}
					break
				}
			}
		}
		if !isLeftHandSide(node) {
			return false
		}
		node = parent
	}
}

// isLeftHandSide reports whether a node is the left operand of its
// parent.
func isLeftHandSide(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.UpdateExpression:
		return true
	case *ast.BinaryExpression:
		return node == parent.Left
	case *ast.LogicalExpression:
		return node == parent.Left
	case *ast.AssignmentExpression:
		return node == parent.Left
	case *ast.ConditionalExpression:
		return node == parent.Test
	case *ast.CallExpression:
		return node == parent.Callee
	case *ast.TaggedTemplateExpression:
		return node == parent.Tag
	}
	return false
}

func isObjectExpressionInOneLineReturn(node, inner ast.Node) bool {
	arrow, ok := node.GetParent().(*ast.ArrowFunctionExpression)
	if !ok || arrow.Body != node {
		return false
	}
	_, ok = inner.(*ast.ObjectExpression)
	return ok
}

// IsConditionalTest is isConditionalTest: whether a node's value is used
// only as the test of a condition, through logical expressions, the
// branches of conditional expressions, the last expression of a sequence
// and negations.
func IsConditionalTest(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case nil:
		return false
	case *ast.LogicalExpression:
		return IsConditionalTest(parent)
	case *ast.ConditionalExpression:
		if parent.Consequent == node || parent.Alternate == node {
			return IsConditionalTest(parent)
		}
		return parent.Test == node
	case *ast.SequenceExpression:
		if len(parent.Expressions) > 0 && parent.Expressions[len(parent.Expressions)-1] == node {
			return IsConditionalTest(parent)
		}
	case *ast.UnaryExpression:
		if parent.Operator == "!" {
			return IsConditionalTest(parent)
		}
	case *ast.DoWhileStatement:
		return parent.Test == node
	case *ast.IfStatement:
		return parent.Test == node
	case *ast.ForStatement:
		return parent.Test == node
	case *ast.WhileStatement:
		return parent.Test == node
	}
	return false
}
