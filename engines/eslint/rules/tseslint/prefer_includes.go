package tseslint

import (
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-includes", preferIncludes) }

// preferIncludes ports prefer-includes.
func preferIncludes(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	globalScope := sc.GetScope(sc.AST)
	services := tu.GetParserServices(ctx)

	isNumber := func(node ast.Node, value float64) bool {
		evaluated := astutils.GetStaticValue(node, globalScope)
		return evaluated != nil && astutils.StrictEqual(evaluated.Value, value)
	}
	isPositiveCheck := func(node *ast.BinaryExpression) bool {
		switch node.Operator {
		case "!==", "!=", ">":
			return isNumber(node.Right, -1)
		case ">=":
			return isNumber(node.Right, 0)
		}
		return false
	}
	isNegativeCheck := func(node *ast.BinaryExpression) bool {
		switch node.Operator {
		case "===", "==", "<=":
			return isNumber(node.Right, -1)
		case "<":
			return isNumber(node.Right, 0)
		}
		return false
	}

	checkArrayIndexOf := func(node *ast.MemberExpression, allowFixing bool) {
		if !tsutil.IsStaticMemberAccessOfValue(node, sc, "indexOf") {
			return
		}
		// The selectors match a member access that is an argument of the
		// call as well; upstream then reports the comparison of the call's
		// result and fixes the argument. The port checks the callee only.
		callNode, ok := node.GetParent().(*ast.CallExpression)
		if !ok || callNode.Callee != ast.Node(node) {
			return
		}
		compare := callNode.GetParent()
		if compare.Type() == "ChainExpression" {
			compare = compare.GetParent()
		}
		compareNode, ok := compare.(*ast.BinaryExpression)
		if !ok {
			return
		}
		negative := isNegativeCheck(compareNode)
		if !negative && !isPositiveCheck(compareNode) {
			return
		}
		symbol := services.GetSymbolAtLocation(node.Property)
		if symbol == nil || len(symbol.Declarations) == 0 {
			return
		}
		// Every declaration of indexOf needs an includes method with the
		// same parameters.
		checker := services.Checker()
		for _, indexOfDecl := range symbol.Declarations {
			t := checker.GetTypeAtLocation(indexOfDecl.Parent)
			includes := checker.GetPropertyOfType(t, "includes")
			if includes == nil {
				return
			}
			same := false
			for _, includesDecl := range includes.Declarations {
				if hasSameParameters(includesDecl, indexOfDecl) {
					same = true
					break
				}
			}
			if !same {
				return
			}
		}
		d := linter.ReportDescriptor{Node: compareNode, MessageID: "preferIncludes"}
		if allowFixing {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				var fixes []linter.Fix
				if negative {
					fixes = append(fixes, f.InsertTextBefore(callNode, "!"))
				}
				return append(fixes,
					f.ReplaceText(node.Property, "includes"),
					f.RemoveRange(ast.Range{callNode.GetRange()[1], compareNode.GetRange()[1]}))
			}
		}
		ctx.Report(d)
	}

	return linter.Listeners{
		// a.indexOf(b) !== -1
		"BinaryExpression > CallExpression.left > MemberExpression": func(n ast.Node) {
			checkArrayIndexOf(n.(*ast.MemberExpression), true)
		},
		// a?.indexOf(b) !== -1
		"BinaryExpression > ChainExpression.left > CallExpression > MemberExpression": func(n ast.Node) {
			checkArrayIndexOf(n.(*ast.MemberExpression), false)
		},
		// /bar/.test(foo)
		`CallExpression[arguments.length=1] > MemberExpression.callee[property.name="test"][computed=false]`: func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			callNode := node.GetParent().(*ast.CallExpression)
			text, ok := parseIncludesRegExp(node.Object, globalScope)
			if !ok {
				return
			}
			argument := callNode.Arguments[0]
			checker := services.Checker()
			t := tu.GetConstrainedTypeAtLocation(services, argument)
			includes := checker.GetPropertyOfType(t, "includes")
			if includes == nil || includes.Declarations == nil {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      callNode,
				MessageID: "preferStringIncludes",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					fixes := []linter.Fix{
						f.RemoveRange(ast.Range{callNode.GetRange()[0], argument.GetRange()[0]}),
						f.RemoveRange(ast.Range{argument.GetRange()[1], callNode.GetRange()[1]}),
					}
					if needsParenthesesAsReceiver(argument) {
						fixes = append(fixes, f.InsertTextBefore(argument, "("), f.InsertTextAfter(argument, ")"))
					}
					dot := "."
					if node.Optional {
						dot = "?."
					}
					return append(fixes, f.InsertTextAfter(argument, dot+"includes('"+escapeIncludesString(text)+"')"))
				},
			})
		},
	}
}

// needsParenthesesAsReceiver is whether the fixes of prefer-includes and
// prefer-string-starts-ends-with parenthesize a node they call a method
// on: any node but a literal, template literal, identifier, member
// access or call.
func needsParenthesesAsReceiver(node ast.Node) bool {
	switch node.Type() {
	case "Literal", "TemplateLiteral", "Identifier", "MemberExpression", "CallExpression":
		return false
	}
	return true
}

// hasSameParameters is whether two function-like declarations have
// parameters of the same text.
func hasSameParameters(a, b *tsapi.Node) bool {
	if !tu.IsFunctionLike(a) || !tu.IsFunctionLike(b) {
		return false
	}
	paramsA, paramsB := a.Parameters(), b.Parameters()
	if len(paramsA) != len(paramsB) {
		return false
	}
	for i := range paramsA {
		if tsapi.NodeText(paramsA[i]) != tsapi.NodeText(paramsB[i]) {
			return false
		}
	}
	return true
}

// parseIncludesRegExp is prefer-includes's parseRegExp: the string that a
// regular expression (a static value) matches when it is one sequence of
// characters without the i and g flags.
func parseIncludesRegExp(node ast.Node, globalScope *scope.Scope) (string, bool) {
	evaluated := astutils.GetStaticValue(node, globalScope)
	if evaluated == nil {
		return "", false
	}
	re, ok := evaluated.Value.(*astutils.JSRegExp)
	if !ok || re == nil {
		return "", false
	}
	literal, err := regexpp.NewParser(regexpp.Options{}).ParseLiteral(astutils.ToJSString(re))
	if err != nil {
		return "", false
	}
	flags := literal.FlagsNode.Flags
	if len(literal.Pattern.Alternatives) != 1 || flags.IgnoreCase || flags.Global {
		return "", false
	}
	return regExpCharactersText(literal.Pattern.Alternatives[0].Elements)
}

// regExpCharactersText is String.fromCodePoint of the values of regexpp
// Character nodes, or false when an element is not a Character.
func regExpCharactersText(elements []*regexpp.Node) (string, bool) {
	units := make([]uint16, 0, len(elements))
	for _, e := range elements {
		if e.Type != regexpp.TypeCharacter {
			return "", false
		}
		if e.Value > 0xFFFF {
			units = utf16.AppendRune(units, rune(e.Value))
		} else {
			units = append(units, uint16(e.Value))
		}
	}
	return regexpp.FromUTF16(units), true
}

var includesEscapes = strings.NewReplacer("\x00", `\0`, "\t", `\t`, "\n", `\n`, "\v", `\v`, "\f", `\f`, "\r", `\r`, "'", `\'`, `\`, `\\`)

// escapeIncludesString is prefer-includes's escapeString: the text as the
// content of a single-quoted string literal.
func escapeIncludesString(s string) string {
	return includesEscapes.Replace(s)
}
