package jest

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noStandaloneExpect ports no-standalone-expect.
func noStandaloneExpect(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	additional := stringsOption(ctx.ObjectOption(0), "additionalTestBlockFunctions", nil)
	var callStack []string
	top := func() string {
		if len(callStack) == 0 {
			return ""
		}
		return callStack[len(callStack)-1]
	}
	pop := func() { callStack = callStack[:len(callStack)-1] }
	isCustomTestBlockFunction := func(n ast.Node) bool {
		name, _ := getNodeName(n)
		for _, f := range additional {
			if f == name {
				return true
			}
		}
		return false
	}
	getBlockType := func(statement ast.Node) string {
		fn := statement.GetParent()
		if typeOf(fn) == "FunctionDeclaration" {
			return "function"
		}
		if isFunction(fn) {
			expr := fn.GetParent()
			if typeOf(expr) == "VariableDeclarator" {
				return "function"
			}
			if typeOf(expr) == "CallExpression" && p.isType(expr, "describe") {
				return "describe"
			}
		}
		return ""
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call != nil && call.kind == "expect" {
				if typeOf(call.head.node.GetParent()) == "MemberExpression" && len(call.members) == 1 {
					if v := getAccessorValue(call.members[0]); v != "assertions" && v != "hasAssertions" {
						return
					}
				}
				if parent := top(); parent == "" || parent == "describe" {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedExpect"})
				}
				return
			}
			if (call != nil && call.kind == "test") || isCustomTestBlockFunction(node) {
				callStack = append(callStack, "test")
			}
			if typeOf(node.Callee) == "TaggedTemplateExpression" {
				callStack = append(callStack, "template")
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			t := top()
			if (t == "test" && (p.isType(node, "test") || isCustomTestBlockFunction(node)) && typeOf(node.Callee) != "MemberExpression") ||
				(t == "template" && typeOf(node.Callee) == "TaggedTemplateExpression") {
				pop()
			}
		},
		"BlockStatement": func(n ast.Node) {
			if blockType := getBlockType(n); blockType != "" {
				callStack = append(callStack, blockType)
			}
		},
		"BlockStatement:exit": func(n ast.Node) {
			if len(callStack) > 0 && top() == getBlockType(n) {
				pop()
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			if typeOf(n.GetParent()) != "CallExpression" {
				callStack = append(callStack, "arrow")
			}
		},
		"ArrowFunctionExpression:exit": func(ast.Node) {
			if top() == "arrow" {
				pop()
			}
		},
	}
}

// noTestPrefixes ports no-test-prefixes.
func noTestPrefixes(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil || (call.kind != "describe" && call.kind != "test") {
				return
			}
			if !strings.HasPrefix(call.name, "f") && !strings.HasPrefix(call.name, "x") {
				return
			}
			modifier := "skip"
			if call.name[0] == 'f' {
				modifier = "only"
			}
			parts := []string{call.name[1:], modifier}
			for _, s := range call.members {
				parts = append(parts, getAccessorValue(s))
			}
			preferred := strings.Join(parts, ".")
			funcNode := node.Callee
			switch callee := node.Callee.(type) {
			case *ast.TaggedTemplateExpression:
				funcNode = callee.Tag
			case *ast.CallExpression:
				funcNode = callee.Callee
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "usePreferredName",
				Node:      node.Callee,
				Data:      map[string]any{"preferredNodeName": preferred},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(funcNode, preferred))
				},
			})
		},
	}
}

func paramsLocation(params []ast.Node) *linter.ReportLoc {
	end := params[len(params)-1].GetLoc().End
	return &linter.ReportLoc{Start: params[0].GetLoc().Start, End: &end}
}

