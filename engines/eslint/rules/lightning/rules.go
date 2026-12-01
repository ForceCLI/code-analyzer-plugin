// Package lightning ports the rules of @salesforce/eslint-plugin-lightning
// 2.0.0: valid-apex-method-invocation, which code analyzer's LWC
// configuration turns on, and the three rules that a user configuration
// can turn on. Those three have no messages in their meta and report
// literal messages.
package lightning

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"@salesforce/lightning/valid-apex-method-invocation": validApexMethodInvocation,
	"@salesforce/lightning/no-aura-localization-service": noAuraLocalizationService,
	"@salesforce/lightning/no-moment":                    noMoment,
	"@salesforce/lightning/prefer-i18n-service":          preferI18nService,
}

var apexModulePattern = regexp.MustCompile(`^@salesforce/apex(Continuation)?/`)

func findReference(s *scope.Scope, identifier ast.Node) *scope.Reference {
	for _, r := range s.References {
		if r.Identifier == identifier {
			return r
		}
	}
	return nil
}

func isApexMethodReference(variable *scope.Variable) bool {
	if len(variable.Defs) == 0 {
		return false
	}
	def := variable.Defs[0]
	if def.Type != scope.DefImportBinding || def.Node.Type() != "ImportDefaultSpecifier" {
		return false
	}
	source := def.Parent.(*ast.ImportDeclaration).Source.(*ast.Literal)
	value, ok := source.Value.(string)
	return ok && apexModulePattern.MatchString(value)
}

func isInvalidApexArgument(n ast.Node) bool {
	switch n.Type() {
	case "Literal", "TemplateLiteral", "ArrayExpression":
		return true
	}
	return false
}

// validApexMethodInvocation ports valid-apex-method-invocation.
func validApexMethodInvocation(ctx *linter.RuleContext) linter.Listeners {
	validate := func(node *ast.CallExpression, s *scope.Scope) {
		if len(node.Arguments) == 0 {
			return
		}
		if len(node.Arguments) > 1 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidNumberOfArguments"})
			return
		}
		arg := node.Arguments[0]
		if isInvalidApexArgument(arg) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidArgumentType"})
			return
		}
		if arg.Type() != "Identifier" {
			return
		}
		ref := findReference(s, arg)
		if ref == nil || ref.Resolved == nil || len(ref.Resolved.Defs) == 0 {
			return
		}
		def := ref.Resolved.Defs[0]
		if def.Type != scope.DefVariable {
			return
		}
		declaration, ok := def.Parent.(*ast.VariableDeclaration)
		if !ok || declaration.Kind != "const" {
			return
		}
		declarator, ok := def.Node.(*ast.VariableDeclarator)
		if ok && declarator.Init != nil && isInvalidApexArgument(declarator.Init) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidArgumentType"})
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if node.Callee.Type() != "Identifier" {
				return
			}
			s := ctx.SourceCode.GetScope(node)
			ref := findReference(s, node.Callee)
			if ref == nil || ref.Resolved == nil || !isApexMethodReference(ref.Resolved) {
				return
			}
			validate(node, s)
		},
	}
}
