package reactcompiler

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"testing"
)

// shapeSerializer is record-shapes.js's serialization. When base is set,
// shape and type ids created after it are written relative to it.
type shapeSerializer struct {
	base *struct{ typeCounter, nextAnonId int64 }
}

var generatedIdPattern = regexp.MustCompile(`^<generated_(\d+)>$`)

func (s *shapeSerializer) shapeId(id string) any {
	if id == "" {
		return nil
	}
	if m := generatedIdPattern.FindStringSubmatch(id); s.base != nil && m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		if n >= s.base.nextAnonId {
			return fmt.Sprintf("<generated_+%d>", n-s.base.nextAnonId)
		}
	}
	return id
}

func (s *shapeSerializer) typeId(id TypeId) any {
	if s.base != nil && int64(id) >= s.base.typeCounter {
		return "+" + strconv.FormatInt(int64(id)-s.base.typeCounter, 10)
	}
	return int(id)
}

func (s *shapeSerializer) typ(t Type) any {
	switch t := t.(type) {
	case *ObjectType:
		return map[string]any{"kind": "Object", "shapeId": s.shapeId(t.ShapeId)}
	case *FunctionType:
		return map[string]any{"kind": "Function", "shapeId": s.shapeId(t.ShapeId), "return": s.typ(t.Return), "isConstructor": t.IsConstructor}
	case *TypeVar:
		return map[string]any{"kind": "Type", "id": s.typeId(t.Id)}
	}
	return map[string]any{"kind": t.TypeKind()}
}

func (s *shapeSerializer) place(p *Place) any {
	id := p.Identifier
	if p.Effect != EffectUnknown || p.Reactive || !p.Loc.IsGenerated() || !id.Loc.IsGenerated() || id.Name != nil ||
		*id.MutableRange != (MutableRange{}) || int(id.DeclarationId) != int(id.Id) {
		panic("unexpected place")
	}
	return map[string]any{"id": int(id.Id), "type": s.typ(id.Type)}
}

func (s *shapeSerializer) effect(e AliasingEffect) any {
	out := map[string]any{"kind": e.AliasingEffectKind()}
	switch e := e.(type) {
	case *ImmutableCaptureEffect:
		out["from"], out["into"] = s.place(e.From), s.place(e.Into)
	case *CreateFromEffect:
		out["from"], out["into"] = s.place(e.From), s.place(e.Into)
	case *CaptureEffect:
		out["from"], out["into"] = s.place(e.From), s.place(e.Into)
	case *AliasEffect:
		out["from"], out["into"] = s.place(e.From), s.place(e.Into)
	case *AssignEffect:
		out["from"], out["into"] = s.place(e.From), s.place(e.Into)
	case *MutateEffect:
		out["value"] = s.place(e.Value)
	case *MutateTransitiveConditionallyEffect:
		out["value"] = s.place(e.Value)
	case *CreateEffect:
		out["into"], out["reason"], out["value"] = s.place(e.Into), string(e.Reason), string(e.Value)
	case *FreezeEffect:
		out["value"], out["reason"] = s.place(e.Value), string(e.Reason)
	case *ApplyEffect:
		args := make([]any, len(e.Args))
		for i, a := range e.Args {
			switch a := a.(type) {
			case *Place:
				args[i] = s.place(a)
			case *SpreadPattern:
				args[i] = map[string]any{"kind": "Spread", "place": s.place(a.Place)}
			default:
				args[i] = map[string]any{"kind": a.ArgumentKind()}
			}
		}
		out["receiver"], out["function"], out["mutatesFunction"] = s.place(e.Receiver), s.place(e.Function), e.MutatesFunction
		out["args"], out["into"], out["signature"] = args, s.place(e.Into), nil
		out["loc"] = "generated"
	default:
		panic(fmt.Sprintf("unexpected effect %T", e))
	}
	return out
}

