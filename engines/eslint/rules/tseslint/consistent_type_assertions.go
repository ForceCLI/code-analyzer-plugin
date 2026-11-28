package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-type-assertions", consistentTypeAssertions) }

type consistentTypeAssertionsOptions struct {
	ArrayLiteralTypeAssertions  string `json:"arrayLiteralTypeAssertions"`
	AssertionStyle              string `json:"assertionStyle"`
	ObjectLiteralTypeAssertions string `json:"objectLiteralTypeAssertions"`
}

// consistentTypeAssertions ports consistent-type-assertions.
func consistentTypeAssertions(ctx *linter.RuleContext) linter.Listeners {
	var options consistentTypeAssertionsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	sc := ctx.SourceCode
	isConst := func(node ast.Node) bool {
		ref, ok := node.(*ast.TSTypeReference)
		if !ok {
			return false
		}
		id, ok := ref.TypeName.(*ast.Identifier)
		return ok && id.Name == "const"
	}
	expressionOf := func(node ast.Node) ast.Node { return nodeProp(node, "expression") }
	typeAnnotationOf := func(node ast.Node) ast.Node { return nodeProp(node, "typeAnnotation") }

	reportIncorrectAssertionType := func(node ast.Node) {
		messageID := options.AssertionStyle
		if isConst(typeAnnotationOf(node)) && messageID == "never" {
			return
		}
		d := linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{}}
		if messageID != "never" {
			d.Data["cast"] = sc.GetText(typeAnnotationOf(node))
		}
		if messageID == "as" {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				expressionCode := sc.GetText(expressionOf(node))
				typeAnnotationCode := sc.GetText(typeAnnotationOf(node))
				asPrecedence := tsutil.PrecedenceRelational
				parentPrecedence := tsParentPrecedence(node)
				expressionPrecedence := tsutil.GetOperatorPrecedenceForNode(expressionOf(node))
				text := getWrappedCode(expressionCode, expressionPrecedence, asPrecedence) + " as " + typeAnnotationCode
				if !tsutil.IsParenthesized(node, sc) {
					text = getWrappedCode(text, asPrecedence, parentPrecedence)
				}
				return linter.Fixes(f.ReplaceText(node, text))
			}
		}
		ctx.Report(d)
	}
	checkType := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.TSAnyKeyword, *ast.TSUnknownKeyword:
			return false
		case *ast.TSTypeReference:
			return !isConst(n) || n.TypeName.Type() == "TSQualifiedName"
		}
		return true
	}
	getSuggestions := func(node ast.Node, annotationMessageID, satisfiesMessageID string) []linter.SuggestionDescriptor {
		var suggestions []linter.SuggestionDescriptor
		cast := sc.GetText(typeAnnotationOf(node))
		if parent, ok := node.GetParent().(*ast.VariableDeclarator); ok && nodeProp(parent.ID, "typeAnnotation") == nil {
			suggestions = append(suggestions, linter.SuggestionDescriptor{
				MessageID: annotationMessageID,
				Data:      map[string]any{"cast": cast},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(
						f.InsertTextAfter(parent.ID, ": "+cast),
						f.ReplaceText(node, tsutil.GetTextWithParentheses(sc, expressionOf(node))),
					)
				},
			})
		}
		suggestions = append(suggestions, linter.SuggestionDescriptor{
			MessageID: satisfiesMessageID,
			Data:      map[string]any{"cast": cast},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(
					f.ReplaceText(node, tsutil.GetTextWithParentheses(sc, expressionOf(node))),
					f.InsertTextAfter(node, " satisfies "+cast),
				)
			},
		})
		return suggestions
	}
	isAsParameter := func(node ast.Node) bool {
		parent := node.GetParent()
		switch parent.Type() {
		case "NewExpression", "CallExpression", "ThrowStatement", "AssignmentPattern", "JSXExpressionContainer":
			return true
		case "TemplateLiteral":
			return parent.GetParent().Type() == "TaggedTemplateExpression"
		}
		return false
	}
	checkLiteralAssertion := func(node ast.Node, setting, expressionType, messageID, annotationMessageID, satisfiesMessageID string) {
		if options.AssertionStyle == "never" || setting == "allow" || expressionOf(node).Type() != expressionType {
			return
		}
		if setting == "allow-as-parameter" && isAsParameter(node) {
			return
		}
		if checkType(typeAnnotationOf(node)) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: messageID,
				Suggest:   getSuggestions(node, annotationMessageID, satisfiesMessageID),
			})
		}
	}
	check := func(node ast.Node) {
		checkLiteralAssertion(node, options.ObjectLiteralTypeAssertions, "ObjectExpression", "unexpectedObjectTypeAssertion", "replaceObjectTypeAssertionWithAnnotation", "replaceObjectTypeAssertionWithSatisfies")
		checkLiteralAssertion(node, options.ArrayLiteralTypeAssertions, "ArrayExpression", "unexpectedArrayTypeAssertion", "replaceArrayTypeAssertionWithAnnotation", "replaceArrayTypeAssertionWithSatisfies")
	}
	return linter.Listeners{
		"TSAsExpression": func(node ast.Node) {
			if options.AssertionStyle != "as" {
				reportIncorrectAssertionType(node)
				return
			}
			check(node)
		},
		"TSTypeAssertion": func(node ast.Node) {
			if options.AssertionStyle != "angle-bracket" {
				reportIncorrectAssertionType(node)
				return
			}
			check(node)
		},
	}
}

