package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/static-property-placement"] = detect(staticPropertyPlacement)
}

const (
	staticPublicField  = "static public field"
	staticGetter       = "static getter"
	propertyAssignment = "property assignment"
)

var staticPlacementMessages = map[string]string{
	staticPublicField:  "notStaticClassProp",
	staticGetter:       "notGetterClassFunc",
	propertyAssignment: "declareOutsideClass",
}

// staticPlacementProperties are the properties the rule checks, in order,
// with the test of a node that declares each.
var staticPlacementProperties = []struct {
	name string
	is   func(ast.Node) bool
}{
	{"propTypes", reactutil.IsPropTypesDeclaration},
	{"defaultProps", reactutil.IsDefaultPropsDeclaration},
	{"childContextTypes", reactutil.IsChildContextTypesDeclaration},
	{"contextTypes", reactutil.IsContextTypesDeclaration},
	{"contextType", reactutil.IsContextTypeDeclaration},
	{"displayName", func(n ast.Node) bool { return reactutil.IsDisplayNameDeclaration(reactutil.GetPropertyNameNode(n)) }},
}

// staticPropertyPlacement ports static-property-placement.
func staticPropertyPlacement(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	defaultCheckType := staticPublicField
	if v := ctx.Option(0); truthy(v) {
		defaultCheckType = jsvalue.ToString(v)
	}
	additional := map[string]any{}
	if len(ctx.Options) > 1 {
		additional, _ = ctx.Options[1].(map[string]any)
	}
	config := map[string]string{}
	for _, p := range staticPlacementProperties {
		config[p.name] = defaultCheckType
		if v := additional[p.name]; truthy(v) {
			config[p.name] = jsvalue.ToString(v)
		}
	}
	isContextInClass := func(node ast.Node) bool {
		for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
			if s.Block != nil && s.Block.Type() == "ClassDeclaration" {
				return true
			}
		}
		return false
	}
	reportIncorrectlyPositioned := func(node ast.Node, expected string) {
		name := ""
		for _, p := range staticPlacementProperties {
			if p.is(node) {
				name = p.name
				break
			}
		}
		if name == "" {
			return
		}
		static, _ := node.Prop("static")
		if config[name] != expected || (static != true && (config[name] == staticPublicField || config[name] == staticGetter)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: staticPlacementMessages[config[name]], Data: map[string]any{"name": name}})
		}
	}
	return linter.Listeners{
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if reactutil.GetParentES6Component(ctx, n) == nil {
				return
			}
			reportIncorrectlyPositioned(n, staticPublicField)
		},
		"MemberExpression": func(n ast.Node) {
			right := reactutil.Child(n.GetParent(), "right")
			if right == nil || isContextInClass(n) {
				return
			}
			related := d.getRelatedComponent(n)
			if related == nil || !reactutil.IsES6Component(ctx, related.node) {
				return
			}
			reportIncorrectlyPositioned(n, propertyAssignment)
		},
		"MethodDefinition": func(n ast.Node) {
			m := n.(*ast.MethodDefinition)
			if reactutil.GetParentES6Component(ctx, n) != nil && m.Static && m.Kind == "get" {
				reportIncorrectlyPositioned(n, staticGetter)
			}
		},
	}
}
