package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-bind"] = jsxNoBind
}

// violationTypes is the order in which jsx-no-bind looks up the kinds of
// functions a const variable holds.
var violationTypes = []string{"arrowFunc", "bindCall", "bindExpression", "func"}

// jsxNoBind ports jsx-no-bind: props whose value is a .bind() call, an
// arrow function, a function or a bind expression, directly or through a
// const variable of an enclosing block.
func jsxNoBind(ctx *linter.RuleContext) linter.Listeners {
	configuration := ctx.ObjectOption(0)
	option := func(key string) bool { return reactutilTruthy(configuration[key]) }
	allowBind, allowArrowFunctions, allowFunctions := option("allowBind"), option("allowArrowFunctions"), option("allowFunctions")
	ignoreRefs, ignoreDOMComponents := option("ignoreRefs"), option("ignoreDOMComponents")

	// blockVariableNameSets maps the start of a block to the names of the
	// variables of each violation type it declares.
	blockVariableNameSets := map[int]map[string]map[string]bool{}

	var getNodeViolationType func(n ast.Node) string
	getNodeViolationType = func(n ast.Node) string {
		if c, ok := n.(*ast.CallExpression); ok && !allowBind {
			if m, ok := c.Callee.(*ast.MemberExpression); ok && reactutil.Is(m.Property, "Identifier") && reactutil.NameIs(m.Property, "bind") {
				return "bindCall"
			}
		}
		if c, ok := n.(*ast.ConditionalExpression); ok {
			if t := getNodeViolationType(c.Test); t != "" {
				return t
			}
			if t := getNodeViolationType(c.Consequent); t != "" {
				return t
			}
			return getNodeViolationType(c.Alternate)
		}
		switch n.Type() {
		case "ArrowFunctionExpression":
			if !allowArrowFunctions {
				return "arrowFunc"
			}
		case "FunctionExpression", "FunctionDeclaration":
			if !allowFunctions {
				return "func"
			}
		case "BindExpression":
			if !allowBind {
				return "bindExpression"
			}
		}
		return ""
	}

	getBlockStatementAncestors := func(n ast.Node) []ast.Node {
		ancestors := ctx.SourceCode.GetAncestors(n)
		var blocks []ast.Node
		for i := len(ancestors) - 1; i >= 0; i-- {
			if reactutil.Is(ancestors[i], "BlockStatement") {
				blocks = append(blocks, ancestors[i])
			}
		}
		return blocks
	}

	addVariableNameToSet := func(violationType, name string, blockStart int) {
		if sets, ok := blockVariableNameSets[blockStart]; ok {
			sets[violationType][name] = true
		}
	}

	return linter.Listeners{
		"BlockStatement": func(n ast.Node) {
			sets := map[string]map[string]bool{}
			for _, t := range violationTypes {
				sets[t] = map[string]bool{}
			}
			blockVariableNameSets[n.GetRange()[0]] = sets
		},
		"FunctionDeclaration": func(n ast.Node) {
			blocks := getBlockStatementAncestors(n)
			if t := getNodeViolationType(n); len(blocks) > 0 && t != "" {
				name, _ := reactutil.Name(n.(*ast.FunctionDeclaration).ID)
				addVariableNameToSet(t, name, blocks[0].GetRange()[0])
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init == nil {
				return
			}
			blocks := getBlockStatementAncestors(node)
			t := getNodeViolationType(node.Init)
			decl, ok := node.GetParent().(*ast.VariableDeclaration)
			if len(blocks) > 0 && t != "" && ok && decl.Kind == "const" {
				// A destructuring pattern has no name; upstream adds
				// undefined, which no identifier matches.
				if name, ok := reactutil.Name(node.ID); ok {
					addVariableNameToSet(t, name, blocks[0].GetRange()[0])
				}
			}
		},
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			if ignoreRefs && jsxastutils.PropName(node) == "ref" {
				return
			}
			container, ok := node.Value.(*ast.JSXExpressionContainer)
			if !ok {
				return
			}
			if ignoreDOMComponents && reactutil.IsDOMComponent(node.GetParent()) {
				return
			}
			valueNode := container.Expression
			if id, ok := valueNode.(*ast.Identifier); ok {
				for _, block := range getBlockStatementAncestors(node) {
					sets := blockVariableNameSets[block.GetRange()[0]]
					for _, t := range violationTypes {
						if sets[t][id.Name] {
							ctx.Report(linter.ReportDescriptor{Node: node, MessageID: t})
							return
						}
					}
				}
				return
			}
			if t := getNodeViolationType(valueNode); t != "" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: t})
			}
		},
	}
}
