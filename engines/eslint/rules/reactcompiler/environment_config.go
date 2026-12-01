package reactcompiler

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// ExternalFunction names a function exported by a module.
type ExternalFunction struct {
	Source              string `json:"source"`
	ImportSpecifierName string `json:"importSpecifierName"`
}

// InstrumentationConfig is the enableEmitInstrumentForget option. Gating
// and GlobalGating are nil for null.
type InstrumentationConfig struct {
	Fn           ExternalFunction  `json:"fn"`
	Gating       *ExternalFunction `json:"gating"`
	GlobalGating *string           `json:"globalGating"`
}

// CustomHook is an entry of the customHooks option: the effects of a hook
// that the application defines.
type CustomHook struct {
	Name                string
	EffectKind          Effect
	ValueKind           ValueKind
	NoAlias             bool
	TransitiveMixedData bool
}

// EnvironmentConfig is the environment option of the compiler
// (EnvironmentConfigSchema of HIR/Environment.ts) after parsing, with the
// schema's defaults. The json names are those of upstream. Fields that
// allow null are pointers (nil for null).
type EnvironmentConfig struct {
	CustomHooks []CustomHook `json:"customHooks"`
	// ModuleTypeProvider is nil (null: DefaultModuleTypeProvider is used),
	// a ModuleTypeProvider, or another value from the options, which makes
	// the first import from a module that is not React a Config error.
	ModuleTypeProvider                            any       `json:"moduleTypeProvider"`
	CustomMacros                                  *[]string `json:"customMacros"`
	EnableResetCacheOnSourceFileChanges           *bool     `json:"enableResetCacheOnSourceFileChanges"`
	EnablePreserveExistingMemoizationGuarantees   bool      `json:"enablePreserveExistingMemoizationGuarantees"`
	ValidatePreserveExistingMemoizationGuarantees bool      `json:"validatePreserveExistingMemoizationGuarantees"`
	ValidateExhaustiveMemoizationDependencies     bool      `json:"validateExhaustiveMemoizationDependencies"`
	// ValidateExhaustiveEffectDependencies is "off", "all", "missing-only"
	// or "extra-only".
	ValidateExhaustiveEffectDependencies string `json:"validateExhaustiveEffectDependencies"`
	EnableForest                         bool   `json:"enableForest"`
	// FlowTypeProvider is nil (null) or a value from the options; see
	// NewEnvironment.
	FlowTypeProvider                            any                    `json:"flowTypeProvider"`
	EnableOptionalDependencies                  bool                   `json:"enableOptionalDependencies"`
	EnableNameAnonymousFunctions                bool                   `json:"enableNameAnonymousFunctions"`
	ValidateHooksUsage                          bool                   `json:"validateHooksUsage"`
	ValidateRefAccessDuringRender               bool                   `json:"validateRefAccessDuringRender"`
	ValidateNoSetStateInRender                  bool                   `json:"validateNoSetStateInRender"`
	EnableUseKeyedState                         bool                   `json:"enableUseKeyedState"`
	ValidateNoSetStateInEffects                 bool                   `json:"validateNoSetStateInEffects"`
	ValidateNoDerivedComputationsInEffects      bool                   `json:"validateNoDerivedComputationsInEffects"`
	ValidateNoDerivedComputationsInEffectsExp   bool                   `json:"validateNoDerivedComputationsInEffects_exp"`
	ValidateNoJSXInTryStatements                bool                   `json:"validateNoJSXInTryStatements"`
	ValidateStaticComponents                    bool                   `json:"validateStaticComponents"`
	ValidateNoCapitalizedCalls                  *[]string              `json:"validateNoCapitalizedCalls"`
	ValidateBlocklistedImports                  *[]string              `json:"validateBlocklistedImports"`
	ValidateSourceLocations                     bool                   `json:"validateSourceLocations"`
	ValidateNoImpureFunctionsInRender           bool                   `json:"validateNoImpureFunctionsInRender"`
	ValidateNoFreezingKnownMutableFunctions     bool                   `json:"validateNoFreezingKnownMutableFunctions"`
	EnableAssumeHooksFollowRulesOfReact         bool                   `json:"enableAssumeHooksFollowRulesOfReact"`
	EnableTransitivelyFreezeFunctionExpressions bool                   `json:"enableTransitivelyFreezeFunctionExpressions"`
	EnableEmitHookGuards                        *ExternalFunction      `json:"enableEmitHookGuards"`
	EnableFunctionOutlining                     bool                   `json:"enableFunctionOutlining"`
	EnableJsxOutlining                          bool                   `json:"enableJsxOutlining"`
	EnableEmitInstrumentForget                  *InstrumentationConfig `json:"enableEmitInstrumentForget"`
	AssertValidMutableRanges                    bool                   `json:"assertValidMutableRanges"`
	ThrowUnknownExceptionTestOnly               bool                   `json:"throwUnknownException__testonly"`
	EnableCustomTypeDefinitionForReanimated     bool                   `json:"enableCustomTypeDefinitionForReanimated"`
	EnableTreatRefLikeIdentifiersAsRefs         bool                   `json:"enableTreatRefLikeIdentifiersAsRefs"`
	EnableTreatSetIdentifiersAsStateSetters     bool                   `json:"enableTreatSetIdentifiersAsStateSetters"`
	ValidateNoVoidUseMemo                       bool                   `json:"validateNoVoidUseMemo"`
	EnableAllowSetStateFromRefsInEffects        bool                   `json:"enableAllowSetStateFromRefsInEffects"`
	EnableVerboseNoSetStateInEffect             bool                   `json:"enableVerboseNoSetStateInEffect"`
}

