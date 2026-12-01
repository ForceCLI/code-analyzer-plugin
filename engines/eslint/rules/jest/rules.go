// Package jest ports the 71 rules of eslint-plugin-jest 29.16.0: the
// rules that code analyzer's LWC configuration names, and the others,
// which run when a user configuration turns them on (the configuration
// turns off no-deprecated-functions). The rules use the plugin's
// parseJestFnCall, which recognizes calls of jest's functions (describe,
// test, expect and the others) that are globals, aliases of globals
// (settings.jest.globalAliases) or imports from @jest/globals
// (settings.jest.globalPackage). no-error-equal, no-unnecessary-assertion,
// unbound-method and valid-expect-with-promise require type information
// (typeinfo); unbound-method runs the port of
// @typescript-eslint/unbound-method. Messages come from the catalog. The
// rules that are not in this file or rules_more.go have files of their
// own, which register them from init.
package jest

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"jest/expect-expect":                 expectExpect,
	"jest/no-alias-methods":              noAliasMethods,
	"jest/no-commented-out-tests":        noCommentedOutTests,
	"jest/no-deprecated-functions":       noDeprecatedFunctions,
	"jest/no-conditional-expect":         noConditionalExpect,
	"jest/no-disabled-tests":             noDisabledTests,
	"jest/no-done-callback":              noDoneCallback,
	"jest/no-export":                     noExport,
	"jest/no-focused-tests":              noFocusedTests,
	"jest/no-identical-title":            noIdenticalTitle,
	"jest/no-interpolation-in-snapshots": noInterpolationInSnapshots,
	"jest/no-jasmine-globals":            noJasmineGlobals,
	"jest/no-mocks-import":               noMocksImport,
	"jest/no-standalone-expect":          noStandaloneExpect,
	"jest/no-test-prefixes":              noTestPrefixes,
	"jest/valid-describe-callback":       validDescribeCallback,
	"jest/valid-expect":                  validExpect,
	"jest/valid-expect-in-promise":       validExpectInPromise,
	"jest/valid-title":                   validTitle,
}

// register adds a rule whose implementation is in a file of its own; the
// file calls it from init.
func register(name string, create func(*linter.RuleContext) linter.Listeners) {
	Rules["jest/"+name] = create
}

// jsSpace is the set of characters of JavaScript's \s, for character
// classes of Go regular expressions.
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

