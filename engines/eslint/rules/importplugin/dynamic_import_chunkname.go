package importplugin

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	chunknamePaddedComment = jsregex.MustNew(`^ (\S[\s\S]+\S) $`, "")
	chunknameCommentStyle  = jsregex.MustNew(`^( ((webpackChunkName: .+)|((webpackPrefetch|webpackPreload): (true|false|-?[0-9]+))|(webpackIgnore: (true|false))|((webpackInclude|webpackExclude): \/.*\/)|(webpackMode: ["'](lazy|lazy-once|eager|weak)["'])|(webpackExports: (['"]\w+['"]|\[(['"]\w+['"], *)+(['"]\w+['"]*)\]))),?)+ $`, "")
	chunknameTrailingComma = jsregex.MustNew(`,$`, "")
)

// chunknameContextGlobals are the names a new V8 context (vm.createContext
// of Node.js 25.2.1) defines on its global object, and the properties the
// global object inherits from Object.prototype.
var chunknameContextGlobals = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Fields(`AggregateError Array ArrayBuffer AsyncDisposableStack Atomics BigInt
		BigInt64Array BigUint64Array Boolean DataView Date DisposableStack Error EvalError
		FinalizationRegistry Float16Array Float32Array Float64Array Function Infinity Int16Array
		Int32Array Int8Array Intl Iterator JSON Map Math NaN Number Object Promise Proxy RangeError
		ReferenceError Reflect RegExp Set SharedArrayBuffer String SuppressedError Symbol SyntaxError
		TypeError URIError Uint16Array Uint32Array Uint8Array Uint8ClampedArray WeakMap WeakRef WeakSet
		WebAssembly console decodeURI decodeURIComponent encodeURI encodeURIComponent escape eval
		globalThis isFinite isNaN parseFloat parseInt undefined unescape
		constructor __defineGetter__ __defineSetter__ hasOwnProperty __lookupGetter__ __lookupSetter__
		isPrototypeOf propertyIsEnumerable toString valueOf __proto__ toLocaleString`) {
		names[name] = true
	}
	return names
}()

// chunknameCommentEvaluates ports vm.runInNewContext of
// `(function() {return {<comment>}})()`, which upstream uses to check the
// syntax of a webpack comment: whether the code parses (with the port's
// parser, as a script) and evaluates without an error. The port does not
// run the code. It finds the one error that comments like webpack's give:
// a ReferenceError for a read of a name that neither the new context nor
// the code declares. It treats the code outside uncalled functions as
// evaluated, both branches of conditional and logical expressions
// included, and does not find other errors of evaluation (a call of a
// value that is not a function, a property of undefined).
func chunknameCommentEvaluates(comment string) bool {
	program, err := linter.Parse("(function() {return {"+comment+"}})()", estree.Options{SourceType: "script"})
	if err != nil {
		return false
	}
	declared := map[string]bool{}
	var collect func(n ast.Node)
	collect = func(n ast.Node) {
		switch node := n.(type) {
		case *ast.VariableDeclarator:
			recursivePatternCapture(node.ID, func(id ast.Node) { declared[idName(id)] = true })
		case *ast.FunctionDeclaration:
			declared[idName(node.ID)] = true
		case *ast.FunctionExpression:
			if node.ID != nil {
				declared[idName(node.ID)] = true
			}
			for _, p := range node.Params {
				chunknameDeclarePattern(p, declared)
			}
		case *ast.ArrowFunctionExpression:
			for _, p := range node.Params {
				chunknameDeclarePattern(p, declared)
			}
		case *ast.ClassDeclaration:
			declared[idName(node.ID)] = true
		case *ast.CatchClause:
			if node.Param != nil {
				chunknameDeclarePattern(node.Param, declared)
			}
		}
		n.EachChild(collect)
	}
	collect(program)
	ok := true
	var visit func(n ast.Node, called bool)
	visit = func(n ast.Node, called bool) {
		if !ok || n == nil {
			return
		}
		switch node := n.(type) {
		case *ast.FunctionExpression, *ast.ArrowFunctionExpression, *ast.FunctionDeclaration:
			if !called {
				return
			}
		case *ast.CallExpression:
			visit(node.Callee, true)
			for _, a := range node.Arguments {
				visit(a, false)
			}
			return
		case *ast.Identifier:
			if !declared[node.Name] && !chunknameContextGlobals[node.Name] {
				ok = false
			}
			return
		case *ast.MemberExpression:
			visit(node.Object, false)
			if node.Computed {
				visit(node.Property, false)
			}
			return
		case *ast.Property:
			if node.Computed {
				visit(node.Key, false)
			}
			visit(node.Value, false)
			return
		case *ast.UnaryExpression:
			if node.Operator == "typeof" && node.Argument.Type() == "Identifier" {
				return
			}
		case *ast.AssignmentExpression:
			if node.Operator == "=" && node.Left.Type() == "Identifier" {
				visit(node.Right, false)
				return
			}
		case *ast.VariableDeclarator:
			visit(node.Init, false)
			return
		case *ast.LabeledStatement:
			visit(node.Body, false)
			return
		case *ast.BreakStatement, *ast.ContinueStatement, *ast.MetaProperty, *ast.ClassDeclaration, *ast.ClassExpression:
			return
		}
		n.EachChild(func(child ast.Node) { visit(child, false) })
	}
	visit(program, false)
	return ok
}

