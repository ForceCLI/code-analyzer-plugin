package sfge

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestPlugin_offers_the_sfge_engine(t *testing.T) {
	plugin := NewPlugin()
	if names := plugin.AvailableEngineNames(); len(names) != 1 || names[0] != "sfge" {
		t.Errorf("engine names %v, want [sfge]", names)
	}
	if field, ok := plugin.DescribeEngineConfig("sfge").Field("aer_command"); !ok || field.DefaultValue != "aer" {
		t.Errorf("aer_command description %+v", field)
	}
	if desc := plugin.DescribeEngineConfig("oops"); len(desc.FieldDescriptions) != 0 {
		t.Errorf("description of an unknown engine has fields: %+v", desc)
	}
}

func TestPlugin_fills_in_the_default_aer_command(t *testing.T) {
	config, err := NewPlugin().CreateEngineConfig(context.Background(), "sfge", engineapi.NewConfigValueExtractor(nil, "engines.sfge", ""))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := config.Get("aer_command"); v != "aer" {
		t.Errorf("aer_command %v, want aer", v)
	}
}

func TestPlugin_validates_the_aer_command_like_upstream_validates_java_command(t *testing.T) {
	cases := []struct {
		value   string
		wantErr string
	}{
		{value: "aer"},
		{value: "/opt/aer/bin/aer"},
		{value: "./bin/aer", wantErr: "relative file paths are not allowed"},
		{value: "bin/aer", wantErr: "relative file paths are not allowed"},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			extractor := engineapi.NewConfigValueExtractor(engineapi.ObjectOf("aer_command", c.value), "engines.sfge", "")
			config, err := NewPlugin().CreateEngineConfig(context.Background(), "sfge", extractor)
			if c.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if v, _ := config.Get("aer_command"); v != c.value {
					t.Errorf("aer_command %v, want %s", v, c.value)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) || !strings.Contains(err.Error(), "The 'engines.sfge.aer_command' configuration value is invalid.") {
				t.Errorf("error %v, want one containing %q", err, c.wantErr)
			}
		})
	}
}

func TestPlugin_rejects_unknown_configuration_keys_including_the_java_ones(t *testing.T) {
	extractor := engineapi.NewConfigValueExtractor(engineapi.ObjectOf("java_command", "java"), "engines.sfge", "")
	_, err := NewPlugin().CreateEngineConfig(context.Background(), "sfge", extractor)
	want := `The 'engines.sfge' configuration object contains an invalid key 'java_command'. Valid keys are: ["aer_command"]`
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %s", err, want)
	}
}

func TestPlugin_rejects_unsupported_engine_names(t *testing.T) {
	plugin := NewPlugin()
	want := "The SfgeEnginePlugin does not support an engine with the name 'oops'."
	if _, err := plugin.CreateEngineConfig(context.Background(), "oops", engineapi.NewConfigValueExtractor(nil, "engines.oops", "")); err == nil || err.Error() != want {
		t.Errorf("CreateEngineConfig error %v", err)
	}
	if _, err := plugin.CreateEngine(context.Background(), "oops", nil); err == nil || err.Error() != want {
		t.Errorf("CreateEngine error %v", err)
	}
}

func TestPlugin_creates_an_engine_that_runs_the_configured_command(t *testing.T) {
	runner := &fakeRunner{}
	engine, err := NewPlugin(WithCommandRunner(runner)).CreateEngine(context.Background(), "sfge", engineapi.ObjectOf("aer_command", "/opt/aer/bin/aer"))
	if err != nil {
		t.Fatal(err)
	}
	if engine.Name() != "sfge" {
		t.Errorf("name %s", engine.Name())
	}
	if _, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || runner.calls[0].command != "/opt/aer/bin/aer" || !isPredicateProbe(runner.calls[0].args) {
		t.Errorf("runs %+v, want one of /opt/aer/bin/aer deduce <empty folder> --quiet --predicates", runner.calls)
	}
}

func TestParseMangleOutput_reads_each_query_and_unquotes_strings(t *testing.T) {
	output := "# p(A,B): 2 facts\n" +
		`p("a\tb, \"c\"\\d",1)` + "\n" +
		`p("\u{0000e9}",-2)` + "\n" +
		"\n" +
		"# q(A): 0 facts\n"
	results, err := parseMangleOutput(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].query != "p(A,B)" || results[1].query != "q(A)" || len(results[1].facts) != 0 {
		t.Fatalf("results %+v", results)
	}
	want := [][]string{{"a\tb, \"c\"\\d", "1"}, {"é", "-2"}}
	for i, fact := range results[0].facts {
		if strings.Join(fact, "|") != strings.Join(want[i], "|") {
			t.Errorf("fact %d: %q, want %q", i, fact, want[i])
		}
	}
}

func TestParseMangleOutput_rejects_a_fact_without_a_query(t *testing.T) {
	if _, err := parseMangleOutput("p(\"a\")\n"); err == nil {
		t.Error("expected an error")
	}
}

