package importplugin

import (
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/ajv"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// stringOptions returns the strings of an array option.
func stringOptions(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, item := range list {
		out = append(out, jsString(item))
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// importNoNodejsModules ports rules/no-nodejs-modules.js.
func importNoNodejsModules(ctx *linter.RuleContext) linter.Listeners {
	allowed := stringOptions(ctx.ObjectOption(0)["allow"])
	return moduleVisitor(func(source ast.Node, value string, importer ast.Node) {
		if !containsString(allowed, value) && importType(value, ctx) == "builtin" {
			ctx.Report(linter.ReportDescriptor{Node: importer, Message: `Do not import Node.js builtin module "` + value + `"`})
		}
	}, map[string]any{"commonjs": true})
}

// importNoAbsolutePath ports rules/no-absolute-path.js.
func importNoAbsolutePath(ctx *linter.RuleContext) linter.Listeners {
	options := map[string]any{"esmodule": true, "commonjs": true}
	for k, v := range ctx.ObjectOption(0) {
		options[k] = v
	}
	return moduleVisitor(func(source ast.Node, value string, importer ast.Node) {
		if !isAbsoluteName(value) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:    source,
			Message: "Do not import modules using an absolute path",
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				relative := relativePath(filepath.Dir(physicalFilename(ctx)), value)
				if !strings.HasPrefix(relative, ".") {
					relative = "./" + relative
				}
				text, _ := ajv.Stringify(relative)
				return linter.Fixes(fixer.ReplaceText(source, text))
			},
		})
	}, options)
}

// importNoWebpackLoaderSyntax ports rules/no-webpack-loader-syntax.js.
func importNoWebpackLoaderSyntax(ctx *linter.RuleContext) linter.Listeners {
	return moduleVisitor(func(source ast.Node, value string, importer ast.Node) {
		if strings.Contains(value, "!") {
			ctx.Report(linter.ReportDescriptor{Node: importer, Message: "Unexpected '!' in '" + value + "'. Do not use import syntax to configure webpack loaders."})
		}
	}, map[string]any{"commonjs": true})
}

// importNoDynamicRequire ports rules/no-dynamic-require.js.
func importNoDynamicRequire(ctx *linter.RuleContext) linter.Listeners {
	esmodule := jsTruthy(ctx.ObjectOption(0)["esmodule"])
	const dynamicImportMessage = "Calls to import() should use string literals"
	isStaticValue := func(n ast.Node) bool {
		if n.Type() == "Literal" {
			return true
		}
		template, ok := n.(*ast.TemplateLiteral)
		return ok && len(template.Expressions) == 0
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if len(call.Arguments) == 0 || isStaticValue(call.Arguments[0]) {
				return
			}
			if callee, ok := call.Callee.(*ast.Identifier); ok && callee.Name == "require" {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: "Calls to require() should use string literals"})
				return
			}
			if esmodule && call.Callee.Type() == "Import" {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: dynamicImportMessage})
			}
		},
		"ImportExpression": func(n ast.Node) {
			if !esmodule || isStaticValue(n.(*ast.ImportExpression).Source) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, Message: dynamicImportMessage})
		},
	}
}

// importMaxDependencies ports rules/max-dependencies.js.
func importMaxDependencies(ctx *linter.RuleContext) linter.Listeners {
	option, hasOption := ctx.Option(0).(map[string]any)
	ignoreTypeImports := hasOption && jsTruthy(option["ignoreTypeImports"])
	// max is the option's max as JavaScript prints it: undefined when the
	// option has none, which no size exceeds.
	maxText := "10"
	maxValue, hasMax := 10.0, true
	if hasOption {
		v, ok := option["max"].(float64)
		maxValue, hasMax = v, ok
		maxText = "undefined"
		if ok {
			maxText = jsString(v)
		}
	}
	dependencies := map[string]bool{}
	var lastNode ast.Node
	listeners := moduleVisitor(func(source ast.Node, value string, importer ast.Node) {
		if kind, _ := importer.Prop("importKind"); kind != "type" || !ignoreTypeImports {
			dependencies[value] = true
		}
		lastNode = source
	}, map[string]any{"commonjs": true})
	listeners["Program:exit"] = func(ast.Node) {
		if hasMax && float64(len(dependencies)) > maxValue {
			ctx.Report(linter.ReportDescriptor{Node: lastNode, Message: "Maximum number of dependencies (" + maxText + ") exceeded."})
		}
	}
	return listeners
}
