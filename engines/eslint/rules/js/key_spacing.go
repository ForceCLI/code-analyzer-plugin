package js

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/rivo/uniseg"
)

// keySpacingOptions are the options of one kind of key-spacing check. The
// spacing values are numbers as upstream computes them: a boolean option
// counts as 0 or 1, and an option that upstream leaves undefined is NaN,
// which makes every comparison with it false.
type keySpacingOptions struct {
	on          string
	mode        string
	beforeColon float64
	afterColon  float64
}

// keySpacingSpacing is +value of upstream's initOptionProperty: a boolean
// as 0 or 1, and def when the option is not set.
func keySpacingSpacing(options map[string]any, key string, def float64) float64 {
	if v, ok := options[key]; ok && v != nil {
		if b, ok := v.(bool); ok && b {
			return 1
		}
		return 0
	}
	return def
}

// keySpacingUndefinedNumber is a boolean option as upstream adds it to a
// number: 0 or 1, and NaN when the option is not set.
func keySpacingUndefinedNumber(options map[string]any, key string) float64 {
	if b, ok := options[key].(bool); ok {
		if b {
			return 1
		}
		return 0
	}
	return math.NaN()
}

// keySpacingInitOptionProperty is upstream's initOptionProperty. It
// returns the options and the align option that it takes from from: a
// string align becomes an object with the mode and spacing of from, and an
// object align is returned as it is.
func keySpacingInitOptionProperty(from map[string]any) (keySpacingOptions, any) {
	o := keySpacingOptions{mode: optionString(from, "mode", "strict")}
	if o.mode == "" {
		o.mode = "strict"
	}
	o.beforeColon = keySpacingSpacing(from, "beforeColon", 0)
	o.afterColon = keySpacingSpacing(from, "afterColon", 1)
	switch align := from["align"].(type) {
	case map[string]any:
		return o, align
	case string:
		return o, keySpacingOptions{on: align, mode: o.mode, beforeColon: o.beforeColon, afterColon: o.afterColon}
	}
	return o, nil
}

// keySpacingObject returns options[key] when it is an object, else
// fallback, as upstream's fromOptions.multiLine || fromOptions does.
func keySpacingObject(options map[string]any, key string, fallback map[string]any) map[string]any {
	if m, ok := options[key].(map[string]any); ok {
		return m
	}
	return fallback
}

// keySpacingIsKeyValueProperty reports whether a property is a key-value
// property.
func keySpacingIsKeyValueProperty(n ast.Node) bool {
	p, ok := n.(*ast.Property)
	return ok && !p.Method && !p.Shorthand && p.Kind == "init"
}

