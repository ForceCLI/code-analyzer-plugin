package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/prefer-stateless-function"] = detect(preferStatelessFunction)
}

func isRedundantSuperCall(body []ast.Node, ctorParams []ast.Node) bool {
	if len(body) != 1 {
		return false
	}
	stmt, ok := body[0].(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok || call.Callee.Type() != "Super" {
		return false
	}
	for _, p := range ctorParams {
		if p.Type() != "Identifier" && p.Type() != "RestElement" {
			return false
		}
	}
	args := call.Arguments
	if len(args) == 1 {
		if spread, ok := args[0].(*ast.SpreadElement); ok && nameOf(spread.Argument) == "arguments" && spread.Argument.Type() == "Identifier" {
			return true
		}
	}
	if len(ctorParams) != len(args) {
		return false
	}
	isValidIdentifierPair := func(a, b ast.Node) bool {
		return a.Type() == "Identifier" && b.Type() == "Identifier" && nameOf(a) == nameOf(b)
	}
	for i, p := range ctorParams {
		a := args[i]
		if isValidIdentifierPair(p, a) {
			continue
		}
		rest, isRest := p.(*ast.RestElement)
		spread, isSpread := a.(*ast.SpreadElement)
		if isRest && isSpread && isValidIdentifierPair(rest.Argument, spread.Argument) {
			continue
		}
		return false
	}
	return true
}

func hasOtherProperties(node ast.Node) bool {
	for _, property := range reactutil.GetComponentProperties(node) {
		name := reactutil.GetPropertyName(property)
		isPropTypes := name == "propTypes" || (name == "props" && reactutil.Child(property, "typeAnnotation") != nil)
		isUselessConstructor := false
		if m, ok := property.(*ast.MethodDefinition); ok && m.Kind == "constructor" {
			if body, ok := reactutil.Child(m.Value, "body").(*ast.BlockStatement); ok {
				isUselessConstructor = isRedundantSuperCall(body.Body, reactutil.Children(m.Value, "params"))
			}
		}
		if name != "displayName" && !isPropTypes && name != "contextTypes" && name != "defaultProps" && !isUselessConstructor && name != "render" {
			return true
		}
	}
	return false
}

// preferStatelessFunction ports prefer-stateless-function.
func preferStatelessFunction(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	ignorePureComponents := truthy(ctx.ObjectOption(0)["ignorePureComponents"])
	mark := func(node ast.Node, name string) { setFlag(comps, node, name, true) }
	visitClass := func(n ast.Node) {
		if ignorePureComponents && reactutil.IsPureComponent(ctx, n) {
			mark(n, "hasSCU")
		}
		if len(reactutil.Children(n, "decorators")) > 0 {
			mark(n, "useDecorators")
		}
	}
	return linter.Listeners{
		"ClassDeclaration": visitClass,
		"ClassExpression":  visitClass,
		"VariableDeclarator": func(n ast.Node) {
			decl := n.(*ast.VariableDeclarator)
			pattern, ok := decl.ID.(*ast.ObjectPattern)
			if !ok || decl.Init == nil || decl.Init.Type() != "ThisExpression" {
				return
			}
			useThis := false
			for _, property := range pattern.Properties {
				name := reactutil.GetPropertyName(property)
				if name != "props" && name != "context" {
					useThis = true
					break
				}
			}
			if !useThis {
				mark(n, "usePropsOrContext")
				return
			}
			mark(n, "useThis")
		},
		"MemberExpression": func(n ast.Node) {
			m := n.(*ast.MemberExpression)
			if m.Object.Type() != "ThisExpression" {
				if m.Property != nil && nameOf(m.Property) == "childContextTypes" {
					if c := d.getRelatedComponent(n); c != nil {
						mark(c.node, "hasChildContextTypes")
					}
				}
				return
			}
			var name any
			if s, ok := reactutil.Name(m.Property); ok && s != "" {
				name = s
			} else if lit, ok := m.Property.(*ast.Literal); ok {
				name = literalValue(lit)
			}
			if name == "props" || name == "context" {
				mark(n, "usePropsOrContext")
				return
			}
			mark(n, "useThis")
		},
		"JSXAttribute": func(n ast.Node) {
			if ctx.SourceCode.GetText(n.(*ast.JSXAttribute).Name) == "ref" {
				mark(n, "useRef")
			}
		},
		"ReturnStatement": func(n ast.Node) {
			var blockNode ast.Node
			for s := ctx.SourceCode.GetScope(n); s != nil; s = s.Upper {
				blockNode = nil
				if s.Block != nil {
					blockNode = s.Block.GetParent()
				}
				if blockNode != nil && (blockNode.Type() == "MethodDefinition" || blockNode.Type() == "Property") {
					break
				}
			}
			isRender := blockNode != nil && nameOf(reactutil.Child(blockNode, "key")) == "render"
			allowNull := reactutil.TestReactVersion(ctx, ">= 15.0.0")
			isReturningJSX := d.isReturningJSX(n, !allowNull)
			argument := n.(*ast.ReturnStatement).Argument
			isReturningNull := false
			if lit, ok := argument.(*ast.Literal); ok {
				isReturningNull = reactutil.IsNullLiteral(lit) || lit.Value == false
			}
			if !isRender || (allowNull && (isReturningJSX || isReturningNull)) || (!allowNull && isReturningJSX) {
				return
			}
			mark(n, "invalidReturn")
		},
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if hasOtherProperties(c.node) || c.flag("useThis") || c.flag("useRef") || c.flag("invalidReturn") ||
					c.flag("hasChildContextTypes") || c.flag("useDecorators") || c.flag("hasSCU") {
					continue
				}
				if reactutil.IsES5Component(ctx, c.node) || reactutil.IsES6Component(ctx, c.node) {
					ctx.Report(linter.ReportDescriptor{Node: c.node, MessageID: "componentShouldBePure"})
				}
			}
		},
	}
}
