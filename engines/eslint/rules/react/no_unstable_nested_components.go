package react

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unstable-nested-components"] = detect(noUnstableNestedComponents)
}

const componentAsPropsInfo = " If you want to allow component creation in props, set allowAsProps option to true."

var hookRegexp = regexp.MustCompile(`^use[A-Z0-9].*$`)

func unstableNestedMessage(parentName string) string {
	name := " "
	if parentName != "" {
		name = " “" + parentName + "” "
	}
	return "Do not define components during render. React will see a new component type on every render and destroy the entire subtree’s DOM nodes and state (https://reactjs.org/docs/reconciliation.html#elements-of-different-types). Instead, move this component definition out of the parent component" + name + "and pass data as props."
}

// propMatchesRenderPropPattern matches a prop name against the
// propNamePattern option. Upstream uses minimatch 3.1.5; this port uses
// minimatch 9's matching, which is the same for names without slashes.
func propMatchesRenderPropPattern(name ast.Node, pattern string) bool {
	s, ok := reactutil.Name(name)
	return ok && minimatch.Match(s, pattern, minimatch.Options{})
}

// getClosestMatchingParent returns the closest ancestor of node below the
// Program that matcher accepts.
func getClosestMatchingParent(node ast.Node, matcher func(ast.Node) bool) ast.Node {
	for node != nil && node.GetParent() != nil && node.GetParent().Type() != "Program" {
		if matcher(node.GetParent()) {
			return node.GetParent()
		}
		node = node.GetParent()
	}
	return nil
}

func isMapCall(node ast.Node) bool {
	return node != nil && nameOf(reactutil.Child(reactutil.Child(node, "callee"), "property")) == "map"
}

