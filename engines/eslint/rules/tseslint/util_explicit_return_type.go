package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports dist/util/explicitReturnTypeUtils.js.

// functionInfo is the FunctionInfo of explicitReturnTypeUtils: a function
// and the return statements directly inside it.
type functionInfo struct {
	node    ast.Node
	returns []*ast.ReturnStatement
}

// explicitReturnTypeOptions are the options that explicitReturnTypeUtils
// reads.
type explicitReturnTypeOptions struct {
	AllowExpressions                          bool `json:"allowExpressions"`
	AllowTypedFunctionExpressions             bool `json:"allowTypedFunctionExpressions"`
	AllowHigherOrderFunctions                 bool `json:"allowHigherOrderFunctions"`
	AllowDirectConstAssertionInArrowFunctions bool `json:"allowDirectConstAssertionInArrowFunctions"`
}

func returnTypeOf(node ast.Node) ast.Node {
	return nodeProp(node, "returnType")
}

func isVariableDeclaratorWithTypeAnnotation(node ast.Node) bool {
	d, ok := node.(*ast.VariableDeclarator)
	return ok && nodeProp(d.ID, "typeAnnotation") != nil
}

func isPropertyDefinitionWithTypeAnnotation(node ast.Node) bool {
	p, ok := node.(*ast.PropertyDefinition)
	return ok && p.TypeAnnotation != nil
}

// isFunctionArgument: callee is nil when upstream passes undefined, which
// makes every call expression a typed parent.
func isFunctionArgument(parent, callee ast.Node) bool {
	call, ok := parent.(*ast.CallExpression)
	return ok && call.Callee != callee
}

func isTypedJSX(node ast.Node) bool {
	return node.Type() == "JSXExpressionContainer" || node.Type() == "JSXSpreadAttribute"
}

func isTypedParent(parent, callee ast.Node) bool {
	return tsutil.IsTypeAssertion(parent) ||
		isVariableDeclaratorWithTypeAnnotation(parent) ||
		isDefaultFunctionParameterWithTypeAnnotation(parent) ||
		isPropertyDefinitionWithTypeAnnotation(parent) ||
		isFunctionArgument(parent, callee) ||
		isTypedJSX(parent)
}

func isDefaultFunctionParameterWithTypeAnnotation(node ast.Node) bool {
	p, ok := node.(*ast.AssignmentPattern)
	return ok && nodeProp(p.Left, "typeAnnotation") != nil
}

func isConstructorArgument(node ast.Node) bool {
	return node.Type() == "NewExpression"
}

func isPropertyOfObjectWithType(property ast.Node) bool {
	p, ok := property.(*ast.Property)
	if !ok {
		return false
	}
	objectExpr := p.Parent
	if objectExpr == nil || objectExpr.Type() != "ObjectExpression" {
		return false
	}
	parent := objectExpr.GetParent()
	return isTypedParent(parent, nil) || isPropertyOfObjectWithType(parent)
}

// doesImmediatelyReturnFunctionExpression reports whether a function
// returns a function expression right away.
func doesImmediatelyReturnFunctionExpression(info functionInfo) bool {
	if arrow, ok := info.node.(*ast.ArrowFunctionExpression); ok && tsutil.IsFunction(arrow.Body) {
		return true
	}
	if len(info.returns) == 0 {
		return false
	}
	for _, r := range info.returns {
		if r.Argument == nil || !tsutil.IsFunction(r.Argument) {
			return false
		}
	}
	return true
}

func isConstAssertion(node ast.Node) bool {
	if !tsutil.IsTypeAssertion(node) {
		return false
	}
	ref, ok := nodeProp(node, "typeAnnotation").(*ast.TSTypeReference)
	if !ok {
		return false
	}
	id, ok := ref.TypeName.(*ast.Identifier)
	return ok && id.Name == "const"
}

// isTypedFunctionExpression reports whether a function expression is
// typed by its context.
func isTypedFunctionExpression(node ast.Node, options explicitReturnTypeOptions) bool {
	if !options.AllowTypedFunctionExpressions {
		return false
	}
	parent := node.GetParent()
	return isTypedParent(parent, node) || isPropertyOfObjectWithType(parent) || isConstructorArgument(parent)
}

// isValidFunctionExpressionReturnType reports whether a function
// expression's return type is typed or allowed by the options.
func isValidFunctionExpressionReturnType(node ast.Node, options explicitReturnTypeOptions) bool {
	if isTypedFunctionExpression(node, options) {
		return true
	}
	switch node.GetParent().Type() {
	case "VariableDeclarator", "MethodDefinition", "ExportDefaultDeclaration", "PropertyDefinition":
	default:
		if options.AllowExpressions {
			return true
		}
	}
	arrow, ok := node.(*ast.ArrowFunctionExpression)
	if !options.AllowDirectConstAssertionInArrowFunctions || !ok {
		return false
	}
	body := arrow.Body
	for {
		s, ok := body.(*ast.TSSatisfiesExpression)
		if !ok {
			break
		}
		body = s.Expression
	}
	return isConstAssertion(body)
}

func isValidFunctionReturnType(info functionInfo, options explicitReturnTypeOptions) bool {
	if options.AllowHigherOrderFunctions && doesImmediatelyReturnFunctionExpression(info) {
		return true
	}
	parent := info.node.GetParent()
	return returnTypeOf(info.node) != nil || tsutil.IsConstructor(parent) || tsutil.IsSetter(parent)
}

// checkFunctionReturnType reports a function without a return type at the
// location of its head.
func checkFunctionReturnType(info functionInfo, options explicitReturnTypeOptions, sc *linter.SourceCode, report func(ast.SourceLocation)) {
	if isValidFunctionReturnType(info, options) {
		return
	}
	report(tsutil.GetFunctionHeadLoc(info.node, sc))
}

// checkFunctionExpressionReturnType is checkFunctionExpressionReturnType.
func checkFunctionExpressionReturnType(info functionInfo, options explicitReturnTypeOptions, sc *linter.SourceCode, report func(ast.SourceLocation)) {
	if isValidFunctionExpressionReturnType(info.node, options) {
		return
	}
	checkFunctionReturnType(info, options, sc, report)
}

// ancestorHasReturnType reports whether a function that is returned has an
// enclosing function or typed variable or property that types it.
func ancestorHasReturnType(node ast.Node) bool {
	ancestor := node.GetParent()
	if p, ok := ancestor.(*ast.Property); ok {
		ancestor = p.Value
	}
	isReturnStatement := ancestor.Type() == "ReturnStatement"
	isBodylessArrow := false
	if arrow, ok := ancestor.(*ast.ArrowFunctionExpression); ok {
		isBodylessArrow = arrow.Body.Type() != "BlockStatement"
	}
	if !isReturnStatement && !isBodylessArrow {
		return false
	}
	for ancestor != nil {
		switch a := ancestor.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.FunctionDeclaration:
			if returnTypeOf(a) != nil {
				return true
			}
		case *ast.VariableDeclarator:
			return nodeProp(a.ID, "typeAnnotation") != nil
		case *ast.PropertyDefinition:
			return a.TypeAnnotation != nil
		case *ast.ExpressionStatement:
			return false
		}
		ancestor = ancestor.GetParent()
	}
	return false
}