// validDescribeCallback ports valid-describe-callback.
func validDescribeCallback(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil || call.kind != "describe" {
				return
			}
			if len(node.Arguments) < 1 {
				ctx.Report(linter.ReportDescriptor{MessageID: "nameAndCallback", Loc: linter.LocOf(node.Loc)})
				return
			}
			if len(node.Arguments) < 2 {
				ctx.Report(linter.ReportDescriptor{MessageID: "nameAndCallback", Loc: paramsLocation(node.Arguments)})
				return
			}
			callback := node.Arguments[1]
			if !isFunction(callback) {
				ctx.Report(linter.ReportDescriptor{MessageID: "secondArgumentMustBeFunction", Loc: paramsLocation(node.Arguments)})
				return
			}
			if functionAsync(callback) {
				ctx.Report(linter.ReportDescriptor{MessageID: "noAsyncDescribeCallback", Node: callback})
			}
			noEach := true
			for _, s := range call.members {
				if getAccessorValue(s) == "each" {
					noEach = false
				}
			}
			if params := functionParams(callback); noEach && len(params) > 0 {
				ctx.Report(linter.ReportDescriptor{MessageID: "unexpectedDescribeArgument", Loc: paramsLocation(params)})
			}
			body := functionBody(callback)
			if body.Type() == "CallExpression" {
				ctx.Report(linter.ReportDescriptor{MessageID: "unexpectedReturnInDescribe", Node: callback})
			}
			if block, ok := body.(*ast.BlockStatement); ok {
				for _, statement := range block.Body {
					if statement.Type() == "ReturnStatement" {
						ctx.Report(linter.ReportDescriptor{MessageID: "unexpectedReturnInDescribe", Node: statement})
					}
				}
			}
		},
	}
}

func getPromiseCallExpressionNode(n ast.Node) ast.Node {
	if n.Type() == "ArrayExpression" && typeOf(n.GetParent()) == "CallExpression" {
		n = n.GetParent()
	}
	if call, ok := n.(*ast.CallExpression); ok {
		if m, ok := call.Callee.(*ast.MemberExpression); ok && is(m.Object, "Promise") {
			return call
		}
	}
	return nil
}

func findPromiseCallExpressionNode(n ast.Node) ast.Node {
	parent := n.GetParent()
	if parent != nil && parent.GetParent() != nil && (parent.Type() == "CallExpression" || parent.Type() == "ArrayExpression") {
		return getPromiseCallExpressionNode(parent)
	}
	return nil
}

func findFirstFunctionExpression(n ast.Node) ast.Node {
	parent := n.GetParent()
	if parent == nil {
		return nil
	}
	if isFunction(parent) {
		return parent
	}
	return findFirstFunctionExpression(parent)
}

func getNormalizeFunctionExpression(fn ast.Node) ast.Node {
	if typeOf(fn.GetParent()) == "Property" && fn.Type() == "FunctionExpression" {
		return fn.GetParent()
	}
	return fn
}

func getParentIfThenified(n ast.Node) ast.Node {
	parent := n.GetParent()
	if parent == nil {
		return n
	}
	grand := parent.GetParent()
	if call, ok := grand.(*ast.CallExpression); ok {
		if m, ok := call.Callee.(*ast.MemberExpression); ok && isSupportedAccessor(m.Property, nil) {
			if v := getAccessorValue(m.Property); v == "then" || v == "catch" {
				return getParentIfThenified(grand)
			}
		}
	}
	return n
}

func isAcceptableReturnNode(n ast.Node, allowReturn bool) bool {
	if allowReturn && n.Type() == "ReturnStatement" {
		return true
	}
	if n.Type() == "ConditionalExpression" {
		return isAcceptableReturnNode(n.GetParent(), allowReturn)
	}
	return n.Type() == "ArrowFunctionExpression" || n.Type() == "AwaitExpression"
}

func promiseArrayExceptionKey(loc ast.SourceLocation) string {
	return fmt.Sprintf("%d:%d-%d:%d", loc.Start.Line, loc.Start.Column, loc.End.Line, loc.End.Column)
}

