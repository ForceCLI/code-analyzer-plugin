package linter

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports ESLint's apply-disable-directives.js and the creation of
// disable directives in linter.js.

type parentDirective struct {
	node    *Token
	value   string
	ruleIDs []string
}

// disableDirective is a directive for one rule (ruleID) or for all rules
// (ruleID empty, null in ESLint).
type disableDirective struct {
	parent        *parentDirective
	typ           string
	line          int
	column        int
	ruleID        string
	justification string
	unprocessed   *disableDirective
}

// createDisableDirectives creates the directives of a directive comment,
// one for each rule it names that is defined, and reports the rules that
// are not.
func createDisableDirectives(d Directive, ruleMapper func(string) *Rule, report *fileReport) []*disableDirective {
	ruleIDs := ParseListConfig(d.Value)
	directiveRules := ruleIDs
	if len(directiveRules) == 0 {
		directiveRules = []string{""}
	}
	parent := &parentDirective{node: d.Node, value: d.Value, ruleIDs: ruleIDs}
	var directives []*disableDirective
	for _, ruleID := range directiveRules {
		loc := d.Node.Loc
		if ruleID == "" || ruleMapper(ruleID) != nil {
			pos := loc.Start
			if d.Type == "disable-next-line" {
				pos = loc.End
			}
			directives = append(directives, &disableDirective{
				parent:        parent,
				typ:           d.Type,
				line:          pos.Line,
				column:        pos.Column + 1,
				ruleID:        ruleID,
				justification: d.Justification,
			})
		} else {
			report.addError(lintingProblem{ruleID: ruleID, loc: &loc})
		}
	}
	return directives
}

func compareLocations(aLine, aColumn, bLine, bColumn int) int {
	if aLine != bLine {
		return aLine - bLine
	}
	return aColumn - bColumn
}

func groupByParentDirective(directives []*disableDirective) [][]*disableDirective {
	var order []*parentDirective
	groups := map[*parentDirective][]*disableDirective{}
	for _, d := range directives {
		p := d.unprocessed.parent
		if _, ok := groups[p]; !ok {
			order = append(order, p)
		}
		groups[p] = append(groups[p], d)
	}
	result := make([][]*disableDirective, len(order))
	for i, p := range order {
		result[i] = groups[p]
	}
	return result
}

type unusedDirective struct {
	description string
	fix         Fix
	unprocessed *disableDirective
}

func createIndividualDirectivesRemoval(directives []*disableDirective, parent *parentDirective, sc *SourceCode) []unusedDirective {
	listText := jsvalue.Trim(parent.value)
	listStart := indexOfFrom(sc, listText, parent.node.Range[0])
	var result []unusedDirective
	for _, d := range directives {
		re := jsregex.MustNew(`(?:^|\s*,\s*)(?<quote>['"]?)`+escapeRegExp(d.ruleID)+`\k<quote>(?:\s*,\s*|$)`, "u")
		text := jsregex.TextFromString(listText)
		var matchStart, matchEnd int
		var matchedText string
		if m, err := re.ExecAt(text, 0); err == nil && m != nil {
			matchedText = jsregex.UnitsToString(text.Slice(m.Index(), m.End()))
			matchStart = listStart + m.Index()
			matchEnd = listStart + m.End()
		}
		firstComma := strings.Index(matchedText, ",")
		lastComma := strings.LastIndex(matchedText, ",")
		var removalStart, removalEnd int
		if firstComma != lastComma {
			// The rule is between two others: keep one comma.
			removalStart = matchStart + utf16Len(matchedText[:firstComma])
			removalEnd = matchStart + utf16Len(matchedText[:lastComma])
		} else {
			removalStart, removalEnd = matchStart, matchEnd
		}
		result = append(result, unusedDirective{
			description: "'" + d.ruleID + "'",
			fix:         Fix{Range: [2]int{removalStart, removalEnd}},
			unprocessed: d.unprocessed,
		})
	}
	return result
}

