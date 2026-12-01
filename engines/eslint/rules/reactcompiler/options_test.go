package reactcompiler

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

type recordedError struct {
	Message string `json:"message"`
	Details []struct {
		Category    string  `json:"category"`
		Reason      string  `json:"reason"`
		Description *string `json:"description"`
		Loc         any     `json:"loc"`
	} `json:"details"`
}

type recordedOptions struct {
	Defaults map[string]any `json:"defaults"`
	Lint     map[string]any `json:"lint"`
	Plugin   []struct {
		Input   string         `json:"input"`
		Options map[string]any `json:"options"`
		Error   *recordedError `json:"error"`
	} `json:"plugin"`
	Zod []struct {
		Schema       string          `json:"schema"`
		Input        string          `json:"input"`
		Data         json.RawMessage `json:"data"`
		String       string          `json:"string"`
		FromZodError string          `json:"fromZodError"`
	} `json:"zod"`
	Validate []struct {
		Function string         `json:"function"`
		Input    string         `json:"input"`
		Result   any            `json:"result"`
		Error    *recordedError `json:"error"`
	} `json:"validate"`
}

// serializeOption is record-options.js's serializeValue for an option of
// PluginOptions.
func serializeOption(v any) any {
	switch x := v.(type) {
	case SourcesFunc:
		return map[string]any{"function": true}
	case jsvalue.Object:
		out := map[string]any{}
		for _, e := range x {
			out[e.Key] = serializeOption(e.Value)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = serializeOption(e)
		}
		return out
	case []CustomHook:
		entries := []any{}
		for _, h := range x {
			entries = append(entries, []any{h.Name, map[string]any{
				"effectKind": string(h.EffectKind), "valueKind": string(h.ValueKind),
				"noAlias": h.NoAlias, "transitiveMixedData": h.TransitiveMixedData,
			}})
		}
		return map[string]any{"map": entries}
	}
	return v
}

func serializeEnvironment(t *testing.T, c *EnvironmentConfig) any {
	t.Helper()
	out := normalize(t, c).(map[string]any)
	out["customHooks"] = normalize(t, serializeOption(c.CustomHooks))
	out["moduleTypeProvider"] = normalize(t, serializeOption(c.ModuleTypeProvider))
	out["flowTypeProvider"] = normalize(t, serializeOption(c.FlowTypeProvider))
	return out
}

func serializePluginOptions(t *testing.T, o *PluginOptions) any {
	t.Helper()
	var target any = o.Target.Version
	if o.Target.MetaInternal {
		target = map[string]any{"kind": "donotuse_meta_internal", "runtimeModule": o.Target.RuntimeModule}
	}
	out := map[string]any{
		"compilationMode":        serializeOption(o.CompilationMode),
		"panicThreshold":         serializeOption(o.PanicThreshold),
		"environment":            serializeEnvironment(t, o.Environment),
		"logger":                 serializeOption(o.Logger),
		"gating":                 o.Gating,
		"noEmit":                 serializeOption(o.NoEmit),
		"outputMode":             serializeOption(o.OutputMode),
		"dynamicGating":          o.DynamicGating,
		"eslintSuppressionRules": serializeOption(o.EslintSuppressionRules),
		"flowSuppressions":       serializeOption(o.FlowSuppressions),
		"ignoreUseNoForget":      serializeOption(o.IgnoreUseNoForget),
		"sources":                serializeOption(o.Sources),
		"enableReanimatedCheck":  serializeOption(o.EnableReanimatedCheck),
		"customOptOutDirectives": o.CustomOptOutDirectives,
		"target":                 target,
	}
	return normalize(t, out)
}

func checkError(t *testing.T, name string, got error, want *recordedError) {
	t.Helper()
	ce, ok := got.(*CompilerError)
	if !ok {
		t.Errorf("%s: error %v is not a CompilerError", name, got)
		return
	}
	if ce.Error() != want.Message {
		t.Errorf("%s: message\n got %q\nwant %q", name, ce.Error(), want.Message)
	}
	if len(ce.Details) != len(want.Details) {
		t.Fatalf("%s: %d details, want %d", name, len(ce.Details), len(want.Details))
	}
	for i, d := range ce.Details {
		w := want.Details[i]
		if string(d.Category()) != w.Category || d.Reason() != w.Reason || !reflect.DeepEqual(d.Description(), w.Description) ||
			d.PrimaryLocation() != nil || w.Loc != nil {
			t.Errorf("%s: detail %d: got %s %q %v, want %+v", name, i, d.Category(), d.Reason(), d.Description(), w)
		}
	}
}

func loadRecordedOptions(t *testing.T) *recordedOptions {
	t.Helper()
	var rec recordedOptions
	loadJSON(t, "options.json", &rec)
	return &rec
}

