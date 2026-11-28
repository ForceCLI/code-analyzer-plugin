package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-inferrable-types", noInferrableTypes) }

var inferrableKeywordNames = map[string]string{
	"TSBigIntKeyword":    "bigint",
	"TSBooleanKeyword":   "boolean",
	"TSNullKeyword":      "null",
	"TSNumberKeyword":    "number",
	"TSStringKeyword":    "string",
	"TSSymbolKeyword":    "symbol",
	"TSUndefinedKeyword": "undefined",
}

// noInferrableTypes ports no-inferrable-types.
func noInferrableTypes(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	ignoreParameters := optionBool(option, "ignoreParameters")
	ignoreProperties := optionBool(option, "ignoreProperties")
	sc := ctx.SourceCode

	isFunctionCall := func(init ast.Node, name string) bool {
		call, ok := astutils.SkipChainExpression(init).(*ast.CallExpression)
		if !ok {
			return false
		}
		id, ok := call.Callee.(*ast.Identifier)
		return ok && id.Name == name
	}
	isLiteral := func(init ast.Node, typeName string) bool {
		lit, ok := init.(*ast.Literal)
		return ok && literalTypeOf(lit) == typeName
	}
	isIdentifier := func(init ast.Node, names ...string) bool {
		id, ok := init.(*ast.Identifier)
		if !ok {
			return false
		}
		for _, n := range names {
			if id.Name == n {
				return true
			}
		}
		return false
	}
	hasUnaryPrefix := func(init ast.Node, operators ...string) bool {
		u, ok := init.(*ast.UnaryExpression)
		if !ok {
			return false
		}
		for _, op := range operators {
			if u.Operator == op {
				return true
			}
		}
		return false
	}
	isInferrable := func(annotation, init ast.Node) bool {
		switch annotation.Type() {
		case "TSBigIntKeyword":
			unwrapped := init
			if hasUnaryPrefix(init, "-") {
				unwrapped = init.(*ast.UnaryExpression).Argument
			}
			return isFunctionCall(unwrapped, "BigInt") || unwrapped.Type() == "Literal"
		case "TSBooleanKeyword":
			return hasUnaryPrefix(init, "!") || isFunctionCall(init, "Boolean") || isLiteral(init, "boolean")
		case "TSNumberKeyword":
			unwrapped := init
			if hasUnaryPrefix(init, "+", "-") {
				unwrapped = init.(*ast.UnaryExpression).Argument
			}
			return isIdentifier(unwrapped, "Infinity", "NaN") || isFunctionCall(unwrapped, "Number") || isLiteral(unwrapped, "number")
		case "TSNullKeyword":
			lit, ok := init.(*ast.Literal)
			return ok && lit.Value == nil && lit.Regex == nil && lit.Bigint == ""
		case "TSStringKeyword":
			return isFunctionCall(init, "String") || isLiteral(init, "string") || init.Type() == "TemplateLiteral"
		case "TSSymbolKeyword":
			return isFunctionCall(init, "Symbol")
		case "TSTypeReference":
			ref := annotation.(*ast.TSTypeReference)
			if id, ok := ref.TypeName.(*ast.Identifier); ok && id.Name == "RegExp" {
				lit, ok := init.(*ast.Literal)
				isRegExpLiteral := ok && lit.Regex != nil
				isRegExpNewCall := false
				if n, ok := init.(*ast.NewExpression); ok {
					if callee, ok := n.Callee.(*ast.Identifier); ok && callee.Name == "RegExp" {
						isRegExpNewCall = true
					}
				}
				return isRegExpLiteral || isFunctionCall(init, "RegExp") || isRegExpNewCall
			}
			return false
		case "TSUndefinedKeyword":
			return hasUnaryPrefix(init, "void") || isIdentifier(init, "undefined")
		}
		return false
	}
	reportInferrableType := func(node, typeNode, initNode ast.Node) {
		if typeNode == nil || initNode == nil {
			return
		}
		annotation := typeNode.(*ast.TSTypeAnnotation).TypeAnnotation
		if !isInferrable(annotation, initNode) {
			return
		}
		typ := "RegExp"
		if annotation.Type() != "TSTypeReference" {
			typ = inferrableKeywordNames[annotation.Type()]
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "noInferrableType",
			Data:      map[string]any{"type": typ},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				var fixes []linter.Fix
				removeBefore := false
				if p, ok := node.(*ast.AssignmentPattern); ok {
					if v, _ := p.Left.Prop("optional"); v == true {
						removeBefore = true
					}
				}
				if p, ok := node.(*ast.PropertyDefinition); ok && p.Definite {
					removeBefore = true
				}
				if removeBefore {
					fixes = append(fixes, f.Remove(sc.GetTokenBefore(typeNode)))
				}
				return append(fixes, f.Remove(typeNode))
			},
		})
	}
	parameterVisitor := func(n ast.Node) {
		if ignoreParameters {
			return
		}
		v, _ := n.Prop("params")
		params, _ := v.([]ast.Node)
		for _, param := range params {
			if pp, ok := param.(*ast.TSParameterProperty); ok {
				param = pp.Parameter
			}
			if ap, ok := param.(*ast.AssignmentPattern); ok {
				typeAnnotation, _ := ap.Left.Prop("typeAnnotation")
				typeNode, _ := typeAnnotation.(ast.Node)
				reportInferrableType(ap, typeNode, ap.Right)
			}
		}
	}
	propertyVisitor := func(n ast.Node) {
		var readonly, optional bool
		var typeAnnotation, value ast.Node
		switch p := n.(type) {
		case *ast.PropertyDefinition:
			readonly, optional, typeAnnotation, value = p.Readonly, p.Optional, p.TypeAnnotation, p.Value
		case *ast.AccessorProperty:
			readonly, optional, typeAnnotation, value = p.Readonly, p.Optional, p.TypeAnnotation, p.Value
		}
		if ignoreProperties || readonly || optional {
			return
		}
		reportInferrableType(n, typeAnnotation, value)
	}
	return linter.Listeners{
		"AccessorProperty":        propertyVisitor,
		"ArrowFunctionExpression": parameterVisitor,
		"FunctionDeclaration":     parameterVisitor,
		"FunctionExpression":      parameterVisitor,
		"PropertyDefinition":      propertyVisitor,
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			typeAnnotation, _ := node.ID.Prop("typeAnnotation")
			typeNode, _ := typeAnnotation.(ast.Node)
			reportInferrableType(node, typeNode, node.Init)
		},
	}
}
