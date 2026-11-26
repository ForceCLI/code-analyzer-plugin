package regex

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func newTestPlugin(now time.Time) *Plugin {
	p := NewPlugin().(*Plugin)
	p.SetClock(engineapi.FixedClock{Time: now})
	return p
}

func TestAvailableEngineNames(t *testing.T) {
	if got := newTestPlugin(sampleDate).AvailableEngineNames(); !reflect.DeepEqual(got, []string{"regex"}) {
		t.Errorf("AvailableEngineNames() = %v", got)
	}
}

func TestDescribeEngineConfig(t *testing.T) {
	got := newTestPlugin(sampleDate).DescribeEngineConfig("regex")
	if !reflect.DeepEqual(got, ConfigDescription()) {
		t.Errorf("DescribeEngineConfig() = %#v", got)
	}
	if got.Overview != getMessage("ConfigOverview") || len(got.FieldDescriptions) != 1 ||
		got.FieldDescriptions[0].Field != "custom_rules" || got.FieldDescriptions[0].ValueType != "object" {
		t.Errorf("DescribeEngineConfig() = %#v", got)
	}
}

func TestCreateEngineReturnsRegexEngine(t *testing.T) {
	engine, err := newTestPlugin(sampleDate).CreateEngine(context.Background(), "regex", engineapi.NewConfigObject())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.(*Engine); !ok || engine.Name() != "regex" {
		t.Errorf("CreateEngine() = %T %s", engine, engine.Name())
	}
}

func TestCreateEngineWithInvalidName(t *testing.T) {
	_, err := newTestPlugin(sampleDate).CreateEngine(context.Background(), "OtherEngine", engineapi.NewConfigObject())
	expectError(t, err, getMessage("UnsupportedEngineName", "OtherEngine"))
}

func expectError(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q", message)
	}
	if !strings.Contains(err.Error(), message) {
		t.Errorf("error %q does not contain %q", err.Error(), message)
	}
}

func TestAvoidOldSalesforceApiVersionsDependsOnDate(t *testing.T) {
	cases := []struct {
		date            time.Time
		expectedRegex   string
		expectedVersion int
	}{
		// Summer '24 - 3 years = Summer '21 (52.0)
		{time.Date(2024, time.September, 15, 0, 0, 0, 0, time.UTC), `/<apiVersion>(?<target>([1-9]|[1-4][0-9]|5[0-2])(\.[0-9])?)<\/apiVersion>/g`, 52},
		// Spring '22 - 3 years = Spring '19 (45.0)
		{time.Date(2022, time.March, 1, 0, 0, 0, 0, time.UTC), `/<apiVersion>(?<target>([1-9]|[1-3][0-9]|4[0-5])(\.[0-9])?)<\/apiVersion>/g`, 45},
		// Summer '23 - 3 years = Summer '20 (49.0)
		{time.Date(2023, time.June, 2, 0, 0, 0, 0, time.UTC), `/<apiVersion>(?<target>([1-9]|[1-3][0-9]|4[0-9])(\.[0-9])?)<\/apiVersion>/g`, 49},
		// Winter '26 - 3 years = Winter '23 (56.0)
		{time.Date(2025, time.October, 3, 0, 0, 0, 0, time.UTC), `/<apiVersion>(?<target>([1-9]|[1-4][0-9]|5[0-6])(\.[0-9])?)<\/apiVersion>/g`, 56},
		// Spring '28 - 3 years = Spring '25 (63.0)
		{time.Date(2028, time.April, 7, 0, 0, 0, 0, time.UTC), `/<apiVersion>(?<target>([1-9]|[1-5][0-9]|6[0-3])(\.[0-9])?)<\/apiVersion>/g`, 63},
	}
	for _, tc := range cases {
		engine, err := newTestPlugin(tc.date).CreateEngine(context.Background(), "regex", engineapi.NewConfigObject())
		if err != nil {
			t.Fatal(err)
		}
		rule, ok := engine.(*Engine).Rules().Get("AvoidOldSalesforceApiVersions")
		if !ok {
			t.Fatal("AvoidOldSalesforceApiVersions is missing")
		}
		if rule.Regex != tc.expectedRegex {
			t.Errorf("%s: regex %s, expected %s", tc.date, rule.Regex, tc.expectedRegex)
		}
		if rule.ViolationMessage != getMessage("AvoidOldSalesforceApiVersionsRuleMessage", tc.expectedVersion) {
			t.Errorf("%s: message %s", tc.date, rule.ViolationMessage)
		}
	}
}

