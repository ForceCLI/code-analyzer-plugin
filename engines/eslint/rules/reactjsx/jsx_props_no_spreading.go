package reactjsx

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-props-no-spreading"] = jsxPropsNoSpreading
}

// jsxPropsNoSpreading ports jsx-props-no-spreading: spread attributes, on
// HTML and custom elements unless ignored (with exceptions), and for
// object literals of properties unless explicitSpread is "ignore".
func jsxPropsNoSpreading(ctx *linter.RuleContext) linter.Listeners {
	configuration := ctx.ObjectOption(0)
	isIgnore := func(key string) bool {
		v := configuration[key]
		if !reactutilTruthy(v) {
			return false
		}
		return v == "ignore"
	}
	ignoreHtmlTags, ignoreCustomTags, ignoreExplicitSpread := isIgnore("html"), isIgnore("custom"), isIgnore("explicitSpread")
	var exceptions []string
	if list, ok := configuration["exceptions"].([]any); ok {
		for _, x := range list {
			exceptions = append(exceptions, jsvalue.ToString(x))
		}
	}
	return linter.Listeners{
		"JSXSpreadAttribute": func(n ast.Node) {
			node := n.(*ast.JSXSpreadAttribute)
			tagName := ""
			switch name := reactutil.Child(node.GetParent(), "name").(type) {
			case *ast.JSXIdentifier:
				tagName = name.Name
			case *ast.JSXMemberExpression:
				object, ok := reactutil.Name(name.Object)
				if !ok {
					object = "undefined"
				}
				property, _ := reactutil.Name(name.Property)
				tagName = object + "." + property
			}
			isHTMLTag, isCustomTag := false, false
			if tagName != "" {
				first := utf16.Encode([]rune(tagName))[0]
				upper := first
				if first < 0xD800 || first > 0xDFFF {
					upper = uint16(unicode.ToUpper(rune(first)))
				}
				isHTMLTag = first != upper
				isCustomTag = first == upper || strings.Contains(tagName, ".")
			}
			isException := containsString(exceptions, tagName)
			if isHTMLTag && ((ignoreHtmlTags && !isException) || (!ignoreHtmlTags && isException)) {
				return
			}
			if isCustomTag && ((ignoreCustomTags && !isException) || (!ignoreCustomTags && isException)) {
				return
			}
			if obj, ok := node.Argument.(*ast.ObjectExpression); ok && ignoreExplicitSpread {
				allProperties := true
				for _, p := range obj.Properties {
					if !reactutil.Is(p, "Property") {
						allProperties = false
					}
				}
				if allProperties {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noSpreading"})
		},
	}
}
