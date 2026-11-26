package core

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/rule-selection.test.ts.

type rsFixture struct {
	analyzer        *CodeAnalyzer
	fileSystem      *fakeFileSystem
	plugin          *stubEnginePlugin
	sampleTimestamp time.Time
	clock           engineapi.FixedClock
}

// rsCreateCodeAnalyzer is upstream's createCodeAnalyzer: a CodeAnalyzer with
// a fake file system, a fixed clock and fixed identifiers, without plugins.
func rsCreateCodeAnalyzer(t *testing.T, config *CodeAnalyzerConfig) *rsFixture {
	t.Helper()
	if config == nil {
		config = ConfigWithDefaults()
	}
	f := &rsFixture{fileSystem: newFakeFileSystem()}
	f.analyzer = NewCodeAnalyzerWithFileSystem(config, f.fileSystem)
	f.sampleTimestamp = time.Now().Truncate(time.Millisecond)
	f.clock = engineapi.FixedClock{Time: f.sampleTimestamp}
	f.analyzer.SetClock(f.clock)
	f.analyzer.SetUniqueIDGenerator(fixedUniqueIDGenerator{})
	return f
}

// rsSetupWithStubPlugin is upstream's setupCodeAnalyzerWithStubPlugin.
func rsSetupWithStubPlugin(t *testing.T, config *CodeAnalyzerConfig) *rsFixture {
	t.Helper()
	f := rsCreateCodeAnalyzer(t, config)
	f.plugin = newStubEnginePlugin()
	mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), f.plugin))
	return f
}

func rsConfigFromJSONObject(t *testing.T, jsonText string) *CodeAnalyzerConfig {
	t.Helper()
	value, err := engineapi.ParseJSON([]byte(jsonText))
	mustNoErr(t, err)
	config, err := ConfigFromObject(value.(*engineapi.ConfigObject), "")
	mustNoErr(t, err)
	return config
}

func rsConfigFromFile(t *testing.T, name string) *CodeAnalyzerConfig {
	t.Helper()
	config, err := ConfigFromFile(filepath.Join(testDir, "test-data", name))
	mustNoErr(t, err)
	return config
}

func (f *rsFixture) selectRules(t *testing.T, selectors ...string) *RuleSelection {
	t.Helper()
	selection, err := f.analyzer.SelectRules(context.Background(), selectors, SelectOptions{})
	mustNoErr(t, err)
	return selection
}

func (f *rsFixture) selectRulesErr(selectors ...string) error {
	_, err := f.analyzer.SelectRules(context.Background(), selectors, SelectOptions{})
	return err
}

func rsRuleNamesFor(selection *RuleSelection, engineName string) []string {
	names := []string{}
	for _, rule := range selection.RulesFor(engineName) {
		names = append(names, rule.Name())
	}
	return names
}

func rsExpectEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got: %#v\nwant: %#v", label, got, want)
	}
}

func rsExpectRuleNames(t *testing.T, selection *RuleSelection, engineName string, want []string) {
	t.Helper()
	rsExpectEqual(t, "rules of "+engineName, rsRuleNamesFor(selection, engineName), want)
}

func rsRulesWorkingFolderRoot(root string, clock engineapi.Clock) string {
	return filepath.Join(root, "code-analyzer-0", "rules-"+engineapi.FormatDateTime(clock))
}

func rsMessagesEndingWith(messages []string, suffix string) int {
	count := 0
	for _, m := range messages {
		if strings.HasSuffix(m, suffix) {
			count++
		}
	}
	return count
}

func rsDebugMessagesContaining(events []LogEvent, substring string) []string {
	messages := []string{}
	for _, e := range events {
		if e.LogLevel == LogLevelDebug && strings.Contains(e.Message, substring) {
			messages = append(messages, e.Message)
		}
	}
	return messages
}