// escapeRegExp escapes the characters of a regular expression as the
// escape-string-regexp package does.
func escapeRegExp(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case strings.ContainsRune(`|\{}()[]^$+*?.`, r):
			b.WriteRune('\\')
			b.WriteRune(r)
		case r == '-':
			b.WriteString(`\x2d`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// indexOfFrom returns text.indexOf(search, from) in UTF-16 offsets.
func indexOfFrom(sc *SourceCode, search string, from int) int {
	startByte := sc.index.byteOffset(from)
	i := strings.Index(sc.Text[startByte:], search)
	if i < 0 {
		return -1
	}
	return sc.index.unitOffset(startByte + i)
}

func createDirectiveRemoval(directives []*disableDirective, node *Token) unusedDirective {
	var ruleIDs []string
	for _, d := range directives {
		if d.ruleID != "" {
			ruleIDs = append(ruleIDs, "'"+d.ruleID+"'")
		}
	}
	description := strings.Join(ruleIDs, " or ")
	if len(ruleIDs) > 2 {
		description = strings.Join(ruleIDs[:len(ruleIDs)-1], ", ") + ", or " + ruleIDs[len(ruleIDs)-1]
	}
	return unusedDirective{description: description, fix: Fix{Range: node.Range, Text: " "}, unprocessed: directives[0].unprocessed}
}

func processUnusedDirectives(all []*disableDirective, sc *SourceCode) []unusedDirective {
	var result []unusedDirective
	for _, directives := range groupByParentDirective(all) {
		parent := directives[0].unprocessed.parent
		remaining := map[string]bool{}
		for _, id := range parent.ruleIDs {
			remaining[id] = true
		}
		for _, d := range directives {
			delete(remaining, d.ruleID)
		}
		if len(remaining) > 0 {
			result = append(result, createIndividualDirectivesRemoval(directives, parent, sc)...)
		} else {
			result = append(result, createDirectiveRemoval(directives, parent.node))
		}
	}
	return result
}

// collectUsedEnableDirectives returns the enable directives that end a
// disable directive.
func collectUsedEnableDirectives(directives []*disableDirective) map[*disableDirective]bool {
	enabledRules := map[string]*disableDirective{}
	var enabledOrder []string
	used := map[*disableDirective]bool{}
	clear := func() {
		enabledRules = map[string]*disableDirective{}
		enabledOrder = nil
	}
	set := func(id string, d *disableDirective) {
		if _, ok := enabledRules[id]; !ok {
			enabledOrder = append(enabledOrder, id)
		}
		enabledRules[id] = d
	}
	for i := len(directives) - 1; i >= 0; i-- {
		d := directives[i]
		switch d.typ {
		case "disable":
			if len(enabledRules) == 0 {
				continue
			}
			if d.ruleID == "" {
				for _, id := range enabledOrder {
					used[enabledRules[id]] = true
				}
				clear()
			} else if e, ok := enabledRules[d.ruleID]; ok {
				used[e] = true
			} else if e, ok := enabledRules[""]; ok {
				used[e] = true
			}
		case "enable":
			if d.ruleID == "" {
				clear()
				set("", d)
			} else {
				set(d.ruleID, d)
			}
		}
	}
	return used
}

type applyDirectivesOptions struct {
	sc                            *SourceCode
	problems                      []*Message
	directives                    []*disableDirective
	disableFixes                  bool
	reportUnusedDisableDirectives string
	rulesToIgnore                 map[string]bool
}

func applyDirectives(o applyDirectivesOptions) ([]*Message, []*Message) {
	var problems []*Message
	usedDisable := map[*disableDirective]bool{}
	for _, problem := range o.problems {
		var forProblem []*disableDirective
		next := 0
		for next < len(o.directives) && compareLocations(o.directives[next].line, o.directives[next].column, problem.Line, problem.Column) <= 0 {
			d := o.directives[next]
			next++
			if d.ruleID == "" || d.ruleID == problem.RuleID {
				switch d.typ {
				case "disable":
					forProblem = append(forProblem, d)
				case "enable":
					forProblem = nil
				}
			}
		}
		if len(forProblem) > 0 {
			var suppressions []Suppression
			for _, d := range forProblem {
				suppressions = append(suppressions, Suppression{Kind: "directive", Justification: d.unprocessed.justification})
			}
			if problem.Suppressions != nil {
				problem.Suppressions = append(problem.Suppressions, suppressions...)
			} else {
				problem.Suppressions = suppressions
				usedDisable[forProblem[len(forProblem)-1]] = true
			}
		}
		problems = append(problems, problem)
	}

	var unusedDisable []*disableDirective
	for _, d := range o.directives {
		if d.typ == "disable" && !usedDisable[d] && !o.rulesToIgnore[d.ruleID] {
			unusedDisable = append(unusedDisable, d)
		}
	}
	var unusedEnable []*disableDirective
	for _, d := range o.directives {
		if d.unprocessed.typ == "enable" && !o.rulesToIgnore[d.ruleID] {
			unusedEnable = append(unusedEnable, d)
		}
	}
	if len(unusedEnable) > 0 {
		usedEnable := collectUsedEnableDirectives(o.directives)
		kept := unusedEnable[:0]
		for _, d := range unusedEnable {
			if !usedEnable[d] {
				kept = append(kept, d)
			}
		}
		unusedEnable = kept
	}
	processed := append(processUnusedDirectives(unusedDisable, o.sc), processUnusedDirectives(unusedEnable, o.sc)...)
	var unused []*Message
	for _, u := range processed {
		d := u.unprocessed
		var message string
		if d.typ == "enable" {
			if u.description != "" {
				message = "Unused eslint-enable directive (no matching eslint-disable directives were found for " + u.description + ")."
			} else {
				message = "Unused eslint-enable directive (no matching eslint-disable directives were found)."
			}
		} else if u.description != "" {
			message = "Unused eslint-disable directive (no problems were reported from " + u.description + ")."
		} else {
			message = "Unused eslint-disable directive (no problems were reported)."
		}
		loc := d.parent.node.Loc
		line, column := d.line, d.column
		if d.typ == "disable-next-line" {
			line, column = loc.Start.Line, loc.Start.Column+1
		}
		severity := 2
		if o.reportUnusedDisableDirectives == "warn" {
			severity = 1
		}
		m := &Message{Message: message, Line: line, Column: column, Severity: severity}
		if !o.disableFixes {
			fix := u.fix
			m.Fix = &fix
		}
		unused = append(unused, m)
	}
	return problems, unused
}

// applyDisableDirectives marks the problems that disable directives
// suppress and, unless reportUnusedDisableDirectives is "off", adds
// problems for the directives that suppress nothing.
func applyDisableDirectives(sc *SourceCode, directives []*disableDirective, problems []*Message, disableFixes bool,
	reportUnusedDisableDirectives string, configuredRules []ConfiguredRule, ruleFilter func(string, int) bool) []*Message {
	var block, line []*disableDirective
	for _, d := range directives {
		switch d.typ {
		case "disable", "enable":
			c := *d
			c.unprocessed = d
			block = append(block, &c)
		case "disable-line":
			line = append(line,
				&disableDirective{typ: "disable", line: d.line, column: 1, ruleID: d.ruleID, unprocessed: d},
				&disableDirective{typ: "enable", line: d.line + 1, column: 0, ruleID: d.ruleID, unprocessed: d})
		case "disable-next-line":
			line = append(line,
				&disableDirective{typ: "disable", line: d.line + 1, column: 1, ruleID: d.ruleID, unprocessed: d},
				&disableDirective{typ: "enable", line: d.line + 2, column: 0, ruleID: d.ruleID, unprocessed: d})
		}
	}
	byLocation := func(list []*disableDirective) {
		sort.SliceStable(list, func(i, j int) bool {
			return compareLocations(list[i].line, list[i].column, list[j].line, list[j].column) < 0
		})
	}
	byLocation(block)
	byLocation(line)

	rulesToIgnore := map[string]bool{}
	if ruleFilter != nil {
		for _, r := range configuredRules {
			if r.Severity != 0 && !ruleFilter(r.ID, r.Severity) {
				rulesToIgnore[r.ID] = true
			}
		}
	}
	// A directive for all rules cannot be known to be unused when rules are
	// filtered out.
	if len(rulesToIgnore) > 0 {
		rulesToIgnore[""] = true
	}

	blockProblems, blockUnused := applyDirectives(applyDirectivesOptions{sc: sc, problems: problems, directives: block, disableFixes: disableFixes,
		reportUnusedDisableDirectives: reportUnusedDisableDirectives, rulesToIgnore: rulesToIgnore})
	lineProblems, lineUnused := applyDirectives(applyDirectivesOptions{sc: sc, problems: blockProblems, directives: line, disableFixes: disableFixes,
		reportUnusedDisableDirectives: reportUnusedDisableDirectives, rulesToIgnore: rulesToIgnore})
	if reportUnusedDisableDirectives == "off" {
		return lineProblems
	}
	result := append(append(lineProblems, blockUnused...), lineUnused...)
	sort.SliceStable(result, func(i, j int) bool {
		return compareLocations(result[i].Line, result[i].Column, result[j].Line, result[j].Column) < 0
	})
	return result
}