func stringsOption(option map[string]any, key string, fallback []string) []string {
	v, ok := option[key]
	if !ok {
		return fallback
	}
	list, ok := v.([]any)
	if !ok {
		return fallback
	}
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// matchesAssertFunctionName ports matchesAssertFunctionName of
// expect-expect.
func matchesAssertFunctionName(name string, patterns []string) bool {
	for _, p := range patterns {
		var parts []string
		for _, x := range strings.Split(p, ".") {
			if x == "**" {
				parts = append(parts, `[a-z\d\.]*`)
			} else {
				parts = append(parts, strings.ReplaceAll(x, "*", `[a-z\d]*`))
			}
		}
		source := `^` + strings.Join(parts, `\.`) + `(\.|$)`
		re, err := regexp2.Compile(source, regexp2.ECMAScript|regexp2.IgnoreCase)
		if err != nil {
			// An invalid pattern in assertFunctionNames is an invalid
			// configuration, for which upstream throws too.
			panic(linter.SyntaxError("Invalid regular expression: /" + source + "/ui"))
		}
		if ok, err := re.MatchString(name); err == nil && ok {
			return true
		}
	}
	return false
}

// expectExpect ports expect-expect.
func expectExpect(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	assertFunctionNames := stringsOption(option, "assertFunctionNames", []string{"expect"})
	additionalTestBlockFunctions := stringsOption(option, "additionalTestBlockFunctions", nil)
	var unchecked []ast.Node
	var checkCallExpressionUsed func(nodes []ast.Node)
	checkCallExpressionUsed = func(nodes []ast.Node) {
		for _, node := range nodes {
			index := -1
			if node.Type() == "CallExpression" {
				for i, u := range unchecked {
					if u == node {
						index = i
						break
					}
				}
			}
			if node.Type() == "FunctionDeclaration" {
				checkCallExpressionUsed(p.testCallsOfDeclaredVariables(ctx.SourceCode.GetDeclaredVariables(node)))
			}
			if index != -1 {
				unchecked = append(unchecked[:index], unchecked[index+1:]...)
				break
			}
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			name, _ := getNodeName(node.Callee)
			isAdditional := false
			for _, f := range additionalTestBlockFunctions {
				if f == name {
					isAdditional = true
				}
			}
			if p.isType(node, "test") || isAdditional {
				if m, ok := node.Callee.(*ast.MemberExpression); ok && is(m.Property, "todo") {
					return
				}
				unchecked = append(unchecked, node)
			} else if matchesAssertFunctionName(name, assertFunctionNames) {
				checkCallExpressionUsed(ctx.SourceCode.GetAncestors(node))
			}
		},
		"Program:exit": func(ast.Node) {
			for _, node := range unchecked {
				ctx.Report(linter.ReportDescriptor{MessageID: "noAssertions", Node: node.(*ast.CallExpression).Callee})
			}
		},
	}
}

var aliasMethodNames = map[string]string{
	"toBeCalled":       "toHaveBeenCalled",
	"toBeCalledTimes":  "toHaveBeenCalledTimes",
	"toBeCalledWith":   "toHaveBeenCalledWith",
	"lastCalledWith":   "toHaveBeenLastCalledWith",
	"nthCalledWith":    "toHaveBeenNthCalledWith",
	"toReturn":         "toHaveReturned",
	"toReturnTimes":    "toHaveReturnedTimes",
	"toReturnWith":     "toHaveReturnedWith",
	"lastReturnedWith": "toHaveLastReturnedWith",
	"nthReturnedWith":  "toHaveNthReturnedWith",
	"toThrowError":     "toThrow",
}

// objectPrototypeValues gives String() of the properties of
// Object.prototype, which the in operator and property reads of a plain
// object find.
func objectPrototypeValue(name string) (string, bool) {
	switch name {
	case "constructor":
		return "function Object() { [native code] }", true
	case "__proto__":
		return "[object Object]", true
	case "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf",
		"__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__":
		return "function " + name + "() { [native code] }", true
	}
	return "", false
}

// noAliasMethods ports no-alias-methods.
func noAliasMethods(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			matcher := call.matcher
			alias := getAccessorValue(matcher)
			canonical, ok := aliasMethodNames[alias]
			if !ok {
				canonical, ok = objectPrototypeValue(alias)
			}
			if !ok {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "replaceAlias",
				Data:      map[string]any{"alias": alias, "canonical": canonical},
				Node:      matcher,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(replaceAccessorFixer(fixer, matcher, canonical))
				},
			})
		},
	}
}

var commentedTestPattern = regexp.MustCompile(`(?m)^[` + jsSpace + `]*[xf]?(test|it|describe)(\.\w+|\[['"]\w+['"]\])?[` + jsSpace + `]*\(`)

// noCommentedOutTests ports no-commented-out-tests.
func noCommentedOutTests(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, comment := range ctx.SourceCode.GetAllComments() {
				if commentedTestPattern.MatchString(normalizeLineTerminators(comment.Value)) {
					ctx.Report(linter.ReportDescriptor{MessageID: "commentedTests", Node: comment})
				}
			}
		},
	}
}

// normalizeLineTerminators replaces the line terminators that Go's (?m)
// does not treat as line ends with \n, keeping offsets of no consequence
// for a match test.
func normalizeLineTerminators(s string) string {
	return strings.NewReplacer("\r", "\n", " ", "\n", " ", "\n").Replace(s)
}

