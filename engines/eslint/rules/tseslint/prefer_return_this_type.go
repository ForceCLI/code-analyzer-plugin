package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-return-this-type", preferReturnThisType) }

// preferReturnThisType ports prefer-return-this-type.
func preferReturnThisType(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)

	var tryGetNameInType func(name string, typeNode ast.Node) ast.Node
	tryGetNameInType = func(name string, typeNode ast.Node) ast.Node {
		switch t := typeNode.(type) {
		case *ast.TSTypeReference:
			if id, ok := t.TypeName.(*ast.Identifier); ok && id.Name == name {
				return t
			}
		case *ast.TSUnionType:
			for _, part := range t.Types {
				if found := tryGetNameInType(name, part); found != nil {
					return found
				}
			}
		}
		return nil
	}
	// thisTypeOf is TypeScript's `type.thisType`, which only class and
	// interface types have.
	thisTypeOf := func(t *tsapi.Type) *tsapi.Type {
		if t.Flags()&tsapi.TypeFlagsObject == 0 || t.ObjectFlags()&tsapi.ObjectFlagsClassOrInterface == 0 {
			return nil
		}
		if it := t.AsInterfaceType(); it != nil {
			return it.ThisType()
		}
		return nil
	}
	isFunctionReturningThis := func(originalFunc ast.Node, params []ast.Node, originalClass ast.Node) bool {
		if len(params) > 0 {
			if id, ok := params[0].(*ast.Identifier); ok && id.Name == "this" {
				return false
			}
		}
		fn := services.ESTreeNodeToTSNode(originalFunc)
		body := fn.Body()
		if body == nil {
			return false
		}
		checker := services.Checker()
		classType := services.GetTypeAtLocation(originalClass)
		thisType := thisTypeOf(classType)
		if body.Kind != tsapi.KindBlock {
			t := checker.GetTypeAtLocation(body)
			return thisType != nil && thisType == t
		}
		hasReturnThis := false
		hasReturnClassType := false
		tsutil.ForEachReturnStatement(body, func(stmt *tsapi.Node) bool {
			expr := stmt.Expression()
			if expr == nil {
				return false
			}
			if expr.Kind == tsapi.KindThisKeyword {
				hasReturnThis = true
				return false
			}
			t := checker.GetTypeAtLocation(expr)
			if classType == t {
				hasReturnClassType = true
				return true
			}
			if thisType != nil && thisType == t {
				hasReturnThis = true
				return false
			}
			if t.Flags()&tsapi.TypeFlagsUnion != 0 && slices.Contains(t.Types(), classType) {
				hasReturnClassType = true
				return true
			}
			return false
		})
		return !hasReturnClassType && hasReturnThis
	}
	checkFunction := func(originalFunc ast.Node, originalClass ast.Node) {
		var idNode, returnTypeNode ast.Node
		switch c := originalClass.(type) {
		case *ast.ClassDeclaration:
			idNode = c.ID
		case *ast.ClassExpression:
			idNode = c.ID
		}
		var params []ast.Node
		switch f := originalFunc.(type) {
		case *ast.FunctionExpression:
			returnTypeNode, params = f.ReturnType, f.Params
		case *ast.ArrowFunctionExpression:
			returnTypeNode, params = f.ReturnType, f.Params
		case *ast.TSEmptyBodyFunctionExpression:
			returnTypeNode, params = f.ReturnType, f.Params
		}
		id, _ := idNode.(*ast.Identifier)
		returnType, _ := returnTypeNode.(*ast.TSTypeAnnotation)
		if id == nil || id.Name == "" || returnType == nil {
			return
		}
		node := tryGetNameInType(id.Name, returnType.TypeAnnotation)
		if node == nil {
			return
		}
		if isFunctionReturningThis(originalFunc, params, originalClass) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "useThisType",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(node, "this"))
				},
			})
		}
	}
	checkProperty := func(n ast.Node) {
		var value ast.Node
		switch p := n.(type) {
		case *ast.PropertyDefinition:
			value = p.Value
		case *ast.AccessorProperty:
			value = p.Value
		}
		switch value.(type) {
		case *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			checkFunction(value, n.GetParent().GetParent())
		}
	}
	return linter.Listeners{
		"ClassBody > AccessorProperty": checkProperty,
		"ClassBody > MethodDefinition": func(n ast.Node) {
			checkFunction(n.(*ast.MethodDefinition).Value, n.GetParent().GetParent())
		},
		"ClassBody > PropertyDefinition": checkProperty,
	}
}