var externalFunctionSchema = zObject{fields: []zField{
	{"source", zString{}},
	{"importSpecifierName", zString{}},
}}

var instrumentationSchema = zObject{
	fields: []zField{
		{"fn", externalFunctionSchema},
		{"gating", zNullable{externalFunctionSchema}},
		{"globalGating", zNullable{zString{}}},
	},
	refine: func(out jsvalue.Object) bool {
		gating, _ := out.Get("gating")
		globalGating, _ := out.Get("globalGating")
		return gating != nil || globalGating != nil
	},
	refineMessage: "Expected at least one of gating or globalGating",
}

func boolDefault(v bool) zodSchema {
	return zDefault{zBoolean{}, func() any { return v }}
}

func nullDefault(inner zodSchema) zodSchema {
	return zDefault{zNullable{inner}, func() any { return nil }}
}

// envField is a field of EnvironmentConfigSchema: its name, schema and the
// setter of the parsed value.
type envField struct {
	name   string
	schema zodSchema
	set    func(c *EnvironmentConfig, v any)
}

func boolField(name string, def bool, set func(c *EnvironmentConfig, v bool)) envField {
	return envField{name, boolDefault(def), func(c *EnvironmentConfig, v any) { set(c, v.(bool)) }}
}

func stringsOf(v any) *[]string {
	if v == nil {
		return nil
	}
	items := v.([]any)
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.(string)
	}
	return &out
}

func externalFunctionOf(v any) *ExternalFunction {
	if v == nil {
		return nil
	}
	o := v.(jsvalue.Object)
	source, _ := o.Get("source")
	name, _ := o.Get("importSpecifierName")
	return &ExternalFunction{Source: source.(string), ImportSpecifierName: name.(string)}
}

