package reactutil

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var compatTagRegex = regexp.MustCompile(`^[a-z]`)

// IsDOMComponent reports whether a JSX opening element is a DOM element:
// its name starts with a lower case ASCII letter.
func IsDOMComponent(node ast.Node) bool {
	return compatTagRegex.MatchString(jsxastutils.ElementType(node))
}

// IsFragment reports whether a JSXElement is <Fragment> or
// <React.Fragment>, with the given pragmas.
func IsFragment(node *ast.JSXElement, reactPragma, fragmentPragma string) bool {
	name := node.OpeningElement.(*ast.JSXOpeningElement).Name
	if NameIs(name, fragmentPragma) && Is(name, "JSXIdentifier") {
		return true
	}
	if m, ok := name.(*ast.JSXMemberExpression); ok {
		return Is(m.Object, "JSXIdentifier") && NameIs(m.Object, reactPragma) &&
			Is(m.Property, "JSXIdentifier") && NameIs(m.Property, fragmentPragma)
	}
	return false
}

// IsJSX reports whether node is a JSXElement or JSXFragment.
func IsJSX(node ast.Node) bool {
	return Is(node, "JSXElement") || Is(node, "JSXFragment")
}

// IsJSXAttributeKey reports whether node is a key attribute.
func IsJSXAttributeKey(node ast.Node) bool {
	attr, ok := node.(*ast.JSXAttribute)
	return ok && Is(attr.Name, "JSXIdentifier") && NameIs(attr.Name, "key")
}

// IsWhiteSpaces reports whether value is a string of white space only.
func IsWhiteSpaces(value any) bool {
	s, ok := value.(string)
	return ok && whitespaceOnly.MatchString(s)
}

// IsReturningJSX reports whether a function (or return statement) returns
// JSX: an element, a fragment, a createElement call, null (unless
// ignoreNull), or an identifier initialized with JSX; with strict, both
// branches of conditional and logical expressions must.
func IsReturningJSX(ctx *linter.RuleContext, node ast.Node, strict, ignoreNull bool) bool {
	var isJSXValue func(n ast.Node) bool
	isJSXValue = func(n ast.Node) bool {
		if n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.ConditionalExpression:
			if strict {
				return isJSXValue(x.Consequent) && isJSXValue(x.Alternate)
			}
			return isJSXValue(x.Consequent) || isJSXValue(x.Alternate)
		case *ast.LogicalExpression:
			if strict {
				return isJSXValue(x.Left) && isJSXValue(x.Right)
			}
			return isJSXValue(x.Left) || isJSXValue(x.Right)
		case *ast.SequenceExpression:
			return isJSXValue(x.Expressions[len(x.Expressions)-1])
		case *ast.JSXElement, *ast.JSXFragment:
			return true
		case *ast.CallExpression:
			return IsCreateElement(ctx, x)
		case *ast.Literal:
			return !ignoreNull && IsNullLiteral(x)
		case *ast.Identifier:
			return IsJSX(FindVariableByName(ctx, x, x.Name))
		}
		return false
	}
	found := false
	TraverseReturns(node, func(argument ast.Node) bool {
		if isJSXValue(argument) {
			found = true
			return true
		}
		return false
	})
	return found
}

// IsNullLiteral reports whether a Literal's value is null: not a regular
// expression or BigInt, whose values are objects.
func IsNullLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	return ok && lit.Value == nil && lit.Regex == nil && lit.Bigint == ""
}

// IsReturningOnlyNull reports whether every return of a function returns
// null.
func IsReturningOnlyNull(node ast.Node) bool {
	found, foundSomethingElse := false, false
	TraverseReturns(node, func(argument ast.Node) bool {
		Traverse(argument, func(child ast.Node) VisitAction {
			switch c := child.(type) {
			case *ast.ReturnStatement:
			case *ast.ConditionalExpression:
				if IsNullLiteral(c.Consequent) && IsNullLiteral(c.Alternate) {
					found = true
					return Skip
				}
			case *ast.Literal:
				if IsNullLiteral(c) {
					found = true
					return Skip
				}
			default:
				foundSomethingElse = true
				return Skip
			}
			return Continue
		})
		return false
	})
	return found && !foundSomethingElse
}