// getWrappedCode is getWrappedCode: text in parentheses unless its
// precedence is higher than its parent's.
func getWrappedCode(text string, nodePrecedence, parentPrecedence int) string {
	if nodePrecedence > parentPrecedence {
		return text
	}
	return "(" + text + ")"
}

// tsParentPrecedence returns what upstream's getOperatorPrecedence gives
// for the parent of the TypeScript node of an expression that is not
// parenthesized: the TypeScript parent's kind is derived from the ESTree
// parent. ESTree parents whose TypeScript counterpart is a statement,
// declaration, property assignment, template span or other node that
// getOperatorPrecedence does not list give Invalid. A default value in a
// destructuring assignment has a BinaryExpression parent in TypeScript
// (Assignment precedence) and Invalid here; both are lower than the
// precedence of `as`, so the fix is the same.
func tsParentPrecedence(node ast.Node) int {
	switch p := node.GetParent().(type) {
	case *ast.SequenceExpression:
		return tsutil.PrecedenceComma
	case *ast.SpreadElement:
		if p.Parent != nil && p.Parent.Type() == "ObjectExpression" {
			// SpreadAssignment
			return tsutil.PrecedenceInvalid
		}
		return tsutil.PrecedenceSpread
	case *ast.YieldExpression:
		return tsutil.PrecedenceYield
	case *ast.ConditionalExpression:
		return tsutil.PrecedenceConditional
	case *ast.AssignmentExpression:
		return tsBinaryPrecedence(p.Operator)
	case *ast.BinaryExpression:
		return tsBinaryPrecedence(p.Operator)
	case *ast.LogicalExpression:
		return tsBinaryPrecedence(p.Operator)
	case *ast.TSTypeAssertion, *ast.TSNonNullExpression, *ast.UnaryExpression, *ast.AwaitExpression:
		return tsutil.PrecedenceUnary
	case *ast.UpdateExpression:
		if p.Prefix {
			return tsutil.PrecedenceUnary
		}
		return tsutil.PrecedenceUpdate
	case *ast.CallExpression:
		return tsutil.PrecedenceLeftHandSide
	case *ast.NewExpression:
		if len(p.Arguments) > 0 {
			return tsutil.PrecedenceMember
		}
		return tsutil.PrecedenceLeftHandSide
	case *ast.TaggedTemplateExpression:
		if p.Tag == node {
			return tsutil.PrecedenceMember
		}
		return tsutil.PrecedenceInvalid
	case *ast.MemberExpression, *ast.MetaProperty:
		return tsutil.PrecedenceMember
	case *ast.TSAsExpression, *ast.TSSatisfiesExpression:
		return tsutil.PrecedenceRelational
	case *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.JSXElement, *ast.JSXFragment:
		return tsutil.PrecedencePrimary
	}
	return tsutil.PrecedenceInvalid
}

// tsBinaryPrecedence is getOperatorPrecedence for a TypeScript
// BinaryExpression with the operator token of an ESTree operator.
func tsBinaryPrecedence(operator string) int {
	switch operator {
	case "&&=", "&=", "**=", "*=", "||=", "|=", "^=", "=", ">>=", ">>>=", "<<=", "-=", "%=", "+=", "??=", "/=":
		return tsutil.PrecedenceAssignment
	}
	return tsutil.GetBinaryOperatorPrecedence(operator)
}
