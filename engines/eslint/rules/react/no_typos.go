package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-typos"] = detect(noTypos)
}

// propTypesExports are the keys of the prop-types package (15.8.1), which
// no-typos takes as the valid prop types.
var propTypesExports = []string{"array", "bigint", "bool", "func", "number", "object", "string", "symbol", "any", "arrayOf", "element", "elementType", "instanceOf", "node", "objectOf", "oneOf", "oneOfType", "shape", "exact", "checkPropTypes", "resetWarningCache", "PropTypes"}

var staticClassProperties = []string{"propTypes", "contextTypes", "childContextTypes", "defaultProps"}

// noTypos ports no-typos.
func noTypos(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	var propTypesPackageName, reactPackageName *string

	nameOrUndefined := func(n ast.Node) any {
		if name, ok := reactutil.Name(n); ok {
			return name
		}
		return jsvalue.Undefined
	}
	checkValidPropTypeQualifier := func(node ast.Node) {
		if name, ok := reactutil.Name(node); !ok || name != "isRequired" {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "typoPropTypeChain", Data: map[string]any{"name": nameOrUndefined(node)}})
		}
	}
	checkValidPropType := func(node ast.Node) {
		if name, ok := reactutil.Name(node); ok && name != "" && !contains(propTypesExports, name) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "typoPropType", Data: map[string]any{"name": name}})
		}
	}
	isPropTypesPackage := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			return propTypesPackageName != nil && n.Name == *propTypesPackageName
		case *ast.MemberExpression:
			name, ok := reactutil.Name(n.Object)
			return nameOf(n.Property) == "PropTypes" && ok && reactPackageName != nil && name == *reactPackageName
		}
		return false
	}
	var checkValidProp func(node ast.Node)
	var checkValidPropObject func(node ast.Node)
	checkValidCallExpression := func(node *ast.CallExpression) {
		callee, ok := node.Callee.(*ast.MemberExpression)
		if !ok {
			return
		}
		switch nameOf(callee.Property) {
		case "shape":
			if len(node.Arguments) > 0 {
				checkValidPropObject(node.Arguments[0])
			}
		case "oneOfType":
			if len(node.Arguments) > 0 {
				if arr, ok := node.Arguments[0].(*ast.ArrayExpression); ok {
					for _, el := range arr.Elements {
						checkValidProp(el)
					}
				}
			}
		}
	}
	checkValidProp = func(node ast.Node) {
		if (propTypesPackageName == nil && reactPackageName == nil) || node == nil {
			return
		}
		switch n := node.(type) {
		case *ast.MemberExpression:
			if inner, ok := n.Object.(*ast.MemberExpression); ok && isPropTypesPackage(inner.Object) {
				checkValidPropType(inner.Property)
				checkValidPropTypeQualifier(n.Property)
			} else if isPropTypesPackage(n.Object) && nameOf(n.Property) != "isRequired" {
				checkValidPropType(n.Property)
			} else if call, ok := n.Object.(*ast.CallExpression); ok {
				checkValidPropTypeQualifier(n.Property)
				checkValidCallExpression(call)
			}
		case *ast.CallExpression:
			checkValidCallExpression(n)
		}
	}
	checkValidPropObject = func(node ast.Node) {
		if obj, ok := node.(*ast.ObjectExpression); ok {
			for _, prop := range obj.Properties {
				checkValidProp(reactutil.Child(prop, "value"))
			}
		}
	}
	reportPropertyCasingTypo := func(propertyValue, propertyKey ast.Node, isClassProperty bool) {
		propertyName, ok := reactutil.Name(propertyKey)
		if !ok {
			return
		}
		if propertyName == "propTypes" || propertyName == "contextTypes" || propertyName == "childContextTypes" {
			checkValidPropObject(propertyValue)
		}
		for _, classProp := range staticClassProperties {
			if propertyName != "" && strings.ToLower(classProp) == strings.ToLower(propertyName) && classProp != propertyName {
				messageID := "typoPropDeclaration"
				if isClassProperty {
					messageID = "typoStaticClassProp"
				}
				ctx.Report(linter.ReportDescriptor{Node: propertyKey, MessageID: messageID})
			}
		}
	}
	reportLifecycleMethodCasingTypo := func(node ast.Node) {
		key := reactutil.Child(node, "key")
		var nodeKeyName any = nameOrUndefined(key)
		if lit, ok := key.(*ast.Literal); ok {
			nodeKeyName = literalValue(lit)
		}
		computed, _ := node.Prop("computed")
		name, isString := nodeKeyName.(string)
		if key.Type() == "PrivateName" || (computed == true && !isString) {
			return
		}
		if !isString {
			// Upstream calls toLowerCase on a key that is a number (1() {})
			// and throws a TypeError; such a key names no lifecycle
			// method.
			return
		}
		if name == "" {
			return
		}
		static, _ := node.Prop("static")
		for _, method := range reactutil.StaticLifecycleMethods {
			if static != true && strings.ToLower(name) == strings.ToLower(method) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "staticLifecycleMethod", Data: map[string]any{"method": name}})
			}
		}
		for _, method := range append(append([]string{}, reactutil.InstanceLifecycleMethods...), reactutil.StaticLifecycleMethods...) {
			if strings.ToLower(method) == strings.ToLower(name) && method != name {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "typoLifecycleMethod", Data: map[string]any{"actual": name, "expected": method}})
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			imp := n.(*ast.ImportDeclaration)
			switch literalValue(imp.Source.(*ast.Literal)) {
			case "prop-types":
				if len(imp.Specifiers) > 0 {
					name := nameOf(reactutil.Child(imp.Specifiers[0], "local"))
					propTypesPackageName = &name
				} else {
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noPropTypesBinding"})
				}
			case "react":
				if len(imp.Specifiers) > 0 {
					name := nameOf(reactutil.Child(imp.Specifiers[0], "local"))
					reactPackageName = &name
				} else {
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noReactBinding"})
				}
				for _, s := range imp.Specifiers {
					if imported := reactutil.Child(s, "imported"); imported != nil && nameOf(imported) == "PropTypes" {
						name := nameOf(reactutil.Child(s, "local"))
						propTypesPackageName = &name
						break
					}
				}
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			static, _ := n.Prop("static")
			if static != true || !reactutil.IsES6Component(ctx, n.GetParent().GetParent()) {
				return
			}
			reportPropertyCasingTypo(reactutil.Child(n, "value"), reactutil.Child(n, "key"), true)
		},
		"MemberExpression": func(n ast.Node) {
			m := n.(*ast.MemberExpression)
			propertyName, ok := reactutil.Name(m.Property)
			if !ok || propertyName == "" {
				return
			}
			found := false
			for _, p := range staticClassProperties {
				if strings.ToLower(p) == strings.ToLower(propertyName) {
					found = true
				}
			}
			if !found {
				return
			}
			related := d.getRelatedComponent(n)
			if related == nil {
				return
			}
			if !reactutil.IsES6Component(ctx, related.node) && (related.node.Type() == "ClassDeclaration" || !d.isReturningJSX(related.node, false)) {
				return
			}
			if a, ok := n.GetParent().(*ast.AssignmentExpression); ok && a.Right != nil {
				reportPropertyCasingTypo(a.Right, m.Property, true)
			}
		},
		"MethodDefinition": func(n ast.Node) {
			if !reactutil.IsES6Component(ctx, n.GetParent().GetParent()) {
				return
			}
			reportLifecycleMethodCasingTypo(n)
		},
		"ObjectExpression": func(n ast.Node) {
			if !reactutil.IsES5Component(ctx, n) || comps.get(n) == nil {
				return
			}
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if property.Type() == "SpreadElement" {
					continue
				}
				reportPropertyCasingTypo(reactutil.Child(property, "value"), reactutil.Child(property, "key"), false)
				reportLifecycleMethodCasingTypo(property)
			}
		},
	}
}
