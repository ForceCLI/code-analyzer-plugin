package typeutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// BaseMemberType is a result of GetBaseTypesOfClassMember.
type BaseMemberType struct {
	BaseMemberType *tsapi.Type
	BaseType       *tsapi.Type
	// HeritageToken is the kind of the heritage clause's keyword
	// (KindExtendsKeyword or KindImplementsKeyword).
	HeritageToken tsapi.Kind
}

// GetBaseTypesOfClassMember is the plugin's getBaseTypesOfClassMember: for
// a member of a class that extends a class or implements interfaces, the
// type of the member of the same name of each base type that has one.
func GetBaseTypesOfClassMember(s *typeinfo.Services, memberNode ast.Node) []BaseMemberType {
	memberTsNode := s.ESTreeNodeToTSNode(memberNode)
	if memberTsNode == nil || memberTsNode.Name() == nil {
		return nil
	}
	c := s.Checker()
	memberSymbol := c.GetSymbolAtLocation(memberTsNode.Name())
	if memberSymbol == nil {
		return nil
	}
	classNode := memberTsNode.Parent
	var clauses *tsapi.NodeList
	switch classNode.Kind {
	case tsapi.KindClassDeclaration:
		clauses = classNode.AsClassDeclaration().HeritageClauses
	case tsapi.KindClassExpression:
		clauses = classNode.AsClassExpression().HeritageClauses
	}
	if clauses == nil {
		return nil
	}
	var out []BaseMemberType
	for _, clause := range clauses.Nodes {
		heritage := clause.AsHeritageClause()
		for _, baseTypeNode := range heritage.Types.Nodes {
			baseType := c.GetTypeAtLocation(baseTypeNode)
			baseMemberSymbol := c.GetPropertyOfType(baseType, memberSymbol.Name)
			if baseMemberSymbol == nil {
				continue
			}
			out = append(out, BaseMemberType{
				BaseMemberType: c.GetTypeOfSymbolAtLocation(baseMemberSymbol, memberTsNode),
				BaseType:       baseType,
				HeritageToken:  heritage.Token,
			})
		}
	}
	return out
}