func TestRuleSelectionBasic(t *testing.T) {
	t.Run("When no rule selectors are provided then the Recommended tag is used", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t)
		rsExpectEqual(t, "selection", selection, f.selectRules(t, "Recommended"))

		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		rsExpectEqual(t, "count", selection.Count(), 6)
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleA", "stub2RuleC"})
		rsExpectRuleNames(t, selection, "stubEngine3", []string{"stub3RuleA"})

		stub1RuleB := selection.RulesFor("stubEngine1")[1]
		rsExpectEqual(t, "engine name", stub1RuleB.EngineName(), "stubEngine1")
		rsExpectEqual(t, "description", stub1RuleB.Description(), "Some description for stub1RuleB")
		rsExpectEqual(t, "name", stub1RuleB.Name(), "stub1RuleB")
		rsExpectEqual(t, "resource urls", stub1RuleB.ResourceURLs(), []string{"https://example.com/stub1RuleB"})
		rsExpectEqual(t, "severity", stub1RuleB.SeverityLevel(), SeverityHigh)
		rsExpectEqual(t, "tags", stub1RuleB.Tags(), []string{"Recommended", "Security"})

		rule, err := selection.Rule("stubEngine1", "stub1RuleB")
		mustNoErr(t, err)
		rsExpectEqual(t, "rule from selection", rule, stub1RuleB)
	})

	t.Run("When all is provide then all is returned", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "all")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		rsExpectEqual(t, "count", selection.Count(), 9)
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD", "stub1RuleE"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleA", "stub2RuleB", "stub2RuleC"})
		rsExpectRuleNames(t, selection, "stubEngine3", []string{"stub3RuleA"})
	})

	t.Run("When test selector is an individual rule name then only that rule is selected", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "stub2RuleB")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine2"})
		rsExpectEqual(t, "count", selection.Count(), 1)
		rsExpectRuleNames(t, selection, "stubEngine1", []string{})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleB"})
	})

	t.Run("When test selector is tag then all rules with that tag are selected", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "CodeStyle")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1"})
		rsExpectEqual(t, "count", selection.Count(), 2)
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleD"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{})
	})

	t.Run("When test selector is an engine name then all rules from that engine are selected", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "stubEngine1")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1"})
		rsExpectEqual(t, "count", selection.Count(), 5)
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD", "stub1RuleE"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{})
	})

	t.Run("When test selector a severity level then all rules with that severity are selected", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "3")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleC", "stub1RuleE"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleA"})
		rsExpectRuleNames(t, selection, "stubEngine3", []string{"stub3RuleA"})
	})

	t.Run("When using a colon with a rule selector, then it acts like an intersection of two selectors", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		for _, tc := range []struct {
			selector    string
			stubEngine1 []string
			stubEngine2 []string
		}{
			{"stubEngine1:4", []string{"stub1RuleA", "stub1RuleD"}, []string{}},
			{"stubEngine2:Recommended", []string{}, []string{"stub2RuleA", "stub2RuleC"}},
			{"all:stub1RuleC", []string{"stub1RuleC"}, []string{}},
			{"Recommended:2", []string{"stub1RuleB"}, []string{"stub2RuleC"}},
			{"Custom:Performance", []string{"stub1RuleC"}, []string{"stub2RuleB"}},
			{"Custom:Performance:3", []string{"stub1RuleC"}, []string{}},
			{"Performance:2", []string{}, []string{}},
		} {
			selection := f.selectRules(t, tc.selector)
			rsExpectEqual(t, tc.selector+" stubEngine1", rsRuleNamesFor(selection, "stubEngine1"), tc.stubEngine1)
			rsExpectEqual(t, tc.selector+" stubEngine2", rsRuleNamesFor(selection, "stubEngine2"), tc.stubEngine2)
		}
	})

	for _, tc := range []struct {
		description string
		selectors   []string
	}{
		{"When multiple selectors are provided, then it acts like a union", []string{"Security", "stubEngine2", "stub1RuleD"}},
		{"When using a comma to join two rule selectors, then it acts like a union", []string{"Security,stubEngine2,stub1RuleD"}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			f := rsSetupWithStubPlugin(t, nil)
			selection := f.selectRules(t, tc.selectors...)
			rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2"})
			rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleB", "stub1RuleD"})
			rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleA", "stub2RuleB", "stub2RuleC"})

			// Sanity check against duplicates
			rsExpectEqual(t, "selection without duplicates", f.selectRules(t, "all", "Performance", "DoesNotExist"), f.selectRules(t, "all"))
		})
	}
}