func orNull[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

func effectsOrNull(effects []Effect) any {
	out := make([]any, len(effects))
	for i, e := range effects {
		out[i] = string(e)
	}
	return out
}

func (s *shapeSerializer) signature(f *FunctionSignature) any {
	if f == nil {
		return nil
	}
	out := map[string]any{
		"positionalParams":                effectsOrNull(f.PositionalParams),
		"restParam":                       orNull(string(f.RestParam)),
		"returnType":                      s.typ(f.ReturnType),
		"returnValueKind":                 string(f.ReturnValueKind),
		"returnValueReason":               orNull(string(f.ReturnValueReason)),
		"calleeEffect":                    string(f.CalleeEffect),
		"hookKind":                        orNull(string(f.HookKind)),
		"noAlias":                         f.NoAlias,
		"mutableOnlyIfOperandsAreMutable": f.MutableOnlyIfOperandsAreMutable,
		"impure":                          f.Impure,
		"knownIncompatible":               orNull(f.KnownIncompatible),
		"canonicalName":                   orNull(f.CanonicalName),
		"aliasing":                        nil,
	}
	if a := f.Aliasing; a != nil {
		params := make([]any, len(a.Params))
		for i, p := range a.Params {
			params[i] = int(p)
		}
		var rest any
		if a.Rest != nil {
			rest = int(*a.Rest)
		}
		temporaries := make([]any, len(a.Temporaries))
		for i, p := range a.Temporaries {
			temporaries[i] = s.place(p)
		}
		effects := make([]any, len(a.Effects))
		for i, e := range a.Effects {
			effects[i] = s.effect(e)
		}
		out["aliasing"] = map[string]any{
			"receiver": int(a.Receiver), "params": params, "rest": rest, "returns": int(a.Returns),
			"temporaries": temporaries, "effects": effects,
		}
	}
	return out
}

func (s *shapeSerializer) shape(shape *ObjectShape) any {
	properties := []any{}
	shape.Properties.Each(func(k string, t Type) {
		properties = append(properties, []any{k, s.typ(t)})
	})
	return map[string]any{"properties": properties, "functionType": s.signature(shape.FunctionType)}
}

func (s *shapeSerializer) shapes(registry *ShapeRegistry, except *ShapeRegistry) any {
	out := []any{}
	registry.Each(func(id string, shape *ObjectShape) {
		if except == nil || !except.Has(id) {
			out = append(out, []any{s.shapeId(id), s.shape(shape)})
		}
	})
	return out
}

func (s *shapeSerializer) begin() {
	s.base = &struct{ typeCounter, nextAnonId int64 }{typeCounter.Load(), nextAnonId.Load()}
}

func (s *shapeSerializer) end() (int64, int64) {
	typeIds, shapeIds := typeCounter.Load()-s.base.typeCounter, nextAnonId.Load()-s.base.nextAnonId
	s.base = nil
	return typeIds, shapeIds
}

type recordedShapes struct {
	Counters struct {
		TypeCounter int64 `json:"typeCounter"`
		NextAnonId  int64 `json:"nextAnonId"`
	} `json:"counters"`
	BuiltinShapes []string `json:"builtinShapes"`
	Shapes        any      `json:"shapes"`
	Globals       any      `json:"globals"`
	Modules       []struct {
		Module   string `json:"module"`
		Type     any    `json:"type"`
		Shapes   any    `json:"shapes"`
		TypeIds  int64  `json:"typeIds"`
		ShapeIds int64  `json:"shapeIds"`
	} `json:"modules"`
	Lookups []struct {
		Environment string           `json:"environment"`
		Constructor *json.RawMessage `json:"constructor"`
		Results     []map[string]any `json:"results"`
		TypeIds     int64            `json:"typeIds"`
		ShapeIds    int64            `json:"shapeIds"`
	} `json:"lookups"`
}

func loadRecordedShapes(t *testing.T) *recordedShapes {
	t.Helper()
	var rec recordedShapes
	loadJSON(t, "shapes.json", &rec)
	return &rec
}

func TestBuiltInShapesAndGlobalsMatchTheCompilers(t *testing.T) {
	rec := loadRecordedShapes(t)
	if initialTypeCounter != rec.Counters.TypeCounter || initialAnonId != rec.Counters.NextAnonId {
		t.Errorf("counters after initialization: types %d, shapes %d; want %d, %d",
			initialTypeCounter, initialAnonId, rec.Counters.TypeCounter, rec.Counters.NextAnonId)
	}
	if got := BuiltinShapes.Keys(); toJSON(got) != toJSON(rec.BuiltinShapes) {
		t.Errorf("builtin shapes %v, want %v", got, rec.BuiltinShapes)
	}
	s := &shapeSerializer{}
	if got, want := toJSON(normalize(t, s.shapes(DefaultShapes, nil))), toJSON(rec.Shapes); got != want {
		t.Errorf("shapes differ:\n%s", firstDifference(got, want))
	}
	globals := []any{}
	DefaultGlobals.Each(func(k string, t Type) { globals = append(globals, []any{k, s.typ(t)}) })
	if got, want := toJSON(normalize(t, globals)), toJSON(rec.Globals); got != want {
		t.Errorf("globals differ:\n%s", firstDifference(got, want))
	}
}

func firstDifference(got, want string) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	from := max(i-300, 0)
	return fmt.Sprintf("got  ...%s\nwant ...%s", got[from:min(i+200, len(got))], want[from:min(i+200, len(want))])
}

