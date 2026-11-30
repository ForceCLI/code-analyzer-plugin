package cmd

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// ResultsViewer shows run results.
type ResultsViewer interface {
	View(results *core.RunResults)
}

type resultsNoOpDisplayer struct{}

func (resultsNoOpDisplayer) View(*core.RunResults) {}

type resultsDetailDisplayer struct{ display Display }

type resultsTableDisplayer struct{ display Display }

func (d resultsDetailDisplayer) View(results *core.RunResults) {
	if results.ViolationCount() == 0 {
		return
	}
	d.display.DisplayLog("")
	violations := sortViolations(results.Violations())
	runDir := results.RunDirectory()
	d.display.DisplayLog(getMessage(bundleResultsViewer, "summary.shared.results-relative-to", runDir) + "\n")
	// Upstream logs the styled violations joined by blank lines as one
	// message; they are written one at a time here, as a run can report
	// millions of violations.
	d.display.DisplayLogParts(func(write func(string)) {
		for i, violation := range violations {
			if i > 0 {
				write("\n\n")
			}
			write(styleViolation(violation, i, runDir))
		}
	})
	d.display.DisplayLog("")
}

func formatSeverity(severity core.SeverityLevel) string {
	return fmt.Sprintf("%d (%s)", int(severity), severity.String())
}

func styleViolation(violation *core.Violation, index int, runDir string) string {
	rule := violation.Rule()
	header := getMessage(bundleResultsViewer, "summary.detail.violation-header", index+1, rule.Name())
	body := newPropertyList()
	body.set("severity", textProperty(formatSeverity(rule.SeverityLevel())))
	body.set("engine", textProperty(rule.EngineName()))
	body.set("message", textProperty(violation.Message()))
	keys := []string{"severity", "engine", "message"}
	locations := violation.CodeLocations()
	if len(locations) == 1 {
		body.set("location", textProperty(stringifyLocation(locations[0], false, runDir)))
		keys = append(keys, "location")
	} else if len(locations) > 1 {
		values := make([]string, len(locations))
		for i, location := range locations {
			values[i] = stringifyLocation(location, violation.PrimaryLocationIndex() == i, runDir)
		}
		body.set("locations", listProperty(values))
		keys = append(keys, "locations")
	}
	urls := violation.ResourceURLs()
	if len(urls) == 1 {
		body.set("resource", textProperty(urls[0]))
		keys = append(keys, "resource")
	} else if len(urls) > 1 {
		body.set("resources", listProperty(urls))
		keys = append(keys, "resources")
	}
	return toStyledHeaderAndBody(header, body, keys)
}

func stringifyLocation(location core.CodeLocation, displayMain bool, runDir string) string {
	mainPortion := ""
	if displayMain {
		mainPortion = "(main) "
	}
	filePortion := location.File()
	if filePortion != "" && strings.HasPrefix(filePortion, runDir) {
		filePortion = filePortion[len(runDir):]
	}
	if location.File() == "" {
		filePortion = "undefined"
	}
	rangePortion := ""
	if start := location.StartLine(); start != nil && *start != 0 {
		rangePortion = fmt.Sprintf(" (%d:%d", *start, orOne(location.StartColumn()))
		if end := location.EndLine(); end != nil && *end != 0 {
			rangePortion += fmt.Sprintf("-%d:%d", *end, orOne(location.EndColumn()))
		}
		rangePortion += ")"
	}
	commentPortion := ""
	if location.Comment() != "" {
		commentPortion = ` "` + location.Comment() + `"`
	}
	return mainPortion + filePortion + rangePortion + commentPortion
}

func orOne(value *int) int {
	if value == nil || *value == 0 {
		return 1
	}
	return *value
}

var resultsTableColumns = []TableColumn{
	{Key: "num", Name: getMessage(bundleResultsViewer, "summary.table.num-column")},
	{Key: "severity", Name: getMessage(bundleResultsViewer, "summary.table.severity-column")},
	{Key: "rule", Name: getMessage(bundleResultsViewer, "summary.table.rule-column")},
	{Key: "location", Name: getMessage(bundleResultsViewer, "summary.table.location-column")},
	{Key: "message", Name: getMessage(bundleResultsViewer, "summary.table.message-column")},
}

