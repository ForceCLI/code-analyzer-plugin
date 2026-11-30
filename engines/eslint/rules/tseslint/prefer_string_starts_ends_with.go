package tseslint

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-string-starts-ends-with", preferStringStartsEndsWith) }

// endsWithUnescapedDollar is the rule's test of a pattern that ends with a
// $ after an even number of backslashes.
var endsWithUnescapedDollar = regexp.MustCompile(`[^\\](\\\\)*\$$`)

type parsedStartsEndsRegExp struct {
	isEndsWith, isStartsWith bool
	text                     string
}

// preferStringStartsEndsWith ports prefer-string-starts-ends-with.
func preferStringStartsEndsWith(ctx *linter.RuleContext) linter.Listeners {
	allowSingleElementEquality, _ := ctx.ObjectOption(0)["allowSingleElementEquality"].(string)
	sc := ctx.SourceCode
	globalScope := sc.GetScope(sc.AST)
	services := tu.GetParserServices(ctx)

	isStringType := func(node ast.Node) bool {
		return tu.GetTypeName(services.Checker(), services.GetTypeAtLocation(node)) == "string"
	}
	isNull := func(node ast.Node) bool {
		evaluated := astutils.GetStaticValue(node, globalScope)
		return evaluated != nil && jsvalue.IsNullish(evaluated.Value)
	}
	isNumber := func(node ast.Node, value float64) bool {
		evaluated := astutils.GetStaticValue(node, globalScope)
		return evaluated != nil && astutils.StrictEqual(evaluated.Value, value)
	}
	// isCharacter is whether node is a string of one UTF-16 code unit.
	isCharacter := func(node ast.Node) bool {
		evaluated := astutils.GetStaticValue(node, globalScope)
		if evaluated == nil {
			return false
		}
		s, ok := evaluated.Value.(string)
		return ok && jsvalue.UTF16Len(s) == 1
	}
	isEqualityComparison := func(node ast.Node) (*ast.BinaryExpression, bool) {
		b, ok := node.(*ast.BinaryExpression)
		if !ok {
			return nil, false
		}
		switch b.Operator {
		case "==", "===", "!=", "!==":
			return b, true
		}
		return nil, false
	}
	isSameTokens := func(node1, node2 ast.Node) bool {
		tokens1, tokens2 := sc.GetTokens(node1), sc.GetTokens(node2)
		if len(tokens1) != len(tokens2) {
			return false
		}
		for i := range tokens1 {
			if tokens1[i].Type != tokens2[i].Type || tokens1[i].Value != tokens2[i].Value {
				return false
			}
		}
		return true
	}
	// isLengthExpression is whether node is the length of
	// expectedObjectNode: its `length` property, or the number of a string
	// literal's length.
	isLengthExpression := func(node, expectedObjectNode ast.Node) bool {
		if member, ok := node.(*ast.MemberExpression); ok {
			name, ok := astutils.GetPropertyName(member, globalScope)
			return ok && name == "length" && isSameTokens(member.Object, expectedObjectNode)
		}
		evaluatedLength := astutils.GetStaticValue(node, globalScope)
		evaluatedString := astutils.GetStaticValue(expectedObjectNode, globalScope)
		if evaluatedLength == nil || evaluatedString == nil {
			return false
		}
		length, ok := evaluatedLength.Value.(float64)
		s, isString := evaluatedString.Value.(string)
		return ok && isString && length == float64(jsvalue.UTF16Len(s))
	}
	// isLengthAheadOfEnd is whether node is `-substring.length` or
	// `parentString.length - substring.length`.
	isLengthAheadOfEnd := func(node, substring, parentString ast.Node) bool {
		switch n := node.(type) {
		case *ast.UnaryExpression:
			return n.Operator == "-" && isLengthExpression(n.Argument, substring)
		case *ast.BinaryExpression:
			return n.Operator == "-" && isLengthExpression(n.Left, parentString) && isLengthExpression(n.Right, substring)
		}
		return false
	}
	isLastIndexExpression := func(node, expectedObjectNode ast.Node) bool {
		b, ok := node.(*ast.BinaryExpression)
		return ok && b.Operator == "-" && isLengthExpression(b.Left, expectedObjectNode) && isNumber(b.Right, 1)
	}
	// getPropertyRange is the range of `.foo` or `[foo]` of a member
	// access.
	getPropertyRange := func(node *ast.MemberExpression) ast.Range {
		dotOrOpenBracket := sc.GetTokenAfter(node.Object, linter.Filter(func(t *linter.Token) bool { return !astutils.IsClosingParenToken(t) }))
		return ast.Range{dotOrOpenBracket.Range[0], node.GetRange()[1]}
	}
	// parseRegExpText parses the pattern in the mode of its u or v flag.
	// Upstream gives the parser the u flag only, so a pattern with the v
	// flag is parsed without unicode mode, where `\p{L}` is the characters
	// `p{L}`; the port does not reproduce that bug.
	parseRegExpText := func(pattern string, flags string) (string, bool) {
		parsed, err := regexpp.NewParser(regexpp.Options{}).ParsePattern(pattern, &regexpp.PatternFlags{
			Unicode:     strings.Contains(flags, "u"),
			UnicodeSets: strings.Contains(flags, "v"),
		})
		if err != nil || len(parsed.Alternatives) != 1 {
			return "", false
		}
		// Drop the ^ or $ assertion.
		chars := parsed.Alternatives[0].Elements
		if len(chars) > 0 && chars[0].Type == regexpp.TypeAssertion && chars[0].Kind == "start" {
			chars = chars[1:]
		} else if len(chars) > 0 {
			chars = chars[:len(chars)-1]
		}
		return regExpCharactersText(chars)
	}
	parseRegExp := func(node ast.Node) *parsedStartsEndsRegExp {
		evaluated := astutils.GetStaticValue(node, globalScope)
		if evaluated == nil {
			return nil
		}
		re, ok := evaluated.Value.(*astutils.JSRegExp)
		if !ok || re == nil {
			return nil
		}
		source := re.Source
		isStartsWith := strings.HasPrefix(source, "^")
		isEndsWith := endsWithUnescapedDollar.MatchString(source)
		if isStartsWith == isEndsWith || strings.ContainsAny(re.Flags, "im") {
			return nil
		}
		text, ok := parseRegExpText(source, re.Flags)
		if !ok {
			return nil
		}
		return &parsedStartsEndsRegExp{isEndsWith: isEndsWith, isStartsWith: isStartsWith, text: text}
	}
	getLeftNode := func(init ast.Node) *ast.MemberExpression {
		node := astutils.SkipChainExpression(init)
		if call, ok := node.(*ast.CallExpression); ok {
			node = call.Callee
		}
		return node.(*ast.MemberExpression)
	}
	dot := func(optional bool) string {
		if optional {
			return "?."
		}
		return "."
	}
	// fixWithRightOperand fixes with the right operand as the search
	// string: `foo.slice(0, 3) === 'bar'` to `foo.startsWith('bar')`.
	fixWithRightOperand := func(f *linter.RuleFixer, node *ast.BinaryExpression, kind string, isNegative, isOptional bool) []linter.Fix {
		propertyRange := getPropertyRange(getLeftNode(node.Left))
		var fixes []linter.Fix
		if isNegative {
			fixes = append(fixes, f.InsertTextBefore(node, "!"))
		}
		return append(fixes,
			f.ReplaceTextRange(ast.Range{propertyRange[0], node.Right.GetRange()[0]}, dot(isOptional)+kind+"sWith("),
			f.ReplaceTextRange(ast.Range{node.Right.GetRange()[1], node.GetRange()[1]}, ")"))
	}
	// fixWithArgument fixes with the first argument as the search string:
	// `foo.indexOf('bar') === 0` to `foo.startsWith('bar')`.
	fixWithArgument := func(f *linter.RuleFixer, node *ast.BinaryExpression, callNode ast.Node, calleeNode *ast.MemberExpression, kind string, negative, isOptional bool) []linter.Fix {
		var fixes []linter.Fix
		if negative {
			fixes = append(fixes, f.InsertTextBefore(node, "!"))
		}
		return append(fixes,
			f.ReplaceTextRange(getPropertyRange(calleeNode), dot(isOptional)+kind+"sWith"),
			f.RemoveRange(ast.Range{callNode.GetRange()[1], node.GetRange()[1]}))
	}
	getParent := func(node ast.Node) ast.Node {
		parent := node.GetParent()
		if parent.Type() == "ChainExpression" {
			return parent.GetParent()
		}
		return parent
	}
	startOrEnd := func(isStartsWith bool) string {
		if isStartsWith {
			return "start"
		}
		return "end"
	}
	messageID := func(isStartsWith bool) string {
		if isStartsWith {
			return "preferStartsWith"
		}
		return "preferEndsWith"
	}

	return linter.Listeners{
		// foo[0] === "a"
		// foo.charAt(0) === "a"
		// foo[foo.length - 1] === "a"
		// foo.charAt(foo.length - 1) === "a"
		strings.Join([]string{
			"BinaryExpression > MemberExpression.left[computed=true]",
			`BinaryExpression > CallExpression.left > MemberExpression.callee[property.name="charAt"][computed=false]`,
			"BinaryExpression > ChainExpression.left > MemberExpression[computed=true]",
			`BinaryExpression > ChainExpression.left > CallExpression > MemberExpression.callee[property.name="charAt"][computed=false]`,
		}, ", "): func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			parentNode := getParent(node)
			var indexNode ast.Node
			if call, ok := parentNode.(*ast.CallExpression); ok {
				if len(call.Arguments) == 1 {
					indexNode = call.Arguments[0]
				}
				parentNode = getParent(parentNode)
			} else {
				indexNode = node.Property
			}
			eqNode, isEquality := isEqualityComparison(parentNode)
			if indexNode == nil || !isEquality || !isStringType(node.Object) {
				return
			}
			isEndsWith := isLastIndexExpression(indexNode, node.Object)
			if allowSingleElementEquality == "always" && isEndsWith {
				return
			}
			isStartsWith := !isEndsWith && isNumber(indexNode, 0)
			if allowSingleElementEquality == "always" && isStartsWith || !isStartsWith && !isEndsWith {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      eqNode,
				MessageID: messageID(isStartsWith),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// The fix could change the behavior.
					if !isCharacter(eqNode.Right) {
						return nil
					}
					return fixWithRightOperand(f, eqNode, startOrEnd(isStartsWith), strings.HasPrefix(eqNode.Operator, "!"), node.Optional)
				},
			})
		},
		// foo.indexOf('bar') === 0
		strings.Join([]string{
			`BinaryExpression > CallExpression.left > MemberExpression.callee[property.name="indexOf"][computed=false]`,
			`BinaryExpression > ChainExpression.left > CallExpression > MemberExpression.callee[property.name="indexOf"][computed=false]`,
		}, ", "): func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			callNode := getParent(node).(*ast.CallExpression)
			parentNode, isEquality := isEqualityComparison(getParent(callNode))
			if len(callNode.Arguments) != 1 || !isEquality || !isNumber(parentNode.Right, 0) || !isStringType(node.Object) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      parentNode,
				MessageID: "preferStartsWith",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return fixWithArgument(f, parentNode, callNode, node, "start", strings.HasPrefix(parentNode.Operator, "!"), node.Optional)
				},
			})
		},
		// foo.lastIndexOf('bar') === foo.length - 3
		// foo.lastIndexOf(bar) === foo.length - bar.length
		strings.Join([]string{
			`BinaryExpression > CallExpression.left > MemberExpression.callee[property.name="lastIndexOf"][computed=false]`,
			`BinaryExpression > ChainExpression.left > CallExpression > MemberExpression.callee[property.name="lastIndexOf"][computed=false]`,
		}, ", "): func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			callNode := getParent(node).(*ast.CallExpression)
			parentNode, isEquality := isEqualityComparison(getParent(callNode))
			if len(callNode.Arguments) != 1 || !isEquality {
				return
			}
			right, ok := parentNode.Right.(*ast.BinaryExpression)
			if !ok || right.Operator != "-" || !isLengthExpression(right.Left, node.Object) ||
				!isLengthExpression(right.Right, callNode.Arguments[0]) || !isStringType(node.Object) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      parentNode,
				MessageID: "preferEndsWith",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return fixWithArgument(f, parentNode, callNode, node, "end", strings.HasPrefix(parentNode.Operator, "!"), node.Optional)
				},
			})
		},
		// foo.match(/^bar/) === null
		// foo.match(/bar$/) === null
		strings.Join([]string{
			`BinaryExpression > CallExpression.left > MemberExpression.callee[property.name="match"][computed=false]`,
			`BinaryExpression > ChainExpression.left > CallExpression > MemberExpression.callee[property.name="match"][computed=false]`,
		}, ", "): func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			callNode := getParent(node).(*ast.CallExpression)
			parentNode := getParent(callNode).(*ast.BinaryExpression)
			if !isNull(parentNode.Right) || !isStringType(node.Object) {
				return
			}
			if len(callNode.Arguments) != 1 {
				return
			}
			parsed := parseRegExp(callNode.Arguments[0])
			if parsed == nil {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      callNode,
				MessageID: messageID(parsed.isStartsWith),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					var fixes []linter.Fix
					if !strings.HasPrefix(parentNode.Operator, "!") {
						fixes = append(fixes, f.InsertTextBefore(parentNode, "!"))
					}
					return append(fixes,
						f.ReplaceTextRange(getPropertyRange(node), dot(node.Optional)+startOrEnd(parsed.isStartsWith)+"sWith"),
						f.ReplaceText(callNode.Arguments[0], tsutil.JSONStringify(parsed.text)),
						f.RemoveRange(ast.Range{callNode.GetRange()[1], parentNode.GetRange()[1]}))
				},
			})
		},
		// foo.slice(0, 3) === 'bar'
		// foo.slice(-3) === 'bar'
		// foo.slice(-3, foo.length) === 'bar'
		// foo.substring(0, 3) === 'bar'
		// foo.substring(foo.length - 3) === 'bar'
		// foo.substring(foo.length - 3, foo.length) === 'bar'
		"BinaryExpression > CallExpression.left > MemberExpression, BinaryExpression > ChainExpression.left > CallExpression > MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if !tsutil.IsStaticMemberAccessOfValue(node, sc, "slice", "substring") {
				return
			}
			callNode := getParent(node).(*ast.CallExpression)
			parentNode, isEquality := isEqualityComparison(getParent(callNode))
			if !isEquality || !isStringType(node.Object) {
				return
			}
			isEndsWith, isStartsWith := false, false
			switch len(callNode.Arguments) {
			case 1:
				// foo.slice(-bar.length) === bar
				// foo.slice(foo.length - bar.length) === bar
				isEndsWith = isLengthAheadOfEnd(callNode.Arguments[0], parentNode.Right, node.Object)
			case 2:
				if isNumber(callNode.Arguments[0], 0) && isLengthExpression(callNode.Arguments[1], parentNode.Right) {
					// foo.slice(0, bar.length) === bar
					isStartsWith = true
				} else if (isLengthExpression(callNode.Arguments[1], node.Object) || isNumber(callNode.Arguments[1], 0)) &&
					isLengthAheadOfEnd(callNode.Arguments[0], parentNode.Right, node.Object) {
					// foo.slice(foo.length - bar.length, foo.length) === bar
					// foo.slice(foo.length - bar.length, 0) === bar
					// foo.slice(-bar.length, foo.length) === bar
					// foo.slice(-bar.length, 0) === bar
					isEndsWith = true
				}
			}
			if !isStartsWith && !isEndsWith {
				return
			}
			negativeIndexSupported := false
			if id, ok := node.Property.(*ast.Identifier); ok && id.Name == "slice" {
				negativeIndexSupported = true
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      parentNode,
				MessageID: messageID(isStartsWith),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// The fix could change the behavior.
					if len(parentNode.Operator) == 2 {
						lit, ok := parentNode.Right.(*ast.Literal)
						if !ok {
							return nil
						}
						if _, isString := lit.Value.(string); !isString {
							return nil
						}
					}
					// Strings of unequal length compared for equality, or
					// code that relies on substring reading a negative
					// index as 0, are likely mistakes.
					if isStartsWith {
						if !isLengthExpression(callNode.Arguments[1], parentNode.Right) {
							return nil
						}
					} else {
						posNode := callNode.Arguments[0]
						valid := false
						switch p := posNode.(type) {
						case *ast.BinaryExpression:
							valid = p.Operator == "-" && isLengthExpression(p.Left, node.Object) && isLengthExpression(p.Right, parentNode.Right)
						case *ast.UnaryExpression:
							valid = negativeIndexSupported && p.Operator == "-" && isLengthExpression(p.Argument, parentNode.Right)
						}
						if !valid {
							return nil
						}
					}
					return fixWithRightOperand(f, parentNode, startOrEnd(isStartsWith), strings.HasPrefix(parentNode.Operator, "!"), node.Optional)
				},
			})
		},
		// /^bar/.test(foo)
		// /bar$/.test(foo)
		`CallExpression > MemberExpression.callee[property.name="test"][computed=false]`: func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			callNode := getParent(node).(*ast.CallExpression)
			if len(callNode.Arguments) != 1 {
				return
			}
			parsed := parseRegExp(node.Object)
			if parsed == nil {
				return
			}
			methodName := "endsWith"
			if parsed.isStartsWith {
				methodName = "startsWith"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      callNode,
				MessageID: messageID(parsed.isStartsWith),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					argNode := callNode.Arguments[0]
					fixes := []linter.Fix{f.RemoveRange(ast.Range{callNode.GetRange()[0], argNode.GetRange()[0]})}
					if needsParenthesesAsReceiver(argNode) {
						fixes = append(fixes, f.InsertTextBefore(argNode, "("), f.InsertTextAfter(argNode, ")"))
					}
					return append(fixes, f.InsertTextAfter(argNode, dot(node.Optional)+methodName+"("+tsutil.JSONStringify(parsed.text)))
				},
			})
		},
	}
}
