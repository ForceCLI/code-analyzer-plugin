package js

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noConstantCondition ports no-constant-condition.
func noConstantCondition(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	checkLoops := "allExceptWhileTrue"
	switch v := ctx.ObjectOption(0)["checkLoops"].(type) {
	case bool:
		if v {
			checkLoops = "all"
		} else {
			checkLoops = "none"
		}
	case string:
		checkLoops = v
	}
	var loopSetStack []map[ast.Node]bool
	loopsInCurrentScope := map[ast.Node]bool{}
	isConstantTest := func(node ast.Node) bool {
		test := testOf(node)
		return test != nil && astutils.IsConstant(sc.GetScope(node), test, true)
	}
	checkLoop := func(node ast.Node) {
		if (checkLoops == "all" || checkLoops == "allExceptWhileTrue") && isConstantTest(node) {
			loopsInCurrentScope[node] = true
		}
	}
	checkConstantConditionLoopInSet := func(node ast.Node) {
		if loopsInCurrentScope[node] {
			delete(loopsInCurrentScope, node)
			ctx.Report(linter.ReportDescriptor{Node: testOf(node), MessageID: "unexpected"})
		}
	}
	reportIfConstant := func(node ast.Node) {
		if isConstantTest(node) {
			ctx.Report(linter.ReportDescriptor{Node: testOf(node), MessageID: "unexpected"})
		}
	}
	enterFunction := func(ast.Node) {
		loopSetStack = append(loopSetStack, loopsInCurrentScope)
		loopsInCurrentScope = map[ast.Node]bool{}
	}
	exitFunction := func(ast.Node) {
		loopsInCurrentScope = loopSetStack[len(loopSetStack)-1]
		loopSetStack = loopSetStack[:len(loopSetStack)-1]
	}
	return linter.Listeners{
		"ConditionalExpression": reportIfConstant,
		"IfStatement":           reportIfConstant,
		"WhileStatement": func(node ast.Node) {
			if lit, ok := node.(*ast.WhileStatement).Test.(*ast.Literal); ok && lit.Value == true && checkLoops == "allExceptWhileTrue" {
				return
			}
			checkLoop(node)
		},
		"WhileStatement:exit":      checkConstantConditionLoopInSet,
		"DoWhileStatement":         checkLoop,
		"DoWhileStatement:exit":    checkConstantConditionLoopInSet,
		"ForStatement":             checkLoop,
		"ForStatement > .test":     func(node ast.Node) { checkLoop(node.GetParent()) },
		"ForStatement:exit":        checkConstantConditionLoopInSet,
		"FunctionDeclaration":      enterFunction,
		"FunctionDeclaration:exit": exitFunction,
		"FunctionExpression":       enterFunction,
		"FunctionExpression:exit":  exitFunction,
		"YieldExpression": func(ast.Node) {
			for k := range loopsInCurrentScope {
				delete(loopsInCurrentScope, k)
			}
		},
	}
}

var legacyOctalPattern = regexp.MustCompile(`^0[0-7]+$`)

// scientificNotation is a number as its significant digits and the
// exponent of the first digit.
type scientificNotation struct {
	coefficient string
	magnitude   int
}

func removeLeadingZeros(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return s[i:]
		}
	}
	return s
}

func removeTrailingZeros(s string) string {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] != '0' {
			return s[:i+1]
		}
	}
	return s
}

func normalizeInteger(s string) scientificNotation {
	trimmed := removeLeadingZeros(s)
	return scientificNotation{removeTrailingZeros(trimmed), len(trimmed) - 1}
}

func normalizeFloat(s string) scientificNotation {
	trimmed := removeLeadingZeros(s)
	switch i := strings.Index(trimmed, "."); i {
	case 0:
		digits := removeLeadingZeros(trimmed[1:])
		return scientificNotation{digits, len(digits) - len(trimmed)}
	case -1:
		return scientificNotation{trimmed, len(trimmed) - 1}
	default:
		return scientificNotation{strings.Replace(trimmed, ".", "", 1), i - 1}
	}
}

