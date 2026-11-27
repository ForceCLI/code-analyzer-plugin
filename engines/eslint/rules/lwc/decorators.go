package lwc

import (
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var reservedPublicProperties = map[string]bool{"slot": true, "part": true, "dataset": true}

var ambiguousAttributes = map[string]string{
	"bgcolor":         "bgColor",
	"accesskey":       "accessKey",
	"contenteditable": "contentEditable",
	"contextmenu":     "contextMenu",
	"tabindex":        "tabIndex",
	"maxlength":       "maxLength",
	"maxvalue":        "maxValue",
}

var dataPrefixPattern = regexp.MustCompile(`^data[A-Z]`)

// mixUppercaseAndUnderscore ports /(?=.*_).*[A-Z]/: the name has an
// underscore and an uppercase ASCII letter.
func mixUppercaseAndUnderscore(name string) bool {
	return strings.Contains(name, "_") && strings.ContainsFunc(name, func(r rune) bool { return r >= 'A' && r <= 'Z' })
}

// jsToLowerCase approximates String.prototype.toLowerCase.
func jsToLowerCase(s string) string {
	return strings.ToLower(s)
}

// validAPI ports valid-api.
func validAPI(ctx *linter.RuleContext) linter.Listeners {
	disallowMix := false
	if option, ok := ctx.Option(0).(map[string]any); ok {
		disallowMix, _ = option["disallowUnderscoreUppercaseMix"].(bool)
	}
	validatePropertyName := func(property *ast.Identifier) {
		name := property.Name
		if strings.HasPrefix(name, "on") && name == jsToLowerCase(name) {
			ctx.Report(linter.ReportDescriptor{Node: property, Message: `Invalid public property "` + name + `". Properties starting with "on" are reserved for event handlers.`})
		}
		if reservedPublicProperties[name] {
			ctx.Report(linter.ReportDescriptor{Node: property, Message: `Invalid public property "` + name + `". This property name is a reserved property.`})
		} else if dataPrefixPattern.MatchString(name) {
			ctx.Report(linter.ReportDescriptor{Node: property, Message: `Invalid public property name "` + name + `". Properties starting with "data" correspond to data-* HTML attributes, which are not allowed.`})
		}
		if camel, ok := ambiguousAttributes[name]; ok {
			ctx.Report(linter.ReportDescriptor{Node: property, Message: `Ambiguous public property "` + name + `". Consider renaming the property to it's camelCased version "` + camel + `".`})
		}
		if disallowMix && mixUppercaseAndUnderscore(name) {
			ctx.Report(linter.ReportDescriptor{Node: property, Message: `Avoid using both uppercase and underscores in property names: "` + name + `"`})
		}
	}
	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			seen := map[string]bool{}
			for _, property := range n.(*ast.ClassBody).Body {
				isPublic := false
				for _, d := range decoratorsOf(property) {
					if isAPIDecorator(d) {
						isPublic = true
						break
					}
				}
				if !isPublic {
					continue
				}
				name, ok := identifierName(nodeProp(property, "key"))
				if !ok {
					continue
				}
				if !seen[name] {
					seen[name] = true
				} else {
					ctx.Report(linter.ReportDescriptor{Node: property, Message: `"` + name + `" has already been declared as a public property.`})
				}
			}
		},
		"Decorator": func(n ast.Node) {
			node := n.(*ast.Decorator)
			parent := node.GetParent()
			if call, ok := node.Expression.(*ast.CallExpression); ok {
				if name, ok := identifierName(call.Callee); ok && name == "api" {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@api" decorators don't support argument.`})
				}
			}
			if !isAPIDecorator(node) {
				return
			}
			// Upstream reads parent.key.type and throws for a decorator of a
			// class, which has no key; the port checks names and values of
			// class members only.
			if id, ok := nodeProp(parent, "key").(*ast.Identifier); ok {
				validatePropertyName(id)
				if isClassField(parent) {
					if value := nodeProp(parent, "value"); value != nil {
						if lit, ok := value.(*ast.Literal); ok && lit.Raw == "true" {
							ctx.Report(linter.ReportDescriptor{Node: value, Message: `Invalid public property initialization for "` + id.Name + `". Boolean public properties should not be initialized to "true", consider initializing the property to "false".`})
						}
					}
				}
			}
			if boolProp(parent, "static") {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@api" decorators can only be applied to class fields and methods.`})
			}
		},
	}
}

