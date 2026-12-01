package js

import (
	"errors"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	keywordSpacingPrevToken  = regexp.MustCompile(`^[)\]}>]$`)
	keywordSpacingNextToken  = regexp.MustCompile(`^(?:[(\[{<~!]|\+\+?|--?)$`)
	keywordSpacingPrevTokenM = regexp.MustCompile(`^[)\]}>*]$`)
	keywordSpacingNextTokenM = regexp.MustCompile(`^[{*]$`)
	keywordSpacingCheckType  = regexp.MustCompile(`^(?:JSXElement|RegularExpression|String|Template|PrivateIdentifier)$`)
)

// keywordSpacingKeys are the keywords of utils/keywords.js and the
// contextual keywords the rule checks.
var keywordSpacingKeys = []string{
	"abstract", "boolean", "break", "byte", "case", "catch", "char", "class", "const", "continue",
	"debugger", "default", "delete", "do", "double", "else", "enum", "export", "extends", "false",
	"final", "finally", "float", "for", "function", "goto", "if", "implements", "import", "in",
	"instanceof", "int", "interface", "long", "native", "new", "null", "package", "private",
	"protected", "public", "return", "short", "static", "super", "switch", "synchronized", "this",
	"throw", "throws", "transient", "true", "try", "typeof", "var", "void", "volatile", "while",
	"with",
	"as", "async", "await", "from", "get", "let", "of", "set", "yield",
}