func convertNumberToScientificNotation(s string, parseAsFloat bool) scientificNotation {
	parts := strings.Split(s, "e")
	var n scientificNotation
	if parseAsFloat || strings.Contains(s, ".") {
		n = normalizeFloat(parts[0])
	} else {
		n = normalizeInteger(parts[0])
	}
	if len(parts) > 1 {
		n.magnitude += parseIntPrefix(parts[1])
	}
	return n
}

// parseIntPrefix parses a decimal integer as JavaScript's parseInt does
// with the radix 10: an optional sign and the leading digits.
func parseIntPrefix(s string) int {
	sign := 1
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	n := 0
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		n = n*10 + int(s[i]-'0')
	}
	return sign * n
}

// toPrecision formats a finite positive number as JavaScript's
// Number.prototype.toPrecision does, rounding halves up.
func toPrecision(v float64, p int) string {
	// The exact decimal value of a double has at most 767 significant
	// digits.
	exact := new(big.Float).SetPrec(2000).SetFloat64(v).Text('e', 800)
	mantissa, expText, _ := strings.Cut(exact, "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	e, _ := strconv.Atoi(expText)
	n := []byte(digits[:p])
	if digits[p] >= '5' {
		i := p - 1
		for ; i >= 0; i-- {
			if n[i] == '9' {
				n[i] = '0'
				continue
			}
			n[i]++
			break
		}
		if i < 0 {
			n = append([]byte{'1'}, n[:p-1]...)
			e++
		}
	}
	m := string(n)
	if e < -6 || e >= p {
		s := m[:1]
		if p > 1 {
			s += "." + m[1:]
		}
		if e >= 0 {
			return s + "e+" + strconv.Itoa(e)
		}
		return s + "e-" + strconv.Itoa(-e)
	}
	if e == p-1 {
		return m
	}
	if e >= 0 {
		return m[:e+1] + "." + m[e+1:]
	}
	return "0." + strings.Repeat("0", -(e+1)) + m
}

// noLossOfPrecision ports no-loss-of-precision.
func noLossOfPrecision(ctx *linter.RuleContext) linter.Listeners {
	isBaseTen := func(raw string) bool {
		for _, prefix := range []string{"0x", "0X", "0b", "0B", "0o", "0O"} {
			if strings.HasPrefix(raw, prefix) {
				return false
			}
		}
		return !legacyOctalPattern.MatchString(raw)
	}
	notBaseTenLosesPrecision := func(raw string, value float64) bool {
		rawString := strings.ToUpper(strings.ReplaceAll(raw, "_", ""))
		base := 8
		if strings.HasPrefix(rawString, "0B") {
			base = 2
		} else if strings.HasPrefix(rawString, "0X") {
			base = 16
		}
		i, _ := new(big.Float).SetFloat64(value).Int(nil)
		return !strings.HasSuffix(rawString, strings.ToUpper(i.Text(base)))
	}
	baseTenLosesPrecision := func(raw string, value float64) bool {
		normalizedRaw := convertNumberToScientificNotation(strings.ToLower(strings.ReplaceAll(raw, "_", "")), false)
		requestedPrecision := len(normalizedRaw.coefficient)
		if requestedPrecision > 100 {
			return true
		}
		stored := convertNumberToScientificNotation(toPrecision(value, requestedPrecision), true)
		return normalizedRaw.magnitude != stored.magnitude || normalizedRaw.coefficient != stored.coefficient
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			value, ok := node.Value.(float64)
			if !ok || value == 0 || math.IsNaN(value) {
				return
			}
			var loses bool
			if isBaseTen(node.Raw) {
				loses = baseTenLosesPrecision(node.Raw, value)
			} else {
				loses = notBaseTenLosesPrecision(node.Raw, value)
			}
			if loses {
				ctx.Report(linter.ReportDescriptor{MessageID: "noLossOfPrecision", Node: node})
			}
		},
	}
}