// noConditionalExpect ports no-conditional-expect.
func noConditionalExpect(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	conditionalDepth := 0
	inTestCase := false
	inPromiseCatch := false
	isCatchCall := func(node *ast.CallExpression) bool {
		m, ok := node.Callee.(*ast.MemberExpression)
		return ok && is(m.Property, "catch")
	}
	increase := func(ast.Node) {
		if inTestCase {
			conditionalDepth++
		}
	}
	decrease := func(ast.Node) {
		if inTestCase {
			conditionalDepth--
		}
	}
	return linter.Listeners{
		"FunctionDeclaration": func(n ast.Node) {
			if len(p.testCallsOfDeclaredVariables(ctx.SourceCode.GetDeclaredVariables(n))) > 0 {
				inTestCase = true
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			kind := ""
			if call := p.parse(node); call != nil {
				kind = call.kind
			}
			if kind == "test" {
				inTestCase = true
			}
			if isCatchCall(node) {
				inPromiseCatch = true
			}
			if inTestCase && kind == "expect" && conditionalDepth > 0 {
				ctx.Report(linter.ReportDescriptor{MessageID: "conditionalExpect", Node: node})
			}
			if inPromiseCatch && kind == "expect" {
				ctx.Report(linter.ReportDescriptor{MessageID: "conditionalExpect", Node: node})
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "test") {
				inTestCase = false
			}
			if isCatchCall(n.(*ast.CallExpression)) {
				inPromiseCatch = false
			}
		},
		"CatchClause":                increase,
		"CatchClause:exit":           decrease,
		"IfStatement":                increase,
		"IfStatement:exit":           decrease,
		"SwitchStatement":            increase,
		"SwitchStatement:exit":       decrease,
		"ConditionalExpression":      increase,
		"ConditionalExpression:exit": decrease,
		"LogicalExpression":          increase,
		"LogicalExpression:exit":     decrease,
	}
}

// noDisabledTests ports no-disabled-tests.
func noDisabledTests(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil {
				return
			}
			if call.kind == "test" && len(node.Arguments) < 2 {
				noTodo := true
				for _, s := range call.members {
					if getAccessorValue(s) == "todo" {
						noTodo = false
					}
				}
				if noTodo {
					ctx.Report(linter.ReportDescriptor{MessageID: "missingFunction", Node: node})
				}
			}
			skipped := strings.HasPrefix(call.name, "x")
			for _, s := range call.members {
				if getAccessorValue(s) == "skip" {
					skipped = true
				}
			}
			if skipped {
				ctx.Report(linter.ReportDescriptor{MessageID: "skippedTest", Node: node})
			}
		},
		`CallExpression[callee.name="pending"]`: func(n ast.Node) {
			if resolveScope(ctx.SourceCode.GetScope(n), "pending").found() {
				return
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "skippedTest", Node: n})
		},
	}
}

// noDoneCallback ports no-done-callback.
func noDoneCallback(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	sc := ctx.SourceCode
	findCallbackArg := func(node *ast.CallExpression, isJestEach bool) ast.Node {
		if isJestEach {
			if len(node.Arguments) > 1 {
				return node.Arguments[1]
			}
			return nil
		}
		call := p.parse(node)
		if call != nil && call.kind == "hook" && len(node.Arguments) >= 1 {
			return node.Arguments[0]
		}
		if call != nil && call.kind == "test" && len(node.Arguments) >= 2 {
			return node.Arguments[1]
		}
		return nil
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			name, _ := getNodeName(node.Callee)
			isJestEach := strings.HasSuffix(name, ".each")
			if isJestEach && typeOf(node.Callee) != "TaggedTemplateExpression" {
				return
			}
			callback := findCallbackArg(node, isJestEach)
			callbackArgIndex := 0
			if isJestEach {
				callbackArgIndex = 1
			}
			params := functionParams(callback)
			if callback == nil || !isFunction(callback) || len(params) != 1+callbackArgIndex {
				return
			}
			argument := params[callbackArgIndex]
			id, ok := argument.(*ast.Identifier)
			if !ok {
				ctx.Report(linter.ReportDescriptor{Node: argument, MessageID: "noDoneCallback"})
				return
			}
			if functionAsync(callback) {
				ctx.Report(linter.ReportDescriptor{Node: argument, MessageID: "useAwaitInsteadOfCallback"})
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      argument,
				MessageID: "noDoneCallback",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestWrappingInPromise",
					Data:      map[string]any{"callback": id.Name},
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						body := functionBody(callback)
						firstBodyToken := sc.GetFirstToken(body)
						lastBodyToken := sc.GetLastToken(body)
						firstParam := params[0]
						lastParam := params[len(params)-1]
						tokenBeforeFirstParam := sc.GetTokenBefore(firstParam)
						tokenAfterLastParam := sc.GetTokenAfter(lastParam)
						if tokenAfterLastParam != nil && tokenAfterLastParam.Value == "," {
							tokenAfterLastParam = sc.GetTokenAfter(tokenAfterLastParam)
						}
						// Upstream throws when a token is missing. A function
						// with one parameter always has tokens around the
						// parameter and in its body; should one be missing,
						// the port gives no suggestion.
						if firstBodyToken == nil || lastBodyToken == nil || tokenBeforeFirstParam == nil || tokenAfterLastParam == nil {
							return nil
						}
						argumentFix := fixer.ReplaceText(firstParam, "()")
						if tokenBeforeFirstParam.Value == "(" && tokenAfterLastParam.Value == ")" {
							argumentFix = fixer.RemoveRange(ast.Range{tokenBeforeFirstParam.Range[1], tokenAfterLastParam.Range[0]})
						}
						beforeReplacement := "new Promise(" + id.Name + " => "
						afterReplacement := ")"
						replaceBefore := true
						if body.Type() == "BlockStatement" {
							beforeReplacement = "return " + beforeReplacement + "{"
							afterReplacement += "}"
							replaceBefore = false
						}
						before := fixer.InsertTextAfter(firstBodyToken, beforeReplacement)
						if replaceBefore {
							before = fixer.InsertTextBefore(firstBodyToken, beforeReplacement)
						}
						return linter.Fixes(argumentFix, before, fixer.InsertTextAfter(lastBodyToken, afterReplacement))
					},
				}},
			})
		},
	}
}

