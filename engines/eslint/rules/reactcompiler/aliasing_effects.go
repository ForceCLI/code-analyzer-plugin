package reactcompiler

import "strings"

// This file is Inference/AliasingEffects.ts: the aliasing effects, which
// the aliasing signatures of the built-in shapes and the inference passes
// use, and hashEffect.

// AliasingEffect is an effect of an instruction or of a function
// signature: one of the *...Effect types below.
type AliasingEffect interface {
	AliasingEffectKind() string
}

type FreezeEffect struct {
	Value  *Place
	Reason ValueReason
}

// MutationReason is the reason of a Mutate effect; its only kind is
// "AssignCurrentProperty".
type MutationReason struct {
	Kind string
}

type MutateEffect struct {
	Value *Place
	// Reason is nil when upstream's reason is null or absent.
	Reason *MutationReason
}

type MutateConditionallyEffect struct{ Value *Place }
type MutateTransitiveEffect struct{ Value *Place }
type MutateTransitiveConditionallyEffect struct{ Value *Place }
type CaptureEffect struct{ From, Into *Place }
type AliasEffect struct{ From, Into *Place }
type MaybeAliasEffect struct{ From, Into *Place }
type AssignEffect struct{ From, Into *Place }

type CreateEffect struct {
	Into   *Place
	Value  ValueKind
	Reason ValueReason
}

type CreateFromEffect struct{ From, Into *Place }
type ImmutableCaptureEffect struct{ From, Into *Place }

type ApplyEffect struct {
	Receiver        *Place
	Function        *Place
	MutatesFunction bool
	Args            []Argument
	Into            *Place
	Signature       *FunctionSignature
	Loc             *SourceLocation
}

type MutateFrozenEffect struct {
	Place *Place
	Error *CompilerDiagnostic
}

type MutateGlobalEffect struct {
	Place *Place
	Error *CompilerDiagnostic
}

type ImpureEffect struct {
	Place *Place
	Error *CompilerDiagnostic
}

type RenderEffect struct{ Place *Place }

// CreateFunctionEffect creates a function value from a function expression
// or object method; Function is a *FunctionExpression or an
// *ObjectMethod.
type CreateFunctionEffect struct {
	Captures []*Place
	Function InstructionValue
	Into     *Place
}

// loweredFuncOf is the lowered function of a *FunctionExpression or an
// *ObjectMethod.
func loweredFuncOf(value InstructionValue) *HIRFunction {
	switch v := value.(type) {
	case *FunctionExpression:
		return v.LoweredFunc.Func
	case *ObjectMethod:
		return v.LoweredFunc.Func
	}
	panic("Expected a FunctionExpression or ObjectMethod, got " + value.ValueKind())
}

func (*FreezeEffect) AliasingEffectKind() string              { return "Freeze" }
func (*MutateEffect) AliasingEffectKind() string              { return "Mutate" }
func (*MutateConditionallyEffect) AliasingEffectKind() string { return "MutateConditionally" }
func (*MutateTransitiveEffect) AliasingEffectKind() string    { return "MutateTransitive" }
func (*MutateTransitiveConditionallyEffect) AliasingEffectKind() string {
	return "MutateTransitiveConditionally"
}
func (*CaptureEffect) AliasingEffectKind() string          { return "Capture" }
func (*AliasEffect) AliasingEffectKind() string            { return "Alias" }
func (*MaybeAliasEffect) AliasingEffectKind() string       { return "MaybeAlias" }
func (*AssignEffect) AliasingEffectKind() string           { return "Assign" }
func (*CreateEffect) AliasingEffectKind() string           { return "Create" }
func (*CreateFromEffect) AliasingEffectKind() string       { return "CreateFrom" }
func (*ImmutableCaptureEffect) AliasingEffectKind() string { return "ImmutableCapture" }
func (*ApplyEffect) AliasingEffectKind() string            { return "Apply" }
func (*MutateFrozenEffect) AliasingEffectKind() string     { return "MutateFrozen" }
func (*MutateGlobalEffect) AliasingEffectKind() string     { return "MutateGlobal" }
func (*ImpureEffect) AliasingEffectKind() string           { return "Impure" }
func (*RenderEffect) AliasingEffectKind() string           { return "Render" }
func (*CreateFunctionEffect) AliasingEffectKind() string   { return "CreateFunction" }

