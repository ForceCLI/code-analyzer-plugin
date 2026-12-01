// Package slds ports the 17 rules of @salesforce-ux/eslint-plugin-slds
// 1.2.1: the 14 that Salesforce Code Analyzer 5.16.0's SLDS configuration
// elements turn on, the deprecated no-deprecated-slds-classes, and
// no-deprecated-tokens-slds1 and no-hardcoded-values-slds1, with the
// helpers of the plugin's build/utils, the metadata of
// @salesforce-ux/sds-metadata 1.2.1 and the part of chroma-js 3.2.0 they
// use. CSS files are parsed with skyfire's csstree package (the tree of
// @eslint/css), HTML files with skyfire's eshtml package (the tree of
// @html-eslint/parser).
//
// Where an upstream rule computes a wrong location or fix, the port
// computes the one the rule intends; each such difference is listed in
// PORT_NOTES.md ("Upstream Rule Bugs the Port Does Not Reproduce") and has
// a case in testdata/differences.json.
package slds

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"@salesforce-ux/slds/enforce-bem-usage":                        enforceBemUsage,
	"@salesforce-ux/slds/no-deprecated-classes-slds2":              noDeprecatedClassesSlds2,
	"@salesforce-ux/slds/modal-close-button-issue":                 modalCloseButtonIssue,
	"@salesforce-ux/slds/no-slds-class-overrides":                  noSldsClassOverrides,
	"@salesforce-ux/slds/lwc-token-to-slds-hook":                   lwcTokenToSldsHook,
	"@salesforce-ux/slds/enforce-sds-to-slds-hooks":                enforceSdsToSldsHooks,
	"@salesforce-ux/slds/no-sldshook-fallback-for-lwctoken":        noSldsHookFallbackForLwcToken,
	"@salesforce-ux/slds/no-unsupported-hooks-slds2":               noUnsupportedHooksSlds2,
	"@salesforce-ux/slds/no-slds-var-without-fallback":             noSldsVarWithoutFallback,
	"@salesforce-ux/slds/no-slds-namespace-for-custom-hooks":       noSldsNamespaceForCustomHooks,
	"@salesforce-ux/slds/enforce-component-hook-naming-convention": enforceComponentHookNamingConvention,
	"@salesforce-ux/slds/no-slds-private-var":                      noSldsPrivateVar,
	"@salesforce-ux/slds/no-hardcoded-values-slds2":                noHardcodedValuesSlds2,
	"@salesforce-ux/slds/reduce-annotations":                       reduceAnnotations,
	"@salesforce-ux/slds/no-deprecated-slds-classes":               noDeprecatedSldsClasses,
	"@salesforce-ux/slds/no-deprecated-tokens-slds1":               noDeprecatedTokensSlds1,
	"@salesforce-ux/slds/no-hardcoded-values-slds1":                noHardcodedValuesSlds1,
}

// isCSSFile is the check of the rules that have an HTML and a CSS visitor:
// filename.endsWith(".css") || filename.endsWith(".scss").
func isCSSFile(ctx *linter.RuleContext) bool {
	return strings.HasSuffix(ctx.Filename, ".css") || strings.HasSuffix(ctx.Filename, ".scss")
}

func report(ctx *linter.RuleContext, loc *csstree.Loc, messageID string, data map[string]any, fix func() []linter.Fix) {
	d := linter.ReportDescriptor{Loc: linter.CSSReportLoc(*loc), MessageID: messageID, Data: data}
	if fix != nil {
		d.Fix = func(*linter.RuleFixer) []linter.Fix { return fix() }
	}
	ctx.Report(d)
}

func replace(r ast.Range, text string) []linter.Fix {
	return []linter.Fix{{Range: r, Text: text}}
}

// valueLoc returns the location of a part of a declaration value from its
// positions in the value text, as CSSTree gives them for a parse of the
// text alone.
func valueLoc(value *csstree.Loc, start, end position) *csstree.Loc {
	abs := func(p position) csstree.Position {
		column := p.Column
		if p.Line == 1 {
			column = value.Start.Column + p.Column - 1
		}
		return csstree.Position{Offset: value.Start.Offset + p.Offset, Line: value.Start.Line + p.Line - 1, Column: column}
	}
	return &csstree.Loc{Start: abs(start), End: abs(end)}
}

func declarationValue(ctx *linter.RuleContext, decl *csstree.Declaration) (string, *csstree.Loc) {
	if decl.Value == nil || decl.Value.GetLoc() == nil {
		return "", nil
	}
	return ctx.SourceCode.CSSText(decl.Value), decl.Value.GetLoc()
}

func asDeclaration(n csstree.Node) *csstree.Declaration {
	d, _ := n.(*csstree.Declaration)
	return d
}

// no-slds-class-overrides

