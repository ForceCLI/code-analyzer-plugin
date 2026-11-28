package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-indexed-object-style", consistentIndexedObjectStyle) }

// consistentIndexedObjectStyle ports consistent-indexed-object-style.
func consistentIndexedObjectStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode, _ := ctx.Option(0).(string)
	hasUnpreservedComments := func(node ast.Node, preserved ...ast.Node) bool {
		for _, comment := range sc.GetCommentsInside(node) {
			all := true
			for _, target := range preserved {
				if target == nil {
					continue
				}
				r := target.GetRange()
				if !(comment.Range[0] < r[0] || comment.Range[1] > r[1]) {
					all = false
					break
				}
			}
			if all {
				return true
			}
		}
		return false
	}
	checkMembers := func(members []ast.Node, node ast.Node, parentID ast.Node, prefix, postfix string, safeFix bool) {
		if len(members) != 1 {
			return
		}
		member, ok := members[0].(*ast.TSIndexSignature)
		if !ok || len(member.Parameters) == 0 {
			return
		}
		parameter, ok := member.Parameters[0].(*ast.Identifier)
		if !ok {
			return
		}
		keyType, ok := parameter.TypeAnnotation.(*ast.TSTypeAnnotation)
		if !ok || keyType == nil {
			return
		}
		valueType, ok := member.TypeAnnotation.(*ast.TSTypeAnnotation)
		if !ok || valueType == nil {
			return
		}
		if id, ok := parentID.(*ast.Identifier); ok {
			superVar := astutils.FindVariable(sc.GetScope(id), id.Name)
			if superVar != nil && indexedObjectIsDeeplyReferencingType(node, superVar, map[ast.Node]bool{id: true}) {
				return
			}
		}
		fixOrSuggest := "fix"
		if !safeFix {
			fixOrSuggest = "none"
		} else if hasUnpreservedComments(node, keyType.TypeAnnotation, valueType.TypeAnnotation) {
			fixOrSuggest = "suggest"
		}
		ctx.Report(getFixOrSuggest(linter.ReportDescriptor{Node: node, MessageID: "preferRecord"}, fixOrSuggest, linter.SuggestionDescriptor{
			MessageID: "preferRecordSuggestion",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				key := sc.GetText(keyType.TypeAnnotation)
				value := sc.GetText(valueType.TypeAnnotation)
				record := "Record<" + key + ", " + value + ">"
				if member.Readonly {
					record = "Readonly<" + record + ">"
				}
				return linter.Fixes(f.ReplaceText(node, prefix+record+postfix))
			},
		}))
	}
	listeners := linter.Listeners{}
	if mode == "index-signature" {
		listeners["TSTypeReference"] = func(n ast.Node) {
			node := n.(*ast.TSTypeReference)
			typeName, ok := node.TypeName.(*ast.Identifier)
			if !ok || typeName.Name != "Record" {
				return
			}
			args, ok := node.TypeArguments.(*ast.TSTypeParameterInstantiation)
			if !ok || args == nil || len(args.Params) != 2 {
				return
			}
			params := args.Params
			indexType := params[0].Type()
			shouldFix := indexType == "TSStringKeyword" || indexType == "TSNumberKeyword" || indexType == "TSSymbolKeyword"
			fixOrSuggest := "suggest"
			if shouldFix && !hasUnpreservedComments(node, params[0], params[1]) {
				fixOrSuggest = "fix"
			}
			ctx.Report(getFixOrSuggest(linter.ReportDescriptor{Node: node, MessageID: "preferIndexSignature"}, fixOrSuggest, linter.SuggestionDescriptor{
				MessageID: "preferIndexSignatureSuggestion",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(node, "{ [key: "+sc.GetText(params[0])+"]: "+sc.GetText(params[1])+" }"))
				},
			}))
		}
	}
	if mode == "record" {
		listeners["TSInterfaceDeclaration"] = func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			genericTypes := ""
			if tp, ok := node.TypeParameters.(*ast.TSTypeParameterDeclaration); ok && tp != nil && len(tp.Params) > 0 {
				var texts []string
				for _, p := range tp.Params {
					texts = append(texts, sc.GetText(p))
				}
				genericTypes = "<" + strings.Join(texts, ", ") + ">"
			}
			id := node.ID.(*ast.Identifier)
			body := node.Body.(*ast.TSInterfaceBody)
			checkMembers(body.Body, node, node.ID, "type "+id.Name+genericTypes+" = ", ";", len(node.Extends) == 0 && node.Parent.Type() != "ExportDefaultDeclaration")
		}
		listeners["TSMappedType"] = func(n ast.Node) {
			node := n.(*ast.TSMappedType)
			key := node.Key.(*ast.Identifier)
			var keyVar *scope.Variable
			for _, v := range sc.GetScope(key).Variables {
				if v.Name == key.Name && v.IsTypeVariable() {
					keyVar = v
					break
				}
			}
			if keyVar == nil {
				panic(linter.TypeError("Non-null Assertion Failed: key type parameter must be a defined type variable in its scope"))
			}
			for _, ref := range keyVar.References {
				if ref.IsTypeReference {
					return
				}
			}
			constraint := node.Constraint
			if op, ok := constraint.(*ast.TSTypeOperator); ok && op.Operator == "keyof" && !tsutil.IsParenthesized(constraint, sc) {
				return
			}
			if decl := indexedObjectFindParentDeclaration(node); decl != nil {
				if parentID, ok := decl.ID.(*ast.Identifier); ok {
					superVar := astutils.FindVariable(sc.GetScope(key), parentID.Name)
					if superVar != nil && indexedObjectIsDeeplyReferencingType(node.Parent, superVar, map[ast.Node]bool{parentID: true}) {
						return
					}
				}
			}
			fixOrSuggest := "fix"
			if node.Readonly == "-" {
				fixOrSuggest = "none"
			} else if hasUnpreservedComments(node, constraint, node.TypeAnnotation) {
				fixOrSuggest = "suggest"
			}
			ctx.Report(getFixOrSuggest(linter.ReportDescriptor{Node: node, MessageID: "preferRecord"}, fixOrSuggest, linter.SuggestionDescriptor{
				MessageID: "preferRecordSuggestion",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					valueType := "any"
					if node.TypeAnnotation != nil {
						valueType = sc.GetText(node.TypeAnnotation)
					}
					recordText := "Record<" + sc.GetText(constraint) + ", " + valueType + ">"
					if node.Optional == "+" || node.Optional == true {
						recordText = "Partial<" + recordText + ">"
					} else if node.Optional == "-" {
						recordText = "Required<" + recordText + ">"
					}
					if node.Readonly == "+" || node.Readonly == true {
						recordText = "Readonly<" + recordText + ">"
					}
					return linter.Fixes(f.ReplaceText(node, recordText))
				},
			}))
		}
		listeners["TSTypeLiteral"] = func(n ast.Node) {
			node := n.(*ast.TSTypeLiteral)
			var parentID ast.Node
			if decl := indexedObjectFindParentDeclaration(node); decl != nil {
				parentID = decl.ID
			}
			checkMembers(node.Members, node, parentID, "", "", true)
		}
	}
	return listeners
}

