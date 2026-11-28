package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-props-no-multi-spaces"] = jsxPropsNoMultiSpaces
}

// propsSpacingItem is an attribute, or the element name that precedes the
// first attribute: the name's range, extended to the end of the type
// arguments when there are any, in which case upstream uses a copy of the
// opening element with that range (and the element's location).
type propsSpacingItem struct {
	node   ast.Node
	rng    ast.Range
	loc    ast.SourceLocation
	isCopy bool
}

func (p propsSpacingItem) GetRange() ast.Range        { return p.rng }
func (p propsSpacingItem) GetLoc() ast.SourceLocation { return p.loc }

// jsxPropsNoMultiSpaces ports jsx-props-no-multi-spaces: more than one
// space, or an empty line, between the attributes of an element.
func jsxPropsNoMultiSpaces(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var getPropName func(n ast.Node) string
	getPropName = func(n ast.Node) string {
		switch x := n.(type) {
		case *ast.JSXSpreadAttribute:
			return sc.GetText(x.Argument)
		case *ast.JSXIdentifier:
			return x.Name
		case *ast.JSXMemberExpression:
			return getPropName(x.Object) + "." + nameString(x.Property)
		}
		if name := reactutil.Child(n, "name"); name != nil {
			return nameString(name)
		}
		return sc.GetText(reactutil.Child(n, "object")) + "." + nameString(reactutil.Child(n, "property"))
	}
	itemName := func(p propsSpacingItem) string {
		if p.isCopy {
			// The copy is a JSXOpeningElement: its name's name.
			return nameString(p.node.(*ast.JSXOpeningElement).Name)
		}
		return getPropName(p.node)
	}
	hasEmptyLines := func(first propsSpacingItem, second ast.Node) bool {
		items := []linter.Locatable{first}
		for _, c := range sc.GetCommentsBefore(second) {
			items = append(items, c)
		}
		items = append(items, second)
		for i := 1; i < len(items); i++ {
			if items[i].GetLoc().Start.Line-items[i-1].GetLoc().End.Line >= 2 {
				return true
			}
		}
		return false
	}
	checkSpacing := func(prev propsSpacingItem, node ast.Node) {
		data := func() map[string]any {
			return map[string]any{"prop1": itemName(prev), "prop2": getPropName(node)}
		}
		if hasEmptyLines(prev, node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noLineGap", Data: data()})
		}
		if prev.loc.End.Line != node.GetLoc().End.Line {
			return
		}
		if sc.Slice(prev.rng[1], node.GetRange()[0]) != " " {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "onlyOneSpace", Data: data(), Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{prev.rng[1], node.GetRange()[0]}, " "))
			}})
		}
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			prev := propsSpacingItem{node: node.Name, rng: node.Name.GetRange(), loc: node.Name.GetLoc()}
			if typeArguments := reactutil.GetTypeArguments(node); typeArguments != nil && typeArguments.Type() == "TSTypeParameterInstantiation" {
				prev = propsSpacingItem{node: node, rng: ast.Range{node.Name.GetRange()[0], typeArguments.GetRange()[1]}, loc: node.Loc, isCopy: true}
			}
			for _, prop := range node.Attributes {
				checkSpacing(prev, prop)
				prev = propsSpacingItem{node: prop, rng: prop.GetRange(), loc: prop.GetLoc()}
			}
		},
	}
}

// nameString is String(node.name) in JavaScript for a node whose name may
// be a string or a node: the string, "[object Object]" for a node, and
// "undefined" when there is none.
func nameString(n ast.Node) string {
	if s, ok := reactutil.Name(n); ok {
		return s
	}
	if n != nil {
		if v, ok := n.Prop("name"); ok {
			if c, ok := v.(ast.Node); ok && c != nil {
				return "[object Object]"
			}
		}
	}
	return "undefined"
}
