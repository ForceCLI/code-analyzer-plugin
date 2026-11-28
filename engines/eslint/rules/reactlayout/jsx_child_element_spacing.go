package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-child-element-spacing"] = jsxChildElementSpacing
}

var inlineElements = map[string]bool{
	"a": true, "abbr": true, "acronym": true, "b": true, "bdo": true, "big": true, "button": true, "cite": true,
	"code": true, "dfn": true, "em": true, "i": true, "img": true, "input": true, "kbd": true, "label": true,
	"map": true, "object": true, "q": true, "samp": true, "script": true, "select": true, "small": true,
	"span": true, "strong": true, "sub": true, "sup": true, "textarea": true, "tt": true, "var": true,
}

var (
	textFollowingElement = jsRegexp(`^\s*\n\s*\S`)
	textPrecedingElement = jsRegexp(`\S\s*\n\s*$`)
)

// jsxChildElementSpacing ports jsx-child-element-spacing: text that starts
// or ends with a line break next to an inline element, where the
// rendered output has no space.
func jsxChildElementSpacing(ctx *linter.RuleContext) linter.Listeners {
	elementName := func(n ast.Node) string {
		el, ok := n.(*ast.JSXElement)
		if !ok {
			return ""
		}
		id, ok := el.OpeningElement.(*ast.JSXOpeningElement).Name.(*ast.JSXIdentifier)
		if !ok {
			return ""
		}
		return id.Name
	}
	isInline := func(n ast.Node) bool {
		return inlineElements[elementName(n)]
	}
	handle := func(n ast.Node) {
		var children []ast.Node
		switch x := n.(type) {
		case *ast.JSXElement:
			children = x.Children
		case *ast.JSXFragment:
			children = x.Children
		}
		var lastChild, child ast.Node
		for _, nextChild := range append(append([]ast.Node{}, children...), nil) {
			if (lastChild != nil || nextChild != nil) &&
				(lastChild == nil || isInline(lastChild)) &&
				child != nil && (child.Type() == "Literal" || child.Type() == "JSXText") &&
				(nextChild == nil || isInline(nextChild)) {
				value := textValue(child)
				if lastChild != nil && textFollowingElement.MatchString(value) {
					ctx.Report(linter.ReportDescriptor{Node: lastChild, Loc: linter.LocAt(lastChild.GetLoc().End), MessageID: "spacingAfterPrev", Data: map[string]any{"element": elementName(lastChild)}})
				} else if nextChild != nil && textPrecedingElement.MatchString(value) {
					ctx.Report(linter.ReportDescriptor{Node: nextChild, Loc: linter.LocAt(nextChild.GetLoc().Start), MessageID: "spacingBeforeNext", Data: map[string]any{"element": elementName(nextChild)}})
				}
			}
			lastChild, child = child, nextChild
		}
	}
	return linter.Listeners{
		"JSXElement":  handle,
		"JSXFragment": handle,
	}
}

// textValue returns the value of a JSXText or string Literal.
func textValue(n ast.Node) string {
	switch x := n.(type) {
	case *ast.JSXText:
		return x.Value
	case *ast.Literal:
		s, _ := x.Value.(string)
		return s
	}
	return ""
}
