package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/require-default-props"] = detect(requireDefaultProps)
}

// hasDefaultProp reports whether defaultProps[name] is truthy in
// JavaScript: an own default prop, or a property of Object.prototype.
func hasDefaultProp(defaultProps *orderedMap[*defaultProp], name string) bool {
	if defaultProps != nil && defaultProps.has(name) {
		return true
	}
	return objectPrototypeKeys[name]
}

// requireDefaultProps ports require-default-props.
func requireDefaultProps(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	option := ctx.ObjectOption(0)
	forbidDefaultForRequired := truthy(option["forbidDefaultForRequired"])
	classes := "defaultProps"
	if v := option["classes"]; truthy(v) {
		classes = jsvalue.ToString(v)
	}
	functions := "defaultProps"
	if truthy(option["ignoreFunctionalComponents"]) {
		functions = "ignore"
	} else if v := option["functions"]; truthy(v) {
		functions = jsvalue.ToString(v)
	}
	reportPropTypesWithoutDefault := func(propTypes *propMap, defaultProps *orderedMap[*defaultProp]) {
		for _, name := range propTypes.orderedKeys() {
			prop, _ := propTypes.get(name)
			if prop.node == nil {
				continue
			}
			if prop.isRequired {
				if forbidDefaultForRequired && hasDefaultProp(defaultProps, name) {
					ctx.Report(linter.ReportDescriptor{Node: prop.node, MessageID: "noDefaultWithRequired", Data: map[string]any{"name": name}})
				}
				continue
			}
			if hasDefaultProp(defaultProps, name) {
				continue
			}
			ctx.Report(linter.ReportDescriptor{Node: prop.node, MessageID: "shouldHaveDefault", Data: map[string]any{"name": name}})
		}
	}
	isPropWithNoDefaultValue := func(prop ast.Node) bool {
		if prop.Type() == "RestElement" || prop.Type() == "ExperimentalRestProperty" {
			return false
		}
		return reactutil.Child(prop, "value").Type() != "AssignmentPattern"
	}
	// propTypeOf looks up propTypes[name] for a destructured property, as
	// a JavaScript object lookup: it returns whether the value is truthy
	// and its isRequired.
	propTypeOf := func(propTypes *propMap, prop ast.Node) (found, required bool) {
		key := "undefined"
		if name, ok := reactutil.Name(reactutil.Child(prop, "key")); ok {
			key = name
		}
		t, found, prototypeFunction := lookupDeclared(propTypes, key)
		if !found {
			return false, false
		}
		return true, !prototypeFunction && t.isRequired
	}
	reportFunctionComponent := func(c *component) {
		if c.defaultProps != nil {
			ctx.Report(linter.ReportDescriptor{Node: c.node, MessageID: "noDefaultPropsWithFunction"})
		}
		params := reactutil.Children(c.node, "params")
		if len(params) == 0 {
			return
		}
		propTypes := c.declaredPropTypes
		switch props := params[0].(type) {
		case *ast.Identifier:
			for _, name := range propTypes.orderedKeys() {
				t, _ := propTypes.get(name)
				if !t.isRequired {
					ctx.Report(linter.ReportDescriptor{Node: props, MessageID: "destructureInSignature"})
					break
				}
			}
		case *ast.ObjectPattern:
			for _, prop := range props.Properties {
				found, required := propTypeOf(propTypes, prop)
				if found && required && !isPropWithNoDefaultValue(prop) {
					ctx.Report(linter.ReportDescriptor{Node: prop, MessageID: "noDefaultWithRequired", Data: map[string]any{"name": keyNameOrUndefined(prop)}})
				}
			}
			for _, prop := range props.Properties {
				found, required := propTypeOf(propTypes, prop)
				if found && !required && isPropWithNoDefaultValue(prop) {
					ctx.Report(linter.ReportDescriptor{Node: prop, MessageID: "shouldAssignObjectDefault", Data: map[string]any{"name": keyNameOrUndefined(prop)}})
				}
			}
		}
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if functions == "ignore" && reactutil.IsFunctionLike(c.node) {
					continue
				}
				if classes == "ignore" && reactutil.IsClass(c.node) {
					continue
				}
				if c.defaultPropsUnresolved || c.declaredPropTypes == nil {
					continue
				}
				if functions == "defaultArguments" && reactutil.IsFunctionLike(c.node) {
					reportFunctionComponent(c)
				} else {
					reportPropTypesWithoutDefault(c.declaredPropTypes, c.defaultProps)
				}
			}
		},
	}
}

// keyNameOrUndefined is prop.key.name: the name of a property's key, or
// undefined.
func keyNameOrUndefined(prop ast.Node) any {
	if name, ok := reactutil.Name(reactutil.Child(prop, "key")); ok {
		return name
	}
	return jsvalue.Undefined
}