func (d resultsTableDisplayer) View(results *core.RunResults) {
	if results.ViolationCount() == 0 {
		return
	}
	d.display.DisplayLog("")
	violations := sortViolations(results.Violations())
	var files []string
	for _, violation := range violations {
		if file := violation.PrimaryLocation().File(); file != "" {
			files = append(files, file)
		}
	}
	parentFolder := findLongestCommonParentFolderOf(files)
	// The object of each row is built when the table needs it: a run can
	// report millions of violations.
	row := func(i int) *engineapi.ConfigObject {
		violation := violations[i]
		location := violation.PrimaryLocation()
		relativeFile := "null"
		if location.File() != "" {
			relativeFile = relativePath(parentFolder, location.File())
		}
		return engineapi.ObjectOf(
			"num", i+1,
			"location", relativeFile+":"+optionalInt(location.StartLine())+":"+optionalInt(location.StartColumn()),
			"rule", violation.Rule().EngineName()+":"+violation.Rule().Name(),
			"severity", formatSeverity(violation.Rule().SeverityLevel()),
			"message", violation.Message(),
		)
	}
	d.display.DisplayLog(getMessage(bundleResultsViewer, "summary.shared.results-relative-to", parentFolder))
	d.display.DisplayTable(TableOptions{Columns: resultsTableColumns, RowCount: len(violations), Row: row})
	d.display.DisplayLog("")
}

func optionalInt(value *int) string {
	if value == nil {
		return "undefined"
	}
	return strconv.Itoa(*value)
}

// relativePath is Node's path.relative for absolute paths.
func relativePath(from, to string) string {
	if from == "" {
		from = "."
	}
	relative, err := filepath.Rel(from, to)
	if err != nil {
		return to
	}
	if relative == "." {
		return ""
	}
	return relative
}

// sortViolations orders violations by severity, then file, then start line,
// then start column.
func sortViolations(violations []*core.Violation) []*core.Violation {
	sorted := append([]*core.Violation{}, violations...)
	sort.SliceStable(sorted, func(i, j int) bool {
		v1, v2 := sorted[i], sorted[j]
		if s1, s2 := v1.Rule().SeverityLevel(), v2.Rule().SeverityLevel(); s1 != s2 {
			return s1 < s2
		}
		l1, l2 := v1.PrimaryLocation(), v2.PrimaryLocation()
		if f1, f2 := l1.File(), l2.File(); f1 != f2 {
			return localeCompare(f1, f2) < 0
		}
		if a, b := intOrZero(l1.StartLine()), intOrZero(l2.StartLine()); a != b {
			return a < b
		}
		return intOrZero(l1.StartColumn()) < intOrZero(l2.StartColumn())
	})
	return sorted
}

func intOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

// localeCompare approximates String.prototype.localeCompare for file
// paths: letters compare without regard to case first, and punctuation
// sorts before digits and letters.
func localeCompare(a, b string) int {
	ka, kb := collationKey(a), collationKey(b)
	if c := compareKeys(ka, kb); c != 0 {
		return c
	}
	// Equal without regard to case: lower case sorts first.
	return -strings.Compare(a, b)
}

func collationKey(s string) []rune {
	key := make([]rune, 0, len(s))
	for _, r := range strings.ToLower(s) {
		key = append(key, r)
	}
	return key
}

func collationClass(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return 1
	case (r >= 'a' && r <= 'z') || r > 0x7f:
		return 2
	}
	return 0
}

func compareKeys(a, b []rune) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] == b[i] {
			continue
		}
		ca, cb := collationClass(a[i]), collationClass(b[i])
		if ca != cb {
			return ca - cb
		}
		if a[i] < b[i] {
			return -1
		}
		return 1
	}
	return len(a) - len(b)
}

// findLongestCommonParentFolderOf returns the longest folder that contains
// every file; empty when the files have different roots.
func findLongestCommonParentFolderOf(files []string) string {
	if len(files) == 0 {
		return ""
	}
	roots := map[string]bool{}
	var commonRoot string
	for _, file := range files {
		commonRoot = pathRoot(file)
		roots[commonRoot] = true
	}
	if len(roots) != 1 || commonRoot == "" {
		return ""
	}
	exploded := make([][]string, len(files))
	for i, file := range files {
		var parts []string
		for _, part := range strings.Split(filepath.Dir(file)[len(commonRoot):], string(filepath.Separator)) {
			if part != "" {
				parts = append(parts, part)
			}
		}
		exploded[i] = parts
	}
	var common []string
	for depth := 0; ; depth++ {
		done := false
		for _, parts := range exploded {
			if len(parts) <= depth || parts[depth] != exploded[0][depth] {
				done = true
				break
			}
		}
		if done {
			break
		}
		common = append(common, exploded[0][depth])
	}
	return filepath.Join(append([]string{commonRoot}, common...)...)
}

