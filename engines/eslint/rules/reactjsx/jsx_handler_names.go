package reactjsx

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-handler-names"] = jsxHandlerNames
}

var thisOrBindPrefix = regexp.MustCompile(`^this\.|.*::`)

// jsxHandlerNames ports jsx-handler-names: handler props whose name does
// not start with the prop prefix ("on") and handler functions whose name
// does not start with the handler prefix ("handle").
func jsxHandlerNames(ctx *linter.RuleContext) linter.Listeners {
	configuration := ctx.ObjectOption(0)
	prefixOption := func(key, fallback string) (string, bool) {
		v, ok := configuration[key]
		if ok && v == false {
			return "", false
		}
		if ok && reactutilTruthy(v) {
			return jsvalue.ToString(v), true
		}
		return fallback, true
	}
	eventHandlerPrefix, hasHandlerPrefix := prefixOption("eventHandlerPrefix", "handle")
	eventHandlerPropPrefix, hasPropPrefix := prefixOption("eventHandlerPropPrefix", "on")
	var eventHandlerRegex, propEventHandlerRegex = compileHandlerRegexes(eventHandlerPrefix, hasHandlerPrefix, eventHandlerPropPrefix, hasPropPrefix)
	checkLocal := reactutilTruthy(configuration["checkLocalVariables"])
	checkInlineFunction := reactutilTruthy(configuration["checkInlineFunction"])
	var ignoreComponentNames []string
	if list, ok := configuration["ignoreComponentNames"].([]any); ok {
		for _, x := range list {
			ignoreComponentNames = append(ignoreComponentNames, jsvalue.ToString(x))
		}
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			// Upstream passes the name of a member expression element
			// (undefined) to minimatch, which throws a TypeError; such an
			// element matches no pattern here.
			componentName, hasComponentName := reactutil.Name(reactutil.Child(node.GetParent(), "name"))
			isComponentNameIgnored := false
			if hasComponentName {
				for _, pattern := range ignoreComponentNames {
					if minimatch.Match(componentName, pattern, minimatch.Options{}) {
						isComponentNameIgnored = true
						break
					}
				}
			}
			if node.Value == nil {
				return
			}
			var expression ast.Node
			if container, ok := node.Value.(*ast.JSXExpressionContainer); ok {
				expression = container.Expression
			}
			if expression == nil {
				return
			}
			arrow, isInline := expression.(*ast.ArrowFunctionExpression)
			if !checkInlineFunction && isInline {
				return
			}
			if !checkLocal {
				if isInline {
					callee := reactutil.Child(arrow.Body, "callee")
					if callee == nil || reactutil.Child(callee, "object") == nil {
						return
					}
				} else if reactutil.Child(expression, "object") == nil {
					return
				}
			}
			if isComponentNameIgnored {
				return
			}
			var propKey any = "[object Object]"
			propKeyString := "[object Object]"
			if id, ok := node.Name.(*ast.JSXIdentifier); ok {
				propKey, propKeyString = id.Name, id.Name
			}
			textNode := expression
			if checkInlineFunction && isInline {
				textNode = reactutil.Child(arrow.Body, "callee")
			}
			propValue := allWhitespace.ReplaceAllString(ctx.SourceCode.GetText(textNode), "")
			if loc := thisOrBindPrefix.FindStringIndex(propValue); loc != nil {
				propValue = propValue[:loc[0]] + propValue[loc[1]:]
			}
			if propKeyString == "ref" {
				return
			}
			// nil means that the prefix is disabled (null upstream).
			var propIsEventHandler, propFnIsNamedCorrectly *bool
			if propEventHandlerRegex != nil {
				v := jsTest(propEventHandlerRegex, propKeyString)
				propIsEventHandler = &v
			}
			if eventHandlerRegex != nil {
				v := jsTest(eventHandlerRegex, propValue)
				propFnIsNamedCorrectly = &v
			}
			if propIsEventHandler != nil && *propIsEventHandler && propFnIsNamedCorrectly != nil && !*propFnIsNamedCorrectly {
				var handlerPrefix any = eventHandlerPrefix
				if !hasHandlerPrefix {
					handlerPrefix = nil
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "badHandlerName", Data: map[string]any{"propKey": propKey, "handlerPrefix": handlerPrefix}})
			} else if propFnIsNamedCorrectly != nil && *propFnIsNamedCorrectly && propIsEventHandler != nil && !*propIsEventHandler {
				var handlerPropPrefix any = eventHandlerPropPrefix
				if !hasPropPrefix {
					handlerPropPrefix = nil
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "badPropKey", Data: map[string]any{"propValue": propValue, "handlerPropPrefix": handlerPropPrefix}})
			}
		},
	}
}
