package js

import (
	"strconv"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// quotePropsIsIDStart and quotePropsIsIDPart classify the characters of an
// identifier of ECMAScript 5 (Unicode ID_Start and ID_Continue, without
// characters outside the Basic Multilingual Plane, which acorn rejects
// for ecmaVersion 5).
func quotePropsIsIDStart(r rune) bool {
	if r == '$' || r == '_' {
		return true
	}
	if r > 0xFFFF {
		return false
	}
	switch r {
	case 0x1885, 0x1886, 0x2118, 0x212E, 0x309B, 0x309C:
		return true
	}
	return unicode.In(r, unicode.L, unicode.Nl)
}

func quotePropsIsIDPart(r rune) bool {
	if quotePropsIsIDStart(r) || r == 0x200C || r == 0x200D {
		return true
	}
	if r > 0xFFFF {
		return false
	}
	switch r {
	case 0x00B7, 0x0387, 0x19DA:
		return true
	}
	if r >= 0x1369 && r <= 0x1371 {
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc)
}

// quotePropsWord returns the word of s when s is one identifier name of
// ECMAScript 5, with \uXXXX escapes, which espree.tokenize gives as a
// single Identifier, Keyword, Null or Boolean token whose value is the
// word with the escapes decoded.
func quotePropsWord(s string) (string, bool) {
	runes := []rune(s)
	if len(runes) == 0 {
		return "", false
	}
	word := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); {
		r := runes[i]
		n := 1
		if r == '\\' {
			if i+6 > len(runes) || runes[i+1] != 'u' {
				return "", false
			}
			code, err := strconv.ParseUint(string(runes[i+2:i+6]), 16, 32)
			if err != nil {
				return "", false
			}
			r = rune(code)
			n = 6
		}
		if i == 0 && !quotePropsIsIDStart(r) || i > 0 && !quotePropsIsIDPart(r) {
			return "", false
		}
		word = append(word, r)
		i += n
	}
	return string(word), true
}

// quotePropsAreQuotesRedundant reports whether the value of a string key
// is one token, as espree.tokenize gives it, that may be a key without
// quotes: an identifier name, or a number written as String(number)
// writes it unless skipNumberLiterals is set (areQuotesRedundant).
func quotePropsAreQuotesRedundant(value string, skipNumberLiterals bool) bool {
	if _, ok := quotePropsWord(value); ok {
		return true
	}
	if skipNumberLiterals || value == "" || value[0] < '0' || value[0] > '9' {
		return false
	}
	return jsvalue.NumberToString(jsvalue.StringToNumber(value)) == value
}

// quoteProps ports quote-props.
func quoteProps(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode, _ := ctx.Option(0).(string)
	second := ctx.Option(1)
	options, _ := second.(map[string]any)
	keywords := options["keywords"] == true
	checkUnnecessary := second == nil || options["unnecessary"] != false
	numbers := options["numbers"] == true

	isStringKey := func(key ast.Node) bool {
		lit, ok := key.(*ast.Literal)
		if !ok {
			return false
		}
		_, isString := lit.Value.(string)
		return isString
	}
	keyValue := func(key ast.Node) any {
		if id, ok := key.(*ast.Identifier); ok {
			return id.Name
		}
		if lit, ok := key.(*ast.Literal); ok {
			return lit.Value
		}
		return nil
	}
	getUnquotedKey := func(key ast.Node) string {
		return jsvalue.ToString(keyValue(key))
	}
	getQuotedKey := func(key ast.Node) string {
		if isStringKey(key) {
			return sc.GetText(key)
		}
		return `"` + jsvalue.ToString(keyValue(key)) + `"`
	}

	checkUnnecessaryQuotes := func(node *ast.Property) {
		key := node.Key
		if node.Method || node.Computed || node.Shorthand {
			return
		}
		if isStringKey(key) {
			value := key.(*ast.Literal).Value.(string)
			if word, ok := quotePropsWord(value); ok && keywords && es3Keywords[word] {
				return
			}
			if checkUnnecessary && quotePropsAreQuotesRedundant(value, numbers) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unnecessarilyQuotedProperty",
					Data:      map[string]any{"property": value},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(key, getUnquotedKey(key)))
					},
				})
			}
		} else if id, ok := key.(*ast.Identifier); ok && keywords && es3Keywords[id.Name] {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unquotedReservedProperty",
				Data:      map[string]any{"property": id.Name},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(key, getQuotedKey(key)))
				},
			})
		} else if numbers && astutils.IsNumericLiteral(key) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unquotedNumericProperty",
				Data:      map[string]any{"property": keyValue(key)},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(key, getQuotedKey(key)))
				},
			})
		}
	}

	checkOmittedQuotes := func(node *ast.Property) {
		key := node.Key
		if node.Method || node.Computed || node.Shorthand || isStringKey(key) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "unquotedPropertyFound",
			Data:      map[string]any{"property": keyValue(key)},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(key, getQuotedKey(key)))
			},
		})
	}

	checkConsistency := func(node *ast.ObjectExpression, checkQuotesRedundancy bool) {
		var quotedProps, unquotedProps []*ast.Property
		keywordKeyName := ""
		necessaryQuotes := false
		for _, p := range node.Properties {
			property, ok := p.(*ast.Property)
			if !ok || property.Key == nil || property.Method || property.Computed || property.Shorthand {
				continue
			}
			key := property.Key
			if isStringKey(key) {
				quotedProps = append(quotedProps, property)
				if checkQuotesRedundancy {
					value := key.(*ast.Literal).Value.(string)
					word, _ := quotePropsWord(value)
					necessaryQuotes = necessaryQuotes || !quotePropsAreQuotesRedundant(value, false) || (keywords && es3Keywords[word])
				}
			} else if id, ok := key.(*ast.Identifier); ok && keywords && checkQuotesRedundancy && es3Keywords[id.Name] {
				unquotedProps = append(unquotedProps, property)
				necessaryQuotes = true
				keywordKeyName = id.Name
			} else {
				unquotedProps = append(unquotedProps, property)
			}
		}
		switch {
		case checkQuotesRedundancy && len(quotedProps) > 0 && !necessaryQuotes:
			for _, property := range quotedProps {
				key := property.Key
				ctx.Report(linter.ReportDescriptor{
					Node:      property,
					MessageID: "redundantQuoting",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(key, getUnquotedKey(key)))
					},
				})
			}
		case len(unquotedProps) > 0 && keywordKeyName != "":
			for _, property := range unquotedProps {
				key := property.Key
				ctx.Report(linter.ReportDescriptor{
					Node:      property,
					MessageID: "requireQuotesDueToReservedWord",
					Data:      map[string]any{"property": keywordKeyName},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(key, getQuotedKey(key)))
					},
				})
			}
		case len(quotedProps) > 0 && len(unquotedProps) > 0:
			for _, property := range unquotedProps {
				key := property.Key
				ctx.Report(linter.ReportDescriptor{
					Node:      property,
					MessageID: "inconsistentlyQuotedProperty",
					Data:      map[string]any{"key": keyValue(key)},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(key, getQuotedKey(key)))
					},
				})
			}
		}
	}

	return linter.Listeners{
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			if mode == "always" || mode == "" {
				checkOmittedQuotes(node)
			}
			if mode == "as-needed" {
				checkUnnecessaryQuotes(node)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			node := n.(*ast.ObjectExpression)
			if mode == "consistent" {
				checkConsistency(node, false)
			}
			if mode == "consistent-as-needed" {
				checkConsistency(node, true)
			}
		},
	}
}
