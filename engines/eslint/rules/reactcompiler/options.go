package reactcompiler

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// DynamicGatingOptions is the dynamicGating option.
type DynamicGatingOptions struct {
	Source string `json:"source"`
}

// CompilerReactTarget is the target option: Version "17", "18" or "19",
// or, when MetaInternal is set, {kind: 'donotuse_meta_internal',
// runtimeModule}.
type CompilerReactTarget struct {
	Version       string
	MetaInternal  bool
	RuntimeModule string
}

// SourcesFunc is the type of the default sources option: whether to
// compile a file.
type SourcesFunc func(filename string) bool

// PluginOptions are the compiler's options after parsePluginOptions
// (ParsedPluginOptions). parsePluginOptions validates only environment,
// target, gating, dynamicGating and customOptOutDirectives; it lower-cases
// string values and keeps the other options as the rule options give
// them, so those fields hold any value of the options, with the defaults
// as Go values of the JavaScript types (string, bool, nil, SourcesFunc).
type PluginOptions struct {
	CompilationMode any
	PanicThreshold  any
	Environment     *EnvironmentConfig
	// Logger is nil (null) or the value of the options' logger.
	Logger                 any
	Gating                 *ExternalFunction
	NoEmit                 any
	OutputMode             any
	DynamicGating          *DynamicGatingOptions
	EslintSuppressionRules any
	FlowSuppressions       any
	IgnoreUseNoForget      any
	Sources                any
	EnableReanimatedCheck  any
	CustomOptOutDirectives *[]string
	Target                 CompilerReactTarget
}

// compilerFlags are the keys of defaultOptions, the options that
// parsePluginOptions reads.
var compilerFlags = map[string]bool{
	"compilationMode": true, "panicThreshold": true, "environment": true, "logger": true, "gating": true,
	"noEmit": true, "outputMode": true, "dynamicGating": true, "eslintSuppressionRules": true,
	"flowSuppressions": true, "ignoreUseNoForget": true, "sources": true, "enableReanimatedCheck": true,
	"customOptOutDirectives": true, "target": true,
}

// DefaultOptions is defaultOptions: the options of a compiler given none.
func DefaultOptions() *PluginOptions {
	return &PluginOptions{
		CompilationMode:        "infer",
		PanicThreshold:         "none",
		Environment:            DefaultEnvironmentConfig(),
		Logger:                 nil,
		Gating:                 nil,
		NoEmit:                 false,
		OutputMode:             nil,
		DynamicGating:          nil,
		EslintSuppressionRules: nil,
		FlowSuppressions:       true,
		IgnoreUseNoForget:      false,
		Sources: SourcesFunc(func(filename string) bool {
			return !strings.Contains(filename, "node_modules")
		}),
		EnableReanimatedCheck:  true,
		CustomOptOutDirectives: nil,
		Target:                 CompilerReactTarget{Version: "19"},
	}
}

var dynamicGatingSchema = zObject{fields: []zField{{"source", zString{}}}}

var customOptOutDirectiveSchema = nullDefault(zArray{zString{}})

var compilerReactTargetSchema = zUnion{options: []zodSchema{
	zEnum{[]string{"17"}},
	zEnum{[]string{"18"}},
	zEnum{[]string{"19"}},
	zObject{fields: []zField{
		{"kind", zEnum{[]string{"donotuse_meta_internal"}}},
		{"runtimeModule", zDefault{zString{}, func() any { return "react" }}},
	}},
}}

// ParsePluginOptions is parsePluginOptions. obj holds rule options: nil,
// jsvalue.Undefined, bool, float64, string, []any, jsvalue.Object or
// map[string]any (whose keys are read in sorted order). It returns the
// CompilerError that upstream throws for an invalid option.
func ParsePluginOptions(obj any) (*PluginOptions, error) {
	options := DefaultOptions()
	if !isZodObject(obj) && !isArray(obj) {
		return options, nil
	}
	for _, e := range ownEntries(obj) {
		key, value := e.Key, e.Value
		if s, ok := value.(string); ok {
			value = jsToLowerCase(s)
		}
		if !compilerFlags[key] {
			continue
		}
		switch key {
		case "environment":
			config, err := ParseEnvironmentConfig(value)
			if err != nil {
				return nil, newConfigError("Error in validating environment config. This is an advanced setting and not meant to be used directly", Str(err.Error()))
			}
			options.Environment = config
		case "target":
			target, err := ParseTargetConfig(value)
			if err != nil {
				return nil, err
			}
			options.Target = target
		case "gating":
			if jsvalue.IsNullish(value) {
				options.Gating = nil
			} else {
				f, err := TryParseExternalFunction(value)
				if err != nil {
					return nil, err
				}
				options.Gating = f
			}
		case "dynamicGating":
			if jsvalue.IsNullish(value) {
				options.DynamicGating = nil
			} else {
				out, err := safeParse(dynamicGatingSchema, value)
				if err != nil {
					return nil, newConfigError("Could not parse dynamic gating. Update React Compiler config to fix the error", Str(FromZodError(err)))
				}
				source, _ := out.(jsvalue.Object).Get("source")
				options.DynamicGating = &DynamicGatingOptions{Source: source.(string)}
			}
		case "customOptOutDirectives":
			out, err := safeParse(customOptOutDirectiveSchema, value)
			if err != nil {
				return nil, newConfigError("Could not parse custom opt out directives. Update React Compiler config to fix the error", Str(FromZodError(err)))
			}
			options.CustomOptOutDirectives = stringsOf(out)
		case "compilationMode":
			options.CompilationMode = value
		case "panicThreshold":
			options.PanicThreshold = value
		case "logger":
			options.Logger = value
		case "noEmit":
			options.NoEmit = value
		case "outputMode":
			options.OutputMode = value
		case "eslintSuppressionRules":
			options.EslintSuppressionRules = value
		case "flowSuppressions":
			options.FlowSuppressions = value
		case "ignoreUseNoForget":
			options.IgnoreUseNoForget = value
		case "sources":
			options.Sources = value
		case "enableReanimatedCheck":
			options.EnableReanimatedCheck = value
		}
	}
	return options, nil
}

