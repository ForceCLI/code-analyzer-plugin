package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/function-component-definition"] = detect(functionComponentDefinition)
}

var namedFunctionTemplates = map[string]string{
	"function-declaration": "function {name}{typeParams}({params}){returnType} {body}",
	"arrow-function":       "{varType} {name}{typeAnnotation} = {typeParams}({params}){returnType} => {body}",
	"function-expression":  "{varType} {name}{typeAnnotation} = function{typeParams}({params}){returnType} {body}",
}

var unnamedFunctionTemplates = map[string]string{
	"function-expression": "function{typeParams}({params}){returnType} {body}",
	"arrow-function":      "{typeParams}({params}){returnType} => {body}",
}

// functionParts are the parts of buildFunction, in the order upstream
// replaces them; each replaces the first occurrence of {key}.
var functionPartKeys = []string{"typeAnnotation", "typeParams", "params", "returnType", "body", "name", "varType"}

func buildFunction(template string, parts map[string]string) string {
	for _, key := range functionPartKeys {
		template = strings.Replace(template, "{"+key+"}", parts[key], 1)
	}
	return template
}

func functionHasName(node ast.Node) bool {
	return node.Type() == "FunctionDeclaration" || (node.GetParent() != nil && node.GetParent().Type() == "VariableDeclarator")
}

// functionComponentDefinition ports function-component-definition.
func functionComponentDefinition(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	option := ctx.ObjectOption(0)
	configList := func(v any, fallback string) []string {
		if !truthy(v) {
			return []string{fallback}
		}
		if list, ok := v.([]any); ok {
			out := make([]string, len(list))
			for i, x := range list {
				out[i] = jsvalue.ToString(x)
			}
			return out
		}
		return []string{jsvalue.ToString(v)}
	}
	namedConfig := configList(option["namedComponents"], "function-declaration")
	unnamedConfig := configList(option["unnamedComponents"], "function-expression")
	fileVarType := "var"
	sc := ctx.SourceCode
	nodeText := func(n ast.Node) string {
		if n == nil {
			return ""
		}
		return sc.GetText(n)
	}
	getFixer := func(node ast.Node, typ, template string, rng ast.Range) func(*linter.RuleFixer) []linter.Fix {
		typeAnnotation := ""
		if functionHasName(node) && node.Type() != "FunctionDeclaration" {
			typeAnnotation = nodeText(reactutil.Child(reactutil.Child(node.GetParent(), "id"), "typeAnnotation"))
		}
		typeArguments := reactutil.GetTypeArguments(node)
		if typ == "function-declaration" && typeAnnotation != "" {
			return nil
		}
		if typ == "arrow-function" {
			params := reactutil.Children(typeArguments, "params")
			if len(params) == 1 && reactutil.Child(params[0], "constraint") == nil {
				return nil
			}
		}
		if node.Type() == "FunctionDeclaration" && node.GetParent() != nil && node.GetParent().Type() == "ExportDefaultDeclaration" {
			return nil
		}
		if f, ok := node.(*ast.FunctionExpression); ok && f.ID != nil && nameOf(f.ID) != "" {
			return nil
		}
		varType := fileVarType
		if (node.Type() == "FunctionExpression" || node.Type() == "ArrowFunctionExpression") && node.GetParent().Type() == "VariableDeclarator" {
			varType = node.GetParent().GetParent().(*ast.VariableDeclaration).Kind
		}
		return func(fixer *linter.RuleFixer) []linter.Fix {
			params := reactutil.Children(node, "params")
			paramsText := ""
			if len(params) > 0 {
				paramsText = sc.Slice(params[0].GetRange()[0], params[len(params)-1].GetRange()[1])
			}
			body := reactutil.Child(node, "body")
			bodyText := sc.GetText(body)
			if body.Type() != "BlockStatement" {
				bodyText = "{\n  return " + bodyText + "\n}"
			}
			name := ""
			switch node.Type() {
			case "FunctionDeclaration":
				name = nameOf(reactutil.Child(node, "id"))
			case "ArrowFunctionExpression", "FunctionExpression":
				if functionHasName(node) {
					name = nameOf(reactutil.Child(node.GetParent(), "id"))
				}
			}
			return linter.Fixes(fixer.ReplaceTextRange(rng, buildFunction(template, map[string]string{
				"typeAnnotation": typeAnnotation,
				"typeParams":     nodeText(typeArguments),
				"params":         paramsText,
				"returnType":     nodeText(reactutil.Child(node, "returnType")),
				"body":           bodyText,
				"name":           name,
				"varType":        varType,
			})))
		}
	}
	validate := func(node ast.Node, functionType string) {
		if comps.get(node) == nil {
			return
		}
		if node.GetParent() != nil && node.GetParent().Type() == "Property" {
			return
		}
		if functionHasName(node) && !contains(namedConfig, functionType) {
			rng := node.GetRange()
			if node.Type() != "FunctionDeclaration" {
				rng = node.GetParent().GetParent().GetRange()
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: namedConfig[0], Fix: getFixer(node, namedConfig[0], namedFunctionTemplates[namedConfig[0]], rng)})
		}
		if !functionHasName(node) && !contains(unnamedConfig, functionType) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: unnamedConfig[0], Fix: getFixer(node, unnamedConfig[0], unnamedFunctionTemplates[unnamedConfig[0]], node.GetRange())})
		}
	}
	type pair struct {
		node ast.Node
		typ  string
	}
	var pairs []pair
	hasES6OrJSX := false
	setES6 := func(ast.Node) { hasES6OrJSX = true }
	return linter.Listeners{
		"FunctionDeclaration":     func(n ast.Node) { pairs = append(pairs, pair{n, "function-declaration"}) },
		"ArrowFunctionExpression": func(n ast.Node) { pairs = append(pairs, pair{n, "arrow-function"}) },
		"FunctionExpression":      func(n ast.Node) { pairs = append(pairs, pair{n, "function-expression"}) },
		"VariableDeclaration": func(n ast.Node) {
			kind := n.(*ast.VariableDeclaration).Kind
			hasES6OrJSX = hasES6OrJSX || kind == "const" || kind == "let"
		},
		"Program:exit": func(ast.Node) {
			if hasES6OrJSX {
				fileVarType = "const"
			}
			for _, p := range pairs {
				validate(p.node, p.typ)
			}
		},
		"ImportDeclaration, ExportNamedDeclaration, ExportDefaultDeclaration, ExportAllDeclaration, ExportSpecifier, ExportDefaultSpecifier, JSXElement, TSExportAssignment, TSImportEqualsDeclaration": setES6,
	}
}