// validTrack ports valid-track.
func validTrack(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Decorator": func(n ast.Node) {
			node := n.(*ast.Decorator)
			parent := node.GetParent()
			if call, ok := node.Expression.(*ast.CallExpression); ok {
				if name, ok := identifierName(call.Callee); ok && name == "track" {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@track" decorators don't support argument`})
				}
			}
			if name, ok := identifierName(node.Expression); ok && name == "track" {
				if !isClassField(parent) || boolProp(parent, "static") {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@track" decorators can only be applied to class fields`})
				}
			}
		},
	}
}

// validWire ports valid-wire.
func validWire(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Decorator": func(n ast.Node) {
			node := n.(*ast.Decorator)
			parent := node.GetParent()
			if name, ok := identifierName(node.Expression); ok && name == "wire" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@wire" decorators need to be invoked with a wire adapter as first argument.`})
			}
			call, ok := node.Expression.(*ast.CallExpression)
			if !ok {
				return
			}
			if name, ok := identifierName(call.Callee); !ok || name != "wire" {
				return
			}
			var wireAdapter, wireConfig ast.Node
			if len(call.Arguments) > 0 {
				wireAdapter = call.Arguments[0]
			}
			if len(call.Arguments) > 1 {
				wireConfig = call.Arguments[1]
			}
			if _, isID := wireAdapter.(*ast.Identifier); !isID {
				var incriminated linter.Locatable = node
				if wireAdapter != nil {
					incriminated = wireAdapter
				}
				ctx.Report(linter.ReportDescriptor{Node: incriminated, Message: `"@wire" decorators expect the identifier of an adapter to be passed as first argument.`})
			}
			if wireConfig != nil && wireConfig.Type() != "ObjectExpression" {
				ctx.Report(linter.ReportDescriptor{Node: wireConfig, Message: `"@wire" decorators expect a configuration as an object expression as second argument.`})
			}
			if boolProp(parent, "static") {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@wire" decorators can't be applied to static properties.`})
			}
			method, isMethod := parent.(*ast.MethodDefinition)
			if (!isClassField(parent) && !isMethod) || (isMethod && method.Kind != "method") {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `"@wire" decorators can only be applied to class field and methods.`})
			}
		},
	}
}

// noLeadingUppercaseAPIName ports no-leading-uppercase-api-name.
func noLeadingUppercaseAPIName(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			for _, p := range getPublicProperties(n.(*ast.ClassBody)) {
				first := firstCodeUnit(p.name)
				if first == jsToUpperCase(first) {
					ctx.Report(linter.ReportDescriptor{Node: n, Message: `Invalid property name syntax in "` + p.name + `". Property name must start with a lowercase character.`})
				}
			}
		},
	}
}

// firstCodeUnit returns name[0] in JavaScript: the first UTF-16 code unit
// of an identifier name, which is never empty.
func firstCodeUnit(name string) string {
	units := utf16.Encode([]rune(name))
	return string(utf16.Decode(units[:1]))
}

// jsToUpperCase approximates String.prototype.toUpperCase.
func jsToUpperCase(s string) string {
	return strings.ToUpper(s)
}

// validGraphQLWireAdapterCallbackParameters ports
// valid-graphql-wire-adapter-callback-parameters.
func validGraphQLWireAdapterCallbackParameters(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MethodDefinition": func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			found := false
			for _, decorator := range node.Decorators {
				v, _ := decorator.(*ast.Decorator).Expression.Prop("arguments")
				arguments, _ := v.([]ast.Node)
				for _, argument := range arguments {
					if name, ok := nameProp(argument); ok && name == "graphql" {
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				return
			}
			fn, ok := node.Value.(*ast.FunctionExpression)
			if !ok {
				return
			}
			for _, param := range fn.Params {
				pattern, ok := param.(*ast.ObjectPattern)
				if !ok {
					continue
				}
				for _, property := range pattern.Properties {
					// Upstream reads property.value.name and throws for a
					// rest element, which has no value; the port skips it,
					// since it does not name the error property.
					value := nodeProp(property, "value")
					if value == nil {
						continue
					}
					if name, ok := nameProp(value); ok && name == "error" {
						ctx.Report(linter.ReportDescriptor{Node: node, Message: `@wire graphql callback function object must use "errors" instead of "error"`})
						break
					}
				}
				break
			}
		},
	}
}