func isArray(v any) bool {
	_, ok := v.([]any)
	return ok
}

// ParseTargetConfig is parseTargetConfig.
func ParseTargetConfig(value any) (CompilerReactTarget, error) {
	out, err := safeParse(compilerReactTargetSchema, value)
	if err != nil {
		return CompilerReactTarget{}, newConfigError("Not a valid target", Str(FromZodError(err)))
	}
	if s, ok := out.(string); ok {
		return CompilerReactTarget{Version: s}, nil
	}
	runtimeModule, _ := out.(jsvalue.Object).Get("runtimeModule")
	return CompilerReactTarget{MetaInternal: true, RuntimeModule: runtimeModule.(string)}, nil
}

// LintCompilerOptions is COMPILER_OPTIONS of eslint-plugin-react-hooks's
// RunReactCompiler.ts: the options its rules give the compiler, with the
// plugin's feature flags.
func LintCompilerOptions() jsvalue.Object {
	return jsvalue.Object{
		{Key: "outputMode", Value: "lint"},
		{Key: "panicThreshold", Value: "none"},
		{Key: "flowSuppressions", Value: false},
		{Key: "environment", Value: jsvalue.Object{
			{Key: "validateRefAccessDuringRender", Value: true},
			{Key: "validateNoSetStateInRender", Value: true},
			{Key: "validateNoSetStateInEffects", Value: true},
			{Key: "validateNoJSXInTryStatements", Value: true},
			{Key: "validateNoImpureFunctionsInRender", Value: true},
			{Key: "validateStaticComponents", Value: true},
			{Key: "validateNoFreezingKnownMutableFunctions", Value: true},
			{Key: "validateNoVoidUseMemo", Value: true},
			{Key: "validateNoCapitalizedCalls", Value: []any{}},
			{Key: "validateHooksUsage", Value: true},
			{Key: "validateNoDerivedComputationsInEffects", Value: true},
			{Key: "enableUseKeyedState", Value: false},
			{Key: "enableVerboseNoSetStateInEffect", Value: false},
			{Key: "validateExhaustiveEffectDependencies", Value: "off"},
		}},
	}
}

// MergeRuleOptions merges a rule's first option (context.options[0], or
// nil when there is none) over LintCompilerOptions as
// runReactCompilerImpl does:
//
//	{...COMPILER_OPTIONS, ...userOpts, environment: {...COMPILER_OPTIONS.environment, ...userOpts.environment}}
//
// The result is the input of ParsePluginOptions.
func MergeRuleOptions(userOpts any) any {
	compiler := LintCompilerOptions()
	merged := objectAssign(&mergedObject{}, compiler, userOpts)
	compilerEnvironment, _ := compiler.Get("environment")
	environment := objectAssign(&mergedObject{}, compilerEnvironment, getProperty(userOpts, "environment"))
	merged.own.Set("environment", environment)
	return merged
}

// jsToLowerCase is String.prototype.toLowerCase: Unicode lower-casing with
// the mappings of SpecialCasing.txt that are not language-specific (İ
// becomes i followed by U+0307, and Σ becomes ς at the end of a word).
func jsToLowerCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch r {
		case 'İ':
			b.WriteString("i̇")
		case 'Σ':
			if isFinalSigma(s, i) {
				b.WriteRune('ς')
			} else {
				b.WriteRune('σ')
			}
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// isFinalSigma is the Final_Sigma condition of the Unicode standard: a
// cased letter precedes the Σ at offset i (skipping case-ignorable
// characters) and none follows it.
func isFinalSigma(s string, i int) bool {
	before := false
	for j := i; j > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:j])
		j -= size
		if isCaseIgnorable(r) {
			continue
		}
		before = isCased(r)
		break
	}
	if !before {
		return false
	}
	for j := i + utf8.RuneLen('Σ'); j < len(s); {
		r, size := utf8.DecodeRuneInString(s[j:])
		j += size
		if isCaseIgnorable(r) {
			continue
		}
		return !isCased(r)
	}
	return true
}

func isCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func isCaseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '^', '`', '¨', '­', '¯', '´', '·', '¸',
		'·', '״', '‘', '’', '․', '‧', '︓', '﹒', '﹕',
		'＇', '．', '：':
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}