func indexedObjectFindParentDeclaration(node ast.Node) *ast.TSTypeAliasDeclaration {
	parent := node.GetParent()
	if parent != nil && parent.Type() != "TSTypeAnnotation" {
		if decl, ok := parent.(*ast.TSTypeAliasDeclaration); ok {
			return decl
		}
		return indexedObjectFindParentDeclaration(parent)
	}
	return nil
}

func indexedObjectIsDeeplyReferencingType(node ast.Node, superVar *scope.Variable, visited map[ast.Node]bool) bool {
	if node == nil || visited[node] {
		return false
	}
	visited[node] = true
	anyOf := func(nodes ...ast.Node) bool {
		for _, n := range nodes {
			if indexedObjectIsDeeplyReferencingType(n, superVar, visited) {
				return true
			}
		}
		return false
	}
	switch n := node.(type) {
	case *ast.TSTypeLiteral:
		return anyOf(n.Members...)
	case *ast.TSTypeAliasDeclaration:
		return anyOf(n.TypeAnnotation)
	case *ast.TSIndexedAccessType:
		return anyOf(n.IndexType, n.ObjectType)
	case *ast.TSMappedType:
		if n.TypeAnnotation != nil {
			return anyOf(n.TypeAnnotation)
		}
	case *ast.TSConditionalType:
		return anyOf(n.CheckType, n.ExtendsType, n.FalseType, n.TrueType)
	case *ast.TSUnionType:
		return anyOf(n.Types...)
	case *ast.TSIntersectionType:
		return anyOf(n.Types...)
	case *ast.TSInterfaceDeclaration:
		return anyOf(n.Body.(*ast.TSInterfaceBody).Body...)
	case *ast.TSTypeAnnotation:
		return anyOf(n.TypeAnnotation)
	case *ast.TSIndexSignature:
		if n.TypeAnnotation != nil {
			return anyOf(n.TypeAnnotation)
		}
	case *ast.TSTypeParameterInstantiation:
		return anyOf(n.Params...)
	case *ast.TSTypeReference:
		if anyOf(n.TypeName) {
			return true
		}
		if n.TypeArguments != nil && anyOf(n.TypeArguments) {
			return true
		}
	case *ast.Identifier:
		for _, ref := range superVar.References {
			if isNodeEqual(ref.Identifier, n) {
				return true
			}
		}
		if refVar := astutils.FindVariable(superVar.Scope, n.Name); refVar != nil {
			for _, def := range refVar.Defs {
				if indexedObjectIsDeeplyReferencingType(def.Node, superVar, visited) {
					return true
				}
			}
		}
	}
	return false
}