func pathRoot(path string) string {
	volume := filepath.VolumeName(path)
	rest := path[len(volume):]
	if strings.HasPrefix(rest, string(filepath.Separator)) || strings.HasPrefix(rest, "/") {
		return volume + string(filepath.Separator)
	}
	return volume
}

// RuleViewer shows rules.
type RuleViewer interface {
	View(rules []*core.Rule)
}

type ruleDetailDisplayer struct{ display Display }

type ruleTableDisplayer struct{ display Display }

type rulesNoOpDisplayer struct{}

func (rulesNoOpDisplayer) View([]*core.Rule) {}

func (d ruleDetailDisplayer) View(rules []*core.Rule) {
	d.display.DisplayLog("")
	if len(rules) == 0 {
		return
	}
	styled := make([]string, len(rules))
	for i, rule := range rules {
		header := getMessage(bundleRuleViewer, "summary.detail.header", i+1, rule.Name())
		body := newPropertyList()
		body.set("severity", textProperty(formatSeverity(rule.SeverityLevel())))
		body.set("engine", textProperty(rule.EngineName()))
		keys := []string{"severity", "engine"}
		if len(rule.Tags()) > 0 {
			body.set("tags", textProperty(strings.Join(rule.Tags(), ", ")))
			keys = append(keys, "tags")
		}
		urls := rule.ResourceURLs()
		if len(urls) == 1 {
			body.set("resource", textProperty(urls[0]))
			keys = append(keys, "resource")
		} else if len(urls) > 1 {
			body.set("resources", listProperty(urls))
			keys = append(keys, "resources")
		}
		if rule.Description() != "" {
			body.set("description", textProperty(rule.Description()))
			keys = append(keys, "description")
		}
		styled[i] = toStyledHeaderAndBody(header, body, keys)
	}
	d.display.DisplayLog(strings.Join(styled, "\n\n"))
	d.display.DisplayLog("")
}

var ruleTableColumns = []TableColumn{
	{Key: "num", Name: getMessage(bundleRuleViewer, "summary.table.num-column")},
	{Key: "name", Name: getMessage(bundleRuleViewer, "summary.table.name-column")},
	{Key: "engine", Name: getMessage(bundleRuleViewer, "summary.table.engine-column")},
	{Key: "severity", Name: getMessage(bundleRuleViewer, "summary.table.severity-column")},
	{Key: "tag", Name: getMessage(bundleRuleViewer, "summary.table.tag-column")},
}

func (d ruleTableDisplayer) View(rules []*core.Rule) {
	d.display.DisplayLog("")
	if len(rules) == 0 {
		return
	}
	rows := make([]*engineapi.ConfigObject, len(rules))
	for i, rule := range rules {
		rows[i] = engineapi.ObjectOf(
			"num", i+1,
			"name", rule.Name(),
			"engine", rule.EngineName(),
			"severity", formatSeverity(rule.SeverityLevel()),
			"tag", strings.Join(rule.Tags(), ", "),
		)
	}
	d.display.DisplayTable(TableOptions{Columns: ruleTableColumns, Data: rows})
	d.display.DisplayLog("")
}

// ConfigViewer shows a configuration model.
type ConfigViewer interface {
	View(model ConfigModel) error
}

type configStyledYAMLViewer struct{ display Display }

func (v configStyledYAMLViewer) View(model ConfigModel) error {
	output, err := model.ToFormattedOutput(formatStyledYAML)
	if err != nil {
		return err
	}
	v.display.DisplayLog("\n" + output)
	return nil
}

// actionSummaryViewer shows what an action is about to do and what it did.
type actionSummaryViewer struct{ display Display }

func (v actionSummaryViewer) ViewPreExecutionSummary(logFile string) {
	v.display.DisplayLog("")
	v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "common.streaming-logs-to"))
	v.display.DisplayLog(indent(logFile, 4))
	v.display.DisplayLog("")
}