func TestCreateEngineFailsForDatesOutsideTheSupportedApiVersions(t *testing.T) {
	message := "This method only works for API versions that are >= 20.0 and < 100.0. Please contact Salesforce to fix this method."
	for _, date := range []time.Time{
		time.Date(2006, time.February, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2050, time.February, 1, 0, 0, 0, 0, time.UTC),
	} {
		_, err := newTestPlugin(date).CreateEngine(context.Background(), "regex", engineapi.NewConfigObject())
		expectError(t, err, message)
	}
}

func TestCreateEngineWorksWithTheRealClock(t *testing.T) {
	if _, err := NewPlugin().CreateEngine(context.Background(), "regex", engineapi.NewConfigObject()); err != nil {
		t.Fatal(err)
	}
}

func sampleCustomRuleDefinition() *engineapi.ConfigObject {
	return engineapi.ObjectOf(
		"regex", `/TODO:\s/gi`,
		"description", "Detects TODO comments in code base.",
		"file_extensions", []any{".js", ".ts", ".cls"},
	)
}

func with(object *engineapi.ConfigObject, keysAndValues ...any) *engineapi.ConfigObject {
	clone := object.Clone()
	for i := 0; i+1 < len(keysAndValues); i += 2 {
		clone.Set(keysAndValues[i].(string), keysAndValues[i+1])
	}
	return clone
}

func without(object *engineapi.ConfigObject, keys ...string) *engineapi.ConfigObject {
	clone := object.Clone()
	for _, k := range keys {
		clone.Delete(k)
	}
	return clone
}

func createEngineFromRawConfig(t *testing.T, rawConfig *engineapi.ConfigObject) (*Engine, error) {
	t.Helper()
	p := newTestPlugin(sampleDate)
	extractor := engineapi.NewConfigValueExtractor(rawConfig, "engines.regex", "")
	resolved, err := p.CreateEngineConfig(context.Background(), "regex", extractor)
	if err != nil {
		return nil, err
	}
	engine, err := p.CreateEngine(context.Background(), "regex", resolved)
	if err != nil {
		return nil, err
	}
	return engine.(*Engine), nil
}

func customRulesConfig(keysAndValues ...any) *engineapi.ConfigObject {
	return engineapi.ObjectOf("custom_rules", engineapi.ObjectOf(keysAndValues...))
}

func TestValidCustomRulesAreAppendedToBaseRules(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig(
		"NoTodos", sampleCustomRuleDefinition(),
		"NoHellos", engineapi.ObjectOf("regex", `/hello/gi`, "description", "Detects hellos in project", "tags", []any{"dummy"}),
		"NoTalkingAboutFightClub", engineapi.ObjectOf(
			"regex", `/fight club/gi`,
			"description", "The first rule of Fight Club is don't talk about Fight Club",
			"tags", []any{"PopCulture"},
			"file_extensions", []any{".cls-meta.xml", ".cls_meta.xml"}),
	))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := CreateBaseRules(sampleDate)
	if err != nil {
		t.Fatal(err)
	}
	expected.Set("NoTodos", &Rule{
		Regex:            `/TODO:\s/gi`,
		Description:      "Detects TODO comments in code base.",
		FileExtensions:   []string{".js", ".ts", ".cls"},
		ViolationMessage: getMessage("RuleViolationMessage", `/TODO:\s/gi`, "NoTodos", "Detects TODO comments in code base."),
		Severity:         engineapi.SeverityModerate,
		Tags:             []string{"Recommended", "Custom"},
	})
	expected.Set("NoHellos", &Rule{
		Regex:            `/hello/gi`,
		Description:      "Detects hellos in project",
		ViolationMessage: getMessage("RuleViolationMessage", `/hello/gi`, "NoHellos", "Detects hellos in project"),
		Severity:         engineapi.SeverityModerate,
		Tags:             []string{"dummy"},
	})
	expected.Set("NoTalkingAboutFightClub", &Rule{
		Regex:            `/fight club/gi`,
		Description:      "The first rule of Fight Club is don't talk about Fight Club",
		FileExtensions:   []string{".cls-meta.xml", ".cls_meta.xml"},
		ViolationMessage: getMessage("RuleViolationMessage", `/fight club/gi`, "NoTalkingAboutFightClub", "The first rule of Fight Club is don't talk about Fight Club"),
		Severity:         engineapi.SeverityModerate,
		Tags:             []string{"PopCulture"},
	})
	if !reflect.DeepEqual(engine.Rules(), expected) {
		t.Errorf("rules differ:\n%#v\n%#v", engine.Rules(), expected)
	}
}