func utf16Length(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// validExpect ports valid-expect.
func validExpect(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	alwaysAwait, _ := option["alwaysAwait"].(bool)
	asyncMatchers := stringsOption(option, "asyncMatchers", []string{"toReject", "toResolve"})
	minArgs, maxArgs := 1.0, 1.0
	if v, ok := option["minArgs"].(float64); ok {
		minArgs = v
	}
	if v, ok := option["maxArgs"].(float64); ok {
		maxArgs = v
	}
	arrayExceptions := map[string]bool{}
	type descriptor struct {
		node      ast.Node
		messageID string
	}
	var descriptors []descriptor
	findTopMostMemberExpression := func(n ast.Node) ast.Node {
		top := n
		for parent := n.GetParent(); parent != nil && parent.Type() == "MemberExpression"; parent = parent.GetParent() {
			top = parent
		}
		return top
	}
	plural := func(n float64) string {
		if n == 1 {
			return ""
		}
		return "s"
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			r := p.parseWithReason(node)
			if r.reason != "" {
				var reporting ast.Node = node
				if typeOf(node.GetParent()) == "MemberExpression" {
					reporting = findTopMostMemberExpression(node.GetParent()).(*ast.MemberExpression).Property
				}
				switch r.reason {
				case "matcher-not-found":
					ctx.Report(linter.ReportDescriptor{MessageID: "matcherNotFound", Node: reporting})
				case "matcher-not-called":
					messageID := "matcherNotCalled"
					if isSupportedAccessor(reporting, nil) && modifierNames[getAccessorValue(reporting)] {
						messageID = "matcherNotFound"
					}
					ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: reporting})
				case "modifier-unknown":
					ctx.Report(linter.ReportDescriptor{MessageID: "modifierUnknown", Node: reporting})
				}
				return
			}
			call := r.call
			if call == nil || call.kind != "expect" {
				return
			}
			expect, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok {
				return
			}
			if float64(len(expect.Arguments)) < minArgs {
				expectLength := utf16Length(getAccessorValue(call.head.node))
				start := expect.Loc.Start
				end := ast.Position{Line: start.Line, Column: start.Column + expectLength + 1}
				ctx.Report(linter.ReportDescriptor{
					MessageID: "notEnoughArgs",
					Data:      map[string]any{"amount": jsvalue.NumberToString(minArgs), "s": plural(minArgs)},
					Node:      expect,
					Loc:       &linter.ReportLoc{Start: ast.Position{Line: start.Line, Column: start.Column + expectLength}, End: &end},
				})
			}
			if float64(len(expect.Arguments)) > maxArgs {
				// Upstream reads expect.arguments[maxArgs] and throws for a
				// maxArgs with a fraction, which the schema allows (a
				// number of at least 1). The comparison above allows
				// floor(maxArgs) arguments, so the first extra argument has
				// that index.
				index := int(math.Floor(maxArgs))
				start := expect.Arguments[index].GetLoc().Start
				last := expect.Arguments[len(expect.Arguments)-1].GetLoc().End
				end := ast.Position{Line: last.Line, Column: last.Column - 1}
				ctx.Report(linter.ReportDescriptor{
					MessageID: "tooManyArgs",
					Data:      map[string]any{"amount": jsvalue.NumberToString(maxArgs), "s": plural(maxArgs)},
					Node:      expect,
					Loc:       &linter.ReportLoc{Start: start, End: &end},
				})
			}
			matcher := call.matcher
			parentNode := matcher.GetParent().GetParent()
			shouldBeAwaited := false
			for _, m := range call.modifiers {
				if getAccessorValue(m) != "not" {
					shouldBeAwaited = true
				}
			}
			for _, a := range asyncMatchers {
				if a == getAccessorValue(matcher) {
					shouldBeAwaited = true
				}
			}
			if parentNode.GetParent() == nil || !shouldBeAwaited {
				return
			}
			isParentArrayExpression := parentNode.GetParent().Type() == "ArrayExpression"
			targetNode := getParentIfThenified(parentNode)
			finalNode := findPromiseCallExpressionNode(targetNode)
			if finalNode == nil {
				finalNode = targetNode
			}
			if finalNode.GetParent() != nil && !isAcceptableReturnNode(finalNode.GetParent(), !alwaysAwait) && !arrayExceptions[promiseArrayExceptionKey(finalNode.GetLoc())] {
				messageID := "promisesWithAsyncAssertionsMustBeAwaited"
				if targetNode == finalNode {
					messageID = "asyncMustBeAwaited"
				}
				descriptors = append(descriptors, descriptor{node: finalNode, messageID: messageID})
			}
			if isParentArrayExpression {
				arrayExceptions[promiseArrayExceptionKey(finalNode.GetLoc())] = true
			}
		},
		"Program:exit": func(ast.Node) {
			var fixes []linter.Fix
			orReturned := " or returned"
			if alwaysAwait {
				orReturned = ""
			}
			for index, d := range descriptors {
				d := d
				index := index
				ctx.Report(linter.ReportDescriptor{
					Loc:       linter.LocOf(d.node.GetLoc()),
					Data:      map[string]any{"orReturned": orReturned},
					MessageID: d.messageID,
					Node:      d.node,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						fn := findFirstFunctionExpression(d.node)
						if fn == nil {
							return nil
						}
						foundAsyncFixer := false
						for _, f := range fixes {
							if f.Text == "async " {
								foundAsyncFixer = true
							}
						}
						if !functionAsync(fn) && !foundAsyncFixer {
							fixes = append(fixes, fixer.InsertTextBefore(getNormalizeFunctionExpression(fn), "async "))
						}
						if ret, ok := d.node.GetParent().(*ast.ReturnStatement); alwaysAwait && ok {
							text := strings.Replace(ctx.SourceCode.GetText(ret), "return", "await", 1)
							fixes = append(fixes, fixer.ReplaceText(ret, text))
						} else {
							fixes = append(fixes, fixer.InsertTextBefore(d.node, "await "))
						}
						if index == len(descriptors)-1 {
							return fixes
						}
						return nil
					},
				})
			}
		},
	}
}

