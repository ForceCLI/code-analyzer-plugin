package reactcompiler

// This file holds the types of HIR/TypeSchema.ts: the configuration of a
// module's type that a moduleTypeProvider returns. Upstream validates a
// provider's result with the zod TypeSchema before installing it. The
// port's only provider is DefaultModuleTypeProvider (a provider can only
// be a function, which rule options cannot express), whose configurations
// are valid, so the validation and the "Could not parse module type"
// error are not ported.

// TypeConfig is an *ObjectTypeConfig, *FunctionTypeConfig, *HookTypeConfig
// or *TypeReferenceConfig.
type TypeConfig interface {
	TypeConfigKind() string
}

// TypeConfigProperty is a property of an ObjectTypeConfig.
type TypeConfigProperty struct {
	Name string
	Type TypeConfig
}

// ObjectTypeConfig is {kind: 'object', properties}. Properties keep their
// order; nil is null.
type ObjectTypeConfig struct {
	Properties []TypeConfigProperty
}

// FunctionTypeConfig is {kind: 'function', ...}. RestParam is "" for null;
// CanonicalName and KnownIncompatible are "" when absent.
type FunctionTypeConfig struct {
	PositionalParams                []Effect
	RestParam                       Effect
	CalleeEffect                    Effect
	ReturnType                      TypeConfig
	ReturnValueKind                 ValueKind
	NoAlias                         bool
	MutableOnlyIfOperandsAreMutable bool
	Impure                          bool
	CanonicalName                   string
	Aliasing                        *AliasingSignatureConfig
	KnownIncompatible               string
}

// HookTypeConfig is {kind: 'hook', ...}. PositionalParams nil, RestParam
// "" and ReturnValueKind "" are absent values, which installTypeConfig
// replaces with [], Effect.Freeze and ValueKind.Frozen.
type HookTypeConfig struct {
	PositionalParams  []Effect
	RestParam         Effect
	ReturnType        TypeConfig
	ReturnValueKind   ValueKind
	NoAlias           bool
	Aliasing          *AliasingSignatureConfig
	KnownIncompatible string
}

// TypeReferenceConfig is {kind: 'type', name} with a name of
// BuiltInTypeConfig: "Any", "Ref", "Array", "Primitive" or "MixedReadonly".
type TypeReferenceConfig struct {
	Name string
}

func (*ObjectTypeConfig) TypeConfigKind() string    { return "object" }
func (*FunctionTypeConfig) TypeConfigKind() string  { return "function" }
func (*HookTypeConfig) TypeConfigKind() string      { return "hook" }
func (*TypeReferenceConfig) TypeConfigKind() string { return "type" }

// AliasingSignatureConfig names the receiver, parameters, rest parameter,
// return value and temporaries of an aliasing signature with placeholder
// names that start with "@", and lists effects between them. Rest is ""
// for null.
type AliasingSignatureConfig struct {
	Receiver    string
	Params      []string
	Rest        string
	Returns     string
	Effects     []AliasingEffectConfig
	Temporaries []string
}

// AliasingEffectConfig is an effect of an AliasingSignatureConfig. Kind
// selects the fields upstream's variant has:
//
//   - Freeze: Value, Reason
//   - Mutate, MutateTransitiveConditionally: Value
//   - Create: Into, ValueKind (upstream's "value"), Reason
//   - Assign, Alias, ImmutableCapture, Capture, CreateFrom: From, Into
//   - Impure: Place
//   - Apply: Receiver, Function, MutatesFunction, Args, Into
type AliasingEffectConfig struct {
	Kind            string
	Value           string
	ValueKind       ValueKind
	Reason          ValueReason
	From            string
	Into            string
	Place           string
	Receiver        string
	Function        string
	MutatesFunction bool
	Args            []ApplyArgConfig
}

// ApplyArgConfig is an argument of an Apply effect: a placeholder name
// (Kind ""), {kind: 'Spread', place} or {kind: 'Hole'}.
type ApplyArgConfig struct {
	Kind  string
	Place string
}
