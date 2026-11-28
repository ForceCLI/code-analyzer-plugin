package reactjsx

import (
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-leaked-render"] = jsxNoLeakedRender
}

func isCoerceValidLeftSide(n ast.Node) bool {
	switch n.Type() {
	case "UnaryExpression", "BinaryExpression", "CallExpression":
		return true
	}
	return false
}

func trimLeftNode(n ast.Node) ast.Node {
	if u, ok := n.(*ast.UnaryExpression); ok {
		if inner, ok := u.Argument.(*ast.UnaryExpression); ok {
			return trimLeftNode(inner.Argument)
		}
	}
	return n
}

func isCoerceValidNestedLogicalExpression(n ast.Node) bool {
	if l, ok := n.(*ast.LogicalExpression); ok {
		return isCoerceValidNestedLogicalExpression(l.Left) && isCoerceValidNestedLogicalExpression(l.Right)
	}
	return isCoerceValidLeftSide(n)
}

func extractExpressionBetweenLogicalAnds(n ast.Node) []ast.Node {
	l, ok := n.(*ast.LogicalExpression)
	if !ok || l.Operator != "&&" {
		return []ast.Node{n}
	}
	return append(extractExpressionBetweenLogicalAnds(l.Left), extractExpressionBetweenLogicalAnds(l.Right)...)
}

// consequentIsFalse reports whether n is a conditional expression whose
// consequent is the literal false.
func consequentIsFalse(n ast.Node) bool {
	c, ok := n.(*ast.ConditionalExpression)
	if !ok {
		return false
	}
	lit, ok := c.Consequent.(*ast.Literal)
	return ok && lit.Value == false
}

// rawOrName is node.raw || node.name.
func rawOrName(n ast.Node) string {
	if lit, ok := n.(*ast.Literal); ok && lit.Raw != "" {
		return lit.Raw
	}
	if name, ok := reactutil.Name(n); ok && name != "" {
		return name
	}
	return "undefined"
}

// firstNonSpace is String.prototype.search(/\S/): the UTF-16 index of the
// first character that is not white space, or -1.
func firstNonSpace(s string) int {
	i := 0
	for _, r := range s {
		if !jsvalue.IsWhiteSpaceOrLineTerminator(r) {
			return i
		}
		i += len(utf16.Encode([]rune{r}))
	}
	return -1
}

// spaces is ' '.repeat(n). Upstream throws a RangeError for a negative
// count, which the fix computes when the last line of a multi-line JSX
// element starts in the first or second column; the port uses no spaces.
func spaces(n int) string {
	if n < 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

// jsxNoLeakedRender ports jsx-no-leaked-render: && expressions in JSX
// whose left side may render a value such as 0 or NaN, and (without the
// ternary strategy) conditional expressions whose alternate renders
// nothing.
func jsxNoLeakedRender(ctx *linter.RuleContext) linter.Listeners {
	validStrategies := []string{"ternary", "coerce"}
	if list, ok := ctx.ObjectOption(0)["validStrategies"].([]any); ok {
		validStrategies = nil
		for _, x := range list {
			s := jsvalue.ToString(x)
			if !containsString(validStrategies, s) {
				validStrategies = append(validStrategies, s)
			}
		}
	}
	fixStrategy := ""
	if len(validStrategies) > 0 {
		fixStrategy = validStrategies[0]
	}
	sc := ctx.SourceCode

	ruleFixer := func(fixer *linter.RuleFixer, reportedNode, leftNode, rightNode ast.Node) []linter.Fix {
		rightSideText := sc.GetText(rightNode)
		switch fixStrategy {
		case "coerce":
			var parts []string
			for _, n := range extractExpressionBetweenLogicalAnds(leftNode) {
				text := sc.GetText(n)
				if reactutil.IsParenthesized(sc, n) {
					text = "(" + text + ")"
				}
				prefix := "!!"
				if consequentIsFalse(n.GetParent()) {
					prefix = "!"
				}
				if isCoerceValidNestedLogicalExpression(n) {
					prefix = ""
				}
				parts = append(parts, prefix+text)
			}
			newText := strings.Join(parts, " && ")
			if parent, ok := rightNode.GetParent().(*ast.ConditionalExpression); ok && consequentIsFalse(parent) {
				alternateVal := rawOrName(parent.Alternate)
				if reactutil.Is(parent.Test, "LogicalExpression") {
					return linter.Fixes(fixer.ReplaceText(reportedNode, newText+" ? "+rawOrName(parent.Consequent)+" : "+alternateVal))
				}
				return linter.Fixes(fixer.ReplaceText(reportedNode, newText+" && "+alternateVal))
			}
			switch rightNode.Type() {
			case "ConditionalExpression", "LogicalExpression":
				return linter.Fixes(fixer.ReplaceText(reportedNode, newText+" && ("+rightSideText+")"))
			case "JSXElement":
				lines := strings.Split(rightSideText, "\n")
				if len(lines) > 1 {
					indent := firstNonSpace(lines[len(lines)-1])
					return linter.Fixes(fixer.ReplaceText(reportedNode, newText+" && (\n"+spaces(indent)+rightSideText+"\n"+spaces(indent-2)+")"))
				}
			case "Literal":
				return nil
			}
			return linter.Fixes(fixer.ReplaceText(reportedNode, newText+" && "+rightSideText))
		case "ternary":
			leftSideText := sc.GetText(trimLeftNode(leftNode))
			if reactutil.IsParenthesized(sc, leftNode) {
				leftSideText = "(" + leftSideText + ")"
			}
			return linter.Fixes(fixer.ReplaceText(reportedNode, leftSideText+" ? "+rightSideText+" : null"))
		}
		panic(linter.TypeError(`Invalid value for "validStrategies" option`))
	}

	return linter.Listeners{
		`JSXExpressionContainer > LogicalExpression[operator="&&"]`: func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			leftSide := node.Left
			if containsString(validStrategies, "coerce") {
				if isCoerceValidLeftSide(leftSide) || isCoerceValidNestedLogicalExpression(leftSide) {
					return
				}
				if name, ok := reactutil.Name(leftSide); ok {
					if variable := reactutil.GetVariableFromContext(ctx, node, name); variable != nil && len(variable.Defs) > 0 {
						if lit, ok := reactutil.Child(variable.Defs[0].Node, "init").(*ast.Literal); ok {
							if _, isBool := lit.Value.(bool); isBool {
								return
							}
						}
					}
				}
			}
			if lit, ok := leftSide.(*ast.Literal); ok && lit.Value == "" && reactutil.TestReactVersion(ctx, ">= 18") {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noPotentialLeakedRender", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				return ruleFixer(fixer, node, leftSide, node.Right)
			}})
		},
		"JSXExpressionContainer > ConditionalExpression": func(n ast.Node) {
			if containsString(validStrategies, "ternary") {
				return
			}
			node := n.(*ast.ConditionalExpression)
			isValidTernaryAlternate := false
			if lit, ok := node.Alternate.(*ast.Literal); ok {
				isValidTernaryAlternate = !(reactutil.IsNullLiteral(lit) || lit.Value == false)
			}
			if isValidTernaryAlternate || reactutil.Is(node.Alternate, "JSXElement") {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noPotentialLeakedRender", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				return ruleFixer(fixer, node, node.Test, node.Consequent)
			}})
		},
	}
}
