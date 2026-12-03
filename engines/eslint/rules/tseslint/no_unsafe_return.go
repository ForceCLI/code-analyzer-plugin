package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-return", noUnsafeReturn) }

// noUnsafeReturn ports no-unsafe-return.
func noUnsafeReturn(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	isNoImplicitThis := tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "noImplicitThis")
	const anyOrUnknown = tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown

	checkReturn := func(returnNode, reportingNode ast.Node) {
		functionNode := tsutil.GetParentFunctionNode(returnNode)
		if functionNode == nil {
			return
		}
		tsNode := services.ESTreeNodeToTSNode(returnNode)
		anyType := tu.DiscriminateAnyType(checker.GetTypeAtLocation(tsNode), checker, services.Program, tsNode)
		returnNodeType := services.GetTypeAtLocation(returnNode)
		constrainedReturnNodeType := tu.GetConstrainedTypeAtLocation(services, returnNode)
		functionTSNode := services.ESTreeNodeToTSNode(functionNode)
		// The return type of a function expression does not follow the
		// type it is assigned to (const f: () => Set<string> = () => new
		// Set<any>() returns Set<any>), so its contextual type is used.
		var functionType *tsapi.Type
		if functionTSNode.Kind == tsapi.KindFunctionExpression || functionTSNode.Kind == tsapi.KindArrowFunction {
			functionType = tu.GetContextualType(checker, functionTSNode)
		} else {
			functionType = services.GetTypeAtLocation(functionNode)
		}
		if functionType == nil {
			functionType = services.GetTypeAtLocation(functionNode)
		}
		callSignatures := tu.GetCallSignaturesOfType(checker, functionType)
		async := false
		switch f := functionNode.(type) {
		case *ast.ArrowFunctionExpression:
			async = f.Async
		case *ast.FunctionExpression:
			async = f.Async
		case *ast.FunctionDeclaration:
			async = f.Async
		}
		// An explicit return type that is the type of the returned value
		// is intentional, even if unsafe.
		if functionTSNode.Type() != nil {
			for _, signature := range callSignatures {
				signatureReturnType := checker.GetReturnTypeOfSignature(signature)
				if returnNodeType == signatureReturnType || tu.IsTypeFlagSet(signatureReturnType, anyOrUnknown) {
					return
				}
				if async {
					awaitedSignatureReturnType := checker.GetAwaitedType(signatureReturnType)
					awaitedReturnNodeType := checker.GetAwaitedType(returnNodeType)
					if awaitedReturnNodeType == awaitedSignatureReturnType || (awaitedSignatureReturnType != nil && tu.IsTypeFlagSet(awaitedSignatureReturnType, anyOrUnknown)) {
						return
					}
				}
			}
		}
		if anyType != tu.AnyTypeSafe {
			// any may be returned as unknown, any[] as unknown[], and
			// Promise<any> as a promise of unknown.
			for _, signature := range callSignatures {
				functionReturnType := checker.GetReturnTypeOfSignature(signature)
				if anyType == tu.AnyTypeAny && tu.IsTypeUnknownType(functionReturnType) {
					return
				}
				if anyType == tu.AnyTypeAnyArray && tu.IsTypeUnknownArrayType(functionReturnType, checker) {
					return
				}
				if awaited := checker.GetAwaitedType(functionReturnType); awaited != nil && anyType == tu.AnyTypePromiseAny && tu.IsTypeUnknownType(awaited) {
					return
				}
			}
			if anyType == tu.AnyTypePromiseAny && !async {
				return
			}
			messageID := "unsafeReturn"
			if !isNoImplicitThis {
				// return this
				if thisExpression := tsutil.GetThisExpression(returnNode); thisExpression != nil && tu.IsTypeAnyType(tu.GetConstrainedTypeAtLocation(services, thisExpression)) {
					messageID = "unsafeReturnThis"
				}
			}
			var typeName string
			switch {
			case tu.IsIntrinsicErrorType(constrainedReturnNodeType):
				typeName = "error"
			case anyType == tu.AnyTypeAny:
				typeName = "`any`"
			case anyType == tu.AnyTypePromiseAny:
				typeName = "`Promise<any>`"
			default:
				typeName = "`any[]`"
			}
			ctx.Report(linter.ReportDescriptor{Node: reportingNode, MessageID: messageID, Data: map[string]any{"type": typeName}})
			return
		}
		signatures := checker.GetCallSignatures(functionType)
		if len(signatures) == 0 {
			return
		}
		functionReturnType := checker.GetReturnTypeOfSignature(signatures[0])
		result := tu.IsUnsafeAssignment(returnNodeType, functionReturnType, checker, returnNode)
		if result == nil {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      reportingNode,
			MessageID: "unsafeReturnAssignment",
			Data:      map[string]any{"receiver": checker.TypeToString(result.Receiver), "sender": checker.TypeToString(result.Sender)},
		})
	}
	return linter.Listeners{
		"ArrowFunctionExpression > :not(BlockStatement).body": func(n ast.Node) {
			checkReturn(n, n)
		},
		"ReturnStatement": func(n ast.Node) {
			if argument := n.(*ast.ReturnStatement).Argument; argument != nil {
				checkReturn(argument, n)
			}
		},
	}
}
