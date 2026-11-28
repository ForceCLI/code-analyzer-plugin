package reactmisc

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/iframe-missing-sandbox"] = iframeMissingSandbox
}

var allowedSandboxValues = []string{
	"", "allow-downloads-without-user-activation", "allow-downloads", "allow-forms", "allow-modals",
	"allow-orientation-lock", "allow-pointer-lock", "allow-popups", "allow-popups-to-escape-sandbox",
	"allow-presentation", "allow-same-origin", "allow-scripts", "allow-storage-access-by-user-activation",
	"allow-top-navigation", "allow-top-navigation-by-user-activation",
}

// iframeMissingSandbox ports iframe-missing-sandbox.
func iframeMissingSandbox(ctx *linter.RuleContext) linter.Listeners {
	validate := func(node ast.Node, value ast.Node) {
		lit, ok := value.(*ast.Literal)
		if !ok || !truthy(literalValue(lit)) {
			return
		}
		attribute, ok := lit.Value.(string)
		if !ok || lit.Regex != nil {
			return
		}
		allowScripts, allowSameOrigin := false, false
		for _, v := range strings.Split(attribute, " ") {
			trimmed := jsvalue.Trim(v)
			if !contains(allowedSandboxValues, trimmed) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidValue", Data: map[string]any{"value": trimmed}})
			}
			if trimmed == "allow-scripts" {
				allowScripts = true
			}
			if trimmed == "allow-same-origin" {
				allowSameOrigin = true
			}
		}
		if allowScripts && allowSameOrigin {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidCombination"})
		}
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if !reactutil.Is(node.Name, "JSXIdentifier") || !reactutil.NameIs(node.Name, "iframe") {
				return
			}
			found := false
			for _, a := range node.Attributes {
				attr, ok := a.(*ast.JSXAttribute)
				if !ok || !reactutil.Is(attr.Name, "JSXIdentifier") || !reactutil.NameIs(attr.Name, "sandbox") {
					continue
				}
				found = true
				validate(node, attr.Value)
			}
			if !found {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "attributeMissing"})
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, node) || len(node.Arguments) == 0 {
				return
			}
			if s, ok := stringValue(node.Arguments[0]); !ok || s != "iframe" {
				return
			}
			found := false
			if len(node.Arguments) > 1 {
				for _, p := range reactutil.Children(node.Arguments[1], "properties") {
					if prop, ok := p.(*ast.Property); ok && reactutil.NameIs(prop.Key, "sandbox") {
						found = true
						validate(node, prop.Value)
						break
					}
				}
			}
			if !found {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "attributeMissing"})
			}
		},
	}
}