func chunknameDeclarePattern(p ast.Node, declared map[string]bool) {
	if id, ok := p.(*ast.Identifier); ok {
		declared[id.Name] = true
		return
	}
	recursivePatternCapture(p, func(id ast.Node) { declared[idName(id)] = true })
}

// importDynamicImportChunkname ports rules/dynamic-import-chunkname.js.
func importDynamicImportChunkname(ctx *linter.RuleContext) linter.Listeners {
	config := ctx.ObjectOption(0)
	var importFunctions []string
	if list, ok := config["importFunctions"].([]any); ok {
		for _, f := range list {
			importFunctions = append(importFunctions, jsString(f))
		}
	}
	allowEmpty := jsTruthy(config["allowEmpty"])
	webpackChunknameFormat := `([0-9a-zA-Z-_/.]|\[(request|index)\])+`
	if f, ok := config["webpackChunknameFormat"]; ok && f != nil {
		webpackChunknameFormat = jsString(f)
	}
	chunkSubstrFormat := `webpackChunkName: ["']` + webpackChunknameFormat + `["'],? `
	chunkSubstr, err := jsregex.New(chunkSubstrFormat, "")
	if err != nil {
		panic(linter.SyntaxError(err.Error()))
	}
	eagerMode := jsregex.MustNew(`webpackMode: ["']eager["'],? `, "")
	test := func(re *jsregex.RegExp, s string) bool {
		matched, err := re.Test(jsregex.TextFromString(s))
		return err == nil && matched
	}
	// replacement ports comment.value.replace(re, '').trim().replace(/,$/, '').
	replacement := func(re *jsregex.RegExp, s string) string {
		units, err := re.ReplaceFirst(jsregex.TextFromString(s), nil)
		if err != nil {
			return s
		}
		trimmed := jsTrim(jsregex.NewText(units).String())
		units, err = chunknameTrailingComma.ReplaceFirst(jsregex.TextFromString(trimmed), nil)
		if err != nil {
			return trimmed
		}
		return jsregex.NewText(units).String()
	}
	removeFix := func(comments []*linter.Token, re *jsregex.RegExp) func(*linter.RuleFixer) []linter.Fix {
		return func(fixer *linter.RuleFixer) []linter.Fix {
			for _, comment := range comments {
				if !test(re, comment.Value) {
					continue
				}
				if r := replacement(re, comment.Value); r != "" {
					return linter.Fixes(fixer.ReplaceText(comment, "/* "+r+" */"))
				}
				return linter.Fixes(fixer.Remove(comment))
			}
			return nil
		}
	}
	run := func(node, arg ast.Node) {
		var leadingComments []*linter.Token
		if arg != nil {
			leadingComments = ctx.SourceCode.GetCommentsBefore(arg)
		}
		if len(leadingComments) == 0 && !allowEmpty {
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "dynamic imports require a leading comment with the webpack chunkname"})
			return
		}
		isChunknamePresent, isEagerModePresent := false, false
		for _, comment := range leadingComments {
			if comment.Type != "Block" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "dynamic imports require a /* foo */ style comment, not a // foo comment"})
				return
			}
			if !test(chunknamePaddedComment, comment.Value) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "dynamic imports require a block comment padded with spaces - /* foo */"})
				return
			}
			if !chunknameCommentEvaluates(comment.Value) || !test(chunknameCommentStyle, comment.Value) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `dynamic imports require a "webpack" comment with valid syntax`})
				return
			}
			if test(eagerMode, comment.Value) {
				isEagerModePresent = true
			}
			if test(chunkSubstr, comment.Value) {
				isChunknamePresent = true
			}
		}
		if isChunknamePresent && isEagerModePresent {
			ctx.Report(linter.ReportDescriptor{
				Node:    node,
				Message: "dynamic imports using eager mode do not need a webpackChunkName",
				Suggest: []linter.SuggestionDescriptor{
					{Desc: "Remove webpackChunkName", Fix: removeFix(leadingComments, chunkSubstr)},
					{Desc: "Remove webpackMode", Fix: removeFix(leadingComments, eagerMode)},
				},
			})
		}
		if !isChunknamePresent && !allowEmpty && !isEagerModePresent {
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "dynamic imports require a leading comment in the form /*" + chunkSubstrFormat + "*/"})
		}
	}
	return linter.Listeners{
		"ImportExpression": func(n ast.Node) {
			run(n, n.(*ast.ImportExpression).Source)
		},
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if call.Callee.Type() != "Import" {
				v, _ := call.Callee.Prop("name")
				name, hasName := v.(string)
				found := false
				for _, f := range importFunctions {
					if hasName && f == name {
						found = true
						break
					}
				}
				if !found {
					return
				}
			}
			// Upstream reads the comments before a missing argument of a
			// call without arguments and throws; the port checks the
			// call as a dynamic import without comments.
			var arg ast.Node
			if len(call.Arguments) > 0 {
				arg = call.Arguments[0]
			}
			run(n, arg)
		},
	}
}
