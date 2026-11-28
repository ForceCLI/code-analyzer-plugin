package reactjsx

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-script-url"] = jsxNoScriptURL
}

var isJavaScriptProtocol = regexp.MustCompile(`(?i)^[\x00-\x1f ]*j[\r\n\t]*a[\r\n\t]*v[\r\n\t]*a[\r\n\t]*s[\r\n\t]*c[\r\n\t]*r[\r\n\t]*i[\r\n\t]*p[\r\n\t]*t[\r\n\t]*:`)

// jsxNoScriptURL ports jsx-no-script-url: javascript: URLs in the URL
// attributes of link components (<a href>, the components of the options
// and, with includeFromSettings, of settings.linkComponents).
func jsxNoScriptURL(ctx *linter.RuleContext) linter.Listeners {
	legacyOptions, hasLegacyOption := ctx.Option(0).([]any)
	var objectOption map[string]any
	if hasLegacyOption {
		objectOption, _ = ctx.Option(1).(map[string]any)
	} else {
		objectOption, _ = ctx.Option(0).(map[string]any)
	}
	includeFromSettings := reactutilTruthy(objectOption["includeFromSettings"])
	linkComponents := []reactutil.LinkComponent{{Name: "a", Attributes: []string{"href"}}}
	if includeFromSettings {
		linkComponents = reactutil.GetLinkComponents(ctx)
	}
	for _, opt := range legacyOptions {
		m, _ := opt.(map[string]any)
		name := jsvalue.ToString(m["name"])
		var props []string
		if list, ok := m["props"].([]any); ok {
			for _, p := range list {
				props = append(props, jsvalue.ToString(p))
			}
		}
		replaced := false
		for i, c := range linkComponents {
			if c.Name == name {
				linkComponents[i].Attributes = props
				replaced = true
			}
		}
		if !replaced {
			linkComponents = append(linkComponents, reactutil.LinkComponent{Name: name, Attributes: props})
		}
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			name, ok := attrIdentifierName(node)
			if !ok || name == "" {
				return
			}
			parentName, ok := reactutil.Name(reactutil.Child(node.GetParent(), "name"))
			if !ok || parentName == "" {
				return
			}
			attributes, ok := lookupComponent(linkComponents, parentName)
			if !ok || !containsString(attributes, name) {
				return
			}
			lit, ok := node.Value.(*ast.Literal)
			if !ok || !isJavaScriptProtocol.MatchString(jsvalue.ToString(lit.Value)) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noScriptURL"})
		},
	}
}
