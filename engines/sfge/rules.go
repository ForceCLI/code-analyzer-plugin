package sfge

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

const devPreviewTag = "DevPreview"

// rule is a Graph Engine rule evaluated by the Mangle program.
type rule struct {
	name        string
	severity    engineapi.SeverityLevel
	category    string
	description string
	url         string
	// queries are the out_ atoms of the program that the rule reads.
	queries []string
	convert func(d *deduced, e *Engine) []engineapi.Violation
}

// The names, severities, categories, descriptions and URLs are those that
// SFGE 5.16.0 reports.  ApexNullPointerException is left out: it needs the
// values variables hold along each path, which the facts of aer deduce do
// not describe.
var rules = []rule{
	{
		name:        "ApexFlsViolation",
		severity:    engineapi.SeverityHigh,
		category:    "Security",
		description: "Identifies data read/write operations that may not have CRUD/FLS",
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#apexflsviolation",
		queries:     []string{"out_fls_read(E, Q)", "out_fls_strip(E, Q, S)", "out_fls_dml(E, Op, Kind)", "out_fls_dbquery(E, Op)"},
		convert:     convertFls,
	},
	{
		name:        "AvoidDatabaseOperationInLoop",
		severity:    engineapi.SeverityHigh,
		category:    "Performance",
		description: "Detects database operations inside loops, which can cause degraded performance.",
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#avoiddatabaseoperationinloop",
		queries:     []string{"out_db_loop(E, Op, L)"},
		convert:     convertDbLoop,
	},
	{
		name:        "AvoidMultipleMassSchemaLookups",
		severity:    engineapi.SeverityHigh,
		category:    "Performance",
		description: "Detects mass schema lookups that can cause performance degradation if made more than once in a path. These methods are: Schema.getGlobalDescribe() and Schema.describeSObjects(...). Flagged lookups include those within a loop or multiple invocations in a path.",
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#avoidmultiplemassschemalookups",
		queries:     []string{"out_schema_loop(E, X, L)", "out_schema_preceded(E, Sink, X)", "out_schema_call_stack(E, Sink, C, S)"},
		convert:     convertSchemaLookups,
	},
	{
		name:        "DatabaseOperationsMustUseWithSharing",
		severity:    engineapi.SeverityHigh,
		category:    "Security",
		description: `Identifies a database operation executed outside of a "with sharing" policy. Warns when DML or SOQL operations inherit sharing rules implicitly instead of explicitly.`,
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#databaseoperationsmustusewithsharing",
		queries:     []string{"out_sharing(E, Op, Kind, Inheritance, Class)"},
		convert:     convertSharing,
	},
	{
		name:        "MissingNullCheckOnSoqlVariable",
		severity:    engineapi.SeverityModerate,
		category:    "Performance",
		description: "Identifies SOQL queries with variables in WHERE clauses that lack null checks.",
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#missingnullcheckonsoqlvariable",
		queries:     []string{"out_null_check(E, B, V)"},
		convert:     convertNullCheck,
	},
	{
		name:        "UnimplementedType",
		severity:    engineapi.SeverityLow,
		category:    "Performance",
		description: "Identifies abstract classes and interfaces that are non-global and don't have implementations or extensions.",
		url:         "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-sfge.html#unimplementedtype",
		queries:     []string{"out_unimplemented(T, Kind)"},
		convert:     convertUnimplemented,
	},
}

// ruleDescriptions returns the rule catalog sorted by name, with the tags
// upstream gives: DevPreview, the category and Apex.
func ruleDescriptions() []engineapi.RuleDescription {
	var descriptions []engineapi.RuleDescription
	for _, r := range rules {
		descriptions = append(descriptions, engineapi.RuleDescription{
			Name:          r.name,
			SeverityLevel: r.severity,
			Tags:          []string{devPreviewTag, strings.ReplaceAll(r.category, " ", ""), engineapi.TagApex},
			Description:   getMessage("DeveloperPreviewRuleNotification", r.description),
			ResourceURLs:  []string{r.url},
		})
	}
	sort.Slice(descriptions, func(i, j int) bool { return descriptions[i].Name < descriptions[j].Name })
	return descriptions
}

// selectRules returns the rules named, compared without regard to case.
func selectRules(names []string) []rule {
	var selected []rule
	for _, r := range rules {
		for _, n := range names {
			if strings.EqualFold(n, r.name) {
				selected = append(selected, r)
				break
			}
		}
	}
	return selected
}

func codeLocation(l sourceLocation) engineapi.CodeLocation {
	return engineapi.CodeLocation{File: l.file, StartLine: l.line, StartColumn: l.column}
}

// pathViolation is a violation with the entry point as the first location
// and the sink as the second, primary one, as upstream reports them.  ok is
// false when the facts do not locate either.
func (e *Engine) pathViolation(d *deduced, ruleName, message, entry, sink string) (engineapi.Violation, bool) {
	entryLoc, ok1 := d.location(entry)
	sinkLoc, ok2 := d.location(sink)
	if !ok1 || !ok2 {
		missing := entry
		if ok1 {
			missing = sink
		}
		e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("MissingLocation", missing))
		return engineapi.Violation{}, false
	}
	return engineapi.Violation{
		RuleName:             ruleName,
		Message:              message,
		CodeLocations:        []engineapi.CodeLocation{codeLocation(entryLoc), codeLocation(sinkLoc)},
		PrimaryLocationIndex: 1,
	}, true
}

func (e *Engine) addPathViolation(violations *[]engineapi.Violation, d *deduced, ruleName, message, entry, sink string) {
	if v, ok := e.pathViolation(d, ruleName, message, entry, sink); ok {
		*violations = append(*violations, v)
	}
}

