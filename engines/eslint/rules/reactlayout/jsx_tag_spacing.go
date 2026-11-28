package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-tag-spacing"] = jsxTagSpacing
}

// tokenBeforeClosingBracket ports getTokenBeforeClosingBracket for opening
// and closing elements: the last attribute, or the name.
func tokenBeforeClosingBracket(node ast.Node) ast.Node {
	if opening, ok := node.(*ast.JSXOpeningElement); ok {
		return reactutil.GetTokenBeforeClosingBracket(opening)
	}
	return reactutil.Child(node, "name")
}

func selfClosing(node ast.Node) bool {
	opening, ok := node.(*ast.JSXOpeningElement)
	return ok && opening.SelfClosing
}

func span(start, end ast.Position) *linter.ReportLoc {
	return &linter.ReportLoc{Start: start, End: &end}
}

// jsxTagSpacing ports jsx-tag-spacing: white space after <, before >,
// before /> and between / and > or < and / of JSX tags.
func jsxTagSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := map[string]string{"closingSlash": "never", "beforeSelfClosing": "always", "afterOpening": "never", "beforeClosing": "allow"}
	for k, v := range ctx.ObjectOption(0) {
		if s, ok := v.(string); ok {
			options[k] = s
		} else {
			options[k] = ""
		}
	}
	report := func(node ast.Node, messageID string, loc *linter.ReportLoc, fix func(*linter.RuleFixer) []linter.Fix) {
		ctx.Report(linter.ReportDescriptor{Node: node, Loc: loc, MessageID: messageID, Fix: fix})
	}
	validateClosingSlash := func(node ast.Node, option string) {
		if selfClosing(node) {
			last := sc.GetLastTokens(node, linter.Count(2))
			adjacent := !sc.IsSpaceBetweenTokens(last[0], last[1])
			loc := span(last[0].Loc.Start, last[1].Loc.End)
			if option == "never" && !adjacent {
				report(node, "selfCloseSlashNoSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{last[0].Range[1], last[1].Range[0]}))
				})
			} else if option == "always" && adjacent {
				report(node, "selfCloseSlashNeedSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(last[1], " "))
				})
			}
			return
		}
		first := sc.GetFirstTokens(node, linter.Count(2))
		adjacent := !sc.IsSpaceBetweenTokens(first[0], first[1])
		loc := span(first[0].Loc.Start, first[1].Loc.End)
		if option == "never" && !adjacent {
			report(node, "closeSlashNoSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.RemoveRange(ast.Range{first[0].Range[1], first[1].Range[0]}))
			})
		} else if option == "always" && adjacent {
			report(node, "closeSlashNeedSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBefore(first[1], " "))
			})
		}
	}
	validateBeforeSelfClosing := func(node ast.Node, option string) {
		leftToken := tokenBeforeClosingBracket(node)
		closingSlash := sc.GetTokenAfter(leftToken)
		if node.GetLoc().Start.Line != node.GetLoc().End.Line && option == "proportional-always" {
			if leftToken.GetLoc().End.Line == closingSlash.Loc.Start.Line {
				report(node, "beforeSelfCloseNeedNewline", linter.LocAt(leftToken.GetLoc().End), func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(closingSlash, "\n"))
				})
				return
			}
		}
		if leftToken.GetLoc().End.Line != closingSlash.Loc.Start.Line {
			return
		}
		adjacent := !sc.IsSpaceBetweenTokens(leftToken, closingSlash)
		if (option == "always" || option == "proportional-always") && adjacent {
			report(node, "beforeSelfCloseNeedSpace", linter.LocAt(closingSlash.Loc.Start), func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBefore(closingSlash, " "))
			})
		} else if option == "never" && !adjacent {
			report(node, "beforeSelfCloseNoSpace", linter.LocAt(closingSlash.Loc.Start), func(f *linter.RuleFixer) []linter.Fix {
				previous := sc.GetTokenBefore(closingSlash)
				return linter.Fixes(f.RemoveRange(ast.Range{previous.Range[1], closingSlash.Range[0]}))
			})
		}
	}
	validateAfterOpening := func(node ast.Node, option string) {
		name := reactutil.Child(node, "name")
		openingToken := sc.GetTokenBefore(name)
		if option == "allow-multiline" && openingToken.Loc.Start.Line != name.GetLoc().Start.Line {
			return
		}
		adjacent := !sc.IsSpaceBetweenTokens(openingToken, name)
		loc := span(openingToken.Loc.Start, name.GetLoc().Start)
		if option == "never" || option == "allow-multiline" {
			if !adjacent {
				report(node, "afterOpenNoSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{openingToken.Range[1], name.GetRange()[0]}))
				})
			}
		} else if option == "always" && adjacent {
			report(node, "afterOpenNeedSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBefore(name, " "))
			})
		}
	}
	validateBeforeClosing := func(node ast.Node, option string) {
		if selfClosing(node) {
			return
		}
		var leftToken linter.Locatable
		if option == "proportional-always" {
			leftToken = tokenBeforeClosingBracket(node)
		} else {
			leftToken = sc.GetLastTokens(node, linter.Count(2))[0]
		}
		closingToken := sc.GetTokenAfter(leftToken)
		if node.GetLoc().Start.Line != node.GetLoc().End.Line && option == "proportional-always" {
			if leftToken.GetLoc().End.Line == closingToken.Loc.Start.Line {
				report(node, "beforeCloseNeedNewline", linter.LocAt(leftToken.GetLoc().End), func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(closingToken, "\n"))
				})
				return
			}
		}
		if leftToken.GetLoc().Start.Line != closingToken.Loc.Start.Line {
			return
		}
		adjacent := !sc.IsSpaceBetweenTokens(leftToken, closingToken)
		loc := span(leftToken.GetLoc().End, closingToken.Loc.Start)
		switch {
		case option == "never" && !adjacent:
			report(node, "beforeCloseNoSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.RemoveRange(ast.Range{leftToken.GetRange()[1], closingToken.Range[0]}))
			})
		case option == "always" && adjacent,
			option == "proportional-always" && node.Type() == "JSXOpeningElement" && adjacent != (node.GetLoc().Start.Line == node.GetLoc().End.Line):
			report(node, "beforeCloseNeedSpace", loc, func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBefore(closingToken, " "))
			})
		}
	}
	return linter.Listeners{
		"JSXOpeningElement": func(node ast.Node) {
			if options["closingSlash"] != "allow" && selfClosing(node) {
				validateClosingSlash(node, options["closingSlash"])
			}
			if options["afterOpening"] != "allow" {
				validateAfterOpening(node, options["afterOpening"])
			}
			if options["beforeSelfClosing"] != "allow" && selfClosing(node) {
				validateBeforeSelfClosing(node, options["beforeSelfClosing"])
			}
			if options["beforeClosing"] != "allow" {
				validateBeforeClosing(node, options["beforeClosing"])
			}
		},
		"JSXClosingElement": func(node ast.Node) {
			if options["afterOpening"] != "allow" {
				validateAfterOpening(node, options["afterOpening"])
			}
			if options["closingSlash"] != "allow" {
				validateClosingSlash(node, options["closingSlash"])
			}
			if options["beforeClosing"] != "allow" {
				validateBeforeClosing(node, options["beforeClosing"])
			}
		},
	}
}
