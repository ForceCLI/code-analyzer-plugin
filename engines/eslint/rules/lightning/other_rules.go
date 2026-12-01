package lightning

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nameOf returns node.name for the nodes that have a name (Identifier,
// PrivateIdentifier, JSXIdentifier), and false for the others, for which
// upstream reads undefined.
func nameOf(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name, true
	case *ast.PrivateIdentifier:
		return v.Name, true
	case *ast.JSXIdentifier:
		return v.Name, true
	}
	return "", false
}

// noAuraLocalizationService ports no-aura-localization-service: the
// property localizationService of $A or of a member expression whose
// property is $A.
func noAuraLocalizationService(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			isAura := false
			switch object := node.Object.(type) {
			case *ast.Identifier:
				isAura = object.Name == "$A"
			case *ast.MemberExpression:
				name, ok := nameOf(object.Property)
				isAura = ok && name == "$A"
			}
			if name, ok := nameOf(node.Property); isAura && ok && name == "localizationService" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `Disallow usage of "$A.localizationService".`})
			}
		},
	}
}

const momentMessage = "Using 'moment' library is not allowed."

func isMomentLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return false
	}
	s, ok := lit.Value.(string)
	return ok && s == "moment"
}

// noMoment ports no-moment: require('moment') and imports of moment.
func noMoment(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if name, ok := nameOf(node.Callee); ok && name == "require" && len(node.Arguments) > 0 && isMomentLiteral(node.Arguments[0]) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: momentMessage})
			}
		},
		"ImportDeclaration": func(n ast.Node) {
			if isMomentLiteral(n.(*ast.ImportDeclaration).Source) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: momentMessage})
			}
		},
	}
}

var intlFormatConstructors = map[string]bool{"DateTimeFormat": true, "NumberFormat": true, "RelativeTimeFormat": true}

// preferI18nService ports prefer-i18n-service: new Intl.DateTimeFormat,
// Intl.NumberFormat and Intl.RelativeTimeFormat.
func preferI18nService(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			callee, ok := n.(*ast.NewExpression).Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			object, ok := nameOf(callee.Object)
			if !ok || object != "Intl" {
				return
			}
			if name, ok := nameOf(callee.Property); ok && intlFormatConstructors[name] {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: `Prefer using "@salesforce/i18n-service" over directly calling "Intl".`})
			}
		},
	}
}