func TestCreateEngineConfigErrors(t *testing.T) {
	sharedMessage := func(id string, args ...any) string {
		return engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, id, args...)
	}
	sample := sampleCustomRuleDefinition()
	cases := []struct {
		name     string
		config   *engineapi.ConfigObject
		expected string
	}{
		{"unknown field", engineapi.ObjectOf("unknownField", 3.0),
			sharedMessage("ConfigObjectContainsInvalidKey", "engines.regex", "unknownField", `["custom_rules"]`)},
		{"custom_rules is an array", engineapi.ObjectOf("custom_rules", []any{with(sample, "name", "NoTodos")}),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules", "object", "array")},
		{"malformed regex", customRulesConfig("BadRule", with(sample, "regex", "/something[/gi")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.BadRule.regex",
				getMessage("InvalidRegexDueToError", "/something[/gi", "Invalid regular expression: /something[/gi: Unterminated character class"))},
		{"regex without slashes", customRulesConfig("BadRule", with(sample, "regex", "something[")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.BadRule.regex",
				getMessage("InvalidRegexDueToBadPattern", "something[", `/^\/(.*)\/(.*)$/`))},
		{"regex with one slash", customRulesConfig("BadRule", with(sample, "regex", "something[/gi", "modifier", "gi")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.BadRule.regex",
				getMessage("InvalidRegexDueToBadPattern", "something[/gi", `/^\/(.*)\/(.*)$/`))},
		{"invalid modifiers", customRulesConfig("NoTodos", with(sample, "regex", "/TODO:/glpr")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.NoTodos.regex",
				getMessage("InvalidRegexDueToError", "/TODO:/glpr", "Invalid flags supplied to RegExp constructor 'glpr'"))},
		{"repeated modifiers", customRulesConfig("NoTodos", with(sample, "regex", "/TODO:/gig")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.NoTodos.regex",
				getMessage("InvalidRegexDueToError", "/TODO:/gig", "Invalid flags supplied to RegExp constructor 'gig'"))},
		{"u and v modifiers", customRulesConfig("NoTodos", with(sample, "regex", "/TODO:/guv")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.NoTodos.regex",
				getMessage("InvalidRegexDueToError", "/TODO:/guv", "Invalid flags supplied to RegExp constructor 'guv'"))},
		{"missing global modifier", customRulesConfig("NoTodos", with(sample, "regex", "/TODO:/i")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.NoTodos.regex",
				getMessage("InvalidRegexDueToGlobalModifierNotProvided", "/TODO:/i", "/TODO:/gi"))},
		{"missing regex", customRulesConfig("NoTodos", without(sample, "regex")),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules.NoTodos.regex", "string", "null")},
		{"empty rule name", customRulesConfig("", sample),
			getMessage("InvalidRuleName", "", "engines.regex.custom_rules", `/^[A-Za-z@][A-Za-z_0-9@\-/]*$/`)},
		{"rule name starting with a digit", customRulesConfig("1hello", sample),
			getMessage("InvalidRuleName", "1hello", "engines.regex.custom_rules", `/^[A-Za-z@][A-Za-z_0-9@\-/]*$/`)},
		{"rule name with an invalid character", customRulesConfig("rule*", sample),
			getMessage("InvalidRuleName", "rule*", "engines.regex.custom_rules", `/^[A-Za-z@][A-Za-z_0-9@\-/]*$/`)},
		{"description is not a string", customRulesConfig("NoTodos", with(sample, "description", 4.0)),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules.NoTodos.description", "string", "number")},
		{"description is missing", customRulesConfig("NoTodos", without(sample, "description")),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules.NoTodos.description", "string", "null")},
		{"file_extensions is not an array", customRulesConfig("NoTodos", with(sample, "file_extensions", ".js")),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules.NoTodos.file_extensions", "array", "string")},
		{"file extension without a dot", customRulesConfig("NoTodos", with(sample, "file_extensions", []any{"js"})),
			sharedMessage("ConfigValueMustMatchRegExp", "engines.regex.custom_rules.NoTodos.file_extensions[0]", `/^([.][a-zA-Z0-9-_]+)+$/`)},
		{"invalid severity", customRulesConfig("NoTodos", with(sample, "severity", 7.0)),
			sharedMessage("ConfigValueNotAValidSeverityLevel", "engines.regex.custom_rules.NoTodos.severity",
				`["Critical","High","Moderate","Low","Info",1,2,3,4,5]`, "7")},
		{"tags is not an array", customRulesConfig("NoTodos", with(sample, "tags", "RandomTag")),
			sharedMessage("ConfigValueMustBeOfType", "engines.regex.custom_rules.NoTodos.tags", "array", "string")},
		{"invalid regex_ignore", customRulesConfig("BadRule", with(sample, "regex_ignore", "/bad[pattern/gi")),
			getMessage("InvalidConfigurationValueWithReason", "engines.regex.custom_rules.BadRule.regex_ignore",
				getMessage("InvalidRegexDueToError", "/bad[pattern/gi", "Invalid regular expression: /bad[pattern/gi: Unterminated character class"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := createEngineFromRawConfig(t, tc.config)
			if err == nil || err.Error() != tc.expected {
				t.Errorf("error = %v\nexpected %s", err, tc.expected)
			}
		})
	}
}

func TestFileExtensionsAreNormalizedToUniqueLowerCase(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig("NoTodos",
		with(sampleCustomRuleDefinition(), "file_extensions", []any{".JS", ".JS", ".tS", ".Js"})))
	if err != nil {
		t.Fatal(err)
	}
	rule, _ := engine.Rules().Get("NoTodos")
	if !reflect.DeepEqual(rule.FileExtensions, []string{".js", ".ts"}) {
		t.Errorf("FileExtensions = %v", rule.FileExtensions)
	}
}

func TestCustomViolationMessageIsKept(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig("NoTodos",
		with(sampleCustomRuleDefinition(), "violation_message", "I have a custom message")))
	if err != nil {
		t.Fatal(err)
	}
	rule, _ := engine.Rules().Get("NoTodos")
	if rule.ViolationMessage != "I have a custom message" {
		t.Errorf("ViolationMessage = %q", rule.ViolationMessage)
	}
}

func TestCustomSeverityIsKept(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig(
		"NoTodos", with(sampleCustomRuleDefinition(), "severity", 1.0),
		"OtherRule", with(sampleCustomRuleDefinition(), "severity", "hiGH"),
	))
	if err != nil {
		t.Fatal(err)
	}
	noTodos, _ := engine.Rules().Get("NoTodos")
	other, _ := engine.Rules().Get("OtherRule")
	if noTodos.Severity != engineapi.SeverityCritical || other.Severity != engineapi.SeverityHigh {
		t.Errorf("severities = %v, %v", noTodos.Severity, other.Severity)
	}
}

func TestCustomTagsAreKept(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig("NoTodos",
		with(sampleCustomRuleDefinition(), "tags", []any{"RandomTag"})))
	if err != nil {
		t.Fatal(err)
	}
	rule, _ := engine.Rules().Get("NoTodos")
	if !reflect.DeepEqual(rule.Tags, []string{"RandomTag"}) {
		t.Errorf("Tags = %v", rule.Tags)
	}
}

func TestRegexIgnoreIsIncludedInTheConfig(t *testing.T) {
	engine, err := createEngineFromRawConfig(t, customRulesConfig("EmailHeaderInjection", engineapi.ObjectOf(
		"regex", `/(To|From|Subject):\s*\$\([^)]+\)/gi`,
		"regex_ignore", `/\$\(\s*validatedMessageId\s*\)/gi`,
		"description", "Detects user input in email headers",
		"file_extensions", []any{".dwl"},
	)))
	if err != nil {
		t.Fatal(err)
	}
	rule, _ := engine.Rules().Get("EmailHeaderInjection")
	if !strings.Contains(rule.RegexIgnore, "validatedMessageId") {
		t.Errorf("RegexIgnore = %q", rule.RegexIgnore)
	}
}
