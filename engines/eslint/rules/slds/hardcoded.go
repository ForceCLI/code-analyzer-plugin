package slds

// no-hardcoded-values-slds2 and no-hardcoded-values-slds1:
// build/rules/v9/no-hardcoded-values/ (noHardcodedValueRule.js and the
// color, density, font and box-shadow handlers) with handleShorthandAutoFix
// of hardcoded-shared-utils.js. The two rules differ only in the
// valueToStylingHooks metadata they read.

import (
	"regexp"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/csstree"
)

type hardcodedOptions struct {
	reportNumericValue string
	customMapping      []customMappingEntry
	preferPaletteHook  bool
}

func stringList(v any) []string {
	list, _ := v.([]any)
	var result []string
	for _, x := range list {
		result = append(result, jsvalue.ToString(x))
	}
	return result
}

// readHardcodedOptions reads the rule's options. The entries of
// customMapping are read in the order of jsvalue.OwnKeys of their sorted
// names, since the linter gives option objects as Go maps.
func readHardcodedOptions(ctx *linter.RuleContext) hardcodedOptions {
	options := ctx.ObjectOption(0)
	result := hardcodedOptions{reportNumericValue: "always"}
	if s, ok := options["reportNumericValue"].(string); ok && s != "" {
		result.reportNumericValue = s
	}
	if b, ok := options["preferPaletteHook"].(bool); ok {
		result.preferPaletteHook = b
	}
	if mapping, ok := options["customMapping"].(map[string]any); ok {
		names := make([]string, 0, len(mapping))
		for name := range mapping {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range jsvalue.OwnKeys(names) {
			config, _ := mapping[name].(map[string]any)
			result.customMapping = append(result.customMapping, customMappingEntry{
				hook:       name,
				properties: stringList(config["properties"]),
				values:     stringList(config["values"]),
			})
		}
	}
	return result
}

type replacement struct {
	start, end  position
	replacement string
	display     string
	hasHook     bool
	isNumeric   bool
}

type hardcodedContext struct {
	ctx     *linter.RuleContext
	options hardcodedOptions
	hooks   []valueHooks
}

// shorthandAutoFix is handleShorthandAutoFix: it reports the replacements
// from the last to the first. Each report is at the location of its value
// in the declaration value; upstream puts the start on the line where the
// value starts and the end on the line where it ends, with columns counted
// from the start of the value.
func (h *hardcodedContext) shorthandAutoFix(decl *csstree.Declaration, valueText string, replacements []replacement) {
	if len(replacements) == 0 {
		return
	}
	sort.SliceStable(replacements, func(i, j int) bool { return replacements[i].start.Offset > replacements[j].start.Offset })
	vloc := decl.Value.GetLoc()
	valueRange := linter.CSSRange(decl.Value)
	for _, r := range replacements {
		original := u16Slice(valueText, r.start.Offset, r.end.Offset)
		if r.isNumeric {
			if h.options.reportNumericValue == "never" {
				continue
			}
			if h.options.reportNumericValue == "hasReplacement" && !r.hasHook {
				continue
			}
		}
		loc := valueLoc(vloc, r.start, r.end)
		if r.hasHook {
			var fix func() []linter.Fix
			if original != r.replacement {
				newValue := u16Slice(valueText, 0, r.start.Offset) + r.replacement + u16Slice(valueText, r.start.Offset+u16Len(original), u16Len(valueText))
				if newValue != valueText {
					fix = func() []linter.Fix { return replace(valueRange, newValue) }
				}
			}
			report(h.ctx, loc, "hardcodedValue", map[string]any{"oldValue": original, "newValue": r.display}, fix)
		} else {
			report(h.ctx, loc, "noReplacement", map[string]any{"oldValue": original}, nil)
		}
	}
}

func (h *hardcodedContext) color(decl *csstree.Declaration) {
	cssProperty := strings.ToLower(decl.Property)
	valueText, _ := declarationValue(h.ctx, decl)
	var replacements []replacement
	forEachColorValue(valueText, func(colorValue string, start, end position) {
		if colorValue == "transparent" || !isValidColor(colorValue) {
			return
		}
		hex, ok := convertToHex(colorValue)
		if !ok {
			return
		}
		original := u16Slice(valueText, start.Offset, end.Offset)
		var closest []string
		if hook, ok := getCustomMapping(cssProperty, colorValue, h.options.customMapping); ok {
			closest = []string{hook}
		} else {
			closest = findClosestColorHook(hex, h.hooks, resolveColorPropertyToMatch(cssProperty))
		}
		repl := original
		paletteHook := ""
		if h.options.preferPaletteHook && len(closest) > 1 {
			for _, hook := range closest {
				if strings.Contains(hook, "-palette-") {
					paletteHook = hook
					break
				}
			}
		}
		if paletteHook != "" {
			repl = "var(" + paletteHook + ", " + colorValue + ")"
		} else if len(closest) == 1 {
			repl = "var(" + closest[0] + ", " + colorValue + ")"
		}
		if len(closest) > 0 {
			replacements = append(replacements, replacement{start: start, end: end, replacement: repl, display: formatSuggestionHooks(closest), hasHook: true})
		} else {
			replacements = append(replacements, replacement{start: start, end: end, replacement: repl, display: original})
		}
	})
	h.shorthandAutoFix(decl, valueText, replacements)
}

func (h *hardcodedContext) numericReplacement(v numericValue, closest []string, start, end position) replacement {
	raw := v.raw()
	switch {
	case len(closest) == 1:
		return replacement{start: start, end: end, replacement: "var(" + closest[0] + ", " + raw + ")", display: closest[0], hasHook: true, isNumeric: true}
	case len(closest) > 1:
		return replacement{start: start, end: end, replacement: raw, display: formatSuggestionHooks(closest), hasHook: true, isNumeric: true}
	}
	return replacement{start: start, end: end, replacement: raw, display: raw, isNumeric: true}
}

func (h *hardcodedContext) density(decl *csstree.Declaration) {
	cssProperty := strings.ToLower(decl.Property)
	valueText, _ := declarationValue(h.ctx, decl)
	var replacements []replacement
	forEachDensityValue(valueText, func(v numericValue, start, end position) {
		var closest []string
		if hook, ok := getCustomMapping(cssProperty, v.raw(), h.options.customMapping); ok {
			closest = []string{hook}
		} else {
			closest = stylingHooksForDensityValue(v, h.hooks, resolveDensityPropertyToMatch(cssProperty))
		}
		replacements = append(replacements, h.numericReplacement(v, closest, start, end))
	})
	h.shorthandAutoFix(decl, valueText, replacements)
}

func isValidFontValue(v numericValue, cssProperty string) bool {
	switch cssProperty {
	case "font-size":
		return v.unit != ""
	case "font-weight":
		return v.unit == "" && isKnownFontWeight(v)
	case "font":
		return v.unit == "" && isKnownFontWeight(v) || v.unit != ""
	}
	return false
}

func (h *hardcodedContext) font(decl *csstree.Declaration) {
	cssProperty := strings.ToLower(decl.Property)
	valueText, _ := declarationValue(h.ctx, decl)
	var replacements []replacement
	forEachFontValue(valueText, func(v numericValue, start, end position) {
		if !isValidFontValue(v, cssProperty) {
			return
		}
		propToMatch := "font-size"
		if v.unit == "" && isKnownFontWeight(v) {
			propToMatch = "font-weight"
		}
		var closest []string
		if hook, ok := getCustomMapping(propToMatch, v.raw(), h.options.customMapping); ok {
			closest = []string{hook}
		} else {
			closest = stylingHooksForDensityValue(v, h.hooks, propToMatch)
		}
		replacements = append(replacements, h.numericReplacement(v, closest, start, end))
	})
	h.shorthandAutoFix(decl, valueText, replacements)
}

func (h *hardcodedContext) boxShadow(decl *csstree.Declaration) {
	cssProperty := strings.ToLower(decl.Property)
	valueText, _ := declarationValue(h.ctx, decl)
	reportShadow := func(hooks []string) {
		start := position{Offset: 0, Line: 1, Column: 1}
		end := relativeEnd(valueText)
		r := replacement{start: start, end: end, replacement: valueText, display: formatSuggestionHooks(hooks), hasHook: true}
		if len(hooks) == 1 {
			r.replacement = "var(" + hooks[0] + ", " + valueText + ")"
			r.display = hooks[0]
		}
		h.shorthandAutoFix(decl, valueText, []replacement{r})
	}
	if hook, ok := getCustomMapping(cssProperty, valueText, h.options.customMapping); ok {
		reportShadow([]string{hook})
		return
	}
	parsed := toBoxShadowValue(valueText)
	if len(parsed) == 0 {
		return
	}
	for _, entry := range h.hooks {
		var names []string
		usesBoxShadow := false
		for _, hook := range entry.hooks {
			if contains(hook.Properties, "box-shadow") {
				usesBoxShadow = true
			}
			names = append(names, hook.Name)
		}
		if !usesBoxShadow {
			continue
		}
		hookValue := toBoxShadowValue(entry.value)
		if len(hookValue) > 0 && isBoxShadowMatch(parsed, hookValue) {
			if len(names) > 0 {
				reportShadow(names)
			}
			return
		}
	}
}

// overlapping returns the color properties that a density property names
// or matches, as noHardcodedValueRule.js computes them.
func overlapping() []string {
	var result []string
	for _, colorProp := range colorProperties {
		for _, densityProp := range densificationProperties {
			if densityProp == colorProp {
				result = append(result, colorProp)
				break
			}
			if strings.Contains(densityProp, "*") {
				re := regexp.MustCompile("^" + strings.ReplaceAll(densityProp, "*", ".*") + "$")
				if re.MatchString(colorProp) {
					result = append(result, colorProp)
					break
				}
			}
		}
	}
	return result
}

func noHardcodedValuesSlds2(ctx *linter.RuleContext) linter.Listeners {
	return noHardcodedValues(ctx, loadMetadata().valueToStylingHooks)
}

// noHardcodedValuesSlds1 runs nothing when the settings' sldsRules turn on
// no-hardcoded-values-slds2.
func noHardcodedValuesSlds1(ctx *linter.RuleContext) linter.Listeners {
	if isRuleEnabled(ctx, "@salesforce-ux/slds/no-hardcoded-values-slds2") {
		return linter.Listeners{}
	}
	return noHardcodedValues(ctx, loadSlds1Metadata().valueToStylingHooks)
}

func noHardcodedValues(ctx *linter.RuleContext, hooks []valueHooks) linter.Listeners {
	h := &hardcodedContext{ctx: ctx, options: readHardcodedOptions(ctx), hooks: hooks}
	overlap := overlapping()
	var colorOnly, densityOnly []string
	for _, p := range colorProperties {
		if !contains(overlap, p) {
			colorOnly = append(colorOnly, p)
		}
	}
	for _, p := range densificationProperties {
		if !contains(overlap, p) {
			densityOnly = append(densityOnly, p)
		}
	}
	listeners := linter.Listeners{}
	add := func(selector string, f func(*csstree.Declaration)) {
		listeners[selector] = func(n csstree.Node) {
			if decl := asDeclaration(n); decl != nil {
				f(decl)
			}
		}
	}
	if len(colorOnly) > 0 {
		add(toSelector(colorOnly), h.color)
	}
	if len(densityOnly) > 0 {
		add(toSelector(densityOnly), h.density)
	}
	add(toSelector(fontProperties), h.font)
	add(`Declaration[property="box-shadow"]`, h.boxShadow)
	if len(overlap) > 0 {
		add(toSelector(overlap), func(decl *csstree.Declaration) {
			h.color(decl)
			h.density(decl)
		})
	}
	return listeners
}
