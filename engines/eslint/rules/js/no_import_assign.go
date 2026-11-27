package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	objectMutationFunctions  = regexp.MustCompile(`^(?:assign|definePropert(?:y|ies)|freeze|setPrototypeOf)$`)
	reflectMutationFunctions = regexp.MustCompile(`^(?:(?:define|delete)Property|set(?:PrototypeOf)?)$`)
	objectName               = regexp.MustCompile(`^Object$`)
	reflectName              = regexp.MustCompile(`^Reflect$`)
)

func isAssignmentLeft(node ast.Node) bool {
	switch p := node.GetParent().(type) {
	case *ast.AssignmentExpression:
		return p.Left == node
	case *ast.ArrayPattern, *ast.RestElement:
		return true
	case *ast.Property:
		return p.Value == node && p.GetParent().Type() == "ObjectPattern"
	case *ast.AssignmentPattern:
		return p.Left == node
	}
	return false
}

func isOperandOfMutationUnaryOperator(node ast.Node) bool {
	argument := node
	if node.GetParent().Type() == "ChainExpression" {
		argument = node.GetParent()
	}
	switch p := argument.GetParent().(type) {
	case *ast.UpdateExpression:
		return p.Argument == argument
	case *ast.UnaryExpression:
		return p.Operator == "delete" && p.Argument == argument
	}
	return false
}

func isIterationVariable(node ast.Node) bool {
	switch p := node.GetParent().(type) {
	case *ast.ForInStatement:
		return p.Left == node
	case *ast.ForOfStatement:
		return p.Left == node
	}
	return false
}

func isArgumentOfWellKnownMutationFunction(node ast.Node, s *scope.Scope) bool {
	call, ok := node.GetParent().(*ast.CallExpression)
	if !ok || len(call.Arguments) == 0 || call.Arguments[0] != node {
		return false
	}
	callee := astutils.SkipChainExpression(call.Callee)
	if !astutils.IsSpecificMemberAccessMatch(callee, objectName, objectMutationFunctions) &&
		!astutils.IsSpecificMemberAccessMatch(callee, reflectName, reflectMutationFunctions) {
		return false
	}
	variable := astutils.FindVariableOfNode(s, callee.(*ast.MemberExpression).Object)
	return variable != nil && variable.Scope.Type == scope.TypeGlobal
}

func isMemberWrite(id ast.Node, s *scope.Scope) bool {
	if member, ok := id.GetParent().(*ast.MemberExpression); ok && member.Object == id &&
		(isAssignmentLeft(member) || isOperandOfMutationUnaryOperator(member) || isIterationVariable(member)) {
		return true
	}
	return isArgumentOfWellKnownMutationFunction(id, s)
}

func getWriteNode(id ast.Node) ast.Node {
	for node := id.GetParent(); node != nil; node = node.GetParent() {
		switch node.Type() {
		case "AssignmentExpression", "UpdateExpression", "UnaryExpression", "CallExpression", "ForInStatement", "ForOfStatement":
			return node
		}
	}
	return id
}

// noImportAssign ports no-import-assign.
func noImportAssign(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"ImportDeclaration": func(node ast.Node) {
			s := sc.GetScope(node)
			for _, variable := range sc.GetDeclaredVariables(node) {
				shouldCheckMembers := false
				for _, d := range variable.Defs {
					if d.Node.Type() == "ImportNamespaceSpecifier" {
						shouldCheckMembers = true
					}
				}
				var prevIDNode ast.Node
				for _, reference := range variable.References {
					idNode := reference.Identifier
					// A default value in a destructuring assignment gives
					// two write references for one identifier.
					if idNode == prevIDNode {
						continue
					}
					prevIDNode = idNode
					name := idNode.(*ast.Identifier).Name
					if reference.IsWrite() {
						ctx.Report(linter.ReportDescriptor{Node: getWriteNode(idNode), MessageID: "readonly", Data: map[string]any{"name": name}})
					} else if shouldCheckMembers && isMemberWrite(idNode, s) {
						ctx.Report(linter.ReportDescriptor{Node: getWriteNode(idNode), MessageID: "readonlyMember", Data: map[string]any{"name": name}})
					}
				}
			}
		},
	}
}