func (v actionSummaryViewer) displaySummaryHeader() {
	v.display.DisplayLog(toStyledHeader(getMessage(bundleActionSummaryViewer, "common.summary-header")))
}

func (v actionSummaryViewer) displayLogFileInfo(logFile string) {
	v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "common.logfile-location"))
	v.display.DisplayLog(indent(logFile, 4))
}

func (v actionSummaryViewer) displayOutfiles(outfiles []string, key string) {
	v.display.DisplayLog(getMessage(bundleActionSummaryViewer, key))
	for _, outfile := range outfiles {
		v.display.DisplayLog(indent(outfile, 4))
	}
}

type configActionSummaryViewer struct{ actionSummaryViewer }

func (v configActionSummaryViewer) ViewPostExecutionSummary(logFile, outfile string) {
	v.display.DisplayLog("")
	v.displaySummaryHeader()
	v.display.DisplayLog("")
	if outfile != "" {
		v.displayOutfiles([]string{outfile}, "config-action.outfile-location")
		v.display.DisplayLog("")
	}
	v.displayLogFileInfo(logFile)
}

// ruleSelectionSummary is what the rules summary reads from a selection.
type ruleSelectionSummary interface {
	Count() int
	EngineNames() []string
	RulesFor(engineName string) []*core.Rule
}

type rulesActionSummaryViewer struct{ actionSummaryViewer }

func (v rulesActionSummaryViewer) ViewPostExecutionSummary(selection ruleSelectionSummary, logFile string, outfiles []string) {
	v.display.DisplayLog("")
	v.displaySummaryHeader()
	v.display.DisplayLog("")
	if selection.Count() == 0 {
		v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "rules-action.found-no-rules"))
	} else {
		v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "rules-action.rules-total", selection.Count(), len(selection.EngineNames())))
		for _, engineName := range selection.EngineNames() {
			v.display.DisplayLog(indent(getMessage(bundleActionSummaryViewer, "rules-action.rules-item", len(selection.RulesFor(engineName)), engineName), 4))
		}
	}
	v.display.DisplayLog("")
	if len(outfiles) > 0 {
		v.displayOutfiles(outfiles, "rules-action.outfile-location")
		v.display.DisplayLog("")
	}
	v.displayLogFileInfo(logFile)
}

type runActionSummaryViewer struct{ actionSummaryViewer }

var apexGuruAnalysisModeLabels = map[string]string{"full": "ADVANCED", "static": "BASIC"}

func (v runActionSummaryViewer) ViewPostExecutionSummary(results *core.RunResults, logFile string, outfiles []string) {
	v.display.DisplayLog("")
	v.displaySummaryHeader()
	v.display.DisplayLog("")
	if results.ViolationCount() == 0 {
		v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "run-action.found-no-violations"))
	} else {
		files := map[string]bool{}
		for _, violation := range results.Violations() {
			if file := violation.PrimaryLocation().File(); file != "" {
				files[file] = true
			}
		}
		v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "run-action.violations-total", results.ViolationCount(), len(files)))
		for _, severity := range core.AllSeverityLevels {
			if count := results.ViolationCountOfSeverity(severity); count > 0 {
				v.display.DisplayLog(indent(getMessage(bundleActionSummaryViewer, "run-action.violations-item", count, severity.String()), 4))
			}
		}
	}
	v.displayApexGuruAnalysisMode(results)
	v.display.DisplayLog("")
	if len(outfiles) > 0 {
		v.displayOutfiles(outfiles, "run-action.outfiles-total")
		v.display.DisplayLog("")
	}
	v.displayLogFileInfo(logFile)
}

func (v runActionSummaryViewer) displayApexGuruAnalysisMode(results *core.RunResults) {
	if !containsString(results.EngineNames(), "apexguru") {
		return
	}
	insights := results.EngineInsights("apexguru")
	if insights == nil {
		return
	}
	value, _ := insights.Get("analysisMode")
	mode, ok := value.(string)
	if !ok {
		return
	}
	label, known := apexGuruAnalysisModeLabels[mode]
	if !known {
		label = strings.ToUpper(mode)
	}
	v.display.DisplayLog(getMessage(bundleActionSummaryViewer, "run-action.apexguru-analysis-mode", label))
}
