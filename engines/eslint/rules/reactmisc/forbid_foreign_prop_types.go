package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forbid-foreign-prop-types"] = forbidForeignPropTypes
}

// forbidForeignPropTypes ports forbid-foreign-prop-types.
func forbidForeignPropTypes(ctx *linter.RuleContext) linter.Listeners {
	allowInPropTypes := truthy(ctx.ObjectOption(0)["allowInPropTypes"])
	findParent := func(node ast.Node, types ...string) ast.Node {
		for parent := node.GetParent(); parent != nil && parent.Type() != "Program"; parent = parent.GetParent() {
			for _, t := range types {
				if parent.Type() == t {
					return parent
				}
			}
		}
		return nil
	}
	isAllowedAssignment := func(node ast.Node) bool {
		if !allowInPropTypes {
			return false
		}
		if a, ok := findParent(node, "AssignmentExpression").(*ast.AssignmentExpression); ok && a.Left != nil {
			if reactutil.NameIs(reactutil.Child(a.Left, "property"), "propTypes") {
				return true
			}
		}
		if p := findParent(node, "ClassProperty", "PropertyDefinition"); p != nil {
			if reactutil.NameIs(reactutil.Child(p, "key"), "propTypes") {
				return true
			}
		}
		return false
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if node.Property == nil {
				return
			}
			named := !node.Computed && reactutil.Is(node.Property, "Identifier") && reactutil.NameIs(node.Property, "propTypes")
			literal := false
			if s, ok := stringValue(node.Property); ok && s == "propTypes" {
				literal = true
			}
			if (named || literal) && !reactutil.IsAssignmentLHS(node) && !isAllowedAssignment(node) {
				ctx.Report(linter.ReportDescriptor{Node: node.Property, MessageID: "forbiddenPropType"})
			}
		},
		"ObjectPattern": func(n ast.Node) {
			for _, p := range n.(*ast.ObjectPattern).Properties {
				if prop, ok := p.(*ast.Property); ok && reactutil.NameIs(prop.Key, "propTypes") {
					ctx.Report(linter.ReportDescriptor{Node: prop, MessageID: "forbiddenPropType"})
					return
				}
			}
		},
	}
}