func TestRuleSelectionOperatorPrecedence(t *testing.T) {
	type precedenceCase struct {
		selector         string
		engines          []string
		stubEngine1Rules []string
		stubEngine2Rules []string
		stubEngine3Rules []string
	}
	run := func(t *testing.T, prefix string, cases []precedenceCase) {
		for _, tc := range cases {
			t.Run(prefix+tc.selector, func(t *testing.T) {
				f := rsSetupWithStubPlugin(t, nil)
				selection := f.selectRules(t, tc.selector)
				rsExpectEqual(t, "engine names", selection.EngineNames(), tc.engines)
				rsExpectRuleNames(t, selection, "stubEngine1", tc.stubEngine1Rules)
				rsExpectRuleNames(t, selection, "stubEngine2", tc.stubEngine2Rules)
				rsExpectRuleNames(t, selection, "stubEngine3", tc.stubEngine3Rules)
			})
		}
	}

	run(t, "In the absence of parenthesis-defined ordering, commas are applied after colons. Case: ", []precedenceCase{
		{"Recommended:Performance,2", []string{"stubEngine1", "stubEngine2"},
			[]string{"stub1RuleB", "stub1RuleC"}, []string{"stub2RuleC"}, []string{}},
		{"2,Recommended:Performance", []string{"stubEngine1", "stubEngine2"},
			[]string{"stub1RuleB", "stub1RuleC"}, []string{"stub2RuleC"}, []string{}},
		{"Recommended,3:Performance", []string{"stubEngine1", "stubEngine2", "stubEngine3"},
			[]string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{"stub2RuleA", "stub2RuleC"}, []string{"stub3RuleA"}},
		{"3:Performance,Recommended", []string{"stubEngine1", "stubEngine2", "stubEngine3"},
			[]string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{"stub2RuleA", "stub2RuleC"}, []string{"stub3RuleA"}},
	})

	run(t, "Operations within parentheses resolve before operations outside them. Case: ", []precedenceCase{
		{"(2,3):stubEngine1", []string{"stubEngine1"},
			[]string{"stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{}, []string{}},
		{"stubEngine1:(2,3)", []string{"stubEngine1"},
			[]string{"stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{}, []string{}},
		{"(stubEngine1:2),3", []string{"stubEngine1", "stubEngine2", "stubEngine3"},
			[]string{"stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{"stub2RuleA"}, []string{"stub3RuleA"}},
		{"3,(stubEngine1:2)", []string{"stubEngine1", "stubEngine2", "stubEngine3"},
			[]string{"stub1RuleB", "stub1RuleC", "stub1RuleE"}, []string{"stub2RuleA"}, []string{"stub3RuleA"}},
	})

	t.Run("Operations with nested parentheses are properly resolved", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "stubEngine1:(2,Performance:(3,4))")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1"})
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleB", "stub1RuleC", "stub1RuleE"})
	})

	for _, tc := range []struct {
		description string
		selectors   []string
	}{
		{"When colons are used and multiple selectors are provided, then we get correct union and intersection behavior",
			[]string{"Recommended:Performance", "stubEngine2:2", "stubEngine2:DoesNotExist"}},
		{"When colons and commas are nested via parentheses, then we get correct union and intersection behavior",
			[]string{"(Recommended:Performance),(stubEngine2:2),(stubEngine2:DoesNotExist)"}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			f := rsSetupWithStubPlugin(t, nil)
			selection := f.selectRules(t, tc.selectors...)
			rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2"})
			rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleC"})
			rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleC"})
		})
	}

	t.Run("Redundant parentheses are accepted", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "((((((((stub1RuleC))))))))")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1"})
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleC"})
	})
}

func TestRuleSelectionInvalidSelectors(t *testing.T) {
	for _, tc := range []struct {
		description string
		selector    string
		want        string
	}{
		{"Whitespace within selectors is not allowed", "  (  stubEngine1 ) , ( stubEngine2   )   ", "looks incorrect"},
		{"Empty selectors are rejected. Case: empty string", "", "empty"},
		{"Empty selectors are rejected. Case: empty parentheses", "()", "empty"},
		{"leading commas are rejected", ",asdfasdf", "start or end with an operator"},
		{"leading colons are rejected", ":asdfasdf", "start or end with an operator"},
		{"trailing commas are rejected", "asdfasdf,", "start or end with an operator"},
		{"trailing colons are rejected", "asdfasdf:", "start or end with an operator"},
		{"When parentheses are unbalanced, an error is thrown. Case: a,b)", "a,b)", "looks incorrect"},
		{"When parentheses are unbalanced, an error is thrown. Case: (a,b", "(a,b", "looks incorrect"},
		{"When parentheses are unbalanced, an error is thrown. Case: ((a,b)", "((a,b)", "looks incorrect"},
		{"When parentheses are unbalanced, an error is thrown. Case: (a),b)", "(a),b)", "looks incorrect"},
		{"When parentheses are unbalanced, an error is thrown. Case: )a,b)", ")a,b)", "looks incorrect"},
		{"When parentheses are unbalanced, an error is thrown. Case: a,b(", "a,b(", "looks incorrect"},
		{"When parentheses are not accompanied by valid joiners, an error is thrown. Case: 2(a,b)", "2(a,b)", "looks incorrect"},
		{"When parentheses are not accompanied by valid joiners, an error is thrown. Case: (a,b)2", "(a,b)2", "looks incorrect"},
		{"When parentheses are not accompanied by valid joiners, an error is thrown. Case: 2(a:b)", "2(a:b)", "looks incorrect"},
		{"When parentheses are not accompanied by valid joiners, an error is thrown. Case: (a:b)2", "(a:b)2", "looks incorrect"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			f := rsSetupWithStubPlugin(t, nil)
			expectErrContains(t, f.selectRulesErr(tc.selector), tc.want)
		})
	}
}

func TestRuleSelectionSeverityAndCase(t *testing.T) {
	t.Run("When selecting rules based on severity names instead of severity number, then we correctly return the rules", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t, "High", "Recommended:Low")
		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2"})
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleC"})
	})

	t.Run("When selector is the wrong case, then we still accept the selector since we treat selection with case insensitivity", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection1 := f.selectRules(t, "RecOmmended:higH", "perFORMance")
		rsExpectEqual(t, "engine names", selection1.EngineNames(), []string{"stubEngine1", "stubEngine2"})
		rsExpectRuleNames(t, selection1, "stubEngine1", []string{"stub1RuleB", "stub1RuleC", "stub1RuleE"})
		rsExpectRuleNames(t, selection1, "stubEngine2", []string{"stub2RuleB", "stub2RuleC"})

		rsExpectEqual(t, "Stub1RulEd", f.selectRules(t, "Stub1RulEd"), f.selectRules(t, "stub1RuleD"))
		rsExpectEqual(t, "aLL", f.selectRules(t, "aLL"), f.selectRules(t, "all"))
	})
}

