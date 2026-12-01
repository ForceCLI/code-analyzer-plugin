// Package css ports the 9 rules of @eslint/css 0.9.0, the plugin whose CSS
// language code analyzer gives .css files (language "css/css" with
// tolerant parsing), which a user's configuration can turn on. Files are
// parsed with skyfire's csstree package (the tree of @eslint/css-tree
// 3.6.9). no-invalid-properties and no-invalid-at-rules match values with
// a port of CSSTree's lexer and its syntax data (lexer.go); use-baseline
// uses the Baseline data of the plugin (baseline_data.json).
//
// skyfire's csstree gives the preludes of @media, @container and @layer,
// and the prelude of @import when it has a media query list, as a Raw node
// where CSSTree builds MediaQueryList, Condition, Feature, LayerList and
// Layer nodes. The rules here use the Raw node where they can reach the
// same result (CSS_CHECKLIST.md lists what they cannot).
//
// Where an upstream rule throws or computes a wrong location or message,
// the port gives the result the rule intends; each such difference has a
// case in testdata/differences.json.
package css

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/csstree"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"css/no-duplicate-imports":      noDuplicateImports,
	"css/no-empty-blocks":           noEmptyBlocks,
	"css/no-important":              noImportant,
	"css/no-invalid-at-rules":       noInvalidAtRules,
	"css/no-invalid-properties":     noInvalidProperties,
	"css/prefer-logical-properties": preferLogicalProperties,
	"css/relative-font-units":       relativeFontUnits,
	"css/use-baseline":              useBaseline,
	"css/use-layers":                useLayers,
}

func report(ctx *linter.RuleContext, loc csstree.Loc, messageID string, data map[string]any) {
	ctx.Report(linter.ReportDescriptor{Loc: linter.CSSReportLoc(loc), MessageID: messageID, Data: data})
}

func nodeLoc(n csstree.Node) (csstree.Loc, bool) {
	if n == nil {
		return csstree.Loc{}, false
	}
	loc := n.GetLoc()
	if loc == nil {
		return csstree.Loc{}, false
	}
	return *loc, true
}

// nameLoc is the location the rules give a declaration's property or an
// at-rule's name: from the node's start to the end of length UTF-16 code
// units on the start line.
func nameLoc(n csstree.Node, length int) csstree.Loc {
	loc, _ := nodeLoc(n)
	end := loc.Start
	end.Column += length
	return csstree.Loc{Start: loc.Start, End: end}
}