// noUnstableNestedComponents ports no-unstable-nested-components.
func noUnstableNestedComponents(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	allowAsProps := false
	for _, o := range ctx.Options {
		if m, ok := o.(map[string]any); ok && truthy(m["allowAsProps"]) {
			allowAsProps = true
		}
	}
	propNamePattern := "render*"
	if v := ctx.ObjectOption(0)["propNamePattern"]; truthy(v) {
		propNamePattern = jsvalue.ToString(v)
	}
	parentIs := func(node ast.Node, typ string) bool {
		return node != nil && node.GetParent() != nil && node.GetParent().Type() == typ
	}
	isComponentInRenderProp := func(node ast.Node) bool {
		if parentIs(node, "Property") {
			if key := reactutil.Child(node.GetParent(), "key"); key != nil && propMatchesRenderPropPattern(key, propNamePattern) {
				return true
			}
		}
		if parentIs(node, "JSXExpressionContainer") && parentIs(node.GetParent(), "JSXElement") {
			return true
		}
		container := getClosestMatchingParent(node, func(n ast.Node) bool { return n.Type() == "JSXExpressionContainer" })
		if container != nil {
			if attr, ok := container.GetParent().(*ast.JSXAttribute); ok && attr.Name != nil && attr.Name.Type() == "JSXIdentifier" {
				if propMatchesRenderPropPattern(attr.Name, propNamePattern) {
					return true
				}
				if nameOf(attr.Name) == "children" {
					return true
				}
			}
		}
		return false
	}
	isDirectValueOfRenderProperty := func(node ast.Node) bool {
		if !parentIs(node, "Property") {
			return false
		}
		key := reactutil.Child(node.GetParent(), "key")
		return key != nil && key.Type() == "Identifier" && propMatchesRenderPropPattern(key, propNamePattern)
	}
	isReturnStatementOfHook := func(node ast.Node) bool {
		if !parentIs(node, "ReturnStatement") {
			return false
		}
		call := getClosestMatchingParent(node, reactutil.IsCallExpression)
		if call == nil {
			return false
		}
		name, ok := reactutil.Name(reactutil.Child(call, "callee"))
		if !ok {
			name = "undefined"
		}
		return hookRegexp.MatchString(name)
	}
	isInsideRenderMethod := func(node ast.Node) bool {
		parent := d.getParentComponent(node)
		if parent == nil || parent.Type() != "ClassDeclaration" {
			return false
		}
		m, ok := node.GetParent().(*ast.MethodDefinition)
		return ok && m.Key != nil && nameOf(m.Key) == "render"
	}
	isFunctionComponentInsideClassComponent := func(node ast.Node) bool {
		parent := d.getParentComponent(node)
		parentStateless := d.getParentStatelessComponent(node)
		return parent != nil && parentStateless != nil && parent.Type() == "ClassDeclaration" &&
			d.getStatelessComponent(parentStateless) != nil && d.isReturningJSX(node, false)
	}
	isComponentInsideCreateElementsProp := func(node ast.Node) bool {
		if comps.get(node) == nil {
			return false
		}
		createElement := getClosestMatchingParent(node, func(n ast.Node) bool {
			return reactutil.IsCallExpression(n) && reactutil.IsCreateElement(ctx, n)
		})
		if createElement == nil {
			return false
		}
		args := reactutil.Children(createElement, "arguments")
		object := getClosestMatchingParent(node, func(n ast.Node) bool { return n.Type() == "ObjectExpression" })
		if len(args) > 1 {
			return args[1] == object
		}
		// arguments[1] is undefined; it equals a missing object expression.
		return object == nil
	}
	isComponentInProp := func(node ast.Node) bool {
		if parentIs(node, "Property") {
			return d.isReturningJSX(node, false)
		}
		attr := getClosestMatchingParent(node, func(n ast.Node) bool {
			a, ok := n.(*ast.JSXAttribute)
			return ok && a.Value != nil && a.Value.Type() == "JSXExpressionContainer"
		})
		if attr == nil {
			return isComponentInsideCreateElementsProp(node)
		}
		return d.isReturningJSX(node, false)
	}
	isStatelessComponentReturningNull := func(node ast.Node) bool {
		c := d.getStatelessComponent(node)
		return c != nil && !d.isReturningJSX(c, false)
	}
	resolveComponentName := func(node ast.Node) string {
		if name, ok := reactutil.Name(reactutil.Child(node, "id")); ok && name != "" {
			return name
		}
		if node.Type() == "ArrowFunctionExpression" && node.GetParent() != nil {
			if name, ok := reactutil.Name(reactutil.Child(node.GetParent(), "id")); ok {
				return name
			}
		}
		return ""
	}
	validate := func(node ast.Node) {
		if node == nil || node.GetParent() == nil {
			return
		}
		isDeclaredInsideProps := isComponentInProp(node)
		if comps.get(node) == nil && !isFunctionComponentInsideClassComponent(node) && !isDeclaredInsideProps {
			return
		}
		if (isDeclaredInsideProps && (allowAsProps || isComponentInRenderProp(node))) ||
			isMapCall(node) || isMapCall(node.GetParent()) ||
			isReturnStatementOfHook(node) ||
			isDirectValueOfRenderProperty(node) ||
			isInsideRenderMethod(node) ||
			isStatelessComponentReturningNull(node) {
			return
		}
		parentComponent := getClosestMatchingParent(node, func(n ast.Node) bool { return comps.get(n) != nil })
		if parentComponent == nil {
			return
		}
		parentName := resolveComponentName(parentComponent)
		if parentName != "" {
			first := firstCodeUnit(parentName)
			if first == strings.ToLower(first) {
				return
			}
		}
		message := unstableNestedMessage(parentName)
		if isDeclaredInsideProps && !allowAsProps {
			message += componentAsPropsInfo
		}
		ctx.Report(linter.ReportDescriptor{Node: node, Message: message})
	}
	return linter.Listeners{
		"FunctionDeclaration":     validate,
		"ArrowFunctionExpression": validate,
		"FunctionExpression":      validate,
		"ClassDeclaration":        validate,
		"CallExpression":          validate,
	}
}
