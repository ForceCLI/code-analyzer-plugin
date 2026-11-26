package apexguru

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestRules(t *testing.T) {
	rules := Rules()
	if len(rules) != 23 {
		t.Fatalf("expected 23 rules, got %d", len(rules))
	}
	for _, rule := range rules {
		if !reflect.DeepEqual(rule.Tags, []string{Tag}) {
			t.Errorf("%s: tags %v, want exactly [%s]", rule.Name, rule.Tags, Tag)
		}
		// ApexGuru rules are opt-in, so they do not run by default.
		for _, tag := range []string{engineapi.TagRecommended, engineapi.TagPerformance, "DevPreviewApexGuru"} {
			if slices.Contains(rule.Tags, tag) {
				t.Errorf("%s carries the %s tag", rule.Name, tag)
			}
		}
		if len(rule.ResourceURLs) != 1 || !strings.HasPrefix(rule.ResourceURLs[0], "https://help.salesforce.com/") {
			t.Errorf("%s: resource URLs %v", rule.Name, rule.ResourceURLs)
		}
	}
	if Tag != "apex-guru" {
		t.Errorf("Tag = %q", Tag)
	}
	last := rules[len(rules)-1]
	if last.Name != "apexguru-other" || last.SeverityLevel != engineapi.SeverityModerate {
		t.Errorf("fallback rule = %+v", last)
	}
}

func TestRulesSeverities(t *testing.T) {
	want := map[string]engineapi.SeverityLevel{
		"SoqlInALoop":               engineapi.SeverityHigh,
		"ExpensiveMethods":          engineapi.SeverityHigh,
		"Soql Aggregation":          engineapi.SeverityModerate,
		"Redundant Soql":            engineapi.SeverityModerate,
		"WritingFillerStatements":   engineapi.SeverityLow,
		"UsingTheTestMethodKeyword": engineapi.SeverityLow,
	}
	for _, rule := range Rules() {
		if severity, ok := want[rule.Name]; ok && severity != rule.SeverityLevel {
			t.Errorf("%s: severity %v, want %v", rule.Name, rule.SeverityLevel, severity)
		}
	}
}