var (
	allIrregulars             = regexp.MustCompile(`[\f\v\x{0085}\x{feff}\x{00a0}\x{1680}\x{180e}\x{2000}-\x{200b}\x{202f}\x{205f}\x{3000}\x{2028}\x{2029}]`)
	irregularWhitespace       = regexp.MustCompile(`[\f\v\x{0085}\x{feff}\x{00a0}\x{1680}\x{180e}\x{2000}-\x{200b}\x{202f}\x{205f}\x{3000}]+`)
	irregularLineTerminators  = regexp.MustCompile(`[\x{2028}\x{2029}]`)
	lineBreakSequencesPattern = regexp.MustCompile("\r\n|[\r\n  ]")
)

// utf16Index converts a byte offset in s to an offset in UTF-16 code
// units.
func utf16Index(s string, byteOffset int) int {
	n := 0
	for i := 0; i < byteOffset; {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}

// noIrregularWhitespace ports no-irregular-whitespace.
func noIrregularWhitespace(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	flag := func(name string) bool { v, _ := options[name].(bool); return v }
	skipComments, skipStrings, skipRegExps, skipTemplates, skipJSXText := flag("skipComments"), flag("skipStrings"), flag("skipRegExps"), flag("skipTemplates"), flag("skipJSXText")
	sc := ctx.SourceCode
	type irregular struct {
		node       ast.Node
		start, end ast.Position
	}
	var errors []irregular
	removeWhitespaceError := func(loc ast.SourceLocation) {
		kept := errors[:0]
		for _, e := range errors {
			s := e.start
			if s.Line < loc.Start.Line || (s.Line == loc.Start.Line && s.Column < loc.Start.Column) ||
				(s.Line == loc.End.Line && s.Column >= loc.End.Column) || s.Line > loc.End.Line {
				kept = append(kept, e)
			}
		}
		errors = kept
	}
	if !allIrregulars.MatchString(sc.Text) {
		return linter.Listeners{"Program": func(ast.Node) {}}
	}
	listeners := linter.Listeners{
		"Program": func(node ast.Node) {
			for lineIndex, line := range sc.Lines {
				for _, m := range irregularWhitespace.FindAllStringIndex(line, -1) {
					errors = append(errors, irregular{
						node:  node,
						start: ast.Position{Line: lineIndex + 1, Column: utf16Index(line, m[0])},
						end:   ast.Position{Line: lineIndex + 1, Column: utf16Index(line, m[1])},
					})
				}
			}
			source := sc.Text
			linebreaks := lineBreakSequencesPattern.FindAllString(source, -1)
			lastLineIndex := -1
			for _, m := range irregularLineTerminators.FindAllString(source, -1) {
				lineIndex := -1
				for i := lastLineIndex + 1; i < len(linebreaks); i++ {
					if linebreaks[i] == m {
						lineIndex = i
						break
					}
				}
				column := 0
				if lineIndex >= 0 && lineIndex < len(sc.Lines) {
					column = len(utf16.Encode([]rune(sc.Lines[lineIndex])))
				}
				errors = append(errors, irregular{
					node:  node,
					start: ast.Position{Line: lineIndex + 1, Column: column},
					end:   ast.Position{Line: lineIndex + 2, Column: 0},
				})
				lastLineIndex = lineIndex
			}
		},
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			_, isString := node.Value.(string)
			if ((skipStrings && isString) || (skipRegExps && node.Regex != nil)) && allIrregulars.MatchString(node.Raw) {
				removeWhitespaceError(node.GetLoc())
			}
		},
		"TemplateElement": func(n ast.Node) {
			if skipTemplates && allIrregulars.MatchString(n.(*ast.TemplateElement).Value.Raw) {
				removeWhitespaceError(n.GetLoc())
			}
		},
		"JSXText": func(n ast.Node) {
			if skipJSXText && allIrregulars.MatchString(n.(*ast.JSXText).Raw) {
				removeWhitespaceError(n.GetLoc())
			}
		},
		"Program:exit": func(ast.Node) {
			if skipComments {
				for _, c := range sc.GetAllComments() {
					if allIrregulars.MatchString(c.Value) {
						removeWhitespaceError(c.Loc)
					}
				}
			}
			for _, e := range errors {
				end := e.end
				ctx.Report(linter.ReportDescriptor{Node: e.node, Loc: &linter.ReportLoc{Start: e.start, End: &end}, MessageID: "noIrregularWhitespace"})
			}
		},
	}
	return listeners
}