func isPromiseChainCall(n ast.Node) bool {
	call, ok := n.(*ast.CallExpression)
	if !ok {
		return false
	}
	m, ok := call.Callee.(*ast.MemberExpression)
	if !ok || !isSupportedAccessor(m.Property, nil) {
		return false
	}
	if len(call.Arguments) == 0 {
		return false
	}
	switch getAccessorValue(m.Property) {
	case "then":
		return len(call.Arguments) < 3
	case "catch", "finally":
		return len(call.Arguments) < 2
	}
	return false
}

func isPromiseMethodThatUsesValue(argument ast.Node, name string) bool {
	if argument == nil {
		return false
	}
	if call, ok := argument.(*ast.CallExpression); ok && len(call.Arguments) > 0 {
		nodeName, _ := getNodeName(call)
		if nodeName == "Promise.all" || nodeName == "Promise.allSettled" {
			if array, ok := call.Arguments[0].(*ast.ArrayExpression); ok {
				for _, e := range array.Elements {
					if e != nil && isIdentifier(e, &name) {
						return true
					}
				}
			}
		}
		if (nodeName == "Promise.resolve" || nodeName == "Promise.reject") && len(call.Arguments) == 1 {
			return isIdentifier(call.Arguments[0], &name)
		}
	}
	return isIdentifier(argument, &name)
}

func isValueAwaitedInElements(name string, elements []ast.Node) bool {
	for _, element := range elements {
		if aw, ok := element.(*ast.AwaitExpression); ok && isIdentifier(aw.Argument, &name) {
			return true
		}
		if array, ok := element.(*ast.ArrayExpression); ok && isValueAwaitedInElements(name, array.Elements) {
			return true
		}
	}
	return false
}

func isValueAwaitedInArguments(name string, call ast.Node) bool {
	node := call
	for node != nil {
		if c, ok := node.(*ast.CallExpression); ok {
			if isValueAwaitedInElements(name, c.Arguments) {
				return true
			}
			node = c.Callee
		}
		m, ok := node.(*ast.MemberExpression)
		if !ok {
			break
		}
		node = m.Object
	}
	return false
}