func TestIsKnownRule(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"SoqlInALoop", true},
		{"Soql Aggregation", true},
		{"apexguru-other", true},
		{"NonExistentRule", false},
		{"soqlinaloop", false},
	}
	for _, tt := range tests {
		if got := IsKnownRule(tt.name); got != tt.want {
			t.Errorf("IsKnownRule(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
	if FallbackRuleName != "apexguru-other" {
		t.Errorf("FallbackRuleName = %q", FallbackRuleName)
	}
}

func TestRulesReturnsCopies(t *testing.T) {
	rules := Rules()
	rules[0].Tags[0] = "changed"
	if Rules()[0].Tags[0] != Tag {
		t.Error("changing the result of Rules changed the rule table")
	}
}

func TestPlugin(t *testing.T) {
	p := NewPlugin(nil)
	if got := p.AvailableEngineNames(); !reflect.DeepEqual(got, []string{"apexguru"}) {
		t.Errorf("AvailableEngineNames() = %v", got)
	}
	description := p.DescribeEngineConfig("apexguru")
	var fields []string
	for _, f := range description.FieldDescriptions {
		fields = append(fields, f.Field)
	}
	wantFields := []string{"target_org", "api_timeout_ms", "api_initial_retry_ms", "api_max_retry_ms", "api_backoff_multiplier"}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Errorf("fields = %v", fields)
	}
	if !strings.HasPrefix(description.Overview, "Configuration for ApexGuru Engine.") {
		t.Errorf("overview = %q", description.Overview)
	}
	if f, _ := description.Field("api_timeout_ms"); f.DefaultValue != float64(300000) || f.ValueType != "number" {
		t.Errorf("api_timeout_ms description = %+v", f)
	}
	if f, _ := description.Field("target_org"); f.DefaultValue != nil || f.ValueType != "string" {
		t.Errorf("target_org description = %+v", f)
	}

	ctx := context.Background()
	extractor := engineapi.NewConfigValueExtractor(engineapi.NewConfigObject(), "engines.apexguru", "/")
	if _, err := p.CreateEngineConfig(ctx, "other", extractor); err == nil || err.Error() != "Unsupported engine name: other" {
		t.Errorf("CreateEngineConfig(other) error = %v", err)
	}
	if _, err := p.CreateEngine(ctx, "other", engineapi.NewConfigObject()); err == nil || err.Error() != "Unsupported engine name: other" {
		t.Errorf("CreateEngine(other) error = %v", err)
	}
	engine, err := p.CreateEngine(ctx, "apexguru", engineapi.ObjectOf("target_org", "my-org", "api_timeout_ms", float64(1000)))
	if err != nil {
		t.Fatal(err)
	}
	config := engine.(*Engine).config
	want := DefaultConfig
	want.TargetOrg = "my-org"
	want.APITimeoutMs = 1000
	if config != want {
		t.Errorf("config = %+v, want %+v", config, want)
	}
}

func TestCreateEngineConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  *engineapi.ConfigObject
		want    string
		wantErr string
	}{
		{
			name:   "defaults",
			config: engineapi.NewConfigObject(),
			want:   `{"api_timeout_ms":300000,"api_initial_retry_ms":2000,"api_max_retry_ms":60000,"api_backoff_multiplier":2}`,
		},
		{
			name:   "target org and values",
			config: engineapi.ObjectOf("API_Timeout_MS", float64(1500), "target_org", "myorg", "api_backoff_multiplier", float64(1)),
			want:   `{"target_org":"myorg","api_timeout_ms":1500,"api_initial_retry_ms":2000,"api_max_retry_ms":60000,"api_backoff_multiplier":1}`,
		},
		{
			name:    "unknown key",
			config:  engineapi.ObjectOf("api_timeout", float64(1)),
			wantErr: `The 'engines.apexguru' configuration object contains an invalid key 'api_timeout'. Valid keys are: ["api_backoff_multiplier","api_initial_retry_ms","api_max_retry_ms","api_timeout_ms","target_org"]`,
		},
		{
			name:    "target org not a string",
			config:  engineapi.ObjectOf("target_org", float64(3)),
			wantErr: "engines.apexguru.target_org",
		},
		{
			name:    "timeout not a number",
			config:  engineapi.ObjectOf("api_timeout_ms", "5"),
			wantErr: "engines.apexguru.api_timeout_ms",
		},
		{
			name:    "timeout zero",
			config:  engineapi.ObjectOf("api_timeout_ms", float64(0)),
			wantErr: "api_timeout_ms must be greater than 0",
		},
		{
			name:    "initial retry negative",
			config:  engineapi.ObjectOf("api_initial_retry_ms", float64(-1)),
			wantErr: "api_initial_retry_ms must be greater than 0",
		},
		{
			name:    "max retry zero",
			config:  engineapi.ObjectOf("api_max_retry_ms", float64(0)),
			wantErr: "api_max_retry_ms must be greater than 0",
		},
		{
			name:    "max retry below initial retry",
			config:  engineapi.ObjectOf("api_initial_retry_ms", float64(5000), "api_max_retry_ms", float64(4000)),
			wantErr: "api_max_retry_ms must be greater than or equal to api_initial_retry_ms",
		},
		{
			name:    "multiplier below one",
			config:  engineapi.ObjectOf("api_backoff_multiplier", 0.5),
			wantErr: "api_backoff_multiplier must be greater than or equal to 1",
		},
	}
	p := NewPlugin(nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extractor := engineapi.NewConfigValueExtractor(tt.config, "engines.apexguru", "/")
			got, err := p.CreateEngineConfig(context.Background(), "apexguru", extractor)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s := jsonOf(t, got); s != tt.want {
				t.Errorf("config = %s, want %s", s, tt.want)
			}
		})
	}
}

func TestFormatSeconds(t *testing.T) {
	tests := []struct {
		ms   float64
		want string
	}{
		{300000, "300 seconds"},
		{1000, "1 second"},
		{1500, "1.5 seconds"},
		{1234, "1.2 seconds"},
		{1250, "1.3 seconds"},
		{999, "1 second"},
		{50, "0.1 seconds"},
		{0, "0 seconds"},
	}
	for _, tt := range tests {
		if got := formatSeconds(tt.ms); got != tt.want {
			t.Errorf("formatSeconds(%v) = %q, want %q", tt.ms, got, tt.want)
		}
	}
}