// utf16Len returns the length of s in UTF-16 code units.
func utf16Len(s string) int { return utf16Index(s, len(s)) }

// noNonoctalDecimalEscape ports no-nonoctal-decimal-escape.
func noNonoctalDecimalEscape(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	unicodeEscape := func(c byte) string { return `\u` + strconv.FormatInt(int64(c)+0x10000, 16)[1:] }
	createSuggestion := func(messageID string, r ast.Range, replacement string) linter.SuggestionDescriptor {
		return linter.SuggestionDescriptor{
			MessageID: messageID,
			Data:      map[string]any{"original": sc.Slice(r[0], r[1]), "replacement": replacement},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(r, replacement))
			},
		}
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if _, ok := node.Value.(string); !ok {
				return
			}
			raw := node.Raw
			if !strings.Contains(raw, `\8`) && !strings.Contains(raw, `\9`) {
				return
			}
			// This scan follows the sticky regular expression
			// /(?:[^\\]|(?<previousEscape>\\.))*?(?<decimalEscape>\\[89])/suy:
			// each match runs from the end of the previous one to the next
			// \8 or \9, and previousEscape is the escape sequence right
			// before it, if any.
			pos := 0
			for {
				previousEscape := ""
				i := pos
				found := false
				for i < len(raw) {
					if raw[i] == '\\' && i+1 < len(raw) && (raw[i+1] == '8' || raw[i+1] == '9') {
						found = true
						break
					}
					if raw[i] == '\\' && i+1 < len(raw) {
						_, size := utf8.DecodeRuneInString(raw[i+1:])
						previousEscape = raw[i : i+1+size]
						i += 1 + size
						continue
					}
					_, size := utf8.DecodeRuneInString(raw[i:])
					previousEscape = ""
					i += size
				}
				if !found {
					return
				}
				decimalEscape := raw[i : i+2]
				end := node.GetRange()[0] + utf16Len(raw[:i+2])
				start := end - 2
				decimalRange := ast.Range{start, end}
				var suggest []linter.SuggestionDescriptor
				if previousEscape == `\0` {
					// \0\8 would become a legacy octal escape \08 if the
					// backslash of \8 were removed.
					suggest = append(suggest,
						createSuggestion("refactor", ast.Range{start - 2, end}, unicodeEscape(0)+decimalEscape[1:]),
						createSuggestion("refactor", decimalRange, unicodeEscape(decimalEscape[1])),
					)
				} else {
					suggest = append(suggest, createSuggestion("refactor", decimalRange, decimalEscape[1:]))
				}
				suggest = append(suggest, createSuggestion("escapeBackslash", decimalRange, `\`+decimalEscape))
				endLoc := sc.GetLocFromIndex(end)
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: sc.GetLocFromIndex(start), End: &endLoc},
					MessageID: "decimalEscape",
					Data:      map[string]any{"decimalEscape": decimalEscape},
					Suggest:   suggest,
				})
				pos = i + 2
			}
		},
	}
}

// noUnsafeOptionalChaining ports no-unsafe-optional-chaining.
func noUnsafeOptionalChaining(ctx *linter.RuleContext) linter.Listeners {
	disallowArithmeticOperators, _ := ctx.ObjectOption(0)["disallowArithmeticOperators"].(bool)
	unsafeArithmetic := map[string]bool{"+": true, "-": true, "/": true, "*": true, "%": true, "**": true}
	unsafeAssignment := map[string]bool{"+=": true, "-=": true, "/=": true, "*=": true, "%=": true, "**=": true}
	isDestructuringPattern := func(node ast.Node) bool {
		return node != nil && (node.Type() == "ObjectPattern" || node.Type() == "ArrayPattern")
	}
	var checkUndefinedShortCircuit func(node ast.Node, messageID string)
	checkUndefinedShortCircuit = func(node ast.Node, messageID string) {
		switch n := node.(type) {
		case nil:
		case *ast.LogicalExpression:
			switch n.Operator {
			case "||", "??":
				checkUndefinedShortCircuit(n.Right, messageID)
			case "&&":
				checkUndefinedShortCircuit(n.Left, messageID)
				checkUndefinedShortCircuit(n.Right, messageID)
			}
		case *ast.SequenceExpression:
			checkUndefinedShortCircuit(n.Expressions[len(n.Expressions)-1], messageID)
		case *ast.ConditionalExpression:
			checkUndefinedShortCircuit(n.Consequent, messageID)
			checkUndefinedShortCircuit(n.Alternate, messageID)
		case *ast.AwaitExpression:
			checkUndefinedShortCircuit(n.Argument, messageID)
		case *ast.ChainExpression:
			ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: n})
		}
	}
	checkUnsafeUsage := func(node ast.Node) { checkUndefinedShortCircuit(node, "unsafeOptionalChain") }
	checkUnsafeArithmetic := func(node ast.Node) { checkUndefinedShortCircuit(node, "unsafeArithmetic") }
	return linter.Listeners{
		"AssignmentExpression, AssignmentPattern": func(node ast.Node) {
			switch n := node.(type) {
			case *ast.AssignmentExpression:
				if isDestructuringPattern(n.Left) {
					checkUnsafeUsage(n.Right)
				}
			case *ast.AssignmentPattern:
				if isDestructuringPattern(n.Left) {
					checkUnsafeUsage(n.Right)
				}
			}
		},
		"ClassDeclaration, ClassExpression": func(node ast.Node) {
			switch n := node.(type) {
			case *ast.ClassDeclaration:
				checkUnsafeUsage(n.SuperClass)
			case *ast.ClassExpression:
				checkUnsafeUsage(n.SuperClass)
			}
		},
		"CallExpression": func(n ast.Node) {
			if node := n.(*ast.CallExpression); !node.Optional {
				checkUnsafeUsage(node.Callee)
			}
		},
		"NewExpression": func(n ast.Node) { checkUnsafeUsage(n.(*ast.NewExpression).Callee) },
		"VariableDeclarator": func(n ast.Node) {
			if node := n.(*ast.VariableDeclarator); isDestructuringPattern(node.ID) {
				checkUnsafeUsage(node.Init)
			}
		},
		"MemberExpression": func(n ast.Node) {
			if node := n.(*ast.MemberExpression); !node.Optional {
				checkUnsafeUsage(node.Object)
			}
		},
		"TaggedTemplateExpression": func(n ast.Node) { checkUnsafeUsage(n.(*ast.TaggedTemplateExpression).Tag) },
		"ForOfStatement":           func(n ast.Node) { checkUnsafeUsage(n.(*ast.ForOfStatement).Right) },
		"SpreadElement": func(n ast.Node) {
			if parent := n.GetParent(); parent != nil && parent.Type() != "ObjectExpression" {
				checkUnsafeUsage(n.(*ast.SpreadElement).Argument)
			}
		},
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if node.Operator == "in" || node.Operator == "instanceof" {
				checkUnsafeUsage(node.Right)
			}
			if disallowArithmeticOperators && unsafeArithmetic[node.Operator] {
				checkUnsafeArithmetic(node.Right)
				checkUnsafeArithmetic(node.Left)
			}
		},
		"WithStatement": func(n ast.Node) { checkUnsafeUsage(n.(*ast.WithStatement).Object) },
		"UnaryExpression": func(n ast.Node) {
			if node := n.(*ast.UnaryExpression); disallowArithmeticOperators && unsafeArithmetic[node.Operator] {
				checkUnsafeArithmetic(node.Argument)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			if node := n.(*ast.AssignmentExpression); disallowArithmeticOperators && unsafeAssignment[node.Operator] {
				checkUnsafeArithmetic(node.Right)
			}
		},
	}
}
