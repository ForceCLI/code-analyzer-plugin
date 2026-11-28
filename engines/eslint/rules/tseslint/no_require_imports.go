package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-require-imports", noRequireImports) }

// noRequireImports ports no-require-imports.
func noRequireImports(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowAsImport := truthy(options["allowAsImport"])
	var allowPatterns []*jsregex.RegExp
	if list, ok := options["allow"].([]any); ok {
		for _, p := range list {
			allowPatterns = append(allowPatterns, optionJSRegExp(jsvalue.ToString(p), "u"))
		}
	}
	isImportPathAllowed := func(importPath string) bool {
		for _, p := range allowPatterns {
			if testJSRegExp(p, importPath) {
				return true
			}
		}
		return false
	}
	isStringOrTemplateLiteral := func(node ast.Node) bool {
		if lit, ok := node.(*ast.Literal); ok {
			_, isString := lit.Value.(string)
			return isString
		}
		return node.Type() == "TemplateLiteral"
	}
	isAllowedPath := func(node ast.Node) bool {
		if !isStringOrTemplateLiteral(node) {
			return false
		}
		value, ok := tsutil.GetStaticStringValue(node)
		return ok && isImportPathAllowed(value)
	}
	return linter.Listeners{
		`CallExpression[callee.name="require"]`: func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if len(node.Arguments) > 0 && isAllowedPath(node.Arguments[0]) {
				return
			}
			variable := astutils.FindVariable(ctx.SourceCode.GetScope(node), "require")
			// A require that the code declares is not CommonJS's.
			if variable == nil || len(variable.Identifiers) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noRequireImports"})
			}
		},
		"TSExternalModuleReference": func(n ast.Node) {
			node := n.(*ast.TSExternalModuleReference)
			if isAllowedPath(node.Expression) {
				return
			}
			if allowAsImport && node.GetParent().Type() == "TSImportEqualsDeclaration" {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noRequireImports"})
		},
	}
}