func TestRuleSelectionWithConfigOverrides(t *testing.T) {
	t.Run("When config contains rule overrides for the selected rules, then the rule selection contains these overrides", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromFile(t, "sample-config-01.yaml"))
		selection := f.selectRules(t)

		rsExpectEqual(t, "engine names", selection.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		rsExpectEqual(t, "count", selection.Count(), 6)

		// sample-config-01.yaml makes stub1RuleD Recommended and stub2RuleA no longer Recommended.
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC", "stub1RuleD"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleC"})
		rsExpectRuleNames(t, selection, "stubEngine3", []string{"stub3RuleA"})

		// sample-config-01.yaml changes the severity of stub1RuleB.
		stub1RuleB := selection.RulesFor("stubEngine1")[1]
		rsExpectEqual(t, "engine name", stub1RuleB.EngineName(), "stubEngine1")
		rsExpectEqual(t, "name", stub1RuleB.Name(), "stub1RuleB")
		rsExpectEqual(t, "resource urls", stub1RuleB.ResourceURLs(), []string{"https://example.com/stub1RuleB"})
		rsExpectEqual(t, "severity", stub1RuleB.SeverityLevel(), SeverityCritical)
		rsExpectEqual(t, "tags", stub1RuleB.Tags(), []string{"Recommended", "Security"})
	})

	t.Run("When config contains rule overrides, then we can select based on the new tags", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromFile(t, "sample-config-01.yaml"))
		selection := f.selectRules(t, "SomeNewTag")
		rsExpectRuleNames(t, selection, "stubEngine1", []string{})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleA"})

		// sample-config-01.yaml changes the tags of stub2RuleA.
		stub2RuleA := selection.RulesFor("stubEngine2")[0]
		rsExpectEqual(t, "engine name", stub2RuleA.EngineName(), "stubEngine2")
		rsExpectEqual(t, "name", stub2RuleA.Name(), "stub2RuleA")
		rsExpectEqual(t, "resource urls", stub2RuleA.ResourceURLs(), []string{"https://example.com/stub2RuleA"})
		rsExpectEqual(t, "severity", stub2RuleA.SeverityLevel(), SeverityModerate)
		rsExpectEqual(t, "tags", stub2RuleA.Tags(), []string{"Security", "SomeNewTag"})
	})

	t.Run("When config contains severity overrides, then we can select based on the severity values", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromFile(t, "sample-config-01.yaml"))
		selection := f.selectRules(t, "5")
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleD"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{})
	})
}

