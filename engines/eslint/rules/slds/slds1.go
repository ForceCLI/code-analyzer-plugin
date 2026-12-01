package slds

// The deprecated no-deprecated-slds-classes rule and the SLDS 1 rules
// no-deprecated-tokens-slds1 and no-hardcoded-values-slds1 (hardcoded.go),
// which code analyzer's SLDS configuration elements do not turn on.

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isRuleEnabled is isRuleEnabled of utils/rule-utils.js: whether
// settings.sldsRules names the rule with a severity other than "off", 0 or
// false. The severity of a list is its first element.
func isRuleEnabled(ctx *linter.RuleContext, name string) bool {
	rules, _ := ctx.Settings["sldsRules"].(map[string]any)
	config, ok := rules[name]
	if !ok {
		return false
	}
	severity := config
	if list, ok := config.([]any); ok {
		severity = nil
		if len(list) > 0 {
			severity = list[0]
		}
	}
	switch s := severity.(type) {
	case string:
		return s != "off"
	case bool:
		return s
	case float64:
		return s != 0
	case int:
		return s != 0
	case int64:
		return s != 0
	}
	return true
}

// no-deprecated-slds-classes: the CSS visitor of no-deprecated-classes-
// slds2, unless the settings' sldsRules turn that rule on.
func noDeprecatedSldsClasses(ctx *linter.RuleContext) linter.Listeners {
	if isRuleEnabled(ctx, "@salesforce-ux/slds/no-deprecated-classes-slds2") {
		return linter.Listeners{}
	}
	return deprecatedClassesCSSVisitor(ctx)
}

// no-deprecated-tokens-slds1

var sldsHookPattern = mustRegexp(`--slds-[\w-]+`)

// sldsHookFallbackValue is getSldsHookFallbackValue: the SLDS value of a
// global hook, or of the hook its value refers to with var().
func sldsHookFallbackValue(hook string) string {
	values := loadSlds1Metadata().globalSldsValues
	value := values[hook]
	if value == "" || len(value) < 4 || value[:4] != "var(" {
		return value
	}
	if inner := sldsHookPattern.FindString(value); inner != "" {
		return values[inner]
	}
	return ""
}

// tokenReplacement is generateReplacement for a token of
// auraToLwcTokensMapping, whose values all start with --lwc-.
func tokenReplacement(lwcToken string) string {
	if entry, ok := loadMetadata().lwcToSlds[lwcToken]; ok {
		if hook, ok := entry.Replacement.(string); ok && len(hook) >= 7 && hook[:7] == "--slds-" {
			lwcFallback := "var(" + lwcToken + ")"
			if fallback := sldsHookFallbackValue(hook); fallback != "" {
				lwcFallback = "var(" + lwcToken + ", " + fallback + ")"
			}
			return "var(" + hook + ", " + lwcFallback + ")"
		}
	}
	return "var(" + lwcToken + ")"
}

// noDeprecatedTokensSlds1 reports the identifiers in token() and t() calls
// that auraToLwcTokensMapping maps to an --lwc- token. Upstream checks
// `token in auraToLwc`, which is also true for the names of
// Object.prototype's properties (constructor, toString, __proto__); it then
// throws a TypeError calling startsWith on them. The port looks up the
// mapping's own entries and ignores those names.
func noDeprecatedTokensSlds1(ctx *linter.RuleContext) linter.Listeners {
	auraToLwc := loadSlds1Metadata().auraToLwc
	handle := func(n csstree.Node, functionName string) {
		tokenName := ctx.SourceCode.CSSText(n)
		lwcToken, ok := auraToLwc[tokenName]
		if !ok || len(lwcToken) < 6 || lwcToken[:6] != "--lwc-" {
			return
		}
		call := functionName + "(" + tokenName + ")"
		replacement := tokenReplacement(lwcToken)
		offset := n.GetLoc().Start.Offset
		report(ctx, n.GetLoc(), "deprecatedToken", map[string]any{"oldValue": call, "newValue": replacement}, func() []linter.Fix {
			// The fix replaces the call only when the text around the
			// identifier is exactly functionName(tokenName).
			searchStart := max(0, offset-len(functionName)-1)
			searchEnd := min(offset+u16Len(tokenName)+1, ctx.SourceCode.Length())
			if searchEnd < searchStart || ctx.SourceCode.Slice(searchStart, searchEnd) != call {
				return nil
			}
			return replace(ast.Range{searchStart, searchStart + u16Len(call)}, replacement)
		})
	}
	return linter.Listeners{
		"Function[name='token'] Identifier": func(n csstree.Node) { handle(n, "token") },
		"Function[name='t'] Identifier":     func(n csstree.Node) { handle(n, "t") },
	}
}
