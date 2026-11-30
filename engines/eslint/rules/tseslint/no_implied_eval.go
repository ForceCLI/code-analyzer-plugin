package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-implied-eval", noImpliedEval) }

const functionConstructor = "Function"

var (
	impliedEvalGlobalCandidates = map[string]bool{"global": true, "globalThis": true, "window": true}
	evalLikeFunctions           = map[string]bool{"execScript": true, "setImmediate": true, "setInterval": true, "setTimeout": true}
)

// noImpliedEval ports no-implied-eval.
func noImpliedEval(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()

	getCalleeName := func(node ast.Node) (string, bool) {
		switch n := node.(type) {
		case *ast.Identifier:
			return n.Name, true
		case *ast.MemberExpression:
			object, ok := n.Object.(*ast.Identifier)
			if !ok || !impliedEvalGlobalCandidates[object.Name] {
				return "", false
			}
			switch p := n.Property.(type) {
			case *ast.Identifier:
				return p.Name, true
			case *ast.Literal:
				if s, ok := p.Value.(string); ok {
					return s, true
				}
			}
		}
		return "", false
	}
	isFunctionType := func(node ast.Node) bool {
		t := services.GetTypeAtLocation(node)
		if symbol := t.Symbol(); symbol != nil && symbol.Flags&(tsapi.SymbolFlagsFunction|tsapi.SymbolFlagsMethod) != 0 {
			return true
		}
		if tu.IsBuiltinSymbolLike(services.Program, checker, t, functionConstructor) {
			return true
		}
		return len(checker.GetSignaturesOfType(t, tsapi.SignatureKindCall)) > 0
	}
	var isBind func(node ast.Node) bool
	isBind = func(node ast.Node) bool {
		if m, ok := node.(*ast.MemberExpression); ok {
			return isBind(m.Property)
		}
		id, ok := node.(*ast.Identifier)
		return ok && id.Name == "bind"
	}
	isFunction := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression:
			return true
		case *ast.Literal, *ast.TemplateLiteral:
			return false
		case *ast.CallExpression:
			return isBind(n.Callee) || isFunctionType(node)
		}
		return isFunctionType(node)
	}
	checkImpliedEval := func(node, callee ast.Node, args []ast.Node) {
		calleeName, ok := getCalleeName(callee)
		if !ok {
			return
		}
		if calleeName == functionConstructor {
			t := services.GetTypeAtLocation(callee)
			if t.Symbol() == nil || tu.IsBuiltinSymbolLike(services.Program, checker, t, "FunctionConstructor") {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noFunctionConstructor"})
				return
			}
		}
		if len(args) == 0 {
			return
		}
		handler := args[0]
		if evalLikeFunctions[calleeName] && !isFunction(handler) && tsutil.IsReferenceToGlobalFunction(calleeName, node, ctx.SourceCode) {
			ctx.Report(linter.ReportDescriptor{Node: handler, MessageID: "noImpliedEvalError"})
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			checkImpliedEval(node, node.Callee, node.Arguments)
		},
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			checkImpliedEval(node, node.Callee, node.Arguments)
		},
	}
}