func getLeftMostCallExpression(call ast.Node) *ast.CallExpression {
	leftMost := call.(*ast.CallExpression)
	node := call
	for node != nil {
		if c, ok := node.(*ast.CallExpression); ok {
			leftMost = c
			node = c.Callee
		}
		m, ok := node.(*ast.MemberExpression)
		if !ok {
			break
		}
		node = m.Object
	}
	return leftMost
}

func (p *parser) isValueAwaitedOrReturned(identifier *ast.Identifier, body []ast.Node) bool {
	name := identifier.Name
	for _, node := range body {
		if node.GetRange()[0] <= identifier.Range[0] {
			continue
		}
		switch n := node.(type) {
		case *ast.ReturnStatement:
			return isPromiseMethodThatUsesValue(n.Argument, name)
		case *ast.ExpressionStatement:
			if call, ok := n.Expression.(*ast.CallExpression); ok {
				if isValueAwaitedInArguments(name, call) {
					return true
				}
				leftMost := getLeftMostCallExpression(call)
				jestCall := p.parse(call)
				if jestCall != nil && jestCall.kind == "expect" && len(leftMost.Arguments) > 0 && isIdentifier(leftMost.Arguments[0], &name) {
					for _, m := range jestCall.members {
						if v := getAccessorValue(m); v == "resolves" || v == "rejects" {
							return true
						}
					}
				}
			}
			if aw, ok := n.Expression.(*ast.AwaitExpression); ok && isPromiseMethodThatUsesValue(aw.Argument, name) {
				return true
			}
			if assign, ok := n.Expression.(*ast.AssignmentExpression); ok {
				rightName, _ := getNodeName(assign.Right)
				if isIdentifier(assign.Left, &name) && strings.HasPrefix(rightName, name+".") && isPromiseChainCall(assign.Right) {
					continue
				}
				return false
			}
		case *ast.BlockStatement:
			if p.isValueAwaitedOrReturned(identifier, n.Body) {
				return true
			}
		}
	}
	return false
}

// findFirstBlockBodyUp returns the statements of the nearest enclosing
// block, and false when there is none. Upstream throws then; that happens
// for an expression in the expression body of an arrow function, such as
// it('x', () => p = promise.then(...)), whose value is the function's
// return value or part of it.
func findFirstBlockBodyUp(n ast.Node) ([]ast.Node, bool) {
	for parent := n; parent != nil; parent = parent.GetParent() {
		if block, ok := parent.(*ast.BlockStatement); ok {
			return block.Body, true
		}
	}
	return nil, false
}

func (p *parser) isDirectlyWithinTestCaseCall(n ast.Node) bool {
	for parent := n; parent != nil; parent = parent.GetParent() {
		if isFunction(parent) {
			parent = parent.GetParent()
			return typeOf(parent) == "CallExpression" && p.isType(parent, "test")
		}
	}
	return false
}

// validExpectInPromise ports valid-expect-in-promise.
func validExpectInPromise(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	inTestCaseWithDoneCallback := false
	var chains []bool
	isTestCaseCallWithCallbackArg := func(node *ast.CallExpression) bool {
		call := p.parse(node)
		if call == nil || call.kind != "test" {
			return false
		}
		isJestEach := false
		for _, s := range call.members {
			if getAccessorValue(s) == "each" {
				isJestEach = true
			}
		}
		if isJestEach && typeOf(node.Callee) != "TaggedTemplateExpression" {
			return true
		}
		index := 0
		if isJestEach {
			index = 1
		}
		if len(node.Arguments) < 2 {
			return false
		}
		callback := node.Arguments[1]
		return isFunction(callback) && len(functionParams(callback)) == 1+index
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if isTestCaseCallWithCallbackArg(node) {
				inTestCaseWithDoneCallback = true
				return
			}
			if isPromiseChainCall(node) {
				chains = append([]bool{false}, chains...)
				return
			}
			if len(chains) > 0 && p.isType(node, "expect") {
				chains[0] = true
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if inTestCaseWithDoneCallback {
				if p.isType(n, "test") {
					inTestCaseWithDoneCallback = false
				}
				return
			}
			if !isPromiseChainCall(n) {
				return
			}
			hasExpectCall := false
			if len(chains) > 0 {
				hasExpectCall = chains[0]
				chains = chains[1:]
			}
			if !hasExpectCall {
				return
			}
			parent := findTopMostCallExpression(n).GetParent()
			if !p.isDirectlyWithinTestCaseCall(parent) {
				return
			}
			// Without an enclosing block the promise is part of an arrow
			// function's return value, so the port does not report it.
			switch node := parent.(type) {
			case *ast.VariableDeclarator:
				body, ok := findFirstBlockBodyUp(node)
				if !ok {
					return
				}
				id, ok := node.ID.(*ast.Identifier)
				if !ok || p.isValueAwaitedOrReturned(id, body) {
					return
				}
			case *ast.AssignmentExpression:
				id, ok := node.Left.(*ast.Identifier)
				if !ok {
					break
				}
				body, ok := findFirstBlockBodyUp(node)
				if !ok || p.isValueAwaitedOrReturned(id, body) {
					return
				}
			case *ast.ExpressionStatement:
			default:
				return
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "expectInFloatingPromise", Node: parent})
		},
	}
}