func TestDefaultOptionsMatchTheCompilers(t *testing.T) {
	rec := loadRecordedOptions(t)
	if got, want := toJSON(serializePluginOptions(t, DefaultOptions())), toJSON(rec.Defaults); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestTheRulesWithoutOptionsGiveTheCompilerThePluginsLintOptions(t *testing.T) {
	rec := loadRecordedOptions(t)
	options, err := ParsePluginOptions(MergeRuleOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := toJSON(serializePluginOptions(t, options)), toJSON(rec.Lint); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestRuleOptionsAreParsedAsTheCompilerParsesThem(t *testing.T) {
	rec := loadRecordedOptions(t)
	for _, c := range rec.Plugin {
		options, err := ParsePluginOptions(MergeRuleOptions(decodeOrdered(t, c.Input)))
		if c.Error != nil {
			if err == nil {
				t.Errorf("%s: no error, want %q", c.Input, c.Error.Message)
				continue
			}
			checkError(t, c.Input, err, c.Error)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.Input, err)
			continue
		}
		if got, want := toJSON(serializePluginOptions(t, options)), toJSON(c.Options); got != want {
			t.Errorf("%s: got %s\nwant %s", c.Input, got, want)
		}
	}
}

var schemasByName = map[string]zodSchema{
	"EnvironmentConfigSchema":     environmentConfigSchema,
	"ExternalFunctionSchema":      externalFunctionSchema,
	"InstrumentationSchema":       instrumentationSchema,
	"DynamicGatingOptionsSchema":  dynamicGatingSchema,
	"CustomOptOutDirectiveSchema": customOptOutDirectiveSchema,
	"CompilerReactTargetSchema":   compilerReactTargetSchema,
}

func TestSchemasGiveZodsIssuesAndMessages(t *testing.T) {
	rec := loadRecordedOptions(t)
	for _, c := range rec.Zod {
		schema, ok := schemasByName[c.Schema]
		if !ok {
			t.Fatalf("no schema %s", c.Schema)
		}
		name := c.Schema + " " + c.Input
		out, err := safeParse(schema, decodeOrdered(t, c.Input))
		if len(c.Data) > 0 {
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			var data any
			if err := json.Unmarshal(c.Data, &data); err != nil {
				t.Fatal(err)
			}
			if got, want := toJSON(normalize(t, serializeOption(out))), toJSON(data); got != want {
				t.Errorf("%s: got %s\nwant %s", name, got, want)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: no error, want %s", name, c.FromZodError)
			continue
		}
		if got := err.Error(); got != c.String {
			t.Errorf("%s: ZodError message\n got %s\nwant %s", name, got, c.String)
		}
		if got := FromZodError(err); got != c.FromZodError {
			t.Errorf("%s: fromZodError\n got %q\nwant %q", name, got, c.FromZodError)
		}
	}
}

func TestValidateEnvironmentConfigAndTryParseExternalFunction(t *testing.T) {
	rec := loadRecordedOptions(t)
	for _, c := range rec.Validate {
		name := c.Function + " " + c.Input
		input := decodeOrdered(t, c.Input)
		var result any
		var err *CompilerError
		switch c.Function {
		case "validateEnvironmentConfig":
			var config *EnvironmentConfig
			config, err = ValidateEnvironmentConfig(input)
			if err == nil {
				result = serializeEnvironment(t, config)
			}
		case "tryParseExternalFunction":
			var f *ExternalFunction
			f, err = TryParseExternalFunction(input)
			if err == nil {
				result = normalize(t, f)
			}
		}
		if c.Error != nil {
			if err == nil {
				t.Errorf("%s: no error", name)
				continue
			}
			checkError(t, name, err, c.Error)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got, want := toJSON(result), toJSON(c.Result); got != want {
			t.Errorf("%s: got %s\nwant %s", name, got, want)
		}
	}
}

func TestOptionsFromAGoMapAreReadInSortedKeyOrder(t *testing.T) {
	_, err := ParsePluginOptions(map[string]any{"target": "20", "gating": 1.0})
	if err == nil || err.(*CompilerError).Details[0].Reason() != "Could not parse external function. Update React Compiler config to fix the error" {
		t.Errorf("got %v", err)
	}
}

func TestAProtoKeyOfTheEnvironmentOptionSetsThePrototypeThatTheSchemaReads(t *testing.T) {
	_, err := ParsePluginOptions(MergeRuleOptions(decodeOrdered(t, `{"environment": {"__proto__": {"enableForest": 1}}}`)))
	if err == nil {
		t.Fatal("no error")
	}
	want := "Error: Error in validating environment config. This is an advanced setting and not meant to be used directly. " +
		"[\n  {\n    \"expected\": \"boolean\",\n    \"code\": \"invalid_type\",\n    \"path\": [\n      \"enableForest\"\n    ],\n" +
		"    \"message\": \"Invalid input: expected boolean, received number\"\n  }\n]."
	if err.Error() != want {
		t.Errorf("got %q", err.Error())
	}
}

func TestJSToLowerCaseAppliesTheSpecialCasingOfStringPrototypeToLowerCase(t *testing.T) {
	for in, want := range map[string]string{
		"ALL_ERRORS": "all_errors",
		"İΣ":         "i̇ς",
		"AΣ ΣB Σ":    "aς σb σ",
		"AΣ.":        "aς.",
		"AΣ'B":       "aσ'b",
		"Σ":          "σ",
		"ÀÉ":         "àé",
		"İstanb":     "i̇stanb",
	} {
		if got := jsToLowerCase(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestParsedEnvironmentConfigHasTheSchemasFields(t *testing.T) {
	var fields map[string]any
	data, _ := json.Marshal(DefaultEnvironmentConfig())
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != len(environmentFields) {
		t.Errorf("%d json fields, %d schema fields", len(fields), len(environmentFields))
	}
	for _, f := range environmentFields {
		if _, ok := fields[f.name]; !ok {
			t.Errorf("no json field %s", f.name)
		}
	}
}
