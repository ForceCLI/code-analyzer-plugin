package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-var-requires", noVarRequires) }

// noVarRequires ports the deprecated no-var-requires.
func noVarRequires(ctx *linter.RuleContext) linter.Listeners {
	var allowPatterns []*jsregex.RegExp
	if list, ok := ctx.ObjectOption(0)["allow"].([]any); ok {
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
	return linter.Listeners{
		`CallExpression[callee.name="require"]`: func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if len(node.Arguments) > 0 && isStringOrTemplateLiteral(node.Arguments[0]) {
				if value, ok := tsutil.GetStaticStringValue(node.Arguments[0]); ok && isImportPathAllowed(value) {
					return
				}
			}
			parent := node.GetParent()
			if parent.Type() == "ChainExpression" {
				parent = parent.GetParent()
			}
			switch parent.Type() {
			case "CallExpression", "MemberExpression", "NewExpression", "TSAsExpression", "TSTypeAssertion", "VariableDeclarator":
			default:
				return
			}
			variable := astutils.FindVariable(ctx.SourceCode.GetScope(node), "require")
			if variable == nil || len(variable.Identifiers) == 0 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noVarReqs"})
			}
		},
	}
}