func trimFXPrefix(word string) string {
	if strings.HasPrefix(word, "f") || strings.HasPrefix(word, "x") {
		return word[1:]
	}
	return word
}

func doesBinaryExpressionContainStringNode(b *ast.BinaryExpression) bool {
	if isStringNode(b.Right, nil) {
		return true
	}
	if left, ok := b.Left.(*ast.BinaryExpression); ok {
		return doesBinaryExpressionContainStringNode(left)
	}
	return isStringNode(b.Left, nil)
}

func quoteStringValue(n ast.Node) string {
	if t, ok := n.(*ast.TemplateLiteral); ok {
		return "`" + t.Quasis[0].(*ast.TemplateElement).Value.Raw + "`"
	}
	return n.(*ast.Literal).Raw
}

// titlePattern is a compiled mustMatch or mustNotMatch pattern with its
// optional message.
type titlePattern struct {
	re      *regexp2.Regexp
	source  string
	message string
}

func (p *titlePattern) match(s string) bool {
	ok, err := p.re.MatchString(s)
	return err == nil && ok
}

func compileTitlePattern(v any) *titlePattern {
	var matcher, message string
	switch m := v.(type) {
	case string:
		matcher = m
	case []any:
		if len(m) > 0 {
			matcher, _ = m[0].(string)
		}
		if len(m) > 1 {
			message, _ = m[1].(string)
		}
	default:
		return nil
	}
	re, err := regexp2.Compile(matcher, regexp2.ECMAScript)
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + matcher + "/u"))
	}
	return &titlePattern{re: re, source: matcher, message: message}
}

func compileTitlePatterns(v any) map[string]*titlePattern {
	switch m := v.(type) {
	case string, []any:
		p := compileTitlePattern(m)
		return map[string]*titlePattern{"describe": p, "test": p, "it": p}
	case map[string]any:
		result := map[string]*titlePattern{}
		for _, k := range []string{"describe", "test", "it"} {
			if pattern, ok := m[k]; ok && pattern != nil && pattern != "" {
				result[k] = compileTitlePattern(pattern)
			}
		}
		return result
	}
	return map[string]*titlePattern{}
}

var (
	invalidEachSpecifier = regexp.MustCompile(`%[^psdifjo#$%]`)
	leadingQuoteSpace    = regexp.MustCompile("^([`'\"]) +?")
	trailingQuoteSpace   = regexp.MustCompile(" +?([`'\"])$")
	leadingQuotePrefix   = regexp.MustCompile("^([`'\"]).+? ")
)

