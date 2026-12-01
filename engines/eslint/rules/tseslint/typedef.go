package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("typedef", typedef) }

// typedef ports the deprecated typedef.
func typedef(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	arrayDestructuring := truthy(options["arrayDestructuring"])
	arrowParameter := truthy(options["arrowParameter"])
	memberVariableDeclaration := truthy(options["memberVariableDeclaration"])
	objectDestructuring := truthy(options["objectDestructuring"])
	parameter := truthy(options["parameter"])
	propertyDeclaration := truthy(options["propertyDeclaration"])
	variableDeclaration := truthy(options["variableDeclaration"])
	variableDeclarationIgnoreFunction := options["variableDeclarationIgnoreFunction"] == true

	report := func(location ast.Node, name string) {
		if name != "" {
			ctx.Report(linter.ReportDescriptor{Node: location, MessageID: "expectedTypedefNamed", Data: map[string]any{"name": name}})
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: location, MessageID: "expectedTypedef"})
	}
	getNodeName := func(node ast.Node) string {
		if id, ok := node.(*ast.Identifier); ok {
			return id.Name
		}
		return ""
	}
	hasTypeAnnotation := func(node ast.Node) bool { return propNode(node, "typeAnnotation") != nil }
	isForOfStatementContext := func(node ast.Node) bool {
		for current := node.GetParent(); current != nil; current = current.GetParent() {
			switch current.Type() {
			case "VariableDeclarator", "VariableDeclaration", "ObjectPattern", "ArrayPattern", "Property":
			case "ForOfStatement":
				return true
			default:
				return false
			}
		}
		return false
	}
	checkParameters := func(params []ast.Node) {
		for _, param := range params {
			annotationNode := param
			switch p := param.(type) {
			case *ast.AssignmentPattern:
				annotationNode = p.Left
			case *ast.TSParameterProperty:
				annotationNode = p.Parameter
				// constructor(private param: string = "something") {}
				if assignment, ok := annotationNode.(*ast.AssignmentPattern); ok {
					annotationNode = assignment.Left
				}
			}
			if !hasTypeAnnotation(annotationNode) {
				report(param, getNodeName(param))
			}
		}
	}
	isVariableDeclarationIgnoreFunction := func(node ast.Node) bool {
		return variableDeclarationIgnoreFunction && (node.Type() == "ArrowFunctionExpression" || node.Type() == "FunctionExpression")
	}
	isAncestorHasTypeAnnotation := func(node ast.Node) bool {
		for ancestor := node.GetParent(); ancestor != nil; ancestor = ancestor.GetParent() {
			if (ancestor.Type() == "ObjectPattern" || ancestor.Type() == "ArrayPattern") && hasTypeAnnotation(ancestor) {
				return true
			}
		}
		return false
	}
	listeners := linter.Listeners{}
	if arrayDestructuring {
		listeners["ArrayPattern"] = func(node ast.Node) {
			parent := node.GetParent()
			if parent.Type() == "RestElement" && hasTypeAnnotation(parent) {
				return
			}
			if !hasTypeAnnotation(node) && !isForOfStatementContext(node) && !isAncestorHasTypeAnnotation(node) && parent.Type() != "AssignmentExpression" {
				report(node, "")
			}
		}
	}
	if arrowParameter {
		listeners["ArrowFunctionExpression"] = func(node ast.Node) {
			checkParameters(node.(*ast.ArrowFunctionExpression).Params)
		}
	}
	if memberVariableDeclaration {
		listeners["PropertyDefinition"] = func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if !(node.Value != nil && isVariableDeclarationIgnoreFunction(node.Value)) && node.TypeAnnotation == nil {
				report(node, getNodeName(node.Key))
			}
		}
	}
	if parameter {
		listeners["FunctionDeclaration, FunctionExpression"] = func(node ast.Node) {
			checkParameters(propNodes(node, "params"))
		}
	}
	if objectDestructuring {
		listeners["ObjectPattern"] = func(node ast.Node) {
			if !hasTypeAnnotation(node) && !isForOfStatementContext(node) && !isAncestorHasTypeAnnotation(node) {
				report(node, "")
			}
		}
	}
	if propertyDeclaration {
		listeners["TSIndexSignature, TSPropertySignature"] = func(node ast.Node) {
			if hasTypeAnnotation(node) {
				return
			}
			name := ""
			if signature, ok := node.(*ast.TSPropertySignature); ok {
				name = getNodeName(signature.Key)
			}
			report(node, name)
		}
	}
	listeners["VariableDeclarator"] = func(n ast.Node) {
		node := n.(*ast.VariableDeclarator)
		if !variableDeclaration || hasTypeAnnotation(node.ID) ||
			(node.ID.Type() == "ArrayPattern" && !arrayDestructuring) ||
			(node.ID.Type() == "ObjectPattern" && !objectDestructuring) ||
			(node.Init != nil && isVariableDeclarationIgnoreFunction(node.Init)) {
			return
		}
		for current := node.GetParent(); current != nil; {
			switch current.Type() {
			case "VariableDeclaration":
				current = current.GetParent()
				continue
			case "ForOfStatement", "ForInStatement":
				return
			}
			break
		}
		report(node, getNodeName(node.ID))
	}
	return listeners
}
