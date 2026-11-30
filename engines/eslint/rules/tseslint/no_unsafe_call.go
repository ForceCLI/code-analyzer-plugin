package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-call", noUnsafeCall) }

// noUnsafeCall ports no-unsafe-call.
func noUnsafeCall(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	isNoImplicitThis := tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "noImplicitThis")
	checkCall := func(node, reportingNode ast.Node, unsafeMessageID, errorMessageID string) {
		t := tu.GetConstrainedTypeAtLocation(services, node)
		if tu.IsTypeAnyType(t) {
			if !isNoImplicitThis {
				// this(), this.foo() or this.foo[bar]()
				if thisExpression := tsutil.GetThisExpression(node); thisExpression != nil && tu.IsTypeAnyType(tu.GetConstrainedTypeAtLocation(services, thisExpression)) {
					unsafeMessageID = "unsafeCallThis"
					errorMessageID = "errorCallThis"
				}
			}
			messageID := unsafeMessageID
			if tu.IsIntrinsicErrorType(t) {
				messageID = errorMessageID
			}
			ctx.Report(linter.ReportDescriptor{Node: reportingNode, MessageID: messageID, Data: map[string]any{"type": "an `any`"}})
			return
		}
		if tu.IsBuiltinSymbolLike(services.Program, checker, t, "Function") {
			// Function and its subtypes may be constructed when they have a
			// construct signature or a call signature that does not return
			// void, and called when they have a call or construct signature.
			if len(checker.GetConstructSignatures(t)) > 0 {
				return
			}
			callSignatures := checker.GetCallSignatures(t)
			if unsafeMessageID == "unsafeNew" {
				for _, signature := range callSignatures {
					if !tu.HasTypeFlags(checker.GetReturnTypeOfSignature(signature), tsapi.TypeFlagsVoid) {
						return
					}
				}
			} else if len(callSignatures) > 0 {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: reportingNode, MessageID: unsafeMessageID, Data: map[string]any{"type": "a `Function`"}})
		}
	}
	return linter.Listeners{
		"CallExpression > *.callee": func(n ast.Node) {
			checkCall(n, n, "unsafeCall", "errorCall")
		},
		"NewExpression": func(n ast.Node) {
			checkCall(n.(*ast.NewExpression).Callee, n, "unsafeNew", "errorNew")
		},
		"TaggedTemplateExpression > *.tag": func(n ast.Node) {
			checkCall(n, n, "unsafeTemplateTag", "errorTemplateTag")
		},
	}
}