// validTitle ports valid-title.
func validTitle(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	ignoreSpaces, _ := option["ignoreSpaces"].(bool)
	ignoreTypeOfDescribeName, _ := option["ignoreTypeOfDescribeName"].(bool)
	ignoreTypeOfTestName, _ := option["ignoreTypeOfTestName"].(bool)
	disallowedWords := stringsOption(option, "disallowedWords", nil)
	var disallowedWordsRegexp *regexp2.Regexp
	if len(disallowedWords) > 0 {
		re, err := regexp2.Compile(`\b(`+strings.Join(disallowedWords, "|")+`)\b`, regexp2.ECMAScript|regexp2.IgnoreCase)
		if err != nil {
			panic(linter.SyntaxError("Invalid regular expression: /\\b(" + strings.Join(disallowedWords, "|") + ")\\b/iu"))
		}
		disallowedWordsRegexp = re
	}
	mustNotMatchPatterns := compileTitlePatterns(option["mustNotMatch"])
	mustMatchPatterns := compileTitlePatterns(option["mustMatch"])
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil || (call.kind != "describe" && call.kind != "test") {
				return
			}
			if len(node.Arguments) == 0 {
				return
			}
			argument := node.Arguments[0]
			if !isStringNode(argument, nil) {
				if b, ok := argument.(*ast.BinaryExpression); ok && doesBinaryExpressionContainStringNode(b) {
					return
				}
				ignored := (call.kind == "describe" && ignoreTypeOfDescribeName) || (call.kind == "test" && ignoreTypeOfTestName)
				if !ignored && argument.Type() != "TemplateLiteral" {
					ctx.Report(linter.ReportDescriptor{MessageID: "titleMustBeString", Loc: linter.LocOf(argument.GetLoc())})
				}
				return
			}
			title := getStringValue(argument)
			if title == "" {
				name := "test"
				if call.kind == "describe" {
					name = "describe"
				}
				ctx.Report(linter.ReportDescriptor{MessageID: "emptyTitle", Data: map[string]any{"jestFunctionName": name}, Node: node})
				return
			}
			for _, s := range call.members {
				if is(s, "each") {
					if typeOf(s.GetParent().GetParent()) == "CallExpression" {
						if specifier := invalidEachSpecifier.FindString(strings.ReplaceAll(title, "%%", "")); specifier != "" {
							ctx.Report(linter.ReportDescriptor{MessageID: "invalidEachSpecifier", Data: map[string]any{"specifier": specifier}, Node: argument})
						}
					}
					break
				}
			}
			if disallowedWordsRegexp != nil {
				if m, err := disallowedWordsRegexp.FindStringMatch(title); err == nil && m != nil {
					ctx.Report(linter.ReportDescriptor{Data: map[string]any{"word": m.GroupByNumber(1).String()}, MessageID: "disallowedWord", Node: argument})
					return
				}
			}
			if !ignoreSpaces && len(jsvalue.Trim(title)) != len(title) {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "accidentalSpace",
					Node:      argument,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						text := leadingQuoteSpace.ReplaceAllString(quoteStringValue(argument), "$1")
						text = trailingQuoteSpace.ReplaceAllString(text, "$1")
						return linter.Fixes(fixer.ReplaceTextRange(argument.GetRange(), text))
					},
				})
			}
			unprefixedName := trimFXPrefix(call.name)
			firstWord := strings.Split(title, " ")[0]
			if strings.ToLower(firstWord) == unprefixedName {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "duplicatePrefix",
					Node:      argument,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(fixer.ReplaceTextRange(argument.GetRange(), leadingQuotePrefix.ReplaceAllString(quoteStringValue(argument), "$1")))
					},
				})
			}
			if pattern := mustNotMatchPatterns[unprefixedName]; pattern != nil && pattern.match(title) {
				messageID := "mustNotMatch"
				if pattern.message != "" {
					messageID = "mustNotMatchCustom"
				}
				ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: argument, Data: map[string]any{"jestFunctionName": unprefixedName, "pattern": "/" + pattern.source + "/u", "message": pattern.message}})
				return
			}
			if pattern := mustMatchPatterns[unprefixedName]; pattern != nil && !pattern.match(title) {
				messageID := "mustMatch"
				if pattern.message != "" {
					messageID = "mustMatchCustom"
				}
				ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: argument, Data: map[string]any{"jestFunctionName": unprefixedName, "pattern": "/" + pattern.source + "/u", "message": pattern.message}})
			}
		},
	}
}