func TestModuleTypeConfigurationsInstallAsTheCompilerInstallsThem(t *testing.T) {
	rec := loadRecordedShapes(t)
	for _, m := range rec.Modules {
		s := &shapeSerializer{}
		s.begin()
		shapes := DefaultShapes.Clone()
		var typ any
		if m.Module == "reanimated" {
			typ = s.typ(GetReanimatedModuleType(shapes))
		} else if config := DefaultModuleTypeProvider(m.Module); config != nil {
			typ = s.typ(InstallTypeConfig(DefaultGlobals.Clone(), shapes, config, m.Module, GeneratedSource))
		}
		added := s.shapes(shapes, DefaultShapes)
		got := map[string]any{"type": typ, "shapes": added}
		want := map[string]any{"type": m.Type, "shapes": m.Shapes}
		typeIds, shapeIds := s.end()
		if g, w := toJSON(normalize(t, got)), toJSON(want); g != w {
			t.Errorf("%s:\n%s", m.Module, firstDifference(g, w))
		}
		if typeIds != m.TypeIds || shapeIds != m.ShapeIds {
			t.Errorf("%s: %d type ids and %d shape ids, want %d and %d", m.Module, typeIds, shapeIds, m.TypeIds, m.ShapeIds)
		}
	}
}

func lookupEnvironmentConfig(t *testing.T, name string) *EnvironmentConfig {
	t.Helper()
	options, err := ParsePluginOptions(MergeRuleOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	c := *options.Environment
	switch name {
	case "lint":
	case "mutating hooks":
		c.EnableAssumeHooksFollowRulesOfReact = false
	case "reanimated":
		c.EnableCustomTypeDefinitionForReanimated = true
	case "custom hooks":
		c.CustomHooks = []CustomHook{
			{Name: "useMyHook", EffectKind: EffectRead, ValueKind: ValueKindFrozen, TransitiveMixedData: true},
			{Name: "useOther", EffectKind: EffectMutate, ValueKind: ValueKindMutable, NoAlias: true},
		}
	case "custom hook redefining a global":
		c.CustomHooks = []CustomHook{{Name: "useState", EffectKind: EffectRead, ValueKind: ValueKindFrozen}}
	case "module type provider that is not a function":
		c.ModuleTypeProvider = "x"
	case "flow type provider":
		c.FlowTypeProvider = 1.0
	default:
		t.Fatalf("unknown environment %s", name)
	}
	return &c
}

// serializeThrown is record-shapes.js's serializeError of what a function
// panics with.
func serializeThrown(r any) any {
	ce, ok := r.(*CompilerError)
	if !ok {
		return map[string]any{"thrown": fmt.Sprint(r)}
	}
	details := []any{}
	for _, d := range ce.Details {
		class := "CompilerErrorDetail"
		if _, ok := d.(*CompilerDiagnostic); ok {
			class = "CompilerDiagnostic"
		}
		details = append(details, map[string]any{
			"class": class, "category": string(d.Category()), "reason": d.Reason(),
			"description": d.Description(), "loc": serializeLoc(d.PrimaryLocation()),
		})
	}
	return map[string]any{"message": ce.Error(), "details": details}
}

func catch(fn func()) (thrown any) {
	defer func() { thrown = recover() }()
	fn()
	return nil
}

func TestEnvironmentResolvesGlobalsImportsAndPropertiesAsTheCompilerDoes(t *testing.T) {
	rec := loadRecordedShapes(t)
	loc := &SourceLocation{
		Start:    Position{Line: 1, Column: 2, Index: 2, HasIndex: true},
		End:      Position{Line: 1, Column: 9, Index: 9, HasIndex: true},
		Filename: "/project/a.ts",
	}
	filename, code := "/project/a.js", ""
	for _, l := range rec.Lookups {
		s := &shapeSerializer{}
		s.begin()
		var env *Environment
		if thrown := catch(func() {
			env = NewEnvironment(ReactFunctionComponent, OutputModeLint, lookupEnvironmentConfig(t, l.Environment), nil, &filename, &code)
		}); thrown != nil {
			s.end()
			if l.Constructor == nil {
				t.Errorf("%s: constructor threw %v", l.Environment, thrown)
				continue
			}
			var want any
			_ = json.Unmarshal(*l.Constructor, &want)
			if got := toJSON(normalize(t, serializeThrown(thrown))); got != toJSON(want) {
				t.Errorf("%s: constructor threw %s, want %s", l.Environment, got, toJSON(want))
			}
			continue
		}
		if l.Constructor != nil {
			t.Errorf("%s: constructor did not throw", l.Environment)
			continue
		}
		for i, r := range l.Results {
			got := map[string]any{}
			switch {
			case r["binding"] != nil:
				b := r["binding"].(map[string]any)
				binding := NonLocalBinding{Kind: NonLocalBindingKind(b["kind"].(string)), Name: b["name"].(string)}
				if m, ok := b["module"].(string); ok {
					binding.Module = m
				}
				if m, ok := b["imported"].(string); ok {
					binding.Imported = m
				}
				got["binding"] = b
				if thrown := catch(func() {
					if t := env.GetGlobalDeclaration(binding, loc); t != nil {
						got["type"] = s.typ(t)
					} else {
						got["type"] = nil
					}
				}); thrown != nil {
					got["error"] = serializeThrown(thrown)
				}
			case r["receiver"] != nil:
				receiver := typeFromJSON(r["receiver"].(map[string]any))
				property := r["property"]
				got["receiver"], got["property"] = r["receiver"], property
				if thrown := catch(func() {
					if t := env.GetPropertyType(receiver, property); t != nil {
						got["type"] = s.typ(t)
					} else {
						got["type"] = nil
					}
				}); thrown != nil {
					got["error"] = serializeThrown(thrown)
				}
				if thrown := catch(func() {
					if t := env.GetFallthroughPropertyType(receiver, &PrimitiveType{}); t != nil {
						got["fallthrough"] = s.typ(t)
					} else {
						got["fallthrough"] = nil
					}
				}); thrown != nil {
					got["fallthroughError"] = serializeThrown(thrown)
				}
				if f, ok := receiver.(*FunctionType); ok {
					if thrown := catch(func() { got["signature"] = s.signature(env.GetFunctionSignature(f)) }); thrown != nil {
						got["signatureError"] = serializeThrown(thrown)
					}
				}
			case r["ids"] != nil:
				got["ids"] = []any{int(env.NextIdentifierId()), int(env.NextBlockId()), int(env.NextScopeId())}
			default:
				got["enableDropManualMemoization"] = env.EnableDropManualMemoization()
				got["enableMemoization"] = env.EnableMemoization()
				got["enableValidations"] = env.EnableValidations()
			}
			if g, w := toJSON(normalize(t, got)), toJSON(r); g != w {
				t.Errorf("%s %d:\n got %s\nwant %s", l.Environment, i, g, w)
			}
		}
		typeIds, shapeIds := s.end()
		if typeIds != l.TypeIds || shapeIds != l.ShapeIds {
			t.Errorf("%s: %d type ids and %d shape ids, want %d and %d", l.Environment, typeIds, shapeIds, l.TypeIds, l.ShapeIds)
		}
	}
}

func typeFromJSON(m map[string]any) Type {
	shapeId, _ := m["shapeId"].(string)
	switch m["kind"] {
	case "Object":
		return &ObjectType{ShapeId: shapeId}
	case "Function":
		return &FunctionType{ShapeId: shapeId, Return: typeFromJSON(m["return"].(map[string]any)), IsConstructor: m["isConstructor"].(bool)}
	case "Poly":
		return &PolyType{}
	case "Primitive":
		return &PrimitiveType{}
	}
	panic(fmt.Sprint("unexpected type ", m))
}

func TestIsHookNameMatchesUseFollowedByAnUpperCaseLetterOrDigit(t *testing.T) {
	for name, want := range map[string]bool{"useState": true, "use1": true, "use": false, "usefoo": false, "xuseFoo": false, "use_": false} {
		if IsHookName(name) != want {
			t.Errorf("%s: got %v", name, !want)
		}
	}
}

func TestImpureEffectDeclarationsAreATodo(t *testing.T) {
	err := RecoverCompilerError(func() {
		parseAliasingSignatureConfig(&AliasingSignatureConfig{
			Receiver: "@receiver", Returns: "@returns",
			Effects: []AliasingEffectConfig{{Kind: "Impure", Place: "@receiver"}},
		}, "m", GeneratedSource)
	})
	if err == nil || err.Error() != "Todo: Support impure effect declarations" {
		t.Errorf("got %v", err)
	}
}

func TestAliasingSignaturesRejectRepeatedAndUnknownNames(t *testing.T) {
	err := RecoverCompilerError(func() {
		parseAliasingSignatureConfig(&AliasingSignatureConfig{Receiver: "@a", Returns: "@a"}, "m", GeneratedSource)
	})
	if err == nil || err.Error() != "Invariant: Invalid type configuration for module. Expected aliasing signature to have unique names for receiver, params, rest, returns, and temporaries in module 'm'." {
		t.Errorf("got %v", err)
	}
	err = RecoverCompilerError(func() {
		parseAliasingSignatureConfig(&AliasingSignatureConfig{Receiver: "@a", Returns: "@b",
			Effects: []AliasingEffectConfig{{Kind: "Mutate", Value: "@c"}}}, "m", GeneratedSource)
	})
	if err == nil || err.Error() != "Invariant: Invalid type configuration for module. Expected aliasing signature effects to reference known names from receiver/params/rest/returns/temporaries, but '@c' is not a known name in 'm'." {
		t.Errorf("got %v", err)
	}
}

func TestInstallTypeConfigRejectsAHookNameWithoutAHookType(t *testing.T) {
	err := RecoverCompilerError(func() {
		InstallTypeConfig(DefaultGlobals.Clone(), DefaultShapes.Clone(), &ObjectTypeConfig{Properties: []TypeConfigProperty{
			{Name: "useThing", Type: &TypeReferenceConfig{Name: "Any"}},
		}}, "lib", GeneratedSource)
	})
	want := "Error: Invalid type configuration for module. Expected type for object property 'useThing' from module 'lib' to be a hook based on the property name."
	if err == nil || err.Error() != want {
		t.Errorf("got %v", err)
	}
}

func TestTypeEqualsComparesPhiOperandsByIdentityAndReturnsTrueWhereUpstreamCannot(t *testing.T) {
	name := &PropTypeName{Kind: "literal", Literal: PropertyLiteral{String: "a"}}
	phi := &PhiType{Operands: []Type{&PrimitiveType{}}}
	for i, c := range []struct {
		a, b Type
		want bool
	}{
		{&TypeVar{Id: 1}, &TypeVar{Id: 1}, true},
		{&TypeVar{Id: 1}, &TypeVar{Id: 2}, false},
		{&ObjectType{ShapeId: "x"}, &ObjectType{ShapeId: "x"}, true},
		{&ObjectType{}, &ObjectType{}, true},
		{&FunctionType{Return: &PolyType{}}, &FunctionType{Return: &PolyType{}, ShapeId: "x"}, true},
		{&PrimitiveType{}, &PolyType{}, false},
		{phi, phi, true},
		{phi, &PhiType{Operands: phi.Operands}, true},
		{phi, &PhiType{Operands: []Type{&PrimitiveType{}}}, false},
		{phi, &PhiType{}, false},
		{&PropType{ObjectType: &PolyType{}, ObjectName: "o", PropertyName: name}, &PropType{ObjectType: &PolyType{}, ObjectName: "o", PropertyName: name}, true},
		{&PropType{ObjectType: &PolyType{}, ObjectName: "o", PropertyName: name}, &PropType{ObjectType: &PolyType{}, ObjectName: "o", PropertyName: &PropTypeName{Kind: "literal", Literal: PropertyLiteral{String: "a"}}}, false},
	} {
		if got := TypeEquals(c.a, c.b); got != c.want {
			t.Errorf("case %d: got %v", i, got)
		}
	}
}

func TestDuplicateTypeGivesTypeVariablesNewIds(t *testing.T) {
	v := MakeType()
	d := DuplicateType(&FunctionType{Return: v, ShapeId: "s"}).(*FunctionType)
	if d.ShapeId != "s" || d.Return.(*TypeVar).Id == v.Id {
		t.Errorf("got %+v", d)
	}
}

func TestRecordErrorPanicsForAnInvariant(t *testing.T) {
	env := NewEnvironment(ReactFunctionComponent, OutputModeLint, DefaultEnvironmentConfig(), nil, nil, nil)
	env.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{Category: ErrorCategoryTodo, Reason: "a"}))
	if !env.HasErrors() || len(env.AggregateErrors().Details) != 1 {
		t.Fatal("error not recorded")
	}
	err := RecoverCompilerError(func() {
		env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{Category: ErrorCategoryInvariant, Reason: "b"}))
	})
	if err == nil || err.Details[0].Reason() != "b" || len(env.AggregateErrors().Details) != 1 {
		t.Errorf("got %v", err)
	}
}

type eventLog struct{ events []LoggerEvent }

func (l *eventLog) LogEvent(_ *string, e LoggerEvent) { l.events = append(l.events, e) }

func TestLogErrorsLogsACompileErrorEventPerDetail(t *testing.T) {
	log := &eventLog{}
	env := NewEnvironment(ReactFunctionHook, OutputModeLint, DefaultEnvironmentConfig(), log, nil, nil)
	err := NewCompilerError()
	err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{Category: ErrorCategoryTodo, Reason: "a"}))
	err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{Category: ErrorCategoryRefs, Reason: "b"}))
	env.LogErrors(nil)
	env.LogErrors(err)
	if len(log.events) != 2 || log.events[1].(*CompileErrorEvent).Detail.Reason() != "b" || log.events[0].EventKind() != "CompileError" {
		t.Errorf("got %v", log.events)
	}
}
