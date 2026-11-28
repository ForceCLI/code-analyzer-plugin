package reactjsx

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-useless-fragment"] = jsxNoUselessFragment
}

func isJSXTextOrLiteral(n ast.Node) bool {
	return reactutil.Is(n, "JSXText") || reactutil.Is(n, "Literal")
}

func rawOf(n ast.Node) string {
	switch x := n.(type) {
	case *ast.JSXText:
		return x.Raw
	case *ast.Literal:
		return x.Raw
	}
	return ""
}

func isOnlyWhitespace(text string) bool {
	return jsvalue.Trim(text) == ""
}

var (
	leadingSpaces  = regexp.MustCompile(`^[` + jsWhitespace + `]*`)
	trailingSpaces = regexp.MustCompile(`[` + jsWhitespace + `]*$`)
	lowerCaseName  = regexp.MustCompile(`^[a-z]+$`)
)

// trimLikeReact removes leading and trailing white space that contains a
// line break, as React does with JSX text.
func trimLikeReact(text string) string {
	leading := leadingSpaces.FindString(text)
	trailing := trailingSpaces.FindString(text)
	start, end := 0, len(text)
	if strings.Contains(leading, "\n") {
		start = len(leading)
	}
	if strings.Contains(trailing, "\n") {
		end = len(text) - len(trailing)
	}
	if start > end {
		return ""
	}
	return text[start:end]
}

// jsxNoUselessFragment ports jsx-no-useless-fragment: fragments with fewer
// than two children and fragments that are children of HTML elements.
func jsxNoUselessFragment(ctx *linter.RuleContext) linter.Listeners {
	allowExpressions := reactutilTruthy(ctx.ObjectOption(0)["allowExpressions"])
	reactPragma := reactutil.GetFromContext(ctx)
	fragmentPragma := reactutil.GetFragmentFromContext(ctx)
	sc := ctx.SourceCode

	isPaddingSpaces := func(n ast.Node) bool {
		return isJSXTextOrLiteral(n) && isOnlyWhitespace(rawOf(n)) && strings.Contains(rawOf(n), "\n")
	}
	nonPaddingChildren := func(n ast.Node) []ast.Node {
		var out []ast.Node
		for _, child := range reactutil.Children(n, "children") {
			if !isPaddingSpaces(child) {
				out = append(out, child)
			}
		}
		return out
	}
	isFragmentWithSingleExpression := func(n ast.Node) bool {
		children := nonPaddingChildren(n)
		return len(children) == 1 && reactutil.Is(children[0], "JSXExpressionContainer")
	}
	hasLessThanTwoChildren := func(n ast.Node) bool {
		children := nonPaddingChildren(n)
		if len(children) >= 2 {
			return false
		}
		if len(children) == 0 {
			return true
		}
		container, ok := children[0].(*ast.JSXExpressionContainer)
		return !(ok && reactutil.IsCallExpression(container.Expression))
	}
	isFragmentWithOnlyTextAndIsNotChild := func(n ast.Node) bool {
		children := reactutil.Children(n, "children")
		parent := n.GetParent()
		return len(children) == 1 && isJSXTextOrLiteral(children[0]) && !reactutil.IsJSX(parent)
	}
	isChildOfHtmlElement := func(n ast.Node) bool {
		parent, ok := n.GetParent().(*ast.JSXElement)
		if !ok {
			return false
		}
		id, ok := parent.OpeningElement.(*ast.JSXOpeningElement).Name.(*ast.JSXIdentifier)
		return ok && lowerCaseName.MatchString(id.Name)
	}
	isChildOfComponentElement := func(n ast.Node) bool {
		parent, ok := n.GetParent().(*ast.JSXElement)
		return ok && !isChildOfHtmlElement(n) && !reactutil.IsFragment(parent, reactPragma, fragmentPragma)
	}
	canFix := func(n ast.Node) bool {
		if !reactutil.IsJSX(n.GetParent()) {
			children := reactutil.Children(n, "children")
			if len(children) == 0 {
				return false
			}
			for _, child := range children {
				if (isJSXTextOrLiteral(child) && !isOnlyWhitespace(rawOf(child))) || reactutil.Is(child, "JSXExpressionContainer") {
					return false
				}
			}
		}
		if isChildOfComponentElement(n) {
			return false
		}
		if f, ok := n.(*ast.JSXFragment); ok && (f.OpeningFragment == nil || f.ClosingFragment == nil) {
			return false
		}
		return true
	}
	getFix := func(n ast.Node) func(*linter.RuleFixer) []linter.Fix {
		if !canFix(n) {
			return nil
		}
		return func(fixer *linter.RuleFixer) []linter.Fix {
			var opener, closer ast.Node
			selfClosing := false
			switch x := n.(type) {
			case *ast.JSXFragment:
				opener, closer = x.OpeningFragment, x.ClosingFragment
			case *ast.JSXElement:
				opener, closer = x.OpeningElement, x.ClosingElement
				selfClosing = x.OpeningElement.(*ast.JSXOpeningElement).SelfClosing
			}
			childrenText := ""
			if !selfClosing {
				childrenText = sc.Slice(opener.GetRange()[1], closer.GetRange()[0])
			}
			return linter.Fixes(fixer.ReplaceText(n, trimLikeReact(childrenText)))
		}
	}
	checkNode := func(n ast.Node) {
		if e, ok := n.(*ast.JSXElement); ok {
			for _, attr := range e.OpeningElement.(*ast.JSXOpeningElement).Attributes {
				if reactutil.IsJSXAttributeKey(attr) {
					return
				}
			}
		}
		if hasLessThanTwoChildren(n) && !isFragmentWithOnlyTextAndIsNotChild(n) && !(allowExpressions && isFragmentWithSingleExpression(n)) {
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "NeedsMoreChildren", Fix: getFix(n)})
		}
		if isChildOfHtmlElement(n) {
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "ChildOfHtmlElement", Fix: getFix(n)})
		}
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			if reactutil.IsFragment(n.(*ast.JSXElement), reactPragma, fragmentPragma) {
				checkNode(n)
			}
		},
		"JSXFragment": checkNode,
	}
}