var exportPropertyPattern = regexp.MustCompile(`^exports?$`)

// noExport ports no-export.
func noExport(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	var exportNodes []ast.Node
	hasTestCase := false
	addExport := func(n ast.Node) { exportNodes = append(exportNodes, n) }
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			if hasTestCase {
				for _, node := range exportNodes {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedExport"})
				}
			}
		},
		"CallExpression": func(n ast.Node) {
			if p.isType(n, "describe", "test") {
				hasTestCase = true
			}
		},
		"ExportNamedDeclaration, ExportDefaultDeclaration, TSExportAssignment": addExport,
		"AssignmentExpression > MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			object, property := node.Object, node.Property
			if inner, ok := object.(*ast.MemberExpression); ok {
				object, property = inner.Object, inner.Property
			}
			id, ok := object.(*ast.Identifier)
			if !ok || id.Name != "module" || resolveScope(ctx.SourceCode.GetScope(object), "module").found() {
				return
			}
			if prop, ok := property.(*ast.Identifier); ok && exportPropertyPattern.MatchString(prop.Name) {
				exportNodes = append(exportNodes, node)
			}
		},
	}
}

// noFocusedTests ports no-focused-tests.
func noFocusedTests(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil || (call.kind != "test" && call.kind != "describe") {
				return
			}
			if strings.HasPrefix(call.name, "f") {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "focusedTest",
					Node:      call.head.node,
					Suggest: []linter.SuggestionDescriptor{{
						MessageID: "suggestRemoveFocus",
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							if call.head.kind == "import" && call.name != call.head.local {
								return nil
							}
							return linter.Fixes(fixer.RemoveRange(ast.Range{node.Range[0], node.Range[0] + 1}))
						},
					}},
				})
				return
			}
			var onlyNode ast.Node
			for _, s := range call.members {
				if getAccessorValue(s) == "only" {
					onlyNode = s
					break
				}
			}
			if onlyNode == nil {
				return
			}
			extra := 0
			if onlyNode.Type() != "Identifier" {
				extra = 1
			}
			r := onlyNode.GetRange()
			ctx.Report(linter.ReportDescriptor{
				MessageID: "focusedTest",
				Node:      onlyNode,
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemoveFocus",
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(fixer.RemoveRange(ast.Range{r[0] - 1, r[1] + extra}))
					},
				}},
			})
		},
	}
}

// noIdenticalTitle ports no-identical-title.
func noIdenticalTitle(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	type describeContext struct {
		describeTitles, testTitles []string
	}
	contexts := []*describeContext{{}}
	contains := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			current := contexts[len(contexts)-1]
			call := p.parse(node)
			if call == nil {
				return
			}
			if call.kind == "describe" {
				contexts = append(contexts, &describeContext{})
			}
			for _, s := range call.members {
				if is(s, "each") {
					return
				}
			}
			if len(node.Arguments) == 0 || !isStringNode(node.Arguments[0], nil) {
				return
			}
			argument := node.Arguments[0]
			title := getStringValue(argument)
			if call.kind == "test" {
				if contains(current.testTitles, title) {
					ctx.Report(linter.ReportDescriptor{MessageID: "multipleTestTitle", Node: argument})
				}
				current.testTitles = append(current.testTitles, title)
			}
			if call.kind != "describe" {
				return
			}
			if contains(current.describeTitles, title) {
				ctx.Report(linter.ReportDescriptor{MessageID: "multipleDescribeTitle", Node: argument})
			}
			current.describeTitles = append(current.describeTitles, title)
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe") {
				contexts = contexts[:len(contexts)-1]
			}
		},
	}
}

