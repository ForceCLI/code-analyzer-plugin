package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-direct-mutation-state"] = detect(noDirectMutationState)
}

func setFlag(comps *components, node ast.Node, name string, value any) {
	comps.set(node, nil, func(c *component) { c.setExtra(name, value) })
}

// noDirectMutationState ports no-direct-mutation-state.
func noDirectMutationState(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	getOuterMemberExpression := func(node ast.Node) ast.Node {
		for {
			object := reactutil.Child(node, "object")
			if object == nil || reactutil.Child(object, "property") == nil {
				return node
			}
			node = object
		}
	}
	shouldIgnore := func(c *component) bool {
		return c == nil || (c.flag("inConstructor") && !c.flag("inCallExpression"))
	}
	addMutation := func(c *component, node, mutation ast.Node) {
		mutations, _ := c.extra["mutations"].([]ast.Node)
		mutations = append(mutations, mutation)
		// Upstream pushes into the array of the component it read.
		c.setExtra("mutations", mutations)
		comps.set(node, nil, func(t *component) {
			t.setExtra("mutateSetState", true)
			t.setExtra("mutations", mutations)
		})
	}
	return linter.Listeners{
		"MethodDefinition": func(n ast.Node) {
			if n.(*ast.MethodDefinition).Kind == "constructor" {
				setFlag(comps, n, "inConstructor", true)
			}
		},
		"CallExpression": func(n ast.Node) {
			setFlag(comps, n, "inCallExpression", true)
		},
		"AssignmentExpression": func(n ast.Node) {
			comp := comps.get(d.getParentComponent(n))
			left := n.(*ast.AssignmentExpression).Left
			if shouldIgnore(comp) || left == nil || reactutil.Child(left, "object") == nil {
				return
			}
			if reactutil.IsStateMemberExpression(getOuterMemberExpression(left)) {
				addMutation(comp, n, reactutil.Child(left, "object"))
			}
		},
		"UpdateExpression": func(n ast.Node) {
			comp := comps.get(d.getParentComponent(n))
			arg := n.(*ast.UpdateExpression).Argument
			if shouldIgnore(comp) || arg.Type() != "MemberExpression" {
				return
			}
			item := getOuterMemberExpression(arg)
			if reactutil.IsStateMemberExpression(item) {
				addMutation(comp, n, item)
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			setFlag(comps, n, "inCallExpression", false)
		},
		"MethodDefinition:exit": func(n ast.Node) {
			if n.(*ast.MethodDefinition).Kind == "constructor" {
				setFlag(comps, n, "inConstructor", false)
			}
		},
		"Program:exit": func(ast.Node) {
			for _, comp := range comps.list() {
				if !comp.flag("mutateSetState") {
					continue
				}
				mutations, _ := comp.extra["mutations"].([]ast.Node)
				for _, m := range mutations {
					ctx.Report(linter.ReportDescriptor{Node: m, MessageID: "noDirectMutation"})
				}
			}
		},
	}
}
