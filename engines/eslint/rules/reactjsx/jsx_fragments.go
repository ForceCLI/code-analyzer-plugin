package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-fragments"] = jsxFragments
}

// jsxFragments ports jsx-fragments: with "syntax" (the default)
// <React.Fragment> elements without attributes, and with "element"
// fragment shorthand (<>), and fragments of either form before React
// 16.2.
func jsxFragments(ctx *linter.RuleContext) linter.Listeners {
	configuration := "syntax"
	if s, ok := ctx.Option(0).(string); ok && s != "" {
		configuration = s
	}
	reactPragma := reactutil.GetFromContext(ctx)
	fragmentPragma := reactutil.GetFragmentFromContext(ctx)
	openFragLong := "<" + reactPragma + "." + fragmentPragma + ">"
	closeFragLong := "</" + reactPragma + "." + fragmentPragma + ">"
	data := map[string]any{"react": reactPragma, "fragment": fragmentPragma}
	sc := ctx.SourceCode

	reportOnReactVersion := func(node ast.Node) bool {
		if !reactutil.TestReactVersion(ctx, ">= 16.2.0") {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "fragmentsNotSupported"})
			return true
		}
		return false
	}

	// replaced returns the text of node with the ranges of open and close
	// replaced.
	replaced := func(node, open ast.Node, openText string, close ast.Node, closeText string) string {
		r := node.GetRange()
		o := open.GetRange()
		if close == nil {
			return sc.Slice(r[0], o[0]) + openText + sc.Slice(o[1], r[1])
		}
		c := close.GetRange()
		return sc.Slice(r[0], o[0]) + openText + sc.Slice(o[1], c[0]) + closeText + sc.Slice(c[1], r[1])
	}

	refersToReactFragment := func(node ast.Node, name string) bool {
		init := reactutil.FindVariableByName(ctx, node, name)
		if init == nil {
			return false
		}
		if reactutil.Is(init, "Identifier") && reactutil.NameIs(init, reactPragma) {
			return true
		}
		if m, ok := init.(*ast.MemberExpression); ok && reactutil.Is(m.Object, "Identifier") && reactutil.NameIs(m.Object, reactPragma) &&
			reactutil.Is(m.Property, "Identifier") && reactutil.NameIs(m.Property, fragmentPragma) {
			return true
		}
		if callee := reactutil.Child(init, "callee"); callee != nil && reactutil.NameIs(callee, "require") {
			args := reactutil.Children(init, "arguments")
			if len(args) > 0 {
				if lit, ok := args[0].(*ast.Literal); ok && lit.Value == "react" {
					return true
				}
			}
		}
		return false
	}

	var jsxElements []*ast.JSXElement
	fragmentNames := map[string]bool{reactPragma + "." + fragmentPragma: true}

	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			jsxElements = append(jsxElements, n.(*ast.JSXElement))
		},
		"JSXFragment": func(n ast.Node) {
			if reportOnReactVersion(n) {
				return
			}
			if configuration != "element" {
				return
			}
			node := n.(*ast.JSXFragment)
			d := linter.ReportDescriptor{Node: node, MessageID: "preferPragma", Data: data}
			if node.ClosingFragment != nil && node.OpeningFragment != nil {
				d.Fix = func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(node, replaced(node, node.OpeningFragment, openFragLong, node.ClosingFragment, closeFragLong)))
				}
			}
			ctx.Report(d)
		},
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			lit, ok := node.Source.(*ast.Literal)
			if !ok || lit.Value != "react" {
				return
			}
			for _, spec := range node.Specifiers {
				s, ok := spec.(*ast.ImportSpecifier)
				if !ok || s.Imported == nil {
					continue
				}
				if name, ok := reactutil.Name(s.Imported); ok && name == fragmentPragma && s.Local != nil {
					local, _ := reactutil.Name(s.Local)
					fragmentNames[local] = true
				}
			}
		},
		"Program:exit": func(ast.Node) {
			for _, node := range jsxElements {
				opening := node.OpeningElement.(*ast.JSXOpeningElement)
				elName := jsxastutils.ElementType(opening)
				if !fragmentNames[elName] && !refersToReactFragment(node, elName) {
					continue
				}
				if reportOnReactVersion(node) {
					continue
				}
				if configuration == "syntax" && len(opening.Attributes) == 0 {
					node := node
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferFragment", Data: data, Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						if node.ClosingElement == nil {
							return linter.Fixes(fixer.ReplaceText(node, replaced(node, node.OpeningElement, "<></>", nil, "")))
						}
						return linter.Fixes(fixer.ReplaceText(node, replaced(node, node.OpeningElement, "<>", node.ClosingElement, "</>")))
					}})
				}
			}
		},
	}
}
