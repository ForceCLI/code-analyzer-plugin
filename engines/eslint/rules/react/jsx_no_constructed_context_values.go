package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-constructed-context-values"] = detect(jsxNoConstructedContextValues)
}

// construction is what isConstruction finds: the kind of value, the node
// that constructs it, and the node that refers to it (nil when the value
// is constructed in place).
type construction struct {
	typ   string
	node  ast.Node
	usage ast.Node
}

func isConstruction(node ast.Node, callScope *scope.Scope) *construction {
	switch n := node.(type) {
	case *ast.Literal:
		if n.Regex != nil {
			return &construction{typ: "regular expression", node: n}
		}
		return nil
	case *ast.Identifier:
		variable := callScope.Set[n.Name]
		if variable == nil || len(variable.Defs) == 0 {
			return nil
		}
		def := variable.Defs[len(variable.Defs)-1]
		if def.Type != scope.DefVariable && def.Type != scope.DefFunctionName {
			return nil
		}
		if def.Node.Type() == "FunctionDeclaration" {
			return &construction{typ: "function declaration", node: def.Node, usage: n}
		}
		init := reactutil.Child(def.Node, "init")
		if init == nil {
			return nil
		}
		c := isConstruction(init, callScope)
		if c == nil {
			return nil
		}
		return &construction{typ: c.typ, node: c.node, usage: n}
	case *ast.ObjectExpression:
		return &construction{typ: "object", node: n}
	case *ast.ArrayExpression:
		return &construction{typ: "array", node: n}
	case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		return &construction{typ: "function expression", node: n}
	case *ast.ClassExpression:
		return &construction{typ: "class expression", node: n}
	case *ast.NewExpression:
		return &construction{typ: "new expression", node: n}
	case *ast.ConditionalExpression:
		if c := isConstruction(n.Consequent, callScope); c != nil {
			return c
		}
		return isConstruction(n.Alternate, callScope)
	case *ast.LogicalExpression:
		if c := isConstruction(n.Left, callScope); c != nil {
			return c
		}
		return isConstruction(n.Right, callScope)
	case *ast.MemberExpression:
		c := isConstruction(n.Object, callScope)
		if c == nil {
			return nil
		}
		return &construction{typ: c.typ, node: c.node, usage: n.Object}
	case *ast.JSXFragment:
		return &construction{typ: "JSX fragment", node: n}
	case *ast.JSXElement:
		return &construction{typ: "JSX element", node: n}
	case *ast.AssignmentExpression:
		if c := isConstruction(n.Right, callScope); c != nil {
			return &construction{typ: "assignment expression", node: c.node, usage: n}
		}
		return nil
	case *ast.TSAsExpression:
		return isConstruction(n.Expression, callScope)
	}
	if node != nil && node.Type() == "TypeCastExpression" {
		return isConstruction(reactutil.Child(node, "expression"), callScope)
	}
	return nil
}

func isReactContext(ctx *linter.RuleContext, node *ast.JSXIdentifier) bool {
	var variable *scope.Variable
	for s := ctx.SourceCode.GetScope(node); s != nil && variable == nil; s = s.Upper {
		variable = s.Set[node.Name]
	}
	if variable == nil || len(variable.Defs) == 0 {
		return false
	}
	decl, ok := variable.Defs[0].Node.(*ast.VariableDeclarator)
	if !ok {
		return false
	}
	init, ok := decl.Init.(*ast.CallExpression)
	if !ok {
		return false
	}
	switch callee := init.Callee.(type) {
	case *ast.Identifier:
		return callee.Name == "createContext"
	case *ast.MemberExpression:
		return nameOf(callee.Object) == "React" && nameOf(callee.Property) == "createContext"
	}
	return false
}

// jsxNoConstructedContextValues ports jsx-no-constructed-context-values.
func jsxNoConstructedContextValues(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			opening := n.(*ast.JSXOpeningElement)
			switch name := opening.Name.(type) {
			case *ast.JSXMemberExpression:
				if nameOf(name.Property) != "Provider" {
					return
				}
			case *ast.JSXIdentifier:
				if !isReactContext(ctx, name) {
					return
				}
			default:
				return
			}
			var valueAttribute *ast.JSXAttribute
			for _, a := range opening.Attributes {
				if attr, ok := a.(*ast.JSXAttribute); ok && nameOf(attr.Name) == "value" {
					valueAttribute = attr
					break
				}
			}
			if valueAttribute == nil || valueAttribute.Value == nil {
				return
			}
			var valueExpression ast.Node
			if container, ok := valueAttribute.Value.(*ast.JSXExpressionContainer); ok {
				valueExpression = container.Expression
			} else {
				return
			}
			c := isConstruction(valueExpression, ctx.SourceCode.GetScope(n))
			if c == nil || d.getParentComponent(n) == nil {
				return
			}
			data := map[string]any{"type": c.typ, "nodeLine": c.node.GetLoc().Start.Line}
			messageID := "defaultMsg"
			if c.usage != nil {
				messageID = "withIdentifierMsg"
				data["usageLine"] = c.usage.GetLoc().Start.Line
				if name, ok := reactutil.Name(c.usage); ok {
					data["variableName"] = name
				} else {
					data["variableName"] = jsvalue.Undefined
				}
			}
			if c.typ == "function expression" || c.typ == "function declaration" {
				messageID += "Func"
			}
			ctx.Report(linter.ReportDescriptor{Node: c.node, MessageID: messageID, Data: data})
		},
	}
}
