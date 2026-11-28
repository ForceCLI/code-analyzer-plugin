package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-key"] = jsxKey
}

// jsxKey ports jsx-key: elements without a key prop in array literals and
// in the callbacks of map and Array.from.
func jsxKey(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	checkFragmentShorthand, _ := options["checkFragmentShorthand"].(bool)
	checkKeyMustBeforeSpread, _ := options["checkKeyMustBeforeSpread"].(bool)
	warnOnDuplicates, _ := options["warnOnDuplicates"].(bool)
	reactPragma := reactutil.GetFromContext(ctx)
	fragmentPragma := reactutil.GetFragmentFromContext(ctx)
	pragmaData := map[string]any{"reactPrag": reactPragma, "fragPrag": fragmentPragma}

	isKeyAfterSpread := func(attributes []ast.Node) bool {
		hasFoundSpread := false
		for _, attribute := range attributes {
			switch attribute.(type) {
			case *ast.JSXSpreadAttribute:
				hasFoundSpread = true
				continue
			case *ast.JSXAttribute:
				if hasFoundSpread && jsxastutils.PropName(attribute) == "key" {
					return true
				}
			}
		}
		return false
	}

	checkIteratorElement := func(node ast.Node) {
		switch n := node.(type) {
		case *ast.JSXElement:
			attrs := n.OpeningElement.(*ast.JSXOpeningElement).Attributes
			if !jsxastutils.HasProp(attrs, "key", jsxastutils.DefaultHasPropOptions) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingIterKey"})
			} else if checkKeyMustBeforeSpread && isKeyAfterSpread(attrs) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "keyBeforeSpread"})
			}
		case *ast.JSXFragment:
			if checkFragmentShorthand {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingIterKeyUsePrag", Data: pragmaData})
			}
		}
	}

	var getReturnStatements func(node ast.Node, out []*ast.ReturnStatement) []*ast.ReturnStatement
	getReturnStatements = func(node ast.Node, out []*ast.ReturnStatement) []*ast.ReturnStatement {
		switch n := node.(type) {
		case *ast.IfStatement:
			if n.Consequent != nil {
				out = getReturnStatements(n.Consequent, out)
			}
			if n.Alternate != nil {
				out = getReturnStatements(n.Alternate, out)
			}
		case *ast.ReturnStatement:
			out = append(out, n)
		default:
			v, ok := node.Prop("body")
			if !ok {
				return out
			}
			body, ok := v.([]ast.Node)
			if !ok {
				return out
			}
			for _, item := range body {
				switch i := item.(type) {
				case *ast.IfStatement:
					out = getReturnStatements(i, out)
				case *ast.ReturnStatement:
					out = append(out, i)
				}
			}
		}
		return out
	}

	checkFunctionsBlockStatement := func(node ast.Node) {
		if !reactutil.IsFunctionLikeExpression(node) {
			return
		}
		body := reactutil.Child(node, "body")
		if !reactutil.Is(body, "BlockStatement") {
			return
		}
		for _, r := range getReturnStatements(body, nil) {
			if r.Argument != nil {
				checkIteratorElement(r.Argument)
			}
		}
	}

	shouldCheckNode := func(n ast.Node) bool {
		return reactutil.Is(n, "JSXElement") || reactutil.Is(n, "JSXFragment")
	}
	checkArrowFunctionWithJSX := func(node ast.Node) {
		body := reactutil.Child(node, "body")
		if reactutil.Is(node, "ArrowFunctionExpression") && shouldCheckNode(body) {
			checkIteratorElement(body)
		}
		switch b := body.(type) {
		case *ast.ConditionalExpression:
			if shouldCheckNode(b.Consequent) {
				checkIteratorElement(b.Consequent)
			}
			if shouldCheckNode(b.Alternate) {
				checkIteratorElement(b.Alternate)
			}
		case *ast.LogicalExpression:
			if shouldCheckNode(b.Right) {
				checkIteratorElement(b.Right)
			}
		}
	}

	childrenToArraySelector := `:matches(CallExpression[callee.object.object.name=` + reactPragma + `][callee.object.property.name=Children][callee.property.name=toArray],CallExpression[callee.object.name=Children][callee.property.name=toArray])`
	isWithinChildrenToArray := false
	seen := map[ast.Node]bool{}

	checkCallback := func(fn ast.Node) {
		if fn == nil || !reactutil.IsFunctionLikeExpression(fn) {
			return
		}
		checkArrowFunctionWithJSX(fn)
		checkFunctionsBlockStatement(fn)
	}

	return linter.Listeners{
		childrenToArraySelector: func(ast.Node) {
			isWithinChildrenToArray = true
		},
		childrenToArraySelector + ":exit": func(ast.Node) {
			isWithinChildrenToArray = false
		},
		"ArrayExpression, JSXElement > JSXElement": func(node ast.Node) {
			if isWithinChildrenToArray {
				return
			}
			var candidates []ast.Node
			if a, ok := node.(*ast.ArrayExpression); ok {
				candidates = a.Elements
			} else {
				candidates = node.GetParent().(*ast.JSXElement).Children
			}
			var jsx []*ast.JSXElement
			for _, x := range candidates {
				if e, ok := x.(*ast.JSXElement); ok {
					jsx = append(jsx, e)
				}
			}
			if len(jsx) == 0 {
				return
			}
			var order []string
			groups := map[string][]ast.Node{}
			isArray := reactutil.Is(node, "ArrayExpression")
			for _, element := range jsx {
				attrs := element.OpeningElement.(*ast.JSXOpeningElement).Attributes
				var keys []*ast.JSXAttribute
				for _, x := range attrs {
					if a, ok := x.(*ast.JSXAttribute); ok && reactutil.NameIs(a.Name, "key") {
						keys = append(keys, a)
					}
				}
				if len(keys) == 0 {
					if isArray {
						ctx.Report(linter.ReportDescriptor{Node: element, MessageID: "missingArrayKey"})
					}
					continue
				}
				for _, attr := range keys {
					var value string
					if attr.Value == nil {
						// getText(undefined) gives the whole text.
						value = ctx.SourceCode.Text
					} else {
						value = ctx.SourceCode.GetText(attr.Value)
					}
					if _, ok := groups[value]; !ok {
						order = append(order, value)
					}
					groups[value] = append(groups[value], attr)
					if checkKeyMustBeforeSpread && isKeyAfterSpread(attrs) {
						target := node
						if !isArray {
							target = node.GetParent()
						}
						ctx.Report(linter.ReportDescriptor{Node: target, MessageID: "keyBeforeSpread"})
					}
				}
			}
			if warnOnDuplicates {
				for _, value := range order {
					group := groups[value]
					if len(group) <= 1 {
						continue
					}
					for _, n := range group {
						if !seen[n] {
							seen[n] = true
							ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "nonUniqueKeys"})
						}
					}
				}
			}
		},
		"JSXFragment": func(node ast.Node) {
			if !checkFragmentShorthand || isWithinChildrenToArray {
				return
			}
			if reactutil.Is(node.GetParent(), "ArrayExpression") {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingArrayKeyUsePrag", Data: pragmaData})
			}
		},
		`CallExpression[callee.type="MemberExpression"][callee.property.name="map"], CallExpression[callee.type="OptionalMemberExpression"][callee.property.name="map"], OptionalCallExpression[callee.type="MemberExpression"][callee.property.name="map"], OptionalCallExpression[callee.type="OptionalMemberExpression"][callee.property.name="map"]`: func(node ast.Node) {
			if isWithinChildrenToArray {
				return
			}
			args := reactutil.Children(node, "arguments")
			if len(args) > 0 {
				checkCallback(args[0])
			}
		},
		`CallExpression[callee.type="MemberExpression"][callee.property.name="from"]`: func(node ast.Node) {
			if isWithinChildrenToArray {
				return
			}
			args := reactutil.Children(node, "arguments")
			if len(args) > 1 {
				checkCallback(args[1])
			}
		},
	}
}
