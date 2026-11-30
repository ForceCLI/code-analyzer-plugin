package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-mixed-enums", noMixedEnums) }

// The rule's AllowedType.
const (
	enumAllowedNumber = iota
	enumAllowedString
	enumAllowedUnknown
)

func enumMembers(node *ast.TSEnumDeclaration) []ast.Node {
	if body, ok := node.Body.(*ast.TSEnumBody); ok {
		return body.Members
	}
	return nil
}

func tsEnumMembers(decl *tsapi.Node) []*tsapi.Node {
	members := decl.AsEnumDeclaration().Members
	if members == nil {
		return nil
	}
	return members.Nodes
}

// noMixedEnums ports no-mixed-enums.
func noMixedEnums(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	collectNodeDefinitions := func(node *ast.TSEnumDeclaration) (imports []ast.Node, previousSibling *ast.TSEnumDeclaration) {
		name := node.ID.(*ast.Identifier).Name
		s := sc.GetScope(node)
		if s.Upper != nil {
			if v := s.Upper.Set[name]; v != nil {
				for _, def := range v.Defs {
					if decl, ok := def.Node.(*ast.TSEnumDeclaration); ok && decl.Range[0] < node.Range[0] && len(enumMembers(decl)) > 0 {
						previousSibling = decl
						break
					}
				}
			}
		}
		for ; s != nil; s = s.Upper {
			if v := s.Set[name]; v != nil {
				for _, def := range v.Defs {
					if def.Type == scope.DefImportBinding {
						imports = append(imports, def.Node)
					}
				}
			}
		}
		return imports, previousSibling
	}
	allowedTypeForNode := func(node *tsapi.Node) int {
		if tu.HasTypeFlags(services.Checker().GetTypeAtLocation(node), tsapi.TypeFlagsStringLike) {
			return enumAllowedString
		}
		return enumAllowedNumber
	}
	typeFromImported := func(imported ast.Node) (int, bool) {
		t := services.Checker().GetTypeAtLocation(services.ESTreeNodeToTSNode(imported))
		symbol := t.Symbol()
		if symbol == nil {
			return 0, false
		}
		decl := symbol.ValueDeclaration
		if decl == nil || decl.Kind != tsapi.KindEnumDeclaration || len(tsEnumMembers(decl)) == 0 {
			return 0, false
		}
		return allowedTypeForNode(tsEnumMembers(decl)[0]), true
	}
	memberType := func(m ast.Node) int {
		member := m.(*ast.TSEnumMember)
		if member.Initializer == nil {
			return enumAllowedNumber
		}
		switch init := member.Initializer.(type) {
		case *ast.Literal:
			if init.Bigint != "" || init.Regex != nil {
				return enumAllowedUnknown
			}
			switch init.Value.(type) {
			case float64:
				return enumAllowedNumber
			case string:
				return enumAllowedString
			}
			return enumAllowedUnknown
		case *ast.TemplateLiteral:
			return enumAllowedString
		}
		return allowedTypeForNode(services.ESTreeNodeToTSNode(member.Initializer))
	}
	desiredTypeForDefinition := func(node *ast.TSEnumDeclaration) int {
		imports, previousSibling := collectNodeDefinitions(node)
		for _, imported := range imports {
			if t, ok := typeFromImported(imported); ok {
				return t
			}
		}
		if previousSibling != nil {
			return memberType(enumMembers(previousSibling)[0])
		}
		if export, ok := node.Parent.(*ast.ExportNamedDeclaration); ok && export.Parent.Type() == "TSModuleBlock" {
			checker := services.Checker()
			declarations := checker.GetSymbolAtLocation(services.ESTreeNodeToTSNode(node.ID)).Declarations
			initializer := tsEnumMembers(declarations[0])[0].AsEnumMember().Initializer
			if initializer != nil && tu.HasTypeFlags(checker.GetTypeAtLocation(initializer), tsapi.TypeFlagsStringLike) {
				return enumAllowedString
			}
			return enumAllowedNumber
		}
		return memberType(enumMembers(node)[0])
	}
	return linter.Listeners{
		"TSEnumDeclaration": func(n ast.Node) {
			node := n.(*ast.TSEnumDeclaration)
			members := enumMembers(node)
			if len(members) == 0 {
				return
			}
			// Upstream compares with ts.TypeFlags.Unknown, which is 2 in
			// TypeScript 5, the value of AllowedType.Unknown.
			desiredType := desiredTypeForDefinition(node)
			if desiredType == enumAllowedUnknown {
				return
			}
			for _, m := range members {
				currentType := memberType(m)
				if currentType == enumAllowedUnknown {
					return
				}
				if currentType != desiredType {
					var reportNode ast.Node = m
					if init := m.(*ast.TSEnumMember).Initializer; init != nil {
						reportNode = init
					}
					ctx.Report(linter.ReportDescriptor{Node: reportNode, MessageID: "mixed"})
					return
				}
			}
		},
	}
}
