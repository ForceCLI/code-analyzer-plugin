package react

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/hook-use-state"] = detect(hookUseState)
}

var useStateCaseCandidate = regexp.MustCompile(`(^[a-z]+)(.*)`)

func isNodeDestructuring(node ast.Node) bool {
	return node != nil && (node.Type() == "ArrayPattern" || node.Type() == "ObjectPattern")
}

// hookUseState ports hook-use-state: a useState call that is not
// destructured into a value and a setter named set<Value>.
func hookUseState(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	allowDestructuredState := truthy(ctx.ObjectOption(0)["allowDestructuredState"])
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			parent := n.GetParent()
			if (parent != nil && parent.Type() == "ReturnStatement") || !d.isReactHookCall(n, []string{"useState"}) {
				return
			}
			decl, ok := parent.(*ast.VariableDeclarator)
			var pattern *ast.ArrayPattern
			if ok {
				pattern, _ = decl.ID.(*ast.ArrayPattern)
			}
			if pattern == nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "useStateErrorMessage"})
				return
			}
			variableNodes := pattern.Elements
			var valueVariable, setterVariable ast.Node
			if len(variableNodes) > 0 {
				valueVariable = variableNodes[0]
			}
			if len(variableNodes) > 1 {
				setterVariable = variableNodes[1]
			}
			isOnlyValueDestructuring := isNodeDestructuring(valueVariable) && !isNodeDestructuring(setterVariable)
			if allowDestructuredState && isOnlyValueDestructuring {
				return
			}
			var valueVariableName, setterVariableName any = jsvalue.Undefined, jsvalue.Undefined
			if id, ok := valueVariable.(*ast.Identifier); ok {
				valueVariableName = id.Name
			}
			if id, ok := setterVariable.(*ast.Identifier); ok {
				setterVariableName = id.Name
			}
			var expected []string
			if name, ok := valueVariableName.(string); ok && name != "" {
				if m := useStateCaseCandidate.FindStringSubmatch(name); m != nil {
					prefix, suffix := m[1], m[2]
					expected = []string{
						"set" + strings.ToUpper(prefix[:1]) + prefix[1:] + suffix,
						"set" + strings.ToUpper(prefix) + suffix,
					}
				}
			}
			setterName, _ := setterVariableName.(string)
			isSymmetric := valueVariable != nil && setterVariable != nil && contains(expected, setterName) && len(variableNodes) == 2
			if isSymmetric {
				return
			}
			suggestions := []linter.SuggestionDescriptor{{
				MessageID: "suggestPair",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					if len(expected) == 0 {
						return nil
					}
					return linter.Fixes(fixer.ReplaceTextRange(pattern.GetRange(), "["+jsvalue.ToString(valueVariableName)+", "+expected[0]+"]"))
				},
			}}
			defaultReactImportName := ""
			if len(comps.defaultReactImports) > 0 {
				defaultReactImportName = nameOf(comps.defaultReactImports[0].Local)
			}
			var useStateSpecifier, useMemoSpecifier *ast.ImportSpecifier
			for _, s := range comps.namedReactImports {
				if useStateSpecifier == nil && nameOf(s.Imported) == "useState" {
					useStateSpecifier = s
				}
			}
			isSingleGetter := valueVariable != nil && len(variableNodes) == 1
			if isSingleGetter && len(call.Arguments) == 1 {
				for _, s := range comps.namedReactImports {
					if nameOf(s.Imported) == "useMemo" {
						useMemoSpecifier = s
						break
					}
				}
				useMemoCode := "useMemo"
				if useMemoSpecifier != nil {
					useMemoCode = nameOf(useMemoSpecifier.Local)
				} else if defaultReactImportName != "" {
					useMemoCode = defaultReactImportName + ".useMemo"
				}
				memo := linter.SuggestionDescriptor{
					MessageID: "suggestMemo",
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						var fixes []linter.Fix
						if useStateSpecifier != nil && (useMemoSpecifier == nil || defaultReactImportName != "") {
							fixes = append(fixes, fixer.InsertTextAfter(useStateSpecifier, ", useMemo"))
						}
						fixes = append(fixes,
							fixer.ReplaceTextRange(pattern.GetRange(), jsvalue.ToString(valueVariableName)),
							fixer.ReplaceTextRange(call.GetRange(), useMemoCode+"(() => "+ctx.SourceCode.GetText(call.Arguments[0])+", [])"))
						return fixes
					},
				}
				suggestions = append([]linter.SuggestionDescriptor{memo}, suggestions...)
			}
			if isOnlyValueDestructuring {
				ctx.Report(linter.ReportDescriptor{Node: pattern, MessageID: "useStateErrorMessageOrAddOption"})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: pattern, MessageID: "useStateErrorMessage", Suggest: suggestions})
		},
	}
}
