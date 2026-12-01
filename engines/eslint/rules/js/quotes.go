package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// quotesSetting is an entry of QUOTE_SETTINGS.
type quotesSetting struct {
	quote, alternateQuote, description string
}

var quotesSettings = map[string]quotesSetting{
	"double":   {quote: `"`, alternateQuote: "'", description: "doublequote"},
	"single":   {quote: "'", alternateQuote: `"`, description: "singlequote"},
	"backtick": {quote: "`", alternateQuote: `"`, description: "backtick"},
}

// quotesConvert switches the quotes of the source of a string literal or
// template literal to newQuote, escaping and unescaping only the quotes,
// "${" and, from a template literal, line breaks, as QUOTE_SETTINGS'
// convert does with the pattern
// /\\(\$\{|\r\n?|\n|.)|["'`]|\$\{|(\r\n?|\n)/gu.
func quotesConvert(newQuote, str string) string {
	runes := []rune(str)
	oldQuote := string(runes[0])
	if newQuote == oldQuote {
		return str
	}
	inner := runes[1 : len(runes)-1]
	var b strings.Builder
	b.WriteString(newQuote)
	newline := func(i int) int {
		if i < len(inner) && inner[i] == '\r' {
			if i+1 < len(inner) && inner[i+1] == '\n' {
				return 2
			}
			return 1
		}
		if i < len(inner) && inner[i] == '\n' {
			return 1
		}
		return 0
	}
	for i := 0; i < len(inner); {
		r := inner[i]
		var match, escaped string
		isNewline := false
		switch {
		case r == '\\' && i+2 < len(inner) && inner[i+1] == '$' && inner[i+2] == '{':
			match, escaped = `\${`, "${"
		case r == '\\' && newline(i+1) > 0:
			n := newline(i + 1)
			escaped = string(inner[i+1 : i+1+n])
			match = `\` + escaped
		case r == '\\' && i+1 < len(inner) && inner[i+1] != ' ' && inner[i+1] != ' ':
			escaped = string(inner[i+1])
			match = `\` + escaped
		case r == '"' || r == '\'' || r == '`':
			match = string(r)
		case r == '$' && i+1 < len(inner) && inner[i+1] == '{':
			match = "${"
		case newline(i) > 0:
			match = string(inner[i : i+newline(i)])
			isNewline = true
		default:
			b.WriteRune(r)
			i++
			continue
		}
		i += len([]rune(match))
		switch {
		case escaped != "" && (escaped == oldQuote || (oldQuote == "`" && escaped == "${")):
			b.WriteString(escaped)
		case match == newQuote || (newQuote == "`" && match == "${"):
			b.WriteString(`\` + match)
		case isNewline && oldQuote == "`":
			b.WriteString(`\n`)
		default:
			b.WriteString(match)
		}
	}
	b.WriteString(newQuote)
	return b.String()
}

// quotesHasUnescapedLinebreak reports whether raw has a line break preceded
// by an even number of backslashes (UNESCAPED_LINEBREAK_PATTERN).
func quotesHasUnescapedLinebreak(raw string) bool {
	runes := []rune(raw)
	for i, r := range runes {
		if r != '\r' && r != '\n' && r != ' ' && r != ' ' {
			continue
		}
		backslashes := 0
		for j := i - 1; j >= 0 && runes[j] == '\\'; j-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return true
		}
	}
	return false
}