func noSldsClassOverrides(ctx *linter.RuleContext) linter.Listeners {
	classes := loadMetadata().sldsPlusClasses
	return linter.Listeners{
		"SelectorList Selector": func(n csstree.Node) {
			sel, ok := n.(*csstree.Selector)
			if !ok {
				return
			}
			var last *csstree.ClassSelector
			for _, c := range sel.Children {
				if cs, ok := c.(*csstree.ClassSelector); ok {
					last = cs
				}
			}
			if last != nil && strings.HasPrefix(last.Name, "slds-") && classes[last.Name] {
				report(ctx, last.GetLoc(), "sldsClassOverride", map[string]any{"className": last.Name}, nil)
			}
		},
	}
}

// no-deprecated-classes-slds2 (CSS visitor: createCssVisitor of
// no-deprecated-slds-classes.js)

func deprecatedClassesCSSVisitor(ctx *linter.RuleContext) linter.Listeners {
	deprecated := loadMetadata().deprecatedClassSet
	return linter.Listeners{
		"SelectorList Selector ClassSelector": func(n csstree.Node) {
			text := ctx.SourceCode.CSSText(n)
			if text == "" {
				return
			}
			className := u16Slice(text, 1, u16Len(text))
			if className != "" && deprecated[className] {
				report(ctx, n.GetLoc(), "deprecatedClass", map[string]any{"className": className}, nil)
			}
		},
	}
}

// lwc-token-to-slds-hook

func lwcRecommendation(token string) (recommendation any, category string, has bool) {
	entry, ok := loadMetadata().lwcToSlds[token]
	if ok {
		recommendation = entry.Replacement
	}
	switch r := recommendation.(type) {
	case nil:
		category = "empty"
	case string:
		switch {
		case r == "" || r == "--":
			category = "empty"
		case strings.HasPrefix(r, "--slds-"):
			category = "slds_token"
		default:
			category = "raw_value"
		}
	case []any:
		category = "array"
	default:
		category = "raw_value"
	}
	return recommendation, category, ok && category != "empty"
}

func ignoreLwcToken(token string) bool {
	if !strings.HasPrefix(token, "--lwc-") {
		return true
	}
	entry, ok := loadMetadata().lwcToSlds[token]
	return !ok || entry.ContinueToUse
}

func lwcMessage(token string, category string, recommendation any) (string, map[string]any) {
	r, isString := recommendation.(string)
	if recommendation == nil || isString && r == "" {
		return "errorWithNoRecommendation", map[string]any{"oldValue": token}
	}
	switch category {
	case "array":
		var hooks []string
		for _, h := range recommendation.([]any) {
			if s, ok := h.(string); ok {
				hooks = append(hooks, s)
			}
		}
		return "errorWithStyleHooks", map[string]any{"oldValue": token, "newValue": formatSuggestionHooks(hooks)}
	case "slds_token":
		return "errorWithStyleHooks", map[string]any{"oldValue": token, "newValue": r}
	}
	return "errorWithReplacement", map[string]any{"oldValue": token, "newValue": recommendation}
}

func lwcTokenToSldsHook(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil {
				return
			}
			loc := decl.GetLoc()
			property := decl.Property
			if strings.HasPrefix(property, "--lwc-") && !ignoreLwcToken(property) {
				recommendation, category, has := lwcRecommendation(property)
				messageID, data := lwcMessage(property, category, recommendation)
				var fix func() []linter.Fix
				if has && category == "slds_token" {
					start := loc.Start.Offset
					text := recommendation.(string)
					fix = func() []linter.Fix { return replace(ast.Range{start, start + u16Len(property)}, text) }
				}
				report(ctx, loc, messageID, data, fix)
			}
			valueText, vloc := declarationValue(ctx, decl)
			if valueText == "" {
				return
			}
			forEachLwcVariable(valueText, func(v cssVariable, start, end position) {
				if ignoreLwcToken(v.name) {
					return
				}
				recommendation, category, has := lwcRecommendation(v.name)
				messageID, data := lwcMessage(v.name, category, recommendation)
				var suggested string
				hasSuggestion := false
				if has {
					switch category {
					case "slds_token":
						fallback := ""
						if v.hasFallback {
							call := u16Slice(valueText, start.Offset, end.Offset)
							if i := strings.Index(call, ","); i >= 0 {
								fallback = trimJS(call[i+1 : len(call)-1])
							}
						}
						original := "var(" + v.name + ")"
						if fallback != "" {
							original = "var(" + v.name + ", " + fallback + ")"
						}
						suggested = "var(" + recommendation.(string) + ", " + original + ")"
						hasSuggestion = true
					case "raw_value":
						if s, ok := recommendation.(string); ok {
							suggested, hasSuggestion = s, true
						}
					}
				}
				rangeStart := vloc.Start.Offset + start.Offset
				rangeEnd := vloc.Start.Offset + end.Offset
				var fix func() []linter.Fix
				if hasSuggestion {
					fix = func() []linter.Fix { return replace(ast.Range{rangeStart, rangeEnd}, suggested) }
				}
				report(ctx, valueLoc(vloc, start, end), messageID, data, fix)
			})
		},
	}
}

