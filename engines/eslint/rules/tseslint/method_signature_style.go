package tseslint

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("method-signature-style", methodSignatureStyle) }

func propNode(node ast.Node, name string) ast.Node {
	v, _ := node.Prop(name)
	n, _ := v.(ast.Node)
	return n
}

func propBool(node ast.Node, name string) bool {
	v, _ := node.Prop(name)
	b, _ := v.(bool)
	return b
}

func propNodes(node ast.Node, name string) []ast.Node {
	v, _ := node.Prop(name)
	n, _ := v.([]ast.Node)
	return n
}

// methodSignatureStyle ports method-signature-style.
func methodSignatureStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode, _ := ctx.Option(0).(string)
	getMethodKey := func(node ast.Node) string {
		key := sc.GetText(propNode(node, "key"))
		if propBool(node, "computed") {
			key = "[" + key + "]"
		}
		if propBool(node, "optional") {
			key += "?"
		}
		return key
	}
	getMethodParams := func(node ast.Node) string {
		params := "()"
		if list := propNodes(node, "params"); len(list) > 0 {
			open := sc.GetTokenBefore(list[0], linter.Filter(astutils.IsOpeningParenToken))
			closing := sc.GetTokenAfter(list[len(list)-1], linter.Filter(astutils.IsClosingParenToken))
			params = sc.Slice(open.Range[0], closing.Range[1])
		}
		if tp := propNode(node, "typeParameters"); tp != nil {
			params = sc.GetText(tp) + params
		}
		return params
	}
	getMethodReturnType := func(node ast.Node) string {
		rt, ok := propNode(node, "returnType").(*ast.TSTypeAnnotation)
		if !ok || rt == nil {
			return "any"
		}
		return sc.GetText(rt.TypeAnnotation)
	}
	getDelimiter := func(node ast.Node) string {
		last := sc.GetLastToken(node)
		if last != nil && (astutils.IsSemicolonToken(last) || astutils.IsCommaToken(last)) {
			return last.Value
		}
		return ""
	}
	isNodeParentModuleDeclaration := func(node ast.Node) bool {
		for p := node.GetParent(); p != nil; p = p.GetParent() {
			switch p.Type() {
			case "TSModuleDeclaration":
				return true
			case "Program":
				return false
			}
		}
		return false
	}
	returnTypeReferencesThisType := func(node ast.Node) bool {
		rt, ok := node.(*ast.TSTypeAnnotation)
		if !ok || rt == nil {
			return false
		}
		return tsutil.ForEachChildESTree(rt.TypeAnnotation, func(child ast.Node) bool { return child.Type() == "TSThisType" })
	}
	listeners := linter.Listeners{}
	if mode == "property" {
		listeners["TSMethodSignature"] = func(n ast.Node) {
			methodNode := n.(*ast.TSMethodSignature)
			if methodNode.Kind != "method" {
				return
			}
			skipFix := returnTypeReferencesThisType(methodNode.ReturnType)
			members := propNodes(methodNode.Parent, "body")
			if methodNode.Parent.Type() != "TSInterfaceBody" {
				members = propNodes(methodNode.Parent, "members")
			}
			var duplicates []ast.Node
			for _, element := range members {
				if element.Type() == "TSMethodSignature" && element != ast.Node(methodNode) && getMethodKey(element) == getMethodKey(methodNode) {
					duplicates = append(duplicates, element)
				}
			}
			isParentModule := isNodeParentModuleDeclaration(methodNode)
			report := linter.ReportDescriptor{Node: methodNode, MessageID: "errorMethod"}
			if len(duplicates) > 0 {
				if !isParentModule && !skipFix {
					report.Fix = func(f *linter.RuleFixer) []linter.Fix {
						methodNodes := append([]ast.Node{methodNode}, duplicates...)
						sort.SliceStable(methodNodes, func(i, j int) bool { return methodNodes[i].GetRange()[0] < methodNodes[j].GetRange()[0] })
						var types []string
						for _, node := range methodNodes {
							types = append(types, "("+getMethodParams(node)+" => "+getMethodReturnType(node)+")")
						}
						fixes := []linter.Fix{f.ReplaceText(methodNode, getMethodKey(methodNode)+": "+strings.Join(types, " & ")+getDelimiter(methodNode))}
						for _, node := range duplicates {
							if last := sc.GetLastToken(node); last != nil {
								if next := sc.GetTokenAfter(last); next != nil {
									fixes = append(fixes, f.Remove(node), f.ReplaceTextRange(ast.Range{last.Range[1], next.Range[0]}, ""))
								}
							}
						}
						return fixes
					}
				}
				ctx.Report(report)
				return
			}
			if !isParentModule && !skipFix {
				report.Fix = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(methodNode, getMethodKey(methodNode)+": "+getMethodParams(methodNode)+" => "+getMethodReturnType(methodNode)+getDelimiter(methodNode)))
				}
			}
			ctx.Report(report)
		}
	}
	if mode == "method" {
		listeners["TSPropertySignature"] = func(n ast.Node) {
			propertyNode := n.(*ast.TSPropertySignature)
			annotation, ok := propertyNode.TypeAnnotation.(*ast.TSTypeAnnotation)
			if !ok || annotation == nil {
				return
			}
			typeNode, ok := annotation.TypeAnnotation.(*ast.TSFunctionType)
			if !ok {
				return
			}
			fix := func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(propertyNode, getMethodKey(propertyNode)+getMethodParams(typeNode)+": "+getMethodReturnType(typeNode)+getDelimiter(propertyNode)))
			}
			if propertyNode.Readonly {
				ctx.Report(linter.ReportDescriptor{Node: propertyNode, MessageID: "errorProperty", Suggest: []linter.SuggestionDescriptor{{MessageID: "convertToMethodSignature", Fix: fix}}})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: propertyNode, MessageID: "errorProperty", Fix: fix})
		}
	}
	return listeners
}