// HashEffect is hashEffect: a key that is equal for two effects of the
// same kind on the same identifiers (and the same error, for MutateFrozen
// and MutateGlobal), which InferMutationAliasingEffects uses to intern
// effects.
func HashEffect(effect AliasingEffect) string {
	id := func(p *Place) string { return itoa(int(p.Identifier.Id)) }
	join := func(parts ...string) string { return strings.Join(parts, ":") }
	switch e := effect.(type) {
	case *ApplyEffect:
		args := make([]string, len(e.Args))
		for i, arg := range e.Args {
			switch a := arg.(type) {
			case *Place:
				args[i] = id(a)
			case *SpreadPattern:
				args[i] = "..." + id(a.Place)
			}
		}
		return join(e.AliasingEffectKind(), id(e.Receiver), id(e.Function), jsBool(e.MutatesFunction), strings.Join(args, ","), id(e.Into))
	case *CreateFromEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *ImmutableCaptureEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *AssignEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *AliasEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *CaptureEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *MaybeAliasEffect:
		return join(e.AliasingEffectKind(), id(e.From), id(e.Into))
	case *CreateEffect:
		return join(e.AliasingEffectKind(), id(e.Into), string(e.Value), string(e.Reason))
	case *FreezeEffect:
		return join(e.AliasingEffectKind(), id(e.Value), string(e.Reason))
	case *ImpureEffect:
		return join(e.AliasingEffectKind(), id(e.Place))
	case *RenderEffect:
		return join(e.AliasingEffectKind(), id(e.Place))
	case *MutateFrozenEffect:
		return hashErrorEffect(e.AliasingEffectKind(), e.Place, e.Error)
	case *MutateGlobalEffect:
		return hashErrorEffect(e.AliasingEffectKind(), e.Place, e.Error)
	case *MutateEffect:
		return join(e.AliasingEffectKind(), id(e.Value))
	case *MutateConditionallyEffect:
		return join(e.AliasingEffectKind(), id(e.Value))
	case *MutateTransitiveEffect:
		return join(e.AliasingEffectKind(), id(e.Value))
	case *MutateTransitiveConditionallyEffect:
		return join(e.AliasingEffectKind(), id(e.Value))
	case *CreateFunctionEffect:
		captures := make([]string, len(e.Captures))
		for i, p := range e.Captures {
			captures[i] = id(p)
		}
		// The return place identifies the function itself.
		return join(e.AliasingEffectKind(), id(e.Into), id(loweredFuncOf(e.Function).Returns), strings.Join(captures, ","))
	}
	panic("Unexpected effect kind '" + effect.AliasingEffectKind() + "'")
}

// hashErrorEffect hashes a MutateFrozen or MutateGlobal effect; Array.join
// writes a null description as "".
func hashErrorEffect(kind string, place *Place, err *CompilerDiagnostic) string {
	description := ""
	if d := err.Description(); d != nil {
		description = *d
	}
	loc := err.PrimaryLocation()
	if loc == nil {
		loc = GeneratedSource
	}
	return strings.Join([]string{kind, itoa(int(place.Identifier.Id)), string(err.Severity()), err.Reason(), description, PrintSourceLocation(loc)}, ":")
}

// AliasingSignature is the aliasing signature of a function: the
// identifiers that stand for the receiver, parameters, rest parameter and
// return value, the temporaries, and the effects between them.
type AliasingSignature struct {
	Receiver IdentifierId
	Params   []IdentifierId
	// Rest is nil for null.
	Rest        *IdentifierId
	Returns     IdentifierId
	Temporaries []*Place
	Effects     []AliasingEffect
}