// enforce-sds-to-slds-hooks

func toSldsToken(token string) string { return strings.Replace(token, "--sds-", "--slds-", 1) }

func enforceSdsToSldsHooks(ctx *linter.RuleContext) linter.Listeners {
	hooks := loadMetadata().sldsPlusGlobalAndComponent
	ignore := func(token string) bool {
		return !strings.HasPrefix(token, "--sds-") || !hooks[toSldsToken(token)]
	}
	reportAndFix := func(n csstree.Node, oldValue, suggested string) {
		loc := n.GetLoc()
		report(ctx, loc, "replaceSdsWithSlds", map[string]any{"oldValue": oldValue, "suggestedMatch": suggested}, func() []linter.Fix {
			if _, ok := n.(*csstree.Declaration); ok {
				start := loc.Start.Offset
				end := start + u16Len(oldValue)
				if ctx.SourceCode.Slice(start, end) == oldValue {
					return replace(ast.Range{start, end}, suggested)
				}
			}
			return replace(linter.CSSRange(n), suggested)
		})
	}
	return linter.Listeners{
		"Declaration[property=/^--sds-/]": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil || ignore(decl.Property) {
				return
			}
			reportAndFix(decl, decl.Property, toSldsToken(decl.Property))
		},
		"Function[name='var'] Identifier[name=/^--sds-/]": func(n csstree.Node) {
			id, ok := n.(*csstree.Identifier)
			if !ok || ignore(id.Name) {
				return
			}
			reportAndFix(id, id.Name, toSldsToken(id.Name))
		},
	}
}

// no-sldshook-fallback-for-lwctoken

var varFallbackPattern = mustRegexp(`var\(([^,)]+)`)

func noSldsHookFallbackForLwcToken(ctx *linter.RuleContext) linter.Listeners {
	hooks := loadMetadata().sldsPlusGlobalAndComponent
	return linter.Listeners{
		"Function[name='var'] Identifier[name=/^--lwc-/]": func(n csstree.Node) {
			id, ok := n.(*csstree.Identifier)
			if !ok {
				return
			}
			fn, ok := ctx.SourceCode.CSSParent(n).(*csstree.Function)
			if !ok {
				return
			}
			foundComma := false
			var fallback *csstree.Raw
			for _, c := range fn.Children {
				if op, ok := c.(*csstree.Operator); ok && op.Value == "," {
					foundComma = true
					continue
				}
				if raw, ok := c.(*csstree.Raw); ok && foundComma {
					fallback = raw
					break
				}
			}
			if fallback == nil {
				return
			}
			m := varFallbackPattern.FindStringSubmatch(trimJS(fallback.Value))
			if m == nil {
				return
			}
			sldsToken := m[1]
			normalized := strings.Replace(sldsToken, "--sds-", "--slds-", 1)
			if strings.HasPrefix(id.Name, "--lwc-") && strings.HasPrefix(normalized, "--slds-") && hooks[normalized] {
				report(ctx, id.GetLoc(), "unsupportedFallback", map[string]any{"lwcToken": id.Name, "sldsToken": sldsToken}, nil)
			}
		},
	}
}

// no-unsupported-hooks-slds2

func noUnsupportedHooksSlds2(ctx *linter.RuleContext) linter.Listeners {
	deprecated := loadMetadata().deprecatedStylingHooks
	return linter.Listeners{
		"Declaration[property=/^--s(lds|ds)-/]": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil || !deprecated[decl.Property] {
				return
			}
			report(ctx, decl.GetLoc(), "deprecated", map[string]any{"token": decl.Property}, nil)
		},
		"Function[name='var'] Identifier[name=/^--s(lds|ds)-/]": func(n csstree.Node) {
			id, ok := n.(*csstree.Identifier)
			if !ok || !deprecated[id.Name] {
				return
			}
			report(ctx, id.GetLoc(), "deprecated", map[string]any{"token": id.Name}, nil)
		},
	}
}

// no-slds-var-without-fallback