func TestRuleSelectionDisabledRules(t *testing.T) {
	type expectedRules struct {
		engine string
		rules  []string
	}
	for _, tc := range []struct {
		description string
		config      string
		selector    string
		expected    []expectedRules
	}{
		{"When config contains disabled:true for a rule, then that rule is not selected",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true}}}}`,
			"Recommended",
			[]expectedRules{
				{"stubEngine1", []string{"stub1RuleA", "stub1RuleC"}},
				{"stubEngine2", []string{"stub2RuleA", "stub2RuleC"}},
			}},
		{"When config contains disabled:false for a rule, then that rule is still selected normally",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": false}}}}`,
			"Recommended",
			[]expectedRules{
				{"stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleC"}},
				{"stubEngine2", []string{"stub2RuleA", "stub2RuleC"}},
			}},
		{"When multiple rules are disabled via config, then all disabled rules are excluded from selection",
			`{"rules": {
				"stubEngine1": {"stub1RuleA": {"disabled": true}, "stub1RuleB": {"disabled": true}, "stub1RuleC": {"disabled": true}},
				"stubEngine2": {"stub2RuleA": {"disabled": true}}
			}}`,
			"Recommended",
			[]expectedRules{
				{"stubEngine1", []string{}},
				{"stubEngine2", []string{"stub2RuleC"}},
				{"stubEngine3", []string{"stub3RuleA"}},
			}},
		{"When disabled rule is explicitly selected by name, it is still excluded",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true}}}}`,
			"stub1RuleB",
			[]expectedRules{{"stubEngine1", []string{}}}},
		{"When disabled rule is selected via engine name, it is still excluded",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true}, "stub1RuleD": {"disabled": true}}}}`,
			"stubEngine1",
			[]expectedRules{{"stubEngine1", []string{"stub1RuleA", "stub1RuleC", "stub1RuleE"}}}},
		{"When disabled rule is selected via all selector, it is still excluded",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true}}, "stubEngine2": {"stub2RuleA": {"disabled": true}}}}`,
			"all",
			[]expectedRules{
				{"stubEngine1", []string{"stub1RuleA", "stub1RuleC", "stub1RuleD", "stub1RuleE"}},
				{"stubEngine2", []string{"stub2RuleB", "stub2RuleC"}},
			}},
		{"When disabled is combined with other property overrides, the rule is still excluded",
			`{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true, "severity": 1, "tags": ["NewTag"]}}}}`,
			"Recommended",
			[]expectedRules{{"stubEngine1", []string{"stub1RuleA", "stub1RuleC"}}}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			f := rsSetupWithStubPlugin(t, rsConfigFromJSONObject(t, tc.config))
			selection := f.selectRules(t, tc.selector)
			for _, e := range tc.expected {
				rsExpectRuleNames(t, selection, e.engine, e.rules)
			}
		})
	}

	t.Run("When disabled rules are excluded, a single info log message is emitted with all disabled rules", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromJSONObject(t, `{"rules": {"stubEngine1": {"stub1RuleB": {"disabled": true}}}}`))
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t, "Recommended")

		var disabledRuleLogEvents []LogEvent
		for _, e := range recorder.logEvents() {
			if e.LogLevel == LogLevelInfo && strings.Contains(e.Message, "disabled") && strings.Contains(e.Message, "stubEngine1:stub1RuleB") {
				disabledRuleLogEvents = append(disabledRuleLogEvents, e)
			}
		}
		if len(disabledRuleLogEvents) != 1 {
			t.Fatalf("expected 1 log event about disabled rules, got %d", len(disabledRuleLogEvents))
		}
		rsExpectEqual(t, "message", disabledRuleLogEvents[0].Message, getMessage("RulesDisabledInConfig", 1, "stubEngine1:stub1RuleB"))
	})

	t.Run("When multiple disabled rules are excluded, they are all listed in a single log message", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromJSONObject(t, `{"rules": {
			"stubEngine1": {"stub1RuleA": {"disabled": true}, "stub1RuleB": {"disabled": true}},
			"stubEngine2": {"stub2RuleA": {"disabled": true}}
		}}`))
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t, "Recommended")

		var disabledRuleLogEvents []LogEvent
		for _, e := range recorder.logEvents() {
			if e.LogLevel == LogLevelInfo && strings.Contains(e.Message, "disabled") {
				disabledRuleLogEvents = append(disabledRuleLogEvents, e)
			}
		}
		if len(disabledRuleLogEvents) != 1 {
			t.Fatalf("expected 1 log event about disabled rules, got %d", len(disabledRuleLogEvents))
		}
		message := disabledRuleLogEvents[0].Message
		for _, want := range []string{"3 rule(s)", "stubEngine1:stub1RuleA", "stubEngine1:stub1RuleB", "stubEngine2:stub2RuleA"} {
			if !strings.Contains(message, want) {
				t.Errorf("expected message to contain %q, got %q", want, message)
			}
		}
	})

	t.Run("When loading config from yaml file with disabled rules, disabled rules are excluded from selection", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, rsConfigFromFile(t, "sample-config-with-disabled-rule.yaml"))
		selection := f.selectRules(t, "all")
		rsExpectRuleNames(t, selection, "stubEngine1", []string{"stub1RuleA", "stub1RuleB", "stub1RuleD", "stub1RuleE"})
		rsExpectRuleNames(t, selection, "stubEngine2", []string{"stub2RuleB", "stub2RuleC"})
	})
}

func TestRuleSelectionEngineFailures(t *testing.T) {
	t.Run("When an engine fails to return its rules, an error is logged and empty results are returned", func(t *testing.T) {
		f := rsCreateCodeAnalyzer(t, nil)
		mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), newThrowingEnginePlugin2()))
		recorder := recordEvents(f.analyzer, EventTypeLog)

		selection := f.selectRules(t)

		rsExpectEqual(t, "count", selection.Count(), 0)
		var errorEvents []LogEvent
		for _, e := range recorder.logEvents() {
			if e.LogLevel == LogLevelError {
				errorEvents = append(errorEvents, e)
			}
		}
		if len(errorEvents) != 1 {
			t.Fatalf("expected 1 error log event, got %d", len(errorEvents))
		}
		rsExpectEqual(t, "message", errorEvents[0].Message,
			getMessage("PluginErrorWhenGettingRules", "someEngine", "SomeErrorFromDescribeRules")+"\n\n"+
				getMessage("InstructionsToIgnoreErrorAndDisableEngine", "someEngine"))
	})

	t.Run("When an engine returns multiple rules with the same name, then error", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), newRepeatedRuleNameEnginePlugin()))
		expectErrContains(t, f.selectRulesErr(),
			getMessage("EngineReturnedMultipleRulesWithSameName", "repeatedRuleNameEngine", "repeatedRule"))
	})

	t.Run("When attempting to get a rule that does not exist in the selection, then error", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		selection := f.selectRules(t)
		_, err := selection.Rule("stubEngine1", "doesNotExist")
		expectErrContains(t, err, getMessage("RuleDoesNotExistInSelection", "doesNotExist", "stubEngine1"))
		_, err = selection.Rule("oopsEngine", "stub1RuleD")
		expectErrContains(t, err, getMessage("RuleDoesNotExistInSelection", "stub1RuleD", "oopsEngine"))
	})
}

func TestRuleSelectionOptInRuleFamilies(t *testing.T) {
	for _, family := range []struct {
		name      string
		plugin    func() engineapi.EnginePlugin
		engine    string
		testCases []struct {
			description string
			selector    string
			want        []string
		}
	}{
		{name: "apex-guru rule selection behavior", plugin: newApexGuruEnginePlugin, engine: "apexGuruEngine",
			testCases: []struct {
				description string
				selector    string
				want        []string
			}{
				{"apex-guru rules are NOT selected by the default Recommended selector", "Recommended", []string{}},
				{"apex-guru rules are NOT selected by severity number selector", "4", []string{}},
				{"apex-guru rules are NOT selected by severity name selector", "Low", []string{}},
				{"apex-guru rules are NOT selected by all", "all", []string{}},
				{"apex-guru rules ARE selected by engine name", "apexGuruEngine", []string{"apexGuruRule1", "apexGuruRule2"}},
				{"apex-guru rules ARE selected by rule name", "apexGuruRule1", []string{"apexGuruRule1"}},
				{"apex-guru rules ARE selected by the apex-guru tag", "apex-guru", []string{"apexGuruRule1", "apexGuruRule2"}},
				{"apex-guru rules ARE selected by other tag they carry", "Performance", []string{"apexGuruRule1"}},
			}},
		{name: "UIBundle rule selection behavior", plugin: newUIBundleEnginePlugin, engine: "uibundleEngine",
			testCases: []struct {
				description string
				selector    string
				want        []string
			}{
				{"UIBundle rules are NOT selected by severity number selector", "4", []string{}},
				{"UIBundle rules are NOT selected by severity name selector", "Low", []string{}},
				{"UIBundle rules are NOT selected by all", "all", []string{}},
				{"UIBundle rules ARE selected by engine name", "uibundleEngine", []string{"uibundleRule1", "uibundleRule2"}},
				{"UIBundle rules ARE selected by rule name", "uibundleRule1", []string{"uibundleRule1"}},
				{"UIBundle rules ARE selected by UIBundle tag", "UIBundle", []string{"uibundleRule1", "uibundleRule2"}},
				{"UIBundle rules ARE selected by UIBundleIntegrity tag they carry", "UIBundleIntegrity", []string{"uibundleRule1", "uibundleRule2"}},
			}},
	} {
		t.Run(family.name, func(t *testing.T) {
			for _, tc := range family.testCases {
				t.Run(tc.description, func(t *testing.T) {
					f := rsCreateCodeAnalyzer(t, nil)
					mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), family.plugin()))
					rsExpectRuleNames(t, f.selectRules(t, tc.selector), family.engine, tc.want)
				})
			}
		})
	}
}

func TestRuleSelectionDescribeOptions(t *testing.T) {
	t.Run("When selectRules is not provided with SelectOptions, then workspace should be undefined for all engines", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		f.selectRules(t, "all")

		rulesRoot := rsRulesWorkingFolderRoot(tempDir(), f.clock)
		for _, engineName := range []string{"stubEngine1", "stubEngine2"} {
			expected := []engineapi.DescribeOptions{{
				LogFolder:     f.analyzer.Config().LogFolder(),
				WorkingFolder: filepath.Join(rulesRoot, engineName),
				Workspace:     nil,
			}}
			var got []engineapi.DescribeOptions
			switch engine := f.plugin.getCreatedEngine(engineName).(type) {
			case *stubEngine1:
				got = engine.describes()
			case *stubEngine2:
				got = engine.describes()
			}
			rsExpectEqual(t, engineName+" describe options", got, expected)
		}
	})

	t.Run("When selectRules is provided with SelectOptions, then they are forwarded to the engines", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		ctx := context.Background()
		// Upstream uses the package's src and test folders; testdata has no
		// src folder, so package.json takes its place.
		workspace, err := f.analyzer.CreateWorkspace(ctx, []string{toAbsolutePath("package.json"), toAbsolutePath("test")}, nil)
		mustNoErr(t, err)
		_, err = f.analyzer.SelectRules(ctx, []string{"all"}, SelectOptions{Workspace: workspace})
		mustNoErr(t, err)

		for _, engineName := range []string{"stubEngine1", "stubEngine2"} {
			var history []engineapi.DescribeOptions
			switch engine := f.plugin.getCreatedEngine(engineName).(type) {
			case *stubEngine1:
				history = engine.describes()
			case *stubEngine2:
				history = engine.describes()
			}
			if len(history) != 1 {
				t.Fatalf("expected 1 describe call of %s, got %d", engineName, len(history))
			}
			rsExpectEqual(t, engineName+" log folder", history[0].LogFolder, f.analyzer.Config().LogFolder())
			if history[0].Workspace == nil {
				t.Fatalf("expected %s to receive a workspace", engineName)
			}
			rsExpectEqual(t, engineName+" workspace id", history[0].Workspace.ID(), "FixedId")
		}
	})
}

func TestRuleSelectionEvents(t *testing.T) {
	t.Run("When selecting rules, then the log events should include the start and end of each engine's rule gathering", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t)

		logEvents := recorder.logEvents()
		if len(logEvents) < 4 {
			t.Fatalf("expected at least 4 log events, got %d", len(logEvents))
		}
		for _, message := range []string{
			getMessage("GatheringRulesFromEngine", "stubEngine1"),
			getMessage("GatheringRulesFromEngine", "stubEngine2"),
			getMessage("FinishedGatheringRulesFromEngine", 5, "stubEngine1"),
			getMessage("FinishedGatheringRulesFromEngine", 3, "stubEngine2"),
		} {
			expected := LogEvent{Timestamp: f.sampleTimestamp, LogLevel: LogLevelDebug, Message: message}
			found := false
			for _, e := range logEvents {
				if reflect.DeepEqual(e, expected) {
					found = true
				}
			}
			if !found {
				t.Errorf("expected log events to contain %#v", expected)
			}
		}
	})

	t.Run("When selecting rules, then the engine progress events should aggregated and emitted as RuleSelectionProgressEvent", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeRuleSelectionProgress)
		f.selectRules(t)

		events := recorder.all()
		if len(events) != 11 {
			t.Fatalf("expected 11 rule selection progress events, got %d: %#v", len(events), events)
		}
		expectedPercentages := []float64{
			0,                  // initial progress always reported
			6.666666666666667,  // average of 20 from engine1, 0 from engine2, 0 from engine3
			26.666666666666668, // average of 80 from engine1, 0 from engine2, 0 from engine3
			36.666666666666664, // average of 80 from engine1, 30 from engine2, 0 from engine3
			56.666666666666664, // average of 80 from engine1, 90 from engine2, 0 from engine3
			73.33333333333333,  // average of 80 from engine1, 90 from engine2, 50 from engine3
			85,                 // average of 80 from engine1, 90 from engine 2, 85 from engine3
			91.66666666666667,  // average of 100 from engine1, 90 from engine 2, 85 from engine3
			95,                 // average of 100 from engine1, 100 from engine 2, 85 from engine3
			100,                // final progress always reported
		}
		for i, percentComplete := range expectedPercentages {
			rsExpectEqual(t, "progress event", events[i],
				Event(RuleSelectionProgressEvent{Timestamp: f.sampleTimestamp, PercentComplete: percentComplete}))
		}
	})

	t.Run("When selecting rules, then engine-specific log events are wired up and emitted correctly", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeEngineLog)
		f.selectRules(t)

		engineLogEvents := recorder.engineLogEvents()
		if len(engineLogEvents) != 3 {
			t.Fatalf("expected 3 engine log events, got %d", len(engineLogEvents))
		}
		for _, expected := range []EngineLogEvent{
			{Timestamp: f.sampleTimestamp, EngineName: "stubEngine1", LogLevel: LogLevelWarn, Message: "someMiscWarnMessageFromStubEngine1"},
			{Timestamp: f.sampleTimestamp, EngineName: "stubEngine2", LogLevel: LogLevelError, Message: "someMiscErrorMessageFromStubEngine2"},
			{Timestamp: f.sampleTimestamp, EngineName: "stubEngine3", LogLevel: LogLevelError, Message: "someMiscErrorMessageFromStubEngine3"},
		} {
			found := false
			for _, e := range engineLogEvents {
				if reflect.DeepEqual(e, expected) {
					found = true
				}
			}
			if !found {
				t.Errorf("expected engine log events to contain %#v", expected)
			}
		}
	})

	t.Run("When selecting rules, then engine-level telemetry events are wired up and emitted correctly from the engines", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeEngineTelemetry)
		f.selectRules(t)

		events := recorder.all()
		if len(events) != 2 {
			t.Fatalf("expected 2 engine telemetry events, got %d", len(events))
		}
		for _, expected := range []EngineTelemetryEvent{
			{Timestamp: f.sampleTimestamp, EngineName: "stubEngine1", EventName: "Engine1DescribeKey", UUID: "FixedUUID",
				Data: engineapi.ObjectOf("someProperty", float64(4), "someOtherProperty", "klmno", "someThirdProperty", true)},
			{Timestamp: f.sampleTimestamp, EngineName: "stubEngine2", EventName: "Engine2DescribeKey", UUID: "FixedUUID",
				Data: engineapi.ObjectOf("someProperty", float64(5), "someOtherProperty", "pqrst", "someThirdProperty", false)},
		} {
			found := false
			for _, e := range events {
				if reflect.DeepEqual(e, Event(expected)) {
					found = true
				}
			}
			if !found {
				t.Errorf("expected engine telemetry events to contain %#v", expected)
			}
		}
	})
}

func TestRuleSelectionWorkingFolders(t *testing.T) {
	// expectKeptForErrors checks the folders when stubEngine2 and stubEngine3
	// log errors while describing rules and stubEngine1 does not.
	expectKeptForErrors := func(t *testing.T, f *rsFixture, logEvents []LogEvent, rulesRoot string) {
		t.Helper()
		engine1Folder := filepath.Join(rulesRoot, "stubEngine1")
		engine2Folder := filepath.Join(rulesRoot, "stubEngine2")
		engine3Folder := filepath.Join(rulesRoot, "stubEngine3")

		created := f.fileSystem.created()
		for _, folder := range []string{rulesRoot, engine1Folder, engine2Folder, engine3Folder} {
			if !containsStr(created, folder) {
				t.Errorf("expected %s to be created", folder)
			}
		}

		removed := f.fileSystem.removed()
		if containsStr(removed, rulesRoot) {
			t.Errorf("expected %s not to be removed", rulesRoot)
		}
		if !containsStr(removed, engine1Folder) {
			t.Errorf("expected %s to be removed", engine1Folder)
		}
		for _, folder := range []string{engine2Folder, engine3Folder} {
			if containsStr(removed, folder) {
				t.Errorf("expected %s not to be removed", folder)
			}
		}

		for folder, exists := range map[string]bool{rulesRoot: true, engine1Folder: false, engine2Folder: true, engine3Folder: true} {
			rsExpectEqual(t, folder+" exists", f.fileSystem.hasFile(folder), exists)
		}

		messages := rsDebugMessagesContaining(logEvents, "the following temporary working folder will not be removed")
		rsExpectEqual(t, "messages about "+engine1Folder, rsMessagesEndingWith(messages, engine1Folder), 0)
		rsExpectEqual(t, "messages about "+engine2Folder, rsMessagesEndingWith(messages, engine2Folder), 1)
		rsExpectEqual(t, "messages about "+engine2Folder, rsMessagesEndingWith(messages, engine2Folder), 1)
	}

	t.Run("When selecting rules, and one or more engines emit an error log, then their working folders are kept (and logged), but others are still removed", func(t *testing.T) {
		f := rsSetupWithStubPlugin(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t, "all")
		expectKeptForErrors(t, f, recorder.logEvents(), rsRulesWorkingFolderRoot(tempDir(), f.clock))
	})

	t.Run("When selecting rules, the root_working_folder config property designates where the working folders are created", func(t *testing.T) {
		rootWorkingFolder := filepath.Join(testDir, "test-data")
		config, err := ConfigFromObject(engineapi.ObjectOf(FieldRootWorkingFolder, rootWorkingFolder), "")
		mustNoErr(t, err)
		f := rsSetupWithStubPlugin(t, config)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t, "all")
		expectKeptForErrors(t, f, recorder.logEvents(), rsRulesWorkingFolderRoot(rootWorkingFolder, f.clock))
	})

	t.Run("When selecting rules, if preserve_all_working_folders is true, then all working folders are kept regardless of failures and the root is logged", func(t *testing.T) {
		config, err := ConfigFromObject(engineapi.ObjectOf(FieldPreserveAllWorkingFolders, true), "")
		mustNoErr(t, err)
		f := rsSetupWithStubPlugin(t, config)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.selectRules(t, "all")

		rulesRoot := rsRulesWorkingFolderRoot(tempDir(), f.clock)
		folders := []string{rulesRoot}
		for _, engineName := range []string{"stubEngine1", "stubEngine2", "stubEngine3"} {
			folders = append(folders, filepath.Join(rulesRoot, engineName))
		}
		created := f.fileSystem.created()
		removed := f.fileSystem.removed()
		for _, folder := range folders {
			if !containsStr(created, folder) {
				t.Errorf("expected %s to be created", folder)
			}
			if containsStr(removed, folder) {
				t.Errorf("expected %s not to be removed", folder)
			}
			if !f.fileSystem.hasFile(folder) {
				t.Errorf("expected %s to exist", folder)
			}
		}

		count := 0
		for _, m := range rsDebugMessagesContaining(recorder.logEvents(), "all temporary working folders in") {
			if strings.Contains(m, rulesRoot) {
				count++
			}
		}
		rsExpectEqual(t, "messages about the kept root", count, 1)
	})

	t.Run("When selecting rules, if no engine errors, then we fully remove the rules working folder", func(t *testing.T) {
		f := rsCreateCodeAnalyzer(t, nil)
		mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), newEmptyTagEnginePlugin()))
		f.selectRules(t, "all")

		rulesRoot := rsRulesWorkingFolderRoot(tempDir(), f.clock)
		engineFolder := filepath.Join(rulesRoot, "emptyTags")
		created := f.fileSystem.created()
		removed := f.fileSystem.removed()
		for _, folder := range []string{rulesRoot, engineFolder} {
			if !containsStr(created, folder) {
				t.Errorf("expected %s to be created", folder)
			}
			if !containsStr(removed, folder) {
				t.Errorf("expected %s to be removed", folder)
			}
			if f.fileSystem.hasFile(folder) {
				t.Errorf("expected %s not to exist", folder)
			}
		}
	})

	t.Run("When selecting rules, and an engine emit throws an exception, then we keep its rules working folder and log it", func(t *testing.T) {
		f := rsCreateCodeAnalyzer(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		mustNoErr(t, f.analyzer.AddEnginePlugin(context.Background(), newThrowingEnginePlugin2()))
		f.selectRules(t, "all")

		rulesRoot := rsRulesWorkingFolderRoot(tempDir(), f.clock)
		engineFolder := filepath.Join(rulesRoot, "someEngine")
		created := f.fileSystem.created()
		for _, folder := range []string{rulesRoot, engineFolder} {
			if !containsStr(created, folder) {
				t.Errorf("expected %s to be created", folder)
			}
			if !f.fileSystem.hasFile(folder) {
				t.Errorf("expected %s to exist", folder)
			}
		}
		if removed := f.fileSystem.removed(); len(removed) != 0 {
			t.Errorf("expected nothing to be removed, got %v", removed)
		}

		messages := rsDebugMessagesContaining(recorder.logEvents(), "the following temporary working folder will not be removed")
		rsExpectEqual(t, "messages about "+engineFolder, rsMessagesEndingWith(messages, engineFolder), 1)
	})
}
