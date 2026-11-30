package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-template-expression", noUnnecessaryTemplateExpression) }

// backslashesBefore counts the backslashes that immediately precede
// offset i of s.
func backslashesBefore(s string, i int) int {
	n := 0
	for i > 0 && s[i-1] == '\\' {
		n++
		i--
	}
	return n
}

// endsWithUnescapedDollarSign reports whether s ends with a dollar sign
// preceded by an even number of backslashes.
func endsWithUnescapedDollarSign(s string) bool {
	return strings.HasSuffix(s, "$") && backslashesBefore(s, len(s)-1)%2 == 0
}

// escapeTemplateSequences puts a backslash before each ` and ${ of s
// that is preceded by an even number of backslashes, as upstream's
// replaceAll with evenNumOfBackslashesRegExp does.
func escapeTemplateSequences(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if (s[i] == '`' || (s[i] == '$' && i+1 < len(s) && s[i+1] == '{')) && backslashesBefore(s, i)%2 == 0 {
			b.WriteByte('\\')
			if s[i] == '$' {
				b.WriteString("${")
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// isTemplateWhitespace is /^\s*$/.test(s).
func isTemplateWhitespace(s string) bool {
	for _, r := range s {
		if !jsvalue.IsWhiteSpaceOrLineTerminator(r) {
			return false
		}
	}
	return true
}

func startsWithNewLine(s string) bool {
	loc := astutils.LineBreakPattern.FindStringIndex(s)
	return loc != nil && loc[0] == 0
}

func quasiRaw(n ast.Node) string {
	return n.(*ast.TemplateElement).Value.Raw
}

type interpolationInfo struct {
	interpolation ast.Node
	nextQuasi     ast.Node
	prevQuasi     ast.Node
}

// noUnnecessaryTemplateExpression ports no-unnecessary-template-expression.
func noUnnecessaryTemplateExpression(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	isEnumMemberType := func(t *tsapi.Type) bool {
		for _, part := range tu.TypeConstituents(t) {
			if symbol := part.Symbol(); symbol != nil && symbol.ValueDeclaration != nil && symbol.ValueDeclaration.Kind == tsapi.KindEnumMember {
				return true
			}
		}
		return false
	}
	isFixableIdentifier := func(n ast.Node) bool {
		id, ok := n.(*ast.Identifier)
		return ok && (id.Name == "undefined" || id.Name == "Infinity" || id.Name == "NaN")
	}
	hasCommentsBetweenQuasi := func(startQuasi, endQuasi ast.Node) bool {
		startToken := sc.GetTokenByRangeStart(startQuasi.GetRange()[0])
		if startToken == nil {
			panic(linter.TypeError("Non-null Assertion Failed: Expected to find a `${ for the opening template literal."))
		}
		endToken := sc.GetTokenByRangeStart(endQuasi.GetRange()[0])
		if endToken == nil {
			panic(linter.TypeError("Non-null Assertion Failed: Expected to find a } for the closing template literal."))
		}
		return sc.CommentsExistBetween(startToken, endToken)
	}
	quasisOf := func(node ast.Node) []ast.Node {
		if t, ok := node.(*ast.TemplateLiteral); ok {
			return t.Quasis
		}
		return node.(*ast.TSTemplateLiteralType).Quasis
	}
	getInterpolations := func(node ast.Node) []ast.Node {
		if t, ok := node.(*ast.TemplateLiteral); ok {
			return t.Expressions
		}
		return node.(*ast.TSTemplateLiteralType).Types
	}
	isTrivialInterpolation := func(node ast.Node) bool {
		quasis := quasisOf(node)
		return len(quasis) == 2 && quasiRaw(quasis[0]) == "" && quasiRaw(quasis[1]) == ""
	}
	getInterpolationInfos := func(node ast.Node) []interpolationInfo {
		quasis := quasisOf(node)
		var infos []interpolationInfo
		for i, interpolation := range getInterpolations(node) {
			infos = append(infos, interpolationInfo{interpolation: interpolation, nextQuasi: quasis[i+1], prevQuasi: quasis[i]})
		}
		return infos
	}
	getLiteral := func(n ast.Node) *ast.Literal {
		if t, ok := n.(*ast.TSLiteralType); ok {
			n = t.Literal
		}
		lit, _ := n.(*ast.Literal)
		return lit
	}
	getTemplateLiteral := func(n ast.Node) *ast.TemplateLiteral {
		if t, ok := n.(*ast.TSLiteralType); ok {
			n = t.Literal
		}
		tl, _ := n.(*ast.TemplateLiteral)
		return tl
	}
	rangeToLoc := func(start, end int) *linter.ReportLoc {
		e := sc.GetLocFromIndex(end)
		return &linter.ReportLoc{Start: sc.GetLocFromIndex(start), End: &e}
	}
	reportSingleInterpolation := func(node ast.Node) {
		interpolations := getInterpolations(node)
		r := interpolations[0].GetRange()
		ctx.Report(linter.ReportDescriptor{
			Loc:       rangeToLoc(r[0]-2, r[1]+1),
			MessageID: "noUnnecessaryTemplateExpression",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(node, tsutil.GetMovedNodeCode(sc, node, interpolations[0])))
			},
		})
	}
	literalIsWhitespaceString := func(lit *ast.Literal) bool {
		s, ok := lit.Value.(string)
		return ok && isTemplateWhitespace(s)
	}
	templateIsWhitespace := func(t *ast.TemplateLiteral) bool {
		return len(t.Quasis) == 1 && isTemplateWhitespace(quasiRaw(t.Quasis[0]))
	}
	isUnnecessaryValueInterpolation := func(info interpolationInfo) bool {
		if hasCommentsBetweenQuasi(info.prevQuasi, info.nextQuasi) {
			return false
		}
		if isFixableIdentifier(info.interpolation) {
			return true
		}
		if lit, ok := info.interpolation.(*ast.Literal); ok {
			if startsWithNewLine(quasiRaw(info.nextQuasi)) {
				return !literalIsWhitespaceString(lit)
			}
			return true
		}
		if t, ok := info.interpolation.(*ast.TemplateLiteral); ok {
			if startsWithNewLine(quasiRaw(info.nextQuasi)) {
				return !templateIsWhitespace(t)
			}
			return true
		}
		return false
	}
	isUnnecessaryTypeInterpolation := func(info interpolationInfo) bool {
		if hasCommentsBetweenQuasi(info.prevQuasi, info.nextQuasi) {
			return false
		}
		if lit := getLiteral(info.interpolation); lit != nil {
			if startsWithNewLine(quasiRaw(info.nextQuasi)) {
				return !literalIsWhitespaceString(lit)
			}
			return true
		}
		switch info.interpolation.(type) {
		case *ast.TSNullKeyword, *ast.TSUndefinedKeyword:
			return true
		}
		if t := getTemplateLiteral(info.interpolation); t != nil {
			if startsWithNewLine(quasiRaw(info.nextQuasi)) {
				return !templateIsWhitespace(t)
			}
			return true
		}
		return false
	}
	getReportDescriptors := func(infos []interpolationInfo) []linter.ReportDescriptor {
		nextCharacterIsOpeningCurlyBrace := false
		var descriptors []linter.ReportDescriptor
		for i := len(infos) - 1; i >= 0; i-- {
			interpolation, nextQuasi, prevQuasi := infos[i].interpolation, infos[i].nextQuasi, infos[i].prevQuasi
			var fixers []func(*linter.RuleFixer) []linter.Fix
			if raw := quasiRaw(nextQuasi); raw != "" {
				nextCharacterIsOpeningCurlyBrace = strings.HasPrefix(raw, "{")
			}
			literal := getLiteral(interpolation)
			templateLiteral := getTemplateLiteral(interpolation)
			if literal != nil {
				var escapedValue string
				if _, ok := literal.Value.(string); ok {
					escapedValue = literal.Raw[1 : len(literal.Raw)-1]
				} else {
					escapedValue = strings.ReplaceAll(tsutil.LiteralString(literal), `\`, `\\`)
				}
				escapedValue = escapeTemplateSequences(escapedValue)
				if nextCharacterIsOpeningCurlyBrace && endsWithUnescapedDollarSign(escapedValue) {
					escapedValue = escapedValue[:len(escapedValue)-1] + `\$`
				}
				if escapedValue != "" {
					nextCharacterIsOpeningCurlyBrace = strings.HasPrefix(escapedValue, "{")
				}
				value := escapedValue
				fixers = append(fixers, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(literal, value))
				})
			} else if templateLiteral != nil {
				r := templateLiteral.GetRange()
				if nextCharacterIsOpeningCurlyBrace && endsWithUnescapedDollarSign(quasiRaw(templateLiteral.Quasis[len(templateLiteral.Quasis)-1])) {
					fixers = append(fixers, func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{r[1] - 2, r[1] - 2}, `\`))
					})
				}
				if len(templateLiteral.Quasis) == 1 {
					if raw := quasiRaw(templateLiteral.Quasis[0]); raw != "" {
						nextCharacterIsOpeningCurlyBrace = strings.HasPrefix(raw, "{")
					}
				}
				fixers = append(fixers, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{r[0], r[0] + 1}), f.RemoveRange(ast.Range{r[1] - 1, r[1]}))
				})
			} else {
				nextCharacterIsOpeningCurlyBrace = false
			}
			if nextCharacterIsOpeningCurlyBrace && endsWithUnescapedDollarSign(quasiRaw(prevQuasi)) {
				end := prevQuasi.GetRange()[1]
				fixers = append(fixers, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{end - 3, end - 2}, `\$`))
				})
			}
			warnLocStart := prevQuasi.GetRange()[1] - 2
			warnLocEnd := nextQuasi.GetRange()[0] + 1
			ir := interpolation.GetRange()
			descriptors = append(descriptors, linter.ReportDescriptor{
				Loc:       rangeToLoc(warnLocStart, warnLocEnd),
				MessageID: "noUnnecessaryTemplateExpression",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					fixes := linter.Fixes(f.RemoveRange(ast.Range{warnLocStart, ir[0]}), f.RemoveRange(ast.Range{ir[1], warnLocEnd}))
					for _, fixer := range fixers {
						fixes = append(fixes, fixer(f)...)
					}
					return fixes
				},
			})
		}
		return descriptors
	}
	report := func(node ast.Node, isUnnecessary func(interpolationInfo) bool) {
		var infos []interpolationInfo
		for _, info := range getInterpolationInfos(node) {
			if isUnnecessary(info) {
				infos = append(infos, info)
			}
		}
		for _, d := range getReportDescriptors(infos) {
			ctx.Report(d)
		}
	}
	return linter.Listeners{
		"TemplateLiteral": func(n ast.Node) {
			node := n.(*ast.TemplateLiteral)
			if _, ok := node.GetParent().(*ast.TaggedTemplateExpression); ok {
				return
			}
			if isTrivialInterpolation(node) && !hasCommentsBetweenQuasi(node.Quasis[0], node.Quasis[1]) {
				constraintType, _ := tu.GetConstraintInfo(services.Checker(), services.GetTypeAtLocation(node.Expressions[0]))
				if constraintType != nil && tu.IsStringLike(constraintType) {
					reportSingleInterpolation(node)
					return
				}
			}
			report(node, isUnnecessaryValueInterpolation)
		},
		"TSTemplateLiteralType": func(n ast.Node) {
			node := n.(*ast.TSTemplateLiteralType)
			if isTrivialInterpolation(node) && !hasCommentsBetweenQuasi(node.Quasis[0], node.Quasis[1]) {
				constraintType, isTypeParameter := tu.GetConstraintInfo(services.Checker(), services.GetTypeAtLocation(node.Types[0]))
				if constraintType != nil && !isTypeParameter && tu.IsStringLike(constraintType) && !isEnumMemberType(constraintType) {
					reportSingleInterpolation(node)
					return
				}
			}
			report(node, isUnnecessaryTypeInterpolation)
		},
	}
}
