package js

import (
	"regexp"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var regexLiteralPrecedingTokens = map[string]bool{}

func init() {
	for _, t := range strings.Fields("( ; [ , = + * - ? ~ % ** ! typeof instanceof && || ?? return ... delete void in < > <= >= == === != !== << >> >>> & | ^ : { => *= <<= >>= >>>= ^= |= &= ??= ||= &&= **= += -= /= %= / do break continue debugger case throw") {
		regexLiteralPrecedingTokens[t] = true
	}
}

// regexLiteralSafeContent matches the patterns whose characters can be
// written in a regular expression literal as they are.
var regexLiteralSafeContent = regexp.MustCompile("^[-\\w\\\\\\[\\](){} \\t\\r\\n\\v\\f!@#$%^&*+=/~`.><?,'\"|:;]*$")

func regexLiteralEscape(character string) string {
	switch character {
	case "\n", "\\\n":
		return "\\n"
	case "\r", "\\\r":
		return "\\r"
	case "\t", "\\\t":
		return "\\t"
	case "\v", "\\\v":
		return "\\v"
	case "\f", "\\\f":
		return "\\f"
	case "/":
		return "\\/"
	}
	return ""
}

// preferRegexLiterals ports prefer-regex-literals.
func preferRegexLiterals(ctx *linter.RuleContext) linter.Listeners {
	disallowRedundantWrapping, _ := ctx.ObjectOption(0)["disallowRedundantWrapping"].(bool)
	sc := ctx.SourceCode
	ecmaVersion := linter.LatestEcmaVersion
	if ctx.LanguageOptions != nil {
		ecmaVersion = ctx.LanguageOptions.EcmaVersion
	}
	regexppEcmaVersion := min(ecmaVersion, regexpp.LatestEcmaVersion)
	if ecmaVersion <= 5 {
		regexppEcmaVersion = 5
	}

	isStringLiteral := func(node ast.Node) (string, bool) {
		if lit, ok := node.(*ast.Literal); ok {
			s, isString := lit.Value.(string)
			return s, isString
		}
		return "", false
	}
	isRegexLiteral := func(node ast.Node) (*ast.Literal, bool) {
		lit, ok := node.(*ast.Literal)
		return lit, ok && lit.Regex != nil
	}
	isStringRawTaggedStaticTemplateLiteral := func(node ast.Node) (*ast.TaggedTemplateExpression, bool) {
		tagged, ok := node.(*ast.TaggedTemplateExpression)
		if !ok || !astutils.IsSpecificMemberAccess(tagged.Tag, "String", "raw") {
			return nil, false
		}
		member := astutils.SkipChainExpression(tagged.Tag).(*ast.MemberExpression)
		return tagged, sc.IsGlobalReference(member.Object) && astutils.IsStaticTemplateLiteral(tagged.Quasi)
	}
	// getStringValue returns the value of a static string argument.
	getStringValue := func(node ast.Node) (string, bool) {
		if s, ok := isStringLiteral(node); ok {
			return s, true
		}
		if astutils.IsStaticTemplateLiteral(node) {
			cooked := node.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement).Value.Cooked
			if cooked == nil {
				return "", false
			}
			return *cooked, true
		}
		if tagged, ok := isStringRawTaggedStaticTemplateLiteral(node); ok {
			return tagged.Quasi.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement).Value.Raw, true
		}
		return "", false
	}
	isStaticString := func(node ast.Node) bool {
		_, isString := isStringLiteral(node)
		_, isRaw := isStringRawTaggedStaticTemplateLiteral(node)
		return isString || astutils.IsStaticTemplateLiteral(node) || isRaw
	}
	isValidRegexForEcmaVersion := func(pattern string, flags string) bool {
		validator := regexpp.NewValidator(regexpp.Options{EcmaVersion: regexppEcmaVersion}, nil)
		if validator.ValidatePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")}) != nil {
			return false
		}
		return flags == "" || validator.ValidateFlags(flags) == nil
	}
	sortedChars := func(s string) string {
		r := []rune(s)
		sort.Slice(r, func(i, j int) bool { return r[i] < r[j] })
		return string(r)
	}
	mergeRegexFlags := func(a, b string) string {
		var out strings.Builder
		seen := map[rune]bool{}
		for _, r := range a + b {
			if !seen[r] {
				seen[r] = true
				out.WriteRune(r)
			}
		}
		return out.String()
	}
	canFixTo := func(node ast.Node, pattern, flags string) bool {
		tokenBefore := sc.GetTokenBefore(node)
		return len(sc.GetCommentsInside(node)) == 0 &&
			(tokenBefore == nil || regexLiteralPrecedingTokens[tokenBefore.Value]) &&
			isValidRegexForEcmaVersion(pattern, flags)
	}
	getSafeOutput := func(node ast.Node, newRegExpValue string) string {
		tokenBefore, tokenAfter := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
		out := newRegExpValue
		if tokenBefore != nil && tokenBefore.Range[1] == node.GetRange()[0] {
			right, ok := astutils.FirstTokenOf(newRegExpValue)
			if !ok || !astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), right) {
				out = " " + out
			}
		}
		if tokenAfter != nil && node.GetRange()[1] == tokenAfter.Range[0] {
			left, ok := astutils.LastTokenOf(newRegExpValue)
			if !ok || !astutils.CanTokensBeAdjacent(left, astutils.TokenOf(tokenAfter)) {
				out += " "
			}
		}
		return out
	}
	replaceWith := func(refNode ast.Node, output string) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceText(refNode, getSafeOutput(refNode, output)))
		}
	}

	return linter.Listeners{
		"Program": func(node ast.Node) {
			tracker := astutils.NewReferenceTracker(sc.GetScope(node))
			traceMap := &astutils.TraceMap{}
			regExp := traceMap.Prop("RegExp")
			regExp.Call, regExp.Construct = true, true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				refNode := ref.Node
				args := callArguments(refNode)
				regexNode, firstIsRegex := (*ast.Literal)(nil), false
				if len(args) > 0 {
					regexNode, firstIsRegex = isRegexLiteral(args[0])
				}
				unnecessarilyWrapped := (len(args) == 1 && firstIsRegex) || (len(args) == 2 && firstIsRegex && isStaticString(args[1]))
				switch {
				case disallowRedundantWrapping && unnecessarilyWrapped:
					pattern := regexNode.Regex.Pattern
					if len(args) == 2 {
						var suggest []linter.SuggestionDescriptor
						argFlags, _ := getStringValue(args[1])
						if canFixTo(refNode, pattern, argFlags) {
							suggest = append(suggest, linter.SuggestionDescriptor{
								MessageID: "replaceWithLiteralAndFlags",
								Data:      map[string]any{"flags": argFlags},
								Fix:       replaceWith(refNode, "/"+pattern+"/"+argFlags),
							})
						}
						mergedFlags := mergeRegexFlags(regexNode.Regex.Flags, argFlags)
						if sortedChars(mergedFlags) != sortedChars(argFlags) && canFixTo(refNode, pattern, mergedFlags) {
							suggest = append(suggest, linter.SuggestionDescriptor{
								MessageID: "replaceWithIntendedLiteralAndFlags",
								Data:      map[string]any{"flags": mergedFlags},
								Fix:       replaceWith(refNode, "/"+pattern+"/"+mergedFlags),
							})
						}
						ctx.Report(linter.ReportDescriptor{Node: refNode.(linter.Locatable), MessageID: "unexpectedRedundantRegExpWithFlags", Suggest: suggest})
					} else {
						var suggest []linter.SuggestionDescriptor
						if canFixTo(refNode, pattern, regexNode.Regex.Flags) {
							suggest = append(suggest, linter.SuggestionDescriptor{
								MessageID: "replaceWithLiteral",
								Fix:       replaceWith(refNode, sc.GetText(regexNode)),
							})
						}
						ctx.Report(linter.ReportDescriptor{Node: refNode.(linter.Locatable), MessageID: "unexpectedRedundantRegExp", Suggest: suggest})
					}
				case (len(args) == 1 || len(args) == 2) && isStaticString(args[0]) && (len(args) == 1 || isStaticString(args[1])):
					regexContent, _ := getStringValue(args[0])
					flags := ""
					if len(args) > 1 {
						flags, _ = getStringValue(args[1])
					}
					noFix := !canFixTo(refNode, regexContent, flags) || !regexLiteralSafeContent.MatchString(regexContent)
					if regexContent != "" && !noFix {
						charIncrease := 0
						patternAST, err := regexpp.NewParser(regexpp.Options{EcmaVersion: regexppEcmaVersion}).ParsePattern(regexContent,
							&regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
						if err == nil {
							// The content is ASCII, so byte offsets are the
							// UTF-16 offsets of the AST.
							regexpp.Visit(patternAST, regexpp.Handlers{
								OnCharacterEnter: func(characterNode *regexpp.Node) {
									escaped := regexLiteralEscape(characterNode.Raw)
									if escaped == "" {
										return
									}
									regexContent = regexContent[:characterNode.Start+charIncrease] + escaped + regexContent[characterNode.End+charIncrease:]
									if len(characterNode.Raw) == 1 {
										charIncrease++
									}
								},
							})
						}
					}
					content := regexContent
					if content == "" {
						content = "(?:)"
					}
					newRegExpValue := "/" + content + "/" + flags
					var suggest []linter.SuggestionDescriptor
					if !noFix {
						suggest = []linter.SuggestionDescriptor{{MessageID: "replaceWithLiteral", Fix: replaceWith(refNode, newRegExpValue)}}
					}
					ctx.Report(linter.ReportDescriptor{Node: refNode.(linter.Locatable), MessageID: "unexpectedRegExp", Suggest: suggest})
				}
			}
		},
	}
}