// occurrence formats where a loop or call is, as SFGE's OccurrenceInfo does:
// "ForEachStatement at MyClass:23".
func occurrence(d *deduced, label, id string) string {
	loc, _ := d.location(id)
	return fmt.Sprintf("%s at %s:%d", label, d.classes[id], loc.line)
}

// loopLabels are the jorje node types SFGE names loops by.
var loopLabels = map[string]string{
	"ForLoop":     "ForLoopStatement",
	"ForEachLoop": "ForEachStatement",
	"WhileLoop":   "WhileLoopStatement",
	"DoWhileLoop": "DoLoopStatement",
}

func loopOccurrence(d *deduced, loop string) string {
	return occurrence(d, loopLabels[d.attr(loop, "type")], loop)
}

func convertFls(d *deduced, e *Engine) []engineapi.Violation {
	const ruleName = "ApexFlsViolation"
	var violations []engineapi.Violation
	for _, f := range d.results["out_fls_read"] {
		for _, message := range readMessages(d, f[1]) {
			e.addPathViolation(&violations, d, ruleName, message, f[0], f[1])
		}
	}
	for _, f := range d.results["out_fls_strip"] {
		if len(readMessages(d, f[1])) > 0 {
			e.addPathViolation(&violations, d, ruleName, stripWarningMessage(), f[0], f[2])
		}
	}
	for _, f := range d.results["out_fls_dml"] {
		vt, ok := validationTypes[f[2]]
		if !ok {
			continue
		}
		message := writeMessage(vt, d.attr(f[1], "recordType"), d.attrValues(f[1], "setsField"))
		e.addPathViolation(&violations, d, ruleName, message, f[0], f[1])
	}
	for _, f := range d.results["out_fls_dbquery"] {
		e.addPathViolation(&violations, d, ruleName, unresolvedMessage(validationTypes["query"]), f[0], f[1])
	}
	return violations
}

func convertSharing(d *deduced, e *Engine) []engineapi.Violation {
	var violations []engineapi.Violation
	for _, f := range d.results["out_sharing"] {
		message := "Database operation must be executed from a class that enforces sharing rules."
		if f[2] == "warning" {
			message = fmt.Sprintf("Database operation executed in a class that implicitly inherits a sharing policy from %s class %s. Explicitly assign a sharing policy instead.",
				f[3], definingType(f[4]))
		}
		e.addPathViolation(&violations, d, "DatabaseOperationsMustUseWithSharing", message, f[0], f[1])
	}
	return violations
}

func convertDbLoop(d *deduced, e *Engine) []engineapi.Violation {
	var violations []engineapi.Violation
	for _, f := range d.results["out_db_loop"] {
		message := fmt.Sprintf("A database operation occurred inside a loop. [%s]", loopOccurrence(d, f[2]))
		e.addPathViolation(&violations, d, "AvoidDatabaseOperationInLoop", message, f[0], f[1])
	}
	return violations
}

func convertSchemaLookups(d *deduced, e *Engine) []engineapi.Violation {
	const ruleName = "AvoidMultipleMassSchemaLookups"
	var violations []engineapi.Violation
	for _, f := range d.results["out_schema_loop"] {
		message := fmt.Sprintf("%s was called inside a loop. [%s]", d.attr(f[1], "calledAs"), loopOccurrence(d, f[2]))
		e.addPathViolation(&violations, d, ruleName, message, f[0], f[1])
	}
	for _, f := range d.results["out_schema_preceded"] {
		message := fmt.Sprintf("Multiple expensive schema lookups are invoked. [%s]", occurrence(d, d.attr(f[2], "calledAs"), f[2]))
		e.addPathViolation(&violations, d, ruleName, message, f[0], f[1])
	}
	type callStackKey struct{ entry, sink, callee string }
	sites := map[callStackKey][]string{}
	var keys []callStackKey
	for _, f := range d.results["out_schema_call_stack"] {
		key := callStackKey{f[0], f[1], f[2]}
		if _, ok := sites[key]; !ok {
			keys = append(keys, key)
		}
		sites[key] = append(sites[key], f[3])
	}
	for _, key := range keys {
		calls := sites[key]
		sort.SliceStable(calls, func(i, j int) bool {
			a, _ := d.location(calls[i])
			b, _ := d.location(calls[j])
			if a.file != b.file {
				return a.file < b.file
			}
			if a.line != b.line {
				return a.line < b.line
			}
			return a.column < b.column
		})
		var occurrences []string
		for _, s := range calls {
			occurrences = append(occurrences, occurrence(d, d.attr(s, "calledAs"), s))
		}
		message := fmt.Sprintf("%s executed multiple times in the call stack. [%s]", d.attr(key.sink, "calledAs"), strings.Join(occurrences, ", "))
		e.addPathViolation(&violations, d, ruleName, message, key.entry, key.sink)
	}
	return violations
}

func convertNullCheck(d *deduced, e *Engine) []engineapi.Violation {
	var violations []engineapi.Violation
	for _, f := range d.results["out_null_check"] {
		message := fmt.Sprintf("Null check is missing for variable %s used in SOQL query.", f[2])
		e.addPathViolation(&violations, d, "MissingNullCheckOnSoqlVariable", message, f[0], f[1])
	}
	return violations
}

func convertUnimplemented(d *deduced, e *Engine) []engineapi.Violation {
	var violations []engineapi.Violation
	for _, f := range d.results["out_unimplemented"] {
		loc, ok := d.location(f[0])
		if !ok {
			e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("MissingLocation", f[0]))
			continue
		}
		violations = append(violations, engineapi.Violation{
			RuleName:      "UnimplementedType",
			Message:       "Extend, implement, or delete " + f[1] + " " + definingType(f[0]),
			CodeLocations: []engineapi.CodeLocation{codeLocation(loc)},
		})
	}
	return violations
}
