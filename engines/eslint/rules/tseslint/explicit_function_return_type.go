package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("explicit-function-return-type", explicitFunctionReturnType) }

type explicitFunctionReturnTypeOptions struct {
	explicitReturnTypeOptions
	AllowConciseArrowFunctionExpressionsStartingWithVoid bool     `json:"allowConciseArrowFunctionExpressionsStartingWithVoid"`
	AllowedNames                                         []string `json:"allowedNames"`
	AllowFunctionsWithoutTypeParameters                  bool     `json:"allowFunctionsWithoutTypeParameters"`
	AllowIIFEs                                           bool     `json:"allowIIFEs"`
}

// explicitFunctionReturnType ports explicit-function-return-type.
func explicitFunctionReturnType(ctx *linter.RuleContext) linter.Listeners {
	var options explicitFunctionReturnTypeOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	sc := ctx.SourceCode
	var stack []*functionInfo
	enterFunction := func(node ast.Node) {
		stack = append(stack, &functionInfo{node: node})
	}
	pop := func() *functionInfo {
		info := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return info
	}
	isAllowedFunction := func(node ast.Node) bool {
		if options.AllowFunctionsWithoutTypeParameters && nodeProp(node, "typeParameters") == nil {
			return true
		}
		if options.AllowIIFEs && node.GetParent().Type() == "CallExpression" {
			return true
		}
		if len(options.AllowedNames) == 0 {
			return false
		}
		switch node.Type() {
		case "ArrowFunctionExpression", "FunctionExpression":
			funcName := ""
			if id, ok := nodeProp(node, "id").(*ast.Identifier); ok && id.Name != "" {
				funcName = id.Name
			} else {
				switch parent := node.GetParent().(type) {
				case *ast.VariableDeclarator:
					if id, ok := parent.ID.(*ast.Identifier); ok {
						funcName = id.Name
					}
				case *ast.MethodDefinition, *ast.PropertyDefinition, *ast.Property:
					if id, ok := nodeProp(parent, "key").(*ast.Identifier); ok && !tsutil.IsComputed(parent) {
						funcName = id.Name
					}
				}
			}
			if funcName != "" && slices.Contains(options.AllowedNames, funcName) {
				return true
			}
		}
		if fn, ok := node.(*ast.FunctionDeclaration); ok {
			if id, ok := fn.ID.(*ast.Identifier); ok && slices.Contains(options.AllowedNames, id.Name) {
				return true
			}
		}
		return false
	}
	report := func(node ast.Node) func(ast.SourceLocation) {
		return func(loc ast.SourceLocation) {
			ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(loc), Node: node, MessageID: "missingReturnType"})
		}
	}
	exitFunctionExpression := func(node ast.Node) {
		info := pop()
		if arrow, ok := node.(*ast.ArrowFunctionExpression); ok && options.AllowConciseArrowFunctionExpressionsStartingWithVoid && arrow.Expression {
			if u, ok := arrow.Body.(*ast.UnaryExpression); ok && u.Operator == "void" {
				return
			}
		}
		if isAllowedFunction(node) {
			return
		}
		if options.AllowTypedFunctionExpressions && (isValidFunctionExpressionReturnType(node, options.explicitReturnTypeOptions) || ancestorHasReturnType(node)) {
			return
		}
		checkFunctionReturnType(*info, options.explicitReturnTypeOptions, sc, report(node))
	}
	return linter.Listeners{
		"ArrowFunctionExpression, FunctionExpression, FunctionDeclaration": enterFunction,
		"ArrowFunctionExpression:exit":                                     exitFunctionExpression,
		"FunctionDeclaration:exit": func(node ast.Node) {
			info := pop()
			if isAllowedFunction(node) {
				return
			}
			if options.AllowTypedFunctionExpressions && returnTypeOf(node) != nil {
				return
			}
			checkFunctionReturnType(*info, options.explicitReturnTypeOptions, sc, report(node))
		},
		"FunctionExpression:exit": exitFunctionExpression,
		"ReturnStatement": func(node ast.Node) {
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.returns = append(top.returns, node.(*ast.ReturnStatement))
			}
		},
	}
}