func TestMangleString_escapes_quotes_backslashes_and_control_characters(t *testing.T) {
	if got, want := mangleString("C:\\x \"y\"\n"), `"C:\\x \"y\"\n"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestReadMessages_merge_levels_by_object_and_skip_protected_subqueries(t *testing.T) {
	d := &deduced{attrs: map[string]map[string][]string{
		"Q":   {"fromObject": {"Account"}, "selectsField": {"Name", "Id", "Owner.Name"}},
		"Q:1": {"fromObject": {"Contacts"}, "selectsField": {"Email"}, "subqueryOf": {"Q"}},
		"Q:2": {"fromObject": {"account"}, "selectsField": {"Industry"}, "subqueryOf": {"Q"}},
		"U":   {"fromObject": {"Account"}, "selectsField": {"Name"}, "accessMode": {"user"}},
		"U:1": {"fromObject": {"Contacts"}, "selectsField": {"Email"}, "subqueryOf": {"U"}},
		"C":   {"fromObject": {"Account"}, "selectsField": {"Id"}},
		"F":   {"fromObject": {"Account"}, "selectsAllFields": {"ALL"}},
		"R":   {"fromObject": {"Account"}, "selectsField": {"Parent__r.Name"}},
	}}
	cases := map[string][]string{
		"Q": {
			"FLS validation is missing for [READ] operation on [Account] with field(s) [Industry,Name,Owner.Name].",
			"FLS validation is missing for [READ] operation on [Contacts] with field(s) [Email].",
		},
		"U": nil,
		"C": nil,
		"F": {"FLS validation is missing for [READ] operation on [Account] with field(s) [ALL_FIELDS]."},
		"R": {"FLS validation is missing for [READ] operation on [Account]. Confirm that the objects and fields involved in these segments have FLS checks: [Parent__r.Name]."},
	}
	for query, want := range cases {
		if got := readMessages(d, query, nil); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: got %q, want %q", query, got, want)
		}
	}
}

func TestDmlValidations_checks_an_upsert_as_an_insert_and_an_update(t *testing.T) {
	cases := map[string][]string{
		"upsert": {"insert", "update"},
		"insert": {"insert"},
		"delete": {"delete"},
	}
	for kind, want := range cases {
		if got := dmlValidations(kind); !reflect.DeepEqual(got, want) {
			t.Errorf("dmlValidations(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestWriteMessage_names_fields_for_writes_and_only_the_object_for_deletes(t *testing.T) {
	cases := []struct {
		vt     validationType
		object string
		fields []string
		want   string
	}{
		{validationTypes["insert"], "Account", []string{"Phone", "Name", "Id"}, "FLS validation is missing for [INSERT] operation on [Account] with field(s) [Name,Phone]."},
		{validationTypes["update"], "Account", nil, "FLS validation is missing for [UPDATE] operation on [Account] with field(s) [Unknown]."},
		{validationTypes["delete"], "Account", []string{"Name"}, "CRUD validation is missing for [DELETE] operation on [Account]."},
		{validationTypes["insert"], "", nil, "Salesforce Graph Engine couldn't resolve the parameter passed to [INSERT] operation with field(s) [Unknown]. Confirm that this operation has the necessary FLS checks."},
		{validationTypes["delete"], "", nil, "Salesforce Graph Engine couldn't resolve the parameter passed to [DELETE] operation. Confirm that this operation has the necessary CRUD checks."},
	}
	for _, c := range cases {
		if got, ok := writeMessage(c.vt, c.object, c.fields, nil); !ok || got != c.want {
			t.Errorf("got %q (%v), want %q", got, ok, c.want)
		}
	}
}

func TestWriteMessage_matches_describe_checks_by_kind_level_object_and_field(t *testing.T) {
	nameCreateable := describeCheck{"iscreateable", "account", "name"}
	phoneCreateable := describeCheck{"iscreateable", "account", "phone"}
	accountDeletable := describeCheck{"isdeletable", "account", ""}
	cases := []struct {
		name     string
		vt       validationType
		fields   []string
		contexts [][]describeCheck
		want     string
	}{
		{"every field checked", validationTypes["insert"], []string{"Name", "Phone"}, [][]describeCheck{{nameCreateable, phoneCreateable}}, ""},
		{"one field unchecked", validationTypes["insert"], []string{"Name", "Phone"}, [][]describeCheck{{nameCreateable}}, "FLS validation is missing for [INSERT] operation on [Account] with field(s) [Phone]."},
		{"unchecked in one context", validationTypes["insert"], []string{"Name"}, [][]describeCheck{{nameCreateable}, nil}, "FLS validation is missing for [INSERT] operation on [Account] with field(s) [Name]."},
		{"no fields and a field check", validationTypes["insert"], nil, [][]describeCheck{{nameCreateable}}, ""},
		{"check of another kind", validationTypes["update"], []string{"Name"}, [][]describeCheck{{nameCreateable}}, "FLS validation is missing for [UPDATE] operation on [Account] with field(s) [Name]."},
		{"check of another object", validationTypes["insert"], []string{"Name"}, [][]describeCheck{{{"iscreateable", "contact", "name"}}}, "FLS validation is missing for [INSERT] operation on [Account] with field(s) [Name]."},
		{"object check for an insert", validationTypes["insert"], []string{"Name"}, [][]describeCheck{{{"iscreateable", "account", ""}}}, "FLS validation is missing for [INSERT] operation on [Account] with field(s) [Name]."},
		{"object check for a delete", validationTypes["delete"], nil, [][]describeCheck{{accountDeletable}}, ""},
		{"field check for a delete", validationTypes["delete"], nil, [][]describeCheck{{{"isdeletable", "account", "name"}}}, "CRUD validation is missing for [DELETE] operation on [Account]."},
	}
	for _, c := range cases {
		got, ok := writeMessage(c.vt, "Account", c.fields, c.contexts)
		if !ok {
			got = ""
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
