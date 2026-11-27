package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func missingUnicodeFlag(requireFlag, flags string) bool {
	switch requireFlag {
	case "v":
		return !strings.Contains(flags, "v")
	case "u":
		return !strings.Contains(flags, "u")
	}
	return !strings.Contains(flags, "u") && !strings.Contains(flags, "v")
}

// requireUnicodeRegExp ports require-unicode-regexp.
func requireUnicodeRegExp(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	requireFlag, _ := ctx.ObjectOption(0)["requireFlag"].(string)
	ecmaVersion := linter.LatestEcmaVersion
	if ctx.LanguageOptions != nil {
		ecmaVersion = ctx.LanguageOptions.EcmaVersion
	}
	validFlag := requireFlag
	if validFlag == "" {
		validFlag = "u"
	}
	replaceFlag := validFlag
	messageID, suggestMessageID := "requireUFlag", "addUFlag"
	if requireFlag == "v" {
		messageID, suggestMessageID = "requireVFlag", "addVFlag"
	}
	// otherFlag is the flag that the required flag replaces.
	otherFlag := "u"
	if requireFlag == "u" {
		otherFlag = "v"
	}
	return linter.Listeners{
		"Literal[regex]": func(n ast.Node) {
			node := n.(*ast.Literal)
			if !missingUnicodeFlag(requireFlag, node.Regex.Flags) {
				return
			}
			var suggest []linter.SuggestionDescriptor
			if astutils.IsValidWithUnicodeFlag(ecmaVersion, node.Regex.Pattern, validFlag) {
				suggest = []linter.SuggestionDescriptor{{
					MessageID: suggestMessageID,
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						regex := sc.GetText(node)
						slashPos := strings.LastIndex(regex, "/")
						if requireFlag != "" && strings.Contains(regex[slashPos:], otherFlag) {
							return linter.Fixes(f.ReplaceText(node, regex[:slashPos]+strings.Replace(regex[slashPos:], otherFlag, requireFlag, 1)))
						}
						return linter.Fixes(f.InsertTextAfter(node, replaceFlag))
					},
				}}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Suggest: suggest})
		},
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			tracker := astutils.NewReferenceTracker(s)
			traceMap := &astutils.TraceMap{}
			regExp := traceMap.Prop("RegExp")
			regExp.Call, regExp.Construct = true, true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				refNode := ref.Node
				args := callArguments(refNode)
				var patternNode, flagsNode ast.Node
				if len(args) > 0 {
					patternNode = args[0]
				}
				if len(args) > 1 {
					flagsNode = args[1]
				}
				if patternNode != nil && patternNode.Type() == "SpreadElement" {
					continue
				}
				var pattern, flags string
				var patternOK, flagsOK bool
				if patternNode != nil {
					pattern, patternOK = astutils.GetStringIfConstant(patternNode, s)
				}
				if flagsNode != nil {
					flags, flagsOK = astutils.GetStringIfConstant(flagsNode, s)
				}
				missingFlag := flagsNode == nil
				if flagsOK {
					missingFlag = missingUnicodeFlag(requireFlag, flags)
				}
				if !missingFlag {
					continue
				}
				var suggest []linter.SuggestionDescriptor
				if patternOK && astutils.IsValidWithUnicodeFlag(ecmaVersion, pattern, validFlag) {
					suggest = []linter.SuggestionDescriptor{{
						MessageID: suggestMessageID,
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							if flagsNode != nil {
								lit, isLit := flagsNode.(*ast.Literal)
								isStringLiteral := false
								if isLit {
									_, isStringLiteral = lit.Value.(string)
								}
								template, isTemplate := flagsNode.(*ast.TemplateLiteral)
								if !isStringLiteral && !isTemplate {
									// Concatenating a flag to other expressions is
									// not suggested.
									return nil
								}
								flagsNodeText := sc.GetText(flagsNode)
								if strings.Contains(flags, otherFlag) {
									// A u in an escape such as \uXXXX must not be
									// replaced.
									if isStringLiteral && strings.Contains(lit.Raw, "\\") {
										return nil
									}
									if isTemplate {
										if len(template.Expressions) > 0 {
											return nil
										}
										for _, q := range template.Quasis {
											if strings.Contains(q.(*ast.TemplateElement).Value.Raw, "\\") {
												return nil
											}
										}
									}
									return linter.Fixes(f.ReplaceText(flagsNode, strings.Replace(flagsNodeText, otherFlag, replaceFlag, 1)))
								}
								units := regexpp.ToUTF16(flagsNodeText)
								last := len(units) - 1
								return linter.Fixes(f.ReplaceText(flagsNode, regexpp.FromUTF16(units[:last])+replaceFlag+regexpp.FromUTF16(units[last:])))
							}
							penultimateToken := sc.GetLastToken(refNode, linter.Skip(1))
							text := `, "` + replaceFlag + `"`
							if astutils.IsCommaToken(penultimateToken) {
								text = ` "` + replaceFlag + `",`
							}
							return linter.Fixes(f.InsertTextAfter(penultimateToken, text))
						},
					}}
				}
				ctx.Report(linter.ReportDescriptor{Node: refNode.(linter.Locatable), MessageID: messageID, Suggest: suggest})
			}
		},
	}
}