// noInterpolationInSnapshots ports no-interpolation-in-snapshots.
func noInterpolationInSnapshots(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			matcher := getAccessorValue(call.matcher)
			if matcher != "toMatchInlineSnapshot" && matcher != "toThrowErrorMatchingInlineSnapshot" {
				return
			}
			for _, argument := range call.args {
				if t, ok := argument.(*ast.TemplateLiteral); ok && len(t.Expressions) > 0 {
					ctx.Report(linter.ReportDescriptor{MessageID: "noInterpolation", Node: argument})
				}
			}
		},
	}
}

// noJasmineGlobals ports no-jasmine-globals.
func noJasmineGlobals(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			calleeName, ok := getNodeName(node.Callee)
			if !ok || calleeName == "" {
				return
			}
			switch calleeName {
			case "spyOn", "spyOnProperty", "fail", "pending":
				if resolveScope(ctx.SourceCode.GetScope(node), calleeName).found() {
					return
				}
				switch calleeName {
				case "spyOn", "spyOnProperty":
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalGlobal", Data: map[string]any{"global": calleeName, "replacement": "jest.spyOn"}})
				case "fail":
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalFail"})
				case "pending":
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalPending"})
				}
				return
			}
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok || !strings.HasPrefix(calleeName, "jasmine.") {
				return
			}
			functionName := strings.Replace(calleeName, "jasmine.", "", 1)
			switch functionName {
			case "any", "anything", "arrayContaining", "objectContaining", "stringMatching":
				ctx.Report(linter.ReportDescriptor{
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(fixer.ReplaceText(callee.Object, "expect"))
					},
					Node:      node,
					MessageID: "illegalMethod",
					Data:      map[string]any{"method": calleeName, "replacement": "expect." + functionName},
				})
			case "addMatchers":
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalMethod", Data: map[string]any{"method": calleeName, "replacement": "expect.extend"}})
			case "createSpy":
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalMethod", Data: map[string]any{"method": calleeName, "replacement": "jest.fn"}})
			default:
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalJasmine"})
			}
		},
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if !is(node.Object, "jasmine") {
				return
			}
			parent, ok := node.GetParent().(*ast.AssignmentExpression)
			if !ok {
				return
			}
			if is(node.Property, "DEFAULT_TIMEOUT_INTERVAL") {
				if right, ok := parent.Right.(*ast.Literal); ok {
					ctx.Report(linter.ReportDescriptor{
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.ReplaceText(parent, "jest.setTimeout("+literalString(right)+")"))
						},
						Node:      node,
						MessageID: "illegalJasmine",
					})
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "illegalJasmine"})
		},
	}
}

// literalString returns String(literal.value).
func literalString(lit *ast.Literal) string {
	if lit.Regex != nil {
		return "/" + lit.Regex.Pattern + "/" + lit.Regex.Flags
	}
	if lit.Bigint != "" {
		return lit.Bigint
	}
	return jsvalue.ToString(lit.Value)
}

// noMocksImport ports no-mocks-import.
func noMocksImport(ctx *linter.RuleContext) linter.Listeners {
	isMockImportLiteral := func(n ast.Node) bool {
		if !isStringNode(n, nil) {
			return false
		}
		for _, part := range strings.Split(getStringValue(n), "/") {
			if part == "__mocks__" {
				return true
			}
		}
		return false
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			if isMockImportLiteral(n.(*ast.ImportDeclaration).Source) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noManualImport"})
			}
		},
		`CallExpression[callee.name="require"]`: func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if len(node.Arguments) > 0 && isMockImportLiteral(node.Arguments[0]) {
				ctx.Report(linter.ReportDescriptor{Node: node.Arguments[0], MessageID: "noManualImport"})
			}
		},
	}
}