// environmentFields is EnvironmentConfigSchema in the order of its keys,
// which is the order of its issues.
var environmentFields = []envField{
	{"customHooks", zDefault{zMap{}, func() any { return []CustomHook{} }}, func(c *EnvironmentConfig, v any) {
		c.CustomHooks = v.([]CustomHook)
	}},
	{"moduleTypeProvider", nullDefault(zAny{}), func(c *EnvironmentConfig, v any) { c.ModuleTypeProvider = v }},
	{"customMacros", nullDefault(zArray{zString{}}), func(c *EnvironmentConfig, v any) { c.CustomMacros = stringsOf(v) }},
	{"enableResetCacheOnSourceFileChanges", nullDefault(zBoolean{}), func(c *EnvironmentConfig, v any) {
		if v == nil {
			c.EnableResetCacheOnSourceFileChanges = nil
		} else {
			b := v.(bool)
			c.EnableResetCacheOnSourceFileChanges = &b
		}
	}},
	boolField("enablePreserveExistingMemoizationGuarantees", true, func(c *EnvironmentConfig, v bool) { c.EnablePreserveExistingMemoizationGuarantees = v }),
	boolField("validatePreserveExistingMemoizationGuarantees", true, func(c *EnvironmentConfig, v bool) { c.ValidatePreserveExistingMemoizationGuarantees = v }),
	boolField("validateExhaustiveMemoizationDependencies", true, func(c *EnvironmentConfig, v bool) { c.ValidateExhaustiveMemoizationDependencies = v }),
	{"validateExhaustiveEffectDependencies", zDefault{zEnum{[]string{"off", "all", "missing-only", "extra-only"}}, func() any { return "off" }},
		func(c *EnvironmentConfig, v any) { c.ValidateExhaustiveEffectDependencies = v.(string) }},
	boolField("enableForest", false, func(c *EnvironmentConfig, v bool) { c.EnableForest = v }),
	{"flowTypeProvider", nullDefault(zAny{}), func(c *EnvironmentConfig, v any) { c.FlowTypeProvider = v }},
	boolField("enableOptionalDependencies", true, func(c *EnvironmentConfig, v bool) { c.EnableOptionalDependencies = v }),
	boolField("enableNameAnonymousFunctions", false, func(c *EnvironmentConfig, v bool) { c.EnableNameAnonymousFunctions = v }),
	boolField("validateHooksUsage", true, func(c *EnvironmentConfig, v bool) { c.ValidateHooksUsage = v }),
	boolField("validateRefAccessDuringRender", true, func(c *EnvironmentConfig, v bool) { c.ValidateRefAccessDuringRender = v }),
	boolField("validateNoSetStateInRender", true, func(c *EnvironmentConfig, v bool) { c.ValidateNoSetStateInRender = v }),
	boolField("enableUseKeyedState", false, func(c *EnvironmentConfig, v bool) { c.EnableUseKeyedState = v }),
	boolField("validateNoSetStateInEffects", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoSetStateInEffects = v }),
	boolField("validateNoDerivedComputationsInEffects", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoDerivedComputationsInEffects = v }),
	boolField("validateNoDerivedComputationsInEffects_exp", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoDerivedComputationsInEffectsExp = v }),
	boolField("validateNoJSXInTryStatements", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoJSXInTryStatements = v }),
	boolField("validateStaticComponents", false, func(c *EnvironmentConfig, v bool) { c.ValidateStaticComponents = v }),
	{"validateNoCapitalizedCalls", nullDefault(zArray{zString{}}), func(c *EnvironmentConfig, v any) { c.ValidateNoCapitalizedCalls = stringsOf(v) }},
	{"validateBlocklistedImports", nullDefault(zArray{zString{}}), func(c *EnvironmentConfig, v any) { c.ValidateBlocklistedImports = stringsOf(v) }},
	boolField("validateSourceLocations", false, func(c *EnvironmentConfig, v bool) { c.ValidateSourceLocations = v }),
	boolField("validateNoImpureFunctionsInRender", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoImpureFunctionsInRender = v }),
	boolField("validateNoFreezingKnownMutableFunctions", false, func(c *EnvironmentConfig, v bool) { c.ValidateNoFreezingKnownMutableFunctions = v }),
	boolField("enableAssumeHooksFollowRulesOfReact", true, func(c *EnvironmentConfig, v bool) { c.EnableAssumeHooksFollowRulesOfReact = v }),
	boolField("enableTransitivelyFreezeFunctionExpressions", true, func(c *EnvironmentConfig, v bool) { c.EnableTransitivelyFreezeFunctionExpressions = v }),
	{"enableEmitHookGuards", zDefault{zNullable{externalFunctionSchema}, func() any { return nil }}, func(c *EnvironmentConfig, v any) {
		c.EnableEmitHookGuards = externalFunctionOf(v)
	}},
	boolField("enableFunctionOutlining", true, func(c *EnvironmentConfig, v bool) { c.EnableFunctionOutlining = v }),
	boolField("enableJsxOutlining", false, func(c *EnvironmentConfig, v bool) { c.EnableJsxOutlining = v }),
	{"enableEmitInstrumentForget", zDefault{zNullable{instrumentationSchema}, func() any { return nil }}, func(c *EnvironmentConfig, v any) {
		if v == nil {
			c.EnableEmitInstrumentForget = nil
			return
		}
		o := v.(jsvalue.Object)
		fnValue, _ := o.Get("fn")
		gating, _ := o.Get("gating")
		globalGating, _ := o.Get("globalGating")
		config := &InstrumentationConfig{Fn: *externalFunctionOf(fnValue), Gating: externalFunctionOf(gating)}
		if globalGating != nil {
			s := globalGating.(string)
			config.GlobalGating = &s
		}
		c.EnableEmitInstrumentForget = config
	}},
	boolField("assertValidMutableRanges", false, func(c *EnvironmentConfig, v bool) { c.AssertValidMutableRanges = v }),
	boolField("throwUnknownException__testonly", false, func(c *EnvironmentConfig, v bool) { c.ThrowUnknownExceptionTestOnly = v }),
	boolField("enableCustomTypeDefinitionForReanimated", false, func(c *EnvironmentConfig, v bool) { c.EnableCustomTypeDefinitionForReanimated = v }),
	boolField("enableTreatRefLikeIdentifiersAsRefs", true, func(c *EnvironmentConfig, v bool) { c.EnableTreatRefLikeIdentifiersAsRefs = v }),
	boolField("enableTreatSetIdentifiersAsStateSetters", false, func(c *EnvironmentConfig, v bool) { c.EnableTreatSetIdentifiersAsStateSetters = v }),
	boolField("validateNoVoidUseMemo", true, func(c *EnvironmentConfig, v bool) { c.ValidateNoVoidUseMemo = v }),
	boolField("enableAllowSetStateFromRefsInEffects", true, func(c *EnvironmentConfig, v bool) { c.EnableAllowSetStateFromRefsInEffects = v }),
	boolField("enableVerboseNoSetStateInEffect", false, func(c *EnvironmentConfig, v bool) { c.EnableVerboseNoSetStateInEffect = v }),
}