func noSldsVarWithoutFallback(ctx *linter.RuleContext) linter.Listeners {
	fallbacks := loadMetadata().slds1ExcludedVars
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil {
				return
			}
			valueText, _ := declarationValue(ctx, decl)
			if valueText == "" {
				return
			}
			type variable struct {
				name, fallback string
				start, end     int
			}
			var needing []variable
			forEachSldsVariable(valueText, func(v cssVariable, start, end position) {
				if v.hasFallback {
					return
				}
				fallback := fallbacks[v.name]
				if fallback == "" {
					return
				}
				needing = append(needing, variable{v.name, fallback, start.Offset, end.Offset})
			})
			if len(needing) == 0 {
				return
			}
			sorted := append([]variable{}, needing...)
			sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].start > sorted[j].start })
			newValue := valueText
			for _, v := range sorted {
				newValue = u16Slice(newValue, 0, v.start) + "var(" + v.name + ", " + v.fallback + ")" + u16Slice(newValue, v.end, u16Len(newValue))
			}
			valueRange := linter.CSSRange(decl.Value)
			// The variables are reported in the order of the sort, which
			// sorts the list in place.
			for _, v := range sorted {
				report(ctx, decl.GetLoc(), "varWithoutFallback", map[string]any{"cssVar": v.name, "recommendation": v.fallback}, func() []linter.Fix {
					return replace(valueRange, newValue)
				})
			}
		},
	}
}

// no-slds-namespace-for-custom-hooks

func noSldsNamespaceForCustomHooks(ctx *linter.RuleContext) linter.Listeners {
	hooks := loadMetadata().sldsPlusAll
	ignore := func(token string) bool {
		if strings.HasPrefix(token, "--sds-") || strings.HasPrefix(token, "--slds-") {
			return hooks[toSldsToken(token)]
		}
		return true
	}
	withoutNamespace := func(token string) string {
		return strings.Replace(strings.Replace(token, "--slds-", "", 1), "--sds-", "", 1)
	}
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil {
				return
			}
			property := decl.Property
			if (strings.HasPrefix(property, "--slds-") || strings.HasPrefix(property, "--sds-")) && !ignore(property) {
				report(ctx, decl.GetLoc(), "customHookNamespace", map[string]any{"token": property, "tokenWithoutNamespace": withoutNamespace(property)}, nil)
			}
			valueText, vloc := declarationValue(ctx, decl)
			if valueText == "" {
				return
			}
			forEachNamespacedVariable(valueText, func(v cssVariable, start, end position) {
				if ignore(v.name) {
					return
				}
				report(ctx, valueLoc(vloc, start, end), "customHookNamespace", map[string]any{"token": v.name, "tokenWithoutNamespace": withoutNamespace(v.name)}, nil)
			})
		},
	}
}

// enforce-component-hook-naming-convention

func enforceComponentHookNamingConvention(ctx *linter.RuleContext) linter.Listeners {
	deprecated := loadMetadata().slds1DeprecatedComponentHooks
	return linter.Listeners{
		"Declaration[property=/^--slds-c-/], Function[name='var'] Identifier[name=/^--slds-c-/]": func(n csstree.Node) {
			var hook string
			switch x := n.(type) {
			case *csstree.Declaration:
				hook = x.Property
			case *csstree.Identifier:
				hook = x.Name
			default:
				return
			}
			suggested, ok := deprecated[hook]
			if !strings.HasPrefix(hook, "--slds-c-") || !ok {
				return
			}
			report(ctx, n.GetLoc(), "replace", map[string]any{"oldValue": hook, "suggestedMatch": suggested}, func() []linter.Fix {
				if _, ok := n.(*csstree.Declaration); ok {
					text := ctx.SourceCode.CSSText(n)
					colon := strings.Index(text, ":")
					return replace(linter.CSSRange(n), suggested+text[colon:])
				}
				return replace(linter.CSSRange(n), suggested)
			})
		},
	}
}

// no-slds-private-var

func noSldsPrivateVar(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := asDeclaration(n)
			if decl == nil || !strings.HasPrefix(decl.Property, "--_slds-") {
				return
			}
			report(ctx, decl.GetLoc(), "privateVar", map[string]any{"prop": decl.Property}, func() []linter.Fix {
				newProperty := strings.Replace(decl.Property, "--_slds-", "--slds-", 1)
				text := strings.Replace(ctx.SourceCode.CSSText(decl), decl.Property, newProperty, 1)
				return replace(linter.CSSRange(decl), text)
			})
		},
	}
}

// reduce-annotations

var sldsAnnotations = []string{"@sldsValidatorIgnoreNextLine", "@sldsValidatorAllow", "@sldsValidatorIgnore"}

func reduceAnnotations(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"StyleSheet": func(csstree.Node) {
			for _, comment := range ctx.SourceCode.CSSComments() {
				content := trimJS(comment.Value)
				for _, annotation := range sldsAnnotations {
					if strings.HasPrefix(content, annotation) {
						report(ctx, comment.GetLoc(), "removeAnnotation", nil, nil)
						break
					}
				}
			}
		},
	}
}