// keywordSpacing ports keyword-spacing.
func keywordSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	tokensToIgnore := map[*linter.Token]bool{}

	isOpenParenOfTemplate := func(t *linter.Token) bool {
		return t.Type == "Template" && strings.HasSuffix(t.Value, "${")
	}
	isCloseParenOfTemplate := func(t *linter.Token) bool {
		return t.Type == "Template" && strings.HasPrefix(t.Value, "}")
	}

	type check func(token *linter.Token, pattern *regexp.Regexp)

	expectSpaceBefore := func(token *linter.Token, pattern *regexp.Regexp) {
		prev := sc.GetTokenBefore(token)
		if prev != nil &&
			(keywordSpacingCheckType.MatchString(prev.Type) || pattern.MatchString(prev.Value)) &&
			!isOpenParenOfTemplate(prev) &&
			!tokensToIgnore[prev] &&
			astutils.IsTokenOnSameLine(prev, token) &&
			!sc.IsSpaceBetweenTokens(prev, token) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(token.Loc),
				MessageID: "expectedBefore",
				Data:      map[string]any{"value": token.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(token, " "))
				},
			})
		}
	}
	unexpectSpaceBefore := func(token *linter.Token, pattern *regexp.Regexp) {
		prev := sc.GetTokenBefore(token)
		if prev != nil &&
			(keywordSpacingCheckType.MatchString(prev.Type) || pattern.MatchString(prev.Value)) &&
			!isOpenParenOfTemplate(prev) &&
			!tokensToIgnore[prev] &&
			astutils.IsTokenOnSameLine(prev, token) &&
			sc.IsSpaceBetweenTokens(prev, token) {
			end := token.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: prev.Loc.End, End: &end},
				MessageID: "unexpectedBefore",
				Data:      map[string]any{"value": token.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{prev.Range[1], token.Range[0]}))
				},
			})
		}
	}
	expectSpaceAfter := func(token *linter.Token, pattern *regexp.Regexp) {
		next := sc.GetTokenAfter(token)
		if next != nil &&
			(keywordSpacingCheckType.MatchString(next.Type) || pattern.MatchString(next.Value)) &&
			!isCloseParenOfTemplate(next) &&
			!tokensToIgnore[next] &&
			astutils.IsTokenOnSameLine(token, next) &&
			!sc.IsSpaceBetweenTokens(token, next) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(token.Loc),
				MessageID: "expectedAfter",
				Data:      map[string]any{"value": token.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(token, " "))
				},
			})
		}
	}
	unexpectSpaceAfter := func(token *linter.Token, pattern *regexp.Regexp) {
		next := sc.GetTokenAfter(token)
		if next != nil &&
			(keywordSpacingCheckType.MatchString(next.Type) || pattern.MatchString(next.Value)) &&
			!isCloseParenOfTemplate(next) &&
			!tokensToIgnore[next] &&
			astutils.IsTokenOnSameLine(token, next) &&
			sc.IsSpaceBetweenTokens(token, next) {
			end := next.Loc.Start
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: token.Loc.End, End: &end},
				MessageID: "unexpectedAfter",
				Data:      map[string]any{"value": token.Value},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{token.Range[1], next.Range[0]}))
				},
			})
		}
	}

	type methods struct{ before, after check }
	options := ctx.ObjectOption(0)
	before := options["before"] != false
	after := options["after"] != false
	pick := func(before, after bool) methods {
		m := methods{before: expectSpaceBefore, after: expectSpaceAfter}
		if !before {
			m.before = unexpectSpaceBefore
		}
		if !after {
			m.after = unexpectSpaceAfter
		}
		return m
	}
	defaultMethods := pick(before, after)
	overrides, _ := options["overrides"].(map[string]any)
	checkMethodMap := map[string]methods{}
	for _, key := range keywordSpacingKeys {
		override, ok := overrides[key].(map[string]any)
		if !ok {
			checkMethodMap[key] = defaultMethods
			continue
		}
		thisBefore, thisAfter := before, after
		if v, ok := override["before"]; ok {
			thisBefore, _ = v.(bool)
		}
		if v, ok := override["after"]; ok {
			thisAfter, _ = v.(bool)
		}
		checkMethodMap[key] = pick(thisBefore, thisAfter)
	}
	methodsOf := func(token *linter.Token) methods {
		if m, ok := checkMethodMap[token.Value]; ok {
			return m
		}
		return defaultMethods
	}

	checkSpacingBefore := func(token *linter.Token, pattern *regexp.Regexp) {
		if pattern == nil {
			pattern = keywordSpacingPrevToken
		}
		methodsOf(token).before(token, pattern)
	}
	checkSpacingAfter := func(token *linter.Token, pattern *regexp.Regexp) {
		if pattern == nil {
			pattern = keywordSpacingNextToken
		}
		methodsOf(token).after(token, pattern)
	}
	checkSpacingAround := func(token *linter.Token) {
		checkSpacingBefore(token, nil)
		checkSpacingAfter(token, nil)
	}
	checkSpacingAroundFirstToken := func(node ast.Node) {
		if node == nil {
			return
		}
		if first := sc.GetFirstToken(node); first != nil && first.Type == "Keyword" {
			checkSpacingAround(first)
		}
	}
	checkSpacingBeforeFirstToken := func(node ast.Node) {
		if node == nil {
			return
		}
		if first := sc.GetFirstToken(node); first != nil && first.Type == "Keyword" {
			checkSpacingBefore(first, nil)
		}
	}
	checkSpacingAroundTokenBefore := func(node ast.Node) {
		if node != nil {
			checkSpacingAround(sc.GetTokenBefore(node, linter.Filter(astutils.IsKeywordToken)))
		}
	}
	checkSpacingForFunction := func(node ast.Node) {
		first := sc.GetFirstToken(node)
		if first != nil && ((first.Type == "Keyword" && first.Value == "function") || first.Value == "async") {
			checkSpacingBefore(first, nil)
		}
	}
	checkSpacingForClass := func(node ast.Node) {
		checkSpacingAroundFirstToken(node)
		switch n := node.(type) {
		case *ast.ClassDeclaration:
			checkSpacingAroundTokenBefore(n.SuperClass)
		case *ast.ClassExpression:
			checkSpacingAroundTokenBefore(n.SuperClass)
		}
	}
	notOpeningParen := linter.Filter(astutils.Not(astutils.IsOpeningParenToken))
	checkSpacingForInOf := func(right ast.Node) {
		token := sc.GetTokenBefore(right, notOpeningParen)
		if sc.GetTokenBefore(token).Type != "PrivateIdentifier" {
			checkSpacingBefore(token, nil)
		}
		checkSpacingAfter(token, nil)
	}
	checkSpacingForModuleDeclaration := func(n ast.Node) {
		first := sc.GetFirstToken(n)
		checkSpacingBefore(first, keywordSpacingPrevTokenM)
		checkSpacingAfter(first, keywordSpacingNextTokenM)
		if n.Type() == "ExportDefaultDeclaration" {
			checkSpacingAround(sc.GetTokenAfter(first))
		}
		var source ast.Node
		switch node := n.(type) {
		case *ast.ExportAllDeclaration:
			if node.Exported != nil {
				asToken := sc.GetTokenBefore(node.Exported)
				checkSpacingBefore(asToken, keywordSpacingPrevTokenM)
				checkSpacingAfter(asToken, keywordSpacingNextTokenM)
			}
			source = node.Source
		case *ast.ExportNamedDeclaration:
			source = node.Source
		case *ast.ImportDeclaration:
			source = node.Source
		}
		if source != nil {
			fromToken := sc.GetTokenBefore(source)
			checkSpacingBefore(fromToken, keywordSpacingPrevTokenM)
			checkSpacingAfter(fromToken, keywordSpacingNextTokenM)
		}
	}
	checkSpacingForProperty := func(n ast.Node) {
		var key ast.Node
		var static, check bool
		isAsync := func(value ast.Node) bool {
			switch f := value.(type) {
			case *ast.FunctionExpression:
				return f.Async
			case *ast.ArrowFunctionExpression:
				return f.Async
			}
			return false
		}
		switch node := n.(type) {
		case *ast.Property:
			key = node.Key
			check = node.Kind == "get" || node.Kind == "set" || (node.Method && isAsync(node.Value))
		case *ast.MethodDefinition:
			key, static = node.Key, node.Static
			check = node.Kind == "get" || node.Kind == "set" || isAsync(node.Value)
		case *ast.PropertyDefinition:
			key, static = node.Key, node.Static
		}
		if static {
			checkSpacingAroundFirstToken(n)
		}
		if check {
			token := sc.GetTokenBefore(key, linter.Filter(func(t *linter.Token) bool {
				return t.Value == "get" || t.Value == "set" || t.Value == "async"
			}))
			if token == nil {
				panic(errors.New("Failed to find token get, set, or async beside method name"))
			}
			checkSpacingAround(token)
		}
	}

	return linter.Listeners{
		"DebuggerStatement": checkSpacingAroundFirstToken,
		"WithStatement":     checkSpacingAroundFirstToken,
		"BreakStatement":    checkSpacingAroundFirstToken,
		"ContinueStatement": checkSpacingAroundFirstToken,
		"ReturnStatement":   checkSpacingAroundFirstToken,
		"ThrowStatement":    checkSpacingAroundFirstToken,
		"TryStatement": func(n ast.Node) {
			node := n.(*ast.TryStatement)
			checkSpacingAroundFirstToken(node)
			if node.Handler != nil {
				checkSpacingAroundFirstToken(node.Handler)
			}
			checkSpacingAroundTokenBefore(node.Finalizer)
		},
		"IfStatement": func(n ast.Node) {
			checkSpacingAroundFirstToken(n)
			checkSpacingAroundTokenBefore(n.(*ast.IfStatement).Alternate)
		},
		"SwitchStatement": checkSpacingAroundFirstToken,
		"SwitchCase":      checkSpacingAroundFirstToken,
		"DoWhileStatement": func(n ast.Node) {
			checkSpacingAroundFirstToken(n)
			checkSpacingAroundTokenBefore(n.(*ast.DoWhileStatement).Test)
		},
		"ForInStatement": func(n ast.Node) {
			checkSpacingAroundFirstToken(n)
			checkSpacingForInOf(n.(*ast.ForInStatement).Right)
		},
		"ForOfStatement": func(n ast.Node) {
			node := n.(*ast.ForOfStatement)
			if node.Await {
				checkSpacingBefore(sc.GetFirstToken(node), nil)
				checkSpacingAfter(sc.GetFirstToken(node, linter.Skip(1)), nil)
			} else {
				checkSpacingAroundFirstToken(node)
			}
			checkSpacingForInOf(node.Right)
		},
		"ForStatement":             checkSpacingAroundFirstToken,
		"WhileStatement":           checkSpacingAroundFirstToken,
		"ClassDeclaration":         checkSpacingForClass,
		"ExportNamedDeclaration":   checkSpacingForModuleDeclaration,
		"ExportDefaultDeclaration": checkSpacingForModuleDeclaration,
		"ExportAllDeclaration":     checkSpacingForModuleDeclaration,
		"FunctionDeclaration":      checkSpacingForFunction,
		"ImportDeclaration":        checkSpacingForModuleDeclaration,
		"VariableDeclaration":      checkSpacingAroundFirstToken,
		"ArrowFunctionExpression":  checkSpacingForFunction,
		"AwaitExpression": func(n ast.Node) {
			checkSpacingBefore(sc.GetFirstToken(n), nil)
		},
		"ClassExpression":    checkSpacingForClass,
		"FunctionExpression": checkSpacingForFunction,
		"NewExpression":      checkSpacingBeforeFirstToken,
		"Super":              checkSpacingBeforeFirstToken,
		"ThisExpression":     checkSpacingBeforeFirstToken,
		"UnaryExpression":    checkSpacingBeforeFirstToken,
		"YieldExpression":    checkSpacingBeforeFirstToken,
		"ImportSpecifier": func(n ast.Node) {
			node := n.(*ast.ImportSpecifier)
			if node.Imported.GetRange()[0] != node.Local.GetRange()[0] {
				checkSpacingBefore(sc.GetTokenBefore(node.Local), keywordSpacingPrevTokenM)
			}
		},
		"ExportSpecifier": func(n ast.Node) {
			node := n.(*ast.ExportSpecifier)
			if node.Local.GetRange()[0] != node.Exported.GetRange()[0] {
				asToken := sc.GetTokenBefore(node.Exported)
				checkSpacingBefore(asToken, keywordSpacingPrevTokenM)
				checkSpacingAfter(asToken, keywordSpacingNextTokenM)
			}
		},
		"ImportNamespaceSpecifier": func(n ast.Node) {
			checkSpacingBefore(sc.GetFirstToken(n, linter.Skip(1)), keywordSpacingPrevTokenM)
		},
		"MethodDefinition":   checkSpacingForProperty,
		"PropertyDefinition": checkSpacingForProperty,
		"StaticBlock":        checkSpacingAroundFirstToken,
		"Property":           checkSpacingForProperty,
		"BinaryExpression[operator='>']": func(n ast.Node) {
			operator := sc.GetTokenBefore(n.(*ast.BinaryExpression).Right, notOpeningParen)
			tokensToIgnore[operator] = true
		},
	}
}