var environmentConfigSchema = func() zObject {
	fields := make([]zField, len(environmentFields))
	for i, f := range environmentFields {
		fields[i] = zField{f.name, f.schema}
	}
	return zObject{fields: fields}
}()

// ParseEnvironmentConfig is parseEnvironmentConfig: the environment
// configuration given in the options with the defaults of the fields it
// does not set, or the ZodError of an invalid configuration. Keys that
// are not options are ignored.
func ParseEnvironmentConfig(partial any) (*EnvironmentConfig, *ZodError) {
	out, err := safeParse(environmentConfigSchema, partial)
	if err != nil {
		return nil, err
	}
	o := out.(jsvalue.Object)
	config := &EnvironmentConfig{}
	for _, f := range environmentFields {
		v, _ := o.Get(f.name)
		f.set(config, v)
	}
	return config, nil
}

// DefaultEnvironmentConfig is parseEnvironmentConfig({}).
func DefaultEnvironmentConfig() *EnvironmentConfig {
	config, err := ParseEnvironmentConfig(jsvalue.Object{})
	if err != nil {
		panic(err)
	}
	return config
}

// ValidateEnvironmentConfig is validateEnvironmentConfig: the parsed
// configuration, or a CompilerError of category Config whose description
// is fromZodError's message.
func ValidateEnvironmentConfig(partial any) (*EnvironmentConfig, *CompilerError) {
	config, err := ParseEnvironmentConfig(partial)
	if err == nil {
		return config, nil
	}
	return nil, newConfigError("Could not validate environment config. Update React Compiler config to fix the error", Str(FromZodError(err)))
}

// TryParseExternalFunction is tryParseExternalFunction.
func TryParseExternalFunction(value any) (*ExternalFunction, *CompilerError) {
	out, err := safeParse(externalFunctionSchema, value)
	if err == nil {
		return externalFunctionOf(out), nil
	}
	return nil, newConfigError("Could not parse external function. Update React Compiler config to fix the error", Str(FromZodError(err)))
}

// newConfigError is the CompilerError that throwInvalidConfig throws for
// an option, which has no location.
func newConfigError(reason string, description *string) *CompilerError {
	err := NewCompilerError()
	err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Category:    ErrorCategoryConfig,
		Reason:      reason,
		Description: description,
	}))
	return err
}
