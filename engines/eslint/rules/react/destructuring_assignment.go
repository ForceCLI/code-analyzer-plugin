package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/destructuring-assignment"] = detect(destructuringAssignment)
}

// sfcParam is evalParams' description of a parameter: whether it is an
// object pattern, and its name when it is an identifier.
type sfcParam struct {
	destructuring bool
	name          string
}

// destructuringAssignment ports destructuring-assignment.
func destructuringAssignment(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	configuration := "always"
	if v := ctx.Option(0); truthy(v) {
		configuration = jsvalue.ToString(v)
	}
	second, _ := ctx.Option(1).(map[string]any)
	ignoreClassFields := second["ignoreClassFields"] == true
	destructureInSignature := "ignore"
	if v := second["destructureInSignature"]; truthy(v) {
		destructureInSignature = jsvalue.ToString(v)
	}
	// queue holds the parameters of the enclosing function components,
	// the innermost first.
	var queue [][]sfcParam
	findName := func(index int) string {
		for _, params := range queue {
			if index < len(params) && !params[index].destructuring && params[index].name != "" {
				return params[index].name
			}
		}
		return ""
	}
	propsName := func() string { return findName(0) }
	contextName := func() string { return findName(1) }

	handleStatelessComponent := func(n ast.Node) {
		var params []sfcParam
		for _, p := range reactutil.Children(n, "params") {
			param := sfcParam{destructuring: p.Type() == "ObjectPattern"}
			if id, ok := p.(*ast.Identifier); ok {
				param.name = id.Name
			}
			params = append(params, param)
		}
		if comps.get(ctx.SourceCode.GetScope(n).Block) == nil {
			return
		}
		queue = append([][]sfcParam{params}, queue...)
		if len(params) > 0 && params[0].destructuring && comps.get(n) != nil && configuration == "never" {
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noDestructPropsInSFCArg"})
		} else if len(params) > 1 && params[1].destructuring && comps.get(n) != nil && configuration == "never" {
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noDestructContextInSFCArg"})
		}
	}
	handleStatelessComponentExit := func(n ast.Node) {
		if comps.get(ctx.SourceCode.GetScope(n).Block) != nil && len(queue) > 0 {
			queue = queue[1:]
		}
	}
	handleSFCUsage := func(node *ast.MemberExpression) {
		props, context := propsName(), contextName()
		objectName, ok := reactutil.Name(node.Object)
		isPropUsed := ok && ((props != "" && objectName == props) || (context != "" && objectName == context)) && !reactutil.IsAssignmentLHS(node)
		if isPropUsed && configuration == "always" && !node.Optional {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "useDestructAssignment", Data: map[string]any{"type": objectName}})
		}
	}
	isInClassProperty := func(node ast.Node) bool {
		for n := node.GetParent(); n != nil; n = n.GetParent() {
			if n.Type() == "ClassProperty" || n.Type() == "PropertyDefinition" {
				return true
			}
		}
		return false
	}
	handleClassUsage := func(node *ast.MemberExpression) {
		object, ok := node.Object.(*ast.MemberExpression)
		if !ok || object.Object.Type() != "ThisExpression" {
			return
		}
		name := nameOf(object.Property)
		if (name != "props" && name != "context" && name != "state") || reactutil.IsAssignmentLHS(node) {
			return
		}
		if configuration == "always" && !(ignoreClassFields && isInClassProperty(node)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "useDestructAssignment", Data: map[string]any{"type": name}})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":          handleStatelessComponent,
		"ArrowFunctionExpression":      handleStatelessComponent,
		"FunctionExpression":           handleStatelessComponent,
		"FunctionDeclaration:exit":     handleStatelessComponentExit,
		"ArrowFunctionExpression:exit": handleStatelessComponentExit,
		"FunctionExpression:exit":      handleStatelessComponentExit,
		"MemberExpression": func(n ast.Node) {
			m := n.(*ast.MemberExpression)
			if d.getParentStatelessComponent(n) != nil {
				handleSFCUsage(m)
			}
			if d.getParentComponent(n) != nil {
				handleClassUsage(m)
			}
		},
		"TSQualifiedName": func(n ast.Node) {
			if configuration != "always" {
				return
			}
			q := n.(*ast.TSQualifiedName)
			left, ok := q.Left.(*ast.Identifier)
			if !ok || left.Name != propsName() || propsName() == "" {
				return
			}
			inTypeQuery := false
			for p := ast.Node(q); p != nil; p = p.GetParent() {
				if p.Type() == "TSTypeQuery" {
					inTypeQuery = true
					break
				}
			}
			if inTypeQuery && d.getParentStatelessComponent(n) != nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "useDestructAssignment", Data: map[string]any{"type": "props"}})
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			decl := n.(*ast.VariableDeclarator)
			classComponent := d.getParentComponent(n)
			sfc := comps.get(ctx.SourceCode.GetScope(n).Block)
			destructuring := decl.Init != nil && decl.ID != nil && decl.ID.Type() == "ObjectPattern"
			initName, initIsName := reactutil.Name(decl.Init)
			destructuringSFC := destructuring && initIsName && (initName == "props" || initName == "context")
			var initProperty string
			destructuringClass := false
			if m, ok := decl.Init.(*ast.MemberExpression); ok && destructuring && m.Object.Type() == "ThisExpression" {
				initProperty = nameOf(m.Property)
				destructuringClass = initProperty == "props" || initProperty == "context" || initProperty == "state"
			}
			if sfc != nil && destructuringSFC && configuration == "never" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noDestructAssignment", Data: map[string]any{"type": initName}})
			}
			if classComponent != nil && destructuringClass && configuration == "never" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noDestructAssignment", Data: map[string]any{"type": initProperty}})
			}
			if sfc == nil || !destructuringSFC || configuration != "always" || destructureInSignature != "always" || initName != "props" {
				return
			}
			variable := ctx.SourceCode.GetScope(n).Set["props"]
			if variable == nil || len(variable.References) > 1 {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      n,
				MessageID: "destructureInSignature",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					params := reactutil.Children(sfc.node, "params")
					if len(params) == 0 {
						return nil
					}
					param := params[0]
					end := param.GetRange()[1]
					if ta := reactutil.Child(param, "typeAnnotation"); ta != nil {
						end = ta.GetRange()[0]
					}
					return linter.Fixes(
						fixer.ReplaceTextRange(ast.Range{param.GetRange()[0], end}, ctx.SourceCode.GetText(decl.ID)),
						fixer.Remove(n.GetParent()),
					)
				},
			})
		},
	}
}