// quotes ports quotes.
func quotes(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	quoteOption, _ := ctx.Option(0).(string)
	name := quoteOption
	if name == "" {
		name = "double"
	}
	settings, hasSettings := quotesSettings[name]
	options := ctx.Option(1)
	var allowTemplateLiterals, avoidEscape bool
	if m, ok := options.(map[string]any); ok {
		allowTemplateLiterals = m["allowTemplateLiterals"] == true
		avoidEscape = m["avoidEscape"] == true
	}
	if options == "avoid-escape" {
		avoidEscape = true
	}

	isJSXLiteral := func(node ast.Node) bool {
		switch node.GetParent().Type() {
		case "JSXAttribute", "JSXElement", "JSXFragment":
			return true
		}
		return false
	}
	isDirective := func(node ast.Node) bool {
		stmt, ok := node.(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		lit, ok := stmt.Expression.(*ast.Literal)
		if !ok {
			return false
		}
		_, isString := lit.Value.(string)
		return isString && !astutils.IsParenthesised(sc, lit)
	}
	isExpressionInOrJustAfterDirectivePrologue := func(node ast.Node) bool {
		if !astutils.IsTopLevelExpressionStatement(node.GetParent()) {
			return false
		}
		var body []ast.Node
		switch block := node.GetParent().GetParent().(type) {
		case *ast.Program:
			body = block.Body
		case *ast.BlockStatement:
			body = block.Body
		default:
			if b, ok := block.Prop("body"); ok {
				body, _ = b.([]ast.Node)
			}
		}
		for _, statement := range body {
			if statement == node.GetParent() {
				return true
			}
			if !isDirective(statement) {
				break
			}
		}
		return false
	}
	isAllowedAsNonBacktick := func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case *ast.ExpressionStatement:
			return !astutils.IsParenthesised(sc, node) && isExpressionInOrJustAfterDirectivePrologue(node)
		case *ast.Property:
			return parent.Key == node && !parent.Computed
		case *ast.PropertyDefinition:
			return parent.Key == node && !parent.Computed
		case *ast.MethodDefinition:
			return parent.Key == node && !parent.Computed
		case *ast.ImportDeclaration:
			return parent.Source == node
		case *ast.ExportNamedDeclaration:
			return parent.Source == node
		case *ast.ExportAllDeclaration:
			return parent.Exported == node || parent.Source == node
		case *ast.ImportSpecifier:
			return parent.Imported == node
		case *ast.ExportSpecifier:
			return parent.Local == node || parent.Exported == node
		}
		return false
	}
	isUsingFeatureOfTemplateLiteral := func(node *ast.TemplateLiteral) bool {
		if tagged, ok := node.GetParent().(*ast.TaggedTemplateExpression); ok && tagged.Quasi == node {
			return true
		}
		if len(node.Expressions) > 0 {
			return true
		}
		if len(node.Quasis) >= 1 {
			if quasi, ok := node.Quasis[0].(*ast.TemplateElement); ok && quotesHasUnescapedLinebreak(quasi.Value.Raw) {
				return true
			}
		}
		return false
	}

	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if _, isString := node.Value.(string); !hasSettings || !isString {
				return
			}
			rawVal := node.Raw
			isValid := (quoteOption == "backtick" && isAllowedAsNonBacktick(node)) ||
				isJSXLiteral(node) ||
				astutils.IsSurroundedBy(rawVal, settings.quote)
			if !isValid && avoidEscape {
				isValid = astutils.IsSurroundedBy(rawVal, settings.alternateQuote) && strings.Contains(rawVal, settings.quote)
			}
			if isValid {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "wrongQuotes",
				Data:      map[string]any{"description": settings.description},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// An octal or non-octal decimal escape sequence is a
					// syntax error in a template literal.
					if quoteOption == "backtick" && astutils.HasOctalOrNonOctalDecimalEscapeSequence(rawVal) {
						return nil
					}
					return linter.Fixes(f.ReplaceText(node, quotesConvert(settings.quote, node.Raw)))
				},
			})
		},
		"TemplateLiteral": func(n ast.Node) {
			node := n.(*ast.TemplateLiteral)
			if allowTemplateLiterals || quoteOption == "backtick" || isUsingFeatureOfTemplateLiteral(node) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "wrongQuotes",
				Data:      map[string]any{"description": settings.description},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// A template literal that is a statement of its own
					// would become a directive.
					if astutils.IsTopLevelExpressionStatement(node.GetParent()) && !astutils.IsParenthesised(sc, node) {
						return nil
					}
					return linter.Fixes(f.ReplaceText(node, quotesConvert(settings.quote, sc.GetText(node))))
				},
			})
		},
	}
}