// keySpacing ports key-spacing.
func keySpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	if options == nil {
		options = map[string]any{}
	}

	var multiLineOptions, singleLineOptions keySpacingOptions
	var alignmentOptions *keySpacingOptions
	if alignObject, ok := options["align"].(map[string]any); ok {
		align, _ := keySpacingInitOptionProperty(alignObject)
		align.on = optionString(alignObject, "on", "")
		if align.on == "" {
			align.on = "colon"
		}
		alignmentOptions = &align
		multiLineOptions, _ = keySpacingInitOptionProperty(keySpacingObject(options, "multiLine", options))
		singleLineOptions, _ = keySpacingInitOptionProperty(keySpacingObject(options, "singleLine", options))
	} else {
		var multiLineAlign any
		multiLineOptions, multiLineAlign = keySpacingInitOptionProperty(keySpacingObject(options, "multiLine", options))
		singleLineOptions, _ = keySpacingInitOptionProperty(keySpacingObject(options, "singleLine", options))
		switch align := multiLineAlign.(type) {
		case keySpacingOptions:
			if align.mode == "" {
				align.mode = multiLineOptions.mode
			}
			alignmentOptions = &align
		case map[string]any:
			mode := optionString(align, "mode", "")
			if mode == "" {
				mode = multiLineOptions.mode
			}
			alignmentOptions = &keySpacingOptions{
				on:          optionString(align, "on", ""),
				mode:        mode,
				beforeColon: keySpacingUndefinedNumber(align, "beforeColon"),
				afterColon:  keySpacingUndefinedNumber(align, "afterColon"),
			}
		}
	}

	getNextColon := func(node ast.Node) *linter.Token {
		return sc.GetTokenAfter(node, linter.Filter(astutils.IsColonToken))
	}
	getFirstTokenAfterColon := func(node ast.Node) *linter.Token {
		return sc.GetTokenAfter(getNextColon(node))
	}

	continuesPropertyGroup := func(lastMember, candidate ast.Node) bool {
		groupEndLine := lastMember.GetLoc().Start.Line
		var candidateValueStartLine int
		if keySpacingIsKeyValueProperty(candidate) {
			candidateValueStartLine = getFirstTokenAfterColon(candidate.(*ast.Property).Key).Loc.Start.Line
		} else {
			candidateValueStartLine = candidate.GetLoc().Start.Line
		}
		if candidateValueStartLine-groupEndLine <= 1 {
			return true
		}
		leadingComments := sc.GetCommentsBefore(candidate)
		if len(leadingComments) > 0 &&
			leadingComments[0].Loc.Start.Line-groupEndLine <= 1 &&
			candidateValueStartLine-leadingComments[len(leadingComments)-1].Loc.End.Line <= 1 {
			for i := 1; i < len(leadingComments); i++ {
				if leadingComments[i].Loc.Start.Line-leadingComments[i-1].Loc.End.Line > 1 {
					return false
				}
			}
			return true
		}
		return false
	}

	getKey := func(property *ast.Property) string {
		if property.Computed {
			return sc.GetText(property.Key)
		}
		name, ok := astutils.GetStaticPropertyName(property)
		if !ok {
			return "null"
		}
		return name
	}

	report := func(property *ast.Property, side string, whitespace string, expected float64, mode string) {
		diff := float64(utf16Len(whitespace)) - expected
		expectedTruthy := expected != 0 && !math.IsNaN(expected)
		if !(((diff != 0 && !math.IsNaN(diff) && mode == "strict") ||
			(diff < 0 && mode == "minimum") ||
			(diff > 0 && !expectedTruthy && mode == "minimum")) &&
			!(expectedTruthy && astutils.LineBreakPattern.MatchString(whitespace))) {
			return
		}
		nextColon := getNextColon(property.Key)
		tokenBeforeColon := sc.GetTokenBefore(nextColon, linter.IncludeComments())
		tokenAfterColon := sc.GetTokenAfter(nextColon, linter.IncludeComments())
		isKeySide := side == "key"
		isExtra := diff > 0
		diffAbs := int(math.Abs(diff))
		spaces := strings.Repeat(" ", diffAbs)

		var loc *linter.ReportLoc
		switch {
		case isExtra && isKeySide:
			end := nextColon.Loc.Start
			loc = &linter.ReportLoc{Start: tokenBeforeColon.Loc.End, End: &end}
		case isExtra:
			end := tokenAfterColon.Loc.Start
			loc = &linter.ReportLoc{Start: nextColon.Loc.Start, End: &end}
		case isKeySide:
			loc = linter.LocOf(tokenBeforeColon.Loc)
		default:
			loc = linter.LocOf(tokenAfterColon.Loc)
		}

		var fix func(*linter.RuleFixer) []linter.Fix
		var messageID string
		switch {
		case isExtra && isKeySide:
			r := ast.Range{tokenBeforeColon.Range[1], tokenBeforeColon.Range[1] + diffAbs}
			fix = func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.RemoveRange(r)) }
			messageID = "extraKey"
		case isExtra:
			r := ast.Range{tokenAfterColon.Range[0] - diffAbs, tokenAfterColon.Range[0]}
			fix = func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.RemoveRange(r)) }
			messageID = "extraValue"
		case isKeySide:
			fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextAfter(tokenBeforeColon, spaces))
			}
			messageID = "missingKey"
		default:
			fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBefore(tokenAfterColon, spaces))
			}
			messageID = "missingValue"
		}

		var node ast.Node = property.Value
		if isKeySide {
			node = property.Key
		}
		computed := ""
		if property.Computed {
			computed = "computed "
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       loc,
			MessageID: messageID,
			Data:      map[string]any{"computed": computed, "key": getKey(property)},
			Fix:       fix,
		})
	}

	getKeyWidth := func(property *ast.Property) int {
		startToken := sc.GetFirstToken(property)
		endToken := sc.GetTokenBefore(getNextColon(property.Key))
		return uniseg.GraphemeClusterCount(sc.Slice(startToken.Range[0], endToken.Range[1]))
	}

	// getPropertyWhitespace is upstream's /(\s*):(\s*)/u.exec on the text
	// between the key and the value: the white space before the first
	// colon and the white space after it.
	getPropertyWhitespace := func(property *ast.Property) (before, after string, ok bool) {
		start, end := property.Key.GetRange()[1], property.Value.GetRange()[0]
		if end <= start {
			return "", "", false
		}
		text := sc.Slice(start, end)
		colon := strings.IndexByte(text, ':')
		if colon < 0 {
			return "", "", false
		}
		before = strings.TrimRightFunc(text[:colon], jsvalue.IsWhiteSpaceOrLineTerminator)
		before = text[len(before):colon]
		rest := text[colon+1:]
		after = rest[:len(rest)-len(strings.TrimLeftFunc(rest, jsvalue.IsWhiteSpaceOrLineTerminator))]
		return before, after, true
	}

	createGroups := func(node *ast.ObjectExpression) [][]ast.Node {
		if len(node.Properties) == 1 {
			return [][]ast.Node{node.Properties}
		}
		groups := [][]ast.Node{{}}
		for _, property := range node.Properties {
			currentGroup := groups[len(groups)-1]
			if len(currentGroup) == 0 || continuesPropertyGroup(currentGroup[len(currentGroup)-1], property) {
				groups[len(groups)-1] = append(currentGroup, property)
			} else {
				groups = append(groups, []ast.Node{property})
			}
		}
		return groups
	}

	verifyGroupAlignment := func(properties []*ast.Property) {
		length := len(properties)
		widths := make([]int, length)
		targetWidth := math.Inf(-1)
		for i, property := range properties {
			widths[i] = getKeyWidth(property)
			targetWidth = math.Max(targetWidth, float64(widths[i]))
		}
		align := alignmentOptions.on
		var beforeColon, afterColon float64
		mode := alignmentOptions.mode
		if length > 1 {
			beforeColon = alignmentOptions.beforeColon
			afterColon = alignmentOptions.afterColon
		} else {
			beforeColon = multiLineOptions.beforeColon
			afterColon = multiLineOptions.afterColon
		}
		if align == "colon" {
			targetWidth += beforeColon
		} else {
			targetWidth += afterColon
		}
		for i, property := range properties {
			before, after, ok := getPropertyWhitespace(property)
			if !ok {
				continue
			}
			width := float64(widths[i])
			if align == "value" {
				report(property, "key", before, beforeColon, mode)
				report(property, "value", after, targetWidth-width, mode)
			} else {
				report(property, "key", before, targetWidth-width, mode)
				report(property, "value", after, afterColon, mode)
			}
		}
	}

	verifySpacing := func(node *ast.Property, lineOptions keySpacingOptions) {
		before, after, ok := getPropertyWhitespace(node)
		if !ok {
			return
		}
		report(node, "key", before, lineOptions.beforeColon, lineOptions.mode)
		report(node, "value", after, lineOptions.afterColon, lineOptions.mode)
	}

	keyValueProperties := func(nodes []ast.Node) []*ast.Property {
		var properties []*ast.Property
		for _, n := range nodes {
			if keySpacingIsKeyValueProperty(n) {
				properties = append(properties, n.(*ast.Property))
			}
		}
		return properties
	}

	verifyListSpacing := func(properties []*ast.Property, lineOptions keySpacingOptions) {
		for _, property := range properties {
			verifySpacing(property, lineOptions)
		}
	}

	isSingleLine := func(node ast.Node) bool {
		return node.GetLoc().End.Line == node.GetLoc().Start.Line
	}

	if alignmentOptions != nil {
		return linter.Listeners{
			"ObjectExpression": func(n ast.Node) {
				node := n.(*ast.ObjectExpression)
				if isSingleLine(node) {
					verifyListSpacing(keyValueProperties(node.Properties), singleLineOptions)
					return
				}
				for _, group := range createGroups(node) {
					properties := keyValueProperties(group)
					if len(properties) > 0 && properties[0].Loc.Start.Line == properties[len(properties)-1].Loc.End.Line {
						verifyListSpacing(properties, multiLineOptions)
					} else {
						verifyGroupAlignment(properties)
					}
				}
			},
		}
	}

	return linter.Listeners{
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			if isSingleLine(node.GetParent()) {
				verifySpacing(node, singleLineOptions)
			} else {
				verifySpacing(node, multiLineOptions)
			}
		},
	}
}
