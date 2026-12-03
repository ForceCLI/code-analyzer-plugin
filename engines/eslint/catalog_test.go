package eslint

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// Transcribed from test/rule-mappings.test.ts of the upstream engine: the
// rules described for the default configuration are exactly the rules of
// upstream's RULE_MAPPINGS, which the catalog records as the rules with a
// rule set.
func TestRuleMappings_match_the_rules_of_the_base_configs(t *testing.T) {
	t.Chdir(t.TempDir())
	descriptions, err := NewEngine(DefaultConfig()).DescribeRules(context.Background(), describeOptions(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	var described, mapped []string
	for _, d := range descriptions {
		described = append(described, d.Name)
	}
	for _, info := range Catalog() {
		if info.RuleSet != "" {
			mapped = append(mapped, info.Name)
		}
	}
	slices.Sort(described)
	if extra := difference(mapped, described); len(extra) > 0 {
		t.Errorf("rules in the rule mappings that no base config turns on: %v", extra)
	}
	if missing := difference(described, mapped); len(missing) > 0 {
		t.Errorf("described rules missing from the rule mappings: %v", missing)
	}
}

func TestCatalog_counts_rules_by_rule_set(t *testing.T) {
	counts := map[string]int{}
	for _, info := range Catalog() {
		counts[info.RuleSet]++
	}
	want := map[string]int{
		"eslint-base":       199,
		"lwc":               70,
		"react":             101,
		"react-jsx-a11y":    31,
		"slds-css":          12,
		"slds-html":         2,
		"typescript-eslint": 128,
		// Rules the base configurations name that upstream never
		// describes: deprecated rules and rules every configuration turns
		// off.
		"": 268,
	}
	for ruleSet, n := range want {
		if counts[ruleSet] != n {
			t.Errorf("rule set %q has %d rules, want %d", ruleSet, counts[ruleSet], n)
		}
	}
}

func TestCatalog_rules_all_have_a_go_implementation_except_those_not_yet_ported(t *testing.T) {
	var unported, ported []string
	for _, info := range Catalog() {
		switch {
		case !isPorted(info.Name) && !notYetPorted[info.Name]:
			unported = append(unported, info.Name)
		case isPorted(info.Name) && notYetPorted[info.Name]:
			ported = append(ported, info.Name)
		}
	}
	if len(unported) > 0 {
		t.Errorf("rules without a Go implementation: %v", unported)
	}
	if len(ported) > 0 {
		t.Errorf("ported rules still listed in notYetPorted: %v", ported)
	}
}

func TestCatalog_records_rule_metadata(t *testing.T) {
	info, ok := LookupRule("no-unused-vars")
	if !ok {
		t.Fatal("no-unused-vars missing")
	}
	if info.Type != "problem" || info.Description != "Disallow unused variables" || info.URL != "https://eslint.org/docs/latest/rules/no-unused-vars" ||
		info.Messages["unusedVar"] == "" || !info.HasSuggestions || len(info.Schema) == 0 {
		t.Errorf("no-unused-vars: %+v", info)
	}
	if info, _ := LookupRule("prefer-const"); info.Fixable != "code" {
		t.Errorf("prefer-const fixable = %q", info.Fixable)
	}
	if info, _ := LookupRule("no-new-symbol"); !info.Deprecated {
		t.Error("no-new-symbol is not deprecated")
	}
	if PackageVersions()["eslint"] != "9.39.5" || PackageVersions()["@salesforce/code-analyzer-eslint-engine"] != EngineVersion {
		t.Errorf("package versions %v", PackageVersions())
	}
}

// The infrastructure needs of these rules were checked by reading their
// source.
func TestCatalog_infrastructure_of_rules_read_by_hand(t *testing.T) {
	for name, want := range map[string]string{
		// Reports debugger statements from the syntax tree.
		"no-debugger": NeedsAST,
		// Compares the decorators and properties of a class.
		"@lwc/lwc/valid-api": NeedsAST,
		// Compares the tokens of the two operands with astUtils.equalTokens.
		"no-duplicate-case": NeedsTokens,
		// Finds the == operator token to report and fix it.
		"eqeqeq": NeedsTokens,
		// Reads the @jsx pragma comment through util/pragma.js.
		"react/jsx-key": NeedsTokens,
		// Collects variables and references with sourceCode.getScope.
		"no-unused-vars":              NeedsScope,
		"react-hooks/exhaustive-deps": NeedsScope,
		// Listens to onCodePathStart and onCodePathSegmentEnd.
		"getter-return":              NeedsCodePath,
		"no-unreachable":             NeedsCodePath,
		"react-hooks/rules-of-hooks": NeedsCodePath,
		// docs.requiresTypeChecking is true.
		"@typescript-eslint/no-floating-promises": NeedsTypes,
		"@typescript-eslint/naming-convention":    NeedsTypes,
		"@salesforce-ux/slds/enforce-bem-usage":   NeedsHTMLParser,
		"@salesforce-ux/slds/no-slds-private-var": NeedsCSSParser,
		// Configured for HTML and CSS files.
		"@salesforce-ux/slds/no-deprecated-classes-slds2": NeedsHTMLAndCSSParsers,
	} {
		info, ok := LookupRule(name)
		if !ok {
			t.Errorf("%s missing", name)
			continue
		}
		if got := info.Infrastructure(); got != want {
			t.Errorf("%s needs %q, want %q (needs %v)", name, got, want, info.Needs)
		}
	}
	if info, _ := LookupRule("@typescript-eslint/consistent-type-assertions"); !info.UsesTypeInformationWhenAvailable() {
		t.Error("@typescript-eslint/consistent-type-assertions does not use type information when available")
	}
}

// pluginOf returns the namespace of a rule's plugin, or "eslint" for the
// rules built into ESLint.
func pluginOf(ruleName string) string {
	if i := strings.LastIndex(ruleName, "/"); i >= 0 {
		return ruleName[:i]
	}
	return "eslint"
}

// infrastructureTable returns the markdown table of PORT_NOTES.md: for
// each plugin and infrastructure level, the number of Recommended rules
// and of all rules that upstream describes.
func infrastructureTable() string {
	plugins := []string{"eslint", "@lwc/lwc", "@lwc/lwc-platform", "@salesforce/lightning", "import", "jest",
		"react", "react-hooks", "jsx-a11y", "@typescript-eslint", "@salesforce-ux/slds"}
	type count struct{ recommended, all int }
	counts := map[string]map[string]*count{}
	ruleSets := map[string][]string{}
	totals := map[string]*count{}
	for _, info := range Catalog() {
		if info.RuleSet == "" {
			continue
		}
		plugin := pluginOf(info.Name)
		if !slices.Contains(ruleSets[plugin], info.RuleSet) {
			ruleSets[plugin] = append(ruleSets[plugin], info.RuleSet)
		}
		level := info.Infrastructure()
		if counts[plugin] == nil {
			counts[plugin] = map[string]*count{}
		}
		for _, c := range []map[string]*count{counts[plugin], totals} {
			for _, key := range []string{level, "total"} {
				if c[key] == nil {
					c[key] = &count{}
				}
				c[key].all++
				if info.IsRecommended() {
					c[key].recommended++
				}
			}
		}
	}
	var levels []string
	for _, level := range InfrastructureLevels {
		if totals[level] != nil {
			levels = append(levels, level)
		}
	}
	cell := func(c *count) string {
		if c == nil {
			return "-"
		}
		return fmt.Sprintf("%d / %d", c.recommended, c.all)
	}
	var b strings.Builder
	b.WriteString("| Plugin | Rule mappings | " + strings.Join(levels, " | ") + " | Total |\n")
	b.WriteString("|---|---" + strings.Repeat("|---", len(levels)+1) + "|\n")
	for _, plugin := range append(plugins, "") {
		row, label, mappings := counts[plugin], "`"+plugin+"`", strings.Join(ruleSets[plugin], ", ")
		if plugin == "" {
			row, label = totals, "All"
		}
		b.WriteString("| " + label + " | " + mappings)
		for _, level := range append(levels, "total") {
			b.WriteString(" | " + cell(row[level]))
		}
		b.WriteString(" |\n")
	}
	return b.String()
}

const (
	tableStart = "<!-- infrastructure table: generated by TestPortNotes_infrastructure_table_matches_the_catalog -->\n"
	tableEnd   = "<!-- end of infrastructure table -->"
)

func TestPortNotes_infrastructure_table_matches_the_catalog(t *testing.T) {
	data, err := os.ReadFile("PORT_NOTES.md")
	if err != nil {
		t.Fatal(err)
	}
	notes := string(data)
	start, end := strings.Index(notes, tableStart), strings.Index(notes, tableEnd)
	if start < 0 || end < start {
		t.Fatalf("PORT_NOTES.md has no infrastructure table markers; the table is:\n%s", infrastructureTable())
	}
	if got, want := notes[start+len(tableStart):end], infrastructureTable(); got != want {
		t.Errorf("the table in PORT_NOTES.md differs from the catalog; it should be:\n%s", want)
	}
}
