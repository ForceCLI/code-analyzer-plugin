package reactmisc

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unknown-property"] = noUnknownProperty
}

func getDOMPropertyNames(ctx *linter.RuleContext) []string {
	names := append(append([]string{}, domPropertyNamesTwoWords...), domPropertyNamesOneWord...)
	if reactutil.TestReactVersion(ctx, ">= 16.1.0") {
		if reactutil.TestReactVersion(ctx, ">= 16.4.0") {
			names = append(names, reactOnProps...)
			if reactutil.TestReactVersion(ctx, ">= 19") {
				names = append(names, "precedence")
			}
		}
	} else {
		names = append(names, "allowTransparency")
	}
	return names
}

var (
	tagConvention     = regexp.MustCompile(`^[a-z][^-]*$`)
	dataXMLPattern    = regexp.MustCompile(`(?i)^data-xml`)
	dataAttribPattern = regexp.MustCompile(`^data-[^:]*$`)
)

// isValidHTMLTagInJSX reports whether the element of an attribute has a
// lower case name without a hyphen and no "is" attribute.
func isValidHTMLTagInJSX(opening *ast.JSXOpeningElement) bool {
	name, ok := reactutil.Name(opening.Name)
	if !ok || !tagConvention.MatchString(name) {
		return false
	}
	for _, a := range opening.Attributes {
		if attr, ok := a.(*ast.JSXAttribute); ok && reactutil.Is(attr.Name, "JSXIdentifier") && reactutil.NameIs(attr.Name, "is") {
			return false
		}
	}
	return true
}

func normalizeAttributeCase(name string) string {
	for _, element := range domPropertiesIgnoreCase {
		if strings.ToLower(element) == strings.ToLower(name) {
			return element
		}
	}
	return name
}

func getStandardName(ctx *linter.RuleContext, name string) string {
	if s, ok := domAttributeNames[name]; ok {
		return s
	}
	if s, ok := svgDOMAttributeNames[name]; ok {
		return s
	}
	for _, element := range getDOMPropertyNames(ctx) {
		if strings.ToLower(element) == strings.ToLower(name) {
			return element
		}
	}
	return ""
}

// noUnknownProperty ports no-unknown-property.
func noUnknownProperty(ctx *linter.RuleContext) linter.Listeners {
	option, _ := ctx.Option(0).(map[string]any)
	ignoreNames := []string{}
	if option != nil && truthy(option["ignore"]) {
		ignoreNames = stringList(option["ignore"])
	}
	requireDataLowercase := false
	if v, ok := option["requireDataLowercase"]; ok {
		requireDataLowercase = truthy(v)
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			actualName := ctx.SourceCode.GetText(node.Name)
			if contains(ignoreNames, actualName) {
				return
			}
			name := normalizeAttributeCase(actualName)
			opening, _ := node.GetParent().(*ast.JSXOpeningElement)
			if opening == nil {
				return
			}
			if reactutil.Is(opening.Name, "JSXMemberExpression") {
				return
			}
			if !dataXMLPattern.MatchString(name) && dataAttribPattern.MatchString(name) {
				if requireDataLowercase && strings.ToLower(name) != name {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "dataLowercaseRequired", Data: map[string]any{
						"name": actualName, "lowerCaseName": strings.ToLower(actualName),
					}})
				}
				return
			}
			if contains(ariaProperties, name) {
				return
			}
			tagName, _ := reactutil.Name(opening.Name)
			if tagName == "fbt" || tagName == "fbs" {
				return
			}
			if !isValidHTMLTagInJSX(opening) {
				return
			}
			if allowedTags, ok := attributeTagsMap[name]; ok && tagName != "" {
				if !contains(allowedTags, tagName) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidPropOnTag", Data: map[string]any{
						"name": actualName, "tagName": tagName, "allowedTags": strings.Join(allowedTags, ", "),
					}})
				}
				return
			}
			standardName := getStandardName(ctx, name)
			if standardName == name {
				return
			}
			if standardName != "" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unknownPropWithStandardName", Data: map[string]any{
					"name": actualName, "standardName": standardName,
				}, Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(node.Name, standardName))
				}})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unknownProp", Data: map[string]any{"name": actualName}})
		},
	}
}
