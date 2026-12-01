package reactcompiler

import (
	"strconv"
	"sync/atomic"
)

// HookKind is the kind of a hook; "" is null (not a hook).
type HookKind string

const (
	HookKindUseContext          HookKind = "useContext"
	HookKindUseState            HookKind = "useState"
	HookKindUseActionState      HookKind = "useActionState"
	HookKindUseReducer          HookKind = "useReducer"
	HookKindUseRef              HookKind = "useRef"
	HookKindUseEffect           HookKind = "useEffect"
	HookKindUseLayoutEffect     HookKind = "useLayoutEffect"
	HookKindUseInsertionEffect  HookKind = "useInsertionEffect"
	HookKindUseMemo             HookKind = "useMemo"
	HookKindUseCallback         HookKind = "useCallback"
	HookKindUseTransition       HookKind = "useTransition"
	HookKindUseImperativeHandle HookKind = "useImperativeHandle"
	HookKindUseEffectEvent      HookKind = "useEffectEvent"
	HookKindUseOptimistic       HookKind = "useOptimistic"
	HookKindCustom              HookKind = "Custom"
)

// FunctionSignature is the call signature of a function, for type and
// effect inference. RestParam is "" for null, ReturnValueReason "" and
// CanonicalName "" when absent, KnownIncompatible "" for null or absent.
type FunctionSignature struct {
	PositionalParams  []Effect
	RestParam         Effect
	ReturnType        Type
	ReturnValueKind   ValueKind
	ReturnValueReason ValueReason
	CalleeEffect      Effect
	HookKind          HookKind
	// NoAlias reports that the parameters do not alias each other or the
	// return value.
	NoAlias bool
	// MutableOnlyIfOperandsAreMutable is for methods such as
	// Array.prototype.map that mutate the receiver only through mutable
	// arguments.
	MutableOnlyIfOperandsAreMutable bool
	Impure                          bool
	KnownIncompatible               string
	CanonicalName                   string
	Aliasing                        *AliasingSignature
}

// ObjectShape is the shape of an object or function type: its properties
// and, for a function, its call signature.
type ObjectShape struct {
	Properties   *OrderedMap[Type]
	FunctionType *FunctionSignature
}

// ShapeRegistry maps shape ids to shapes.
type ShapeRegistry = OrderedMap[*ObjectShape]

// ShapeProperty is a property given to AddObject and AddFunction.
type ShapeProperty struct {
	Name string
	Type Type
}

// nextAnonId is ObjectShape.ts's module-level counter of generated shape
// ids. Like typeCounter, it continues for the life of the process.
var nextAnonId atomic.Int64

func createAnonId() string {
	return "<generated_" + strconv.FormatInt(nextAnonId.Add(1)-1, 10) + ">"
}

// AddFunction adds a function that is not a hook to registry, with the
// shape id id ("" for a generated one), and returns its type. aliasing,
// when not nil, is parsed into the signature's Aliasing.
func AddFunction(registry *ShapeRegistry, properties []ShapeProperty, fn FunctionSignature, aliasing *AliasingSignatureConfig, id string, isConstructor bool) *FunctionType {
	shapeId := id
	if shapeId == "" {
		shapeId = createAnonId()
	}
	fn.Aliasing = nil
	if aliasing != nil {
		fn.Aliasing = parseAliasingSignatureConfig(aliasing, "<builtin>", GeneratedSource)
	}
	fn.HookKind = ""
	addShape(registry, shapeId, properties, &fn)
	return &FunctionType{Return: fn.ReturnType, ShapeId: shapeId, IsConstructor: isConstructor}
}

// AddHook adds a hook to registry and returns its type.
func AddHook(registry *ShapeRegistry, fn FunctionSignature, aliasing *AliasingSignatureConfig, id string) *FunctionType {
	shapeId := id
	if shapeId == "" {
		shapeId = createAnonId()
	}
	fn.Aliasing = nil
	if aliasing != nil {
		fn.Aliasing = parseAliasingSignatureConfig(aliasing, "<builtin>", GeneratedSource)
	}
	addShape(registry, shapeId, nil, &fn)
	return &FunctionType{Return: fn.ReturnType, ShapeId: shapeId, IsConstructor: false}
}

// AddObject adds an object to registry and returns its type.
func AddObject(registry *ShapeRegistry, id string, properties []ShapeProperty) *ObjectType {
	shapeId := id
	if shapeId == "" {
		shapeId = createAnonId()
	}
	addShape(registry, shapeId, properties, nil)
	return &ObjectType{ShapeId: shapeId}
}

func addShape(registry *ShapeRegistry, id string, properties []ShapeProperty, functionType *FunctionSignature) *ObjectShape {
	props := NewOrderedMap[Type]()
	for _, p := range properties {
		props.Set(p.Name, p.Type)
	}
	shape := &ObjectShape{Properties: props, FunctionType: functionType}
	Invariant(!registry.Has(id), InvariantOptions{
		Reason: "[ObjectShape] Could not add shape to registry: name " + id + " already exists.",
		Loc:    GeneratedSource,
	})
	registry.Set(id, shape)
	return shape
}

func parseAliasingSignatureConfig(config *AliasingSignatureConfig, moduleName string, loc *SourceLocation) *AliasingSignature {
	lifetimes := NewOrderedMap[*Place]()
	define := func(temp string) *Place {
		Invariant(!lifetimes.Has(temp), InvariantOptions{
			Reason:      "Invalid type configuration for module",
			Description: Str("Expected aliasing signature to have unique names for receiver, params, rest, returns, and temporaries in module '" + moduleName + "'"),
			Loc:         loc,
		})
		place := SignatureArgument(lifetimes.Len())
		lifetimes.Set(temp, place)
		return place
	}
	lookup := func(temp string) *Place {
		place, ok := lifetimes.Get(temp)
		Invariant(ok, InvariantOptions{
			Reason:      "Invalid type configuration for module",
			Description: Str("Expected aliasing signature effects to reference known names from receiver/params/rest/returns/temporaries, but '" + temp + "' is not a known name in '" + moduleName + "'"),
			Loc:         loc,
		})
		return place
	}
	receiver := define(config.Receiver)
	params := make([]*Place, len(config.Params))
	for i, p := range config.Params {
		params[i] = define(p)
	}
	var rest *Place
	if config.Rest != "" {
		rest = define(config.Rest)
	}
	returns := define(config.Returns)
	temporaries := make([]*Place, len(config.Temporaries))
	for i, t := range config.Temporaries {
		temporaries[i] = define(t)
	}
	effects := make([]AliasingEffect, len(config.Effects))
	for i, effect := range config.Effects {
		switch effect.Kind {
		case "ImmutableCapture", "CreateFrom", "Capture", "Alias", "Assign":
			from := lookup(effect.From)
			into := lookup(effect.Into)
			switch effect.Kind {
			case "ImmutableCapture":
				effects[i] = &ImmutableCaptureEffect{From: from, Into: into}
			case "CreateFrom":
				effects[i] = &CreateFromEffect{From: from, Into: into}
			case "Capture":
				effects[i] = &CaptureEffect{From: from, Into: into}
			case "Alias":
				effects[i] = &AliasEffect{From: from, Into: into}
			case "Assign":
				effects[i] = &AssignEffect{From: from, Into: into}
			}
		case "Mutate":
			effects[i] = &MutateEffect{Value: lookup(effect.Value)}
		case "MutateTransitiveConditionally":
			effects[i] = &MutateTransitiveConditionallyEffect{Value: lookup(effect.Value)}
		case "Create":
			effects[i] = &CreateEffect{Into: lookup(effect.Into), Reason: effect.Reason, Value: effect.ValueKind}
		case "Freeze":
			effects[i] = &FreezeEffect{Value: lookup(effect.Value), Reason: effect.Reason}
		case "Impure":
			lookup(effect.Place)
			ThrowTodo(CompilerErrorDetailOptions{Reason: "Support impure effect declarations", Loc: GeneratedSource})
		case "Apply":
			receiver := lookup(effect.Receiver)
			fn := lookup(effect.Function)
			args := make([]Argument, len(effect.Args))
			for j, arg := range effect.Args {
				switch arg.Kind {
				case "":
					args[j] = lookup(arg.Place)
				case "Spread":
					args[j] = &SpreadPattern{Place: lookup(arg.Place)}
				default:
					args[j] = &Hole{}
				}
			}
			into := lookup(effect.Into)
			effects[i] = &ApplyEffect{
				Receiver:        receiver,
				Function:        fn,
				MutatesFunction: effect.MutatesFunction,
				Args:            args,
				Into:            into,
				Loc:             loc,
			}
		default:
			panic("Unexpected effect kind '" + effect.Kind + "'")
		}
	}
	signature := &AliasingSignature{
		Receiver:    receiver.Identifier.Id,
		Params:      make([]IdentifierId, len(params)),
		Returns:     returns.Identifier.Id,
		Temporaries: temporaries,
		Effects:     effects,
	}
	for i, p := range params {
		signature.Params[i] = p.Identifier.Id
	}
	if rest != nil {
		id := rest.Identifier.Id
		signature.Rest = &id
	}
	return signature
}

// SignatureArgument is the place that stands for the id-th name of an
// aliasing signature.
func SignatureArgument(id int) *Place {
	return &Place{
		Effect:   EffectUnknown,
		Loc:      GeneratedSource,
		Reactive: false,
		Identifier: &Identifier{
			DeclarationId: MakeDeclarationId(id),
			Id:            MakeIdentifierId(id),
			Loc:           GeneratedSource,
			MutableRange:  &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)},
			Name:          nil,
			Type:          MakeType(),
		},
	}
}

// The ids of the built-in shapes.
const (
	BuiltInPropsId                  = "BuiltInProps"
	BuiltInArrayId                  = "BuiltInArray"
	BuiltInSetId                    = "BuiltInSet"
	BuiltInMapId                    = "BuiltInMap"
	BuiltInWeakSetId                = "BuiltInWeakSet"
	BuiltInWeakMapId                = "BuiltInWeakMap"
	BuiltInFunctionId               = "BuiltInFunction"
	BuiltInJsxId                    = "BuiltInJsx"
	BuiltInObjectId                 = "BuiltInObject"
	BuiltInUseStateId               = "BuiltInUseState"
	BuiltInSetStateId               = "BuiltInSetState"
	BuiltInUseActionStateId         = "BuiltInUseActionState"
	BuiltInSetActionStateId         = "BuiltInSetActionState"
	BuiltInUseRefId                 = "BuiltInUseRefId"
	BuiltInRefValueId               = "BuiltInRefValue"
	BuiltInMixedReadonlyId          = "BuiltInMixedReadonly"
	BuiltInUseEffectHookId          = "BuiltInUseEffectHook"
	BuiltInUseLayoutEffectHookId    = "BuiltInUseLayoutEffectHook"
	BuiltInUseInsertionEffectHookId = "BuiltInUseInsertionEffectHook"
	BuiltInUseOperatorId            = "BuiltInUseOperator"
	BuiltInUseReducerId             = "BuiltInUseReducer"
	BuiltInDispatchId               = "BuiltInDispatch"
	BuiltInUseContextHookId         = "BuiltInUseContextHook"
	BuiltInUseTransitionId          = "BuiltInUseTransition"
	BuiltInUseOptimisticId          = "BuiltInUseOptimistic"
	BuiltInSetOptimisticId          = "BuiltInSetOptimistic"
	BuiltInStartTransitionId        = "BuiltInStartTransition"
	BuiltInUseEffectEventId         = "BuiltInUseEffectEvent"
	BuiltInEffectEventId            = "BuiltInEffectEventFunction"
	ReanimatedSharedValueId         = "ReanimatedSharedValueId"
)

var (
	// BuiltinShapes is BUILTIN_SHAPES: the shapes of the built-in types.
	BuiltinShapes *ShapeRegistry
	// DefaultMutatingHook and DefaultNonmutatingHook are the types of
	// hooks without a definition, used when hooks may or may not mutate
	// their arguments (enableAssumeHooksFollowRulesOfReact).
	DefaultMutatingHook    *FunctionType
	DefaultNonmutatingHook *FunctionType
)

// primitiveType is ObjectShape.ts's PRIMITIVE_TYPE, a shared object.
var primitiveType = &PrimitiveType{}

func objectType(shapeId string) *ObjectType { return &ObjectType{ShapeId: shapeId} }

// fn adds a function without properties and a generated id.
func fn(registry *ShapeRegistry, signature FunctionSignature) *FunctionType {
	return AddFunction(registry, nil, signature, nil, "", false)
}

func fnAliasing(registry *ShapeRegistry, signature FunctionSignature, aliasing *AliasingSignatureConfig) *FunctionType {
	return AddFunction(registry, nil, signature, aliasing, "", false)
}

func prop(name string, t Type) ShapeProperty { return ShapeProperty{Name: name, Type: t} }

// readPrimitive is the signature of methods that read their arguments and
// return a primitive: positionalParams [], restParam Read, calleeEffect
// Read, returnValueKind Primitive.
func readPrimitive() FunctionSignature {
	return FunctionSignature{
		RestParam:       EffectRead,
		ReturnType:      &PrimitiveType{},
		CalleeEffect:    EffectRead,
		ReturnValueKind: ValueKindPrimitive,
	}
}

// conditionallyMutating is the signature of callback-taking methods such
// as Array.prototype.filter.
func conditionallyMutating(returnType Type, kind ValueKind, mutableOnlyIfOperandsAreMutable bool) FunctionSignature {
	return FunctionSignature{
		RestParam:                       EffectConditionallyMutate,
		ReturnType:                      returnType,
		CalleeEffect:                    EffectConditionallyMutate,
		ReturnValueKind:                 kind,
		NoAlias:                         true,
		MutableOnlyIfOperandsAreMutable: mutableOnlyIfOperandsAreMutable,
	}
}

func setterOf(id string, restParam Effect) ShapeProperty {
	return prop("1", AddFunction(BuiltinShapes, nil, FunctionSignature{
		RestParam:       restParam,
		ReturnType:      primitiveType,
		CalleeEffect:    EffectRead,
		ReturnValueKind: ValueKindPrimitive,
	}, nil, id, false))
}

func capturingIterator() FunctionSignature {
	return FunctionSignature{
		ReturnType:      &PolyType{},
		CalleeEffect:    EffectCapture,
		ReturnValueKind: ValueKindMutable,
	}
}

// initBuiltinShapes builds BUILTIN_SHAPES in the order of ObjectShape.ts,
// so that generated shape ids and type ids are those of upstream.
func initBuiltinShapes() {
	r := NewOrderedMap[*ObjectShape]()
	BuiltinShapes = r

	AddObject(r, BuiltInPropsId, []ShapeProperty{prop("ref", objectType(BuiltInUseRefId))})

	AddObject(r, BuiltInArrayId, []ShapeProperty{
		prop("indexOf", fn(r, readPrimitive())),
		prop("includes", fn(r, readPrimitive())),
		prop("pop", fn(r, FunctionSignature{
			ReturnType: &PolyType{}, CalleeEffect: EffectStore, ReturnValueKind: ValueKindMutable,
		})),
		prop("at", fn(r, FunctionSignature{
			PositionalParams: []Effect{EffectRead}, ReturnType: &PolyType{}, CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		})),
		prop("concat", fn(r, FunctionSignature{
			RestParam: EffectCapture, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		})),
		prop("length", primitiveType),
		prop("push", fnAliasing(r, FunctionSignature{
			RestParam: EffectCapture, ReturnType: primitiveType, CalleeEffect: EffectStore,
			ReturnValueKind: ValueKindPrimitive,
		}, &AliasingSignatureConfig{
			Receiver: "@receiver", Rest: "@rest", Returns: "@returns",
			Effects: []AliasingEffectConfig{
				{Kind: "Mutate", Value: "@receiver"},
				{Kind: "Capture", From: "@rest", Into: "@receiver"},
				{Kind: "Create", Into: "@returns", ValueKind: ValueKindPrimitive, Reason: ValueReasonKnownReturnSignature},
			},
		})),
		prop("slice", fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		})),
		prop("map", fnAliasing(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, true),
			&AliasingSignatureConfig{
				Receiver: "@receiver", Params: []string{"@callback"}, Returns: "@returns",
				Temporaries: []string{"@item", "@callbackReturn", "@thisArg"},
				Effects: []AliasingEffectConfig{
					{Kind: "Create", Into: "@returns", ValueKind: ValueKindMutable, Reason: ValueReasonKnownReturnSignature},
					{Kind: "CreateFrom", From: "@receiver", Into: "@item"},
					{Kind: "Create", Into: "@thisArg", ValueKind: ValueKindPrimitive, Reason: ValueReasonKnownReturnSignature},
					{Kind: "Apply", Receiver: "@thisArg", Args: []ApplyArgConfig{{Place: "@item"}, {Kind: "Hole"}, {Place: "@receiver"}},
						Function: "@callback", Into: "@callbackReturn", MutatesFunction: false},
					{Kind: "Capture", From: "@callbackReturn", Into: "@returns"},
				},
			})),
		prop("flatMap", fn(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, true))),
		prop("filter", fn(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, true))),
		prop("every", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("some", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("find", fn(r, conditionallyMutating(&PolyType{}, ValueKindMutable, true))),
		prop("findIndex", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("join", fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: primitiveType, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindPrimitive,
		})),
	})

	AddObject(r, BuiltInObjectId, []ShapeProperty{
		prop("toString", fn(r, FunctionSignature{
			ReturnType: primitiveType, CalleeEffect: EffectRead, ReturnValueKind: ValueKindPrimitive,
		})),
	})

	storePrimitive := func(positional []Effect) FunctionSignature {
		return FunctionSignature{
			PositionalParams: positional, ReturnType: primitiveType, CalleeEffect: EffectStore,
			ReturnValueKind: ValueKindPrimitive,
		}
	}
	readOnePrimitive := func() FunctionSignature {
		return FunctionSignature{
			PositionalParams: []Effect{EffectRead}, ReturnType: primitiveType, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindPrimitive,
		}
	}
	captureOneReturning := func(shapeId string) FunctionSignature {
		return FunctionSignature{
			PositionalParams: []Effect{EffectCapture}, ReturnType: objectType(shapeId), CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		}
	}
	forEach := func() FunctionSignature {
		return conditionallyMutating(primitiveType, ValueKindPrimitive, true)
	}
	getter := func() FunctionSignature {
		return FunctionSignature{
			PositionalParams: []Effect{EffectRead}, ReturnType: &PolyType{}, CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		}
	}

	AddObject(r, BuiltInSetId, []ShapeProperty{
		prop("add", fnAliasing(r, FunctionSignature{
			PositionalParams: []Effect{EffectCapture}, ReturnType: objectType(BuiltInSetId), CalleeEffect: EffectStore,
			ReturnValueKind: ValueKindMutable,
		}, &AliasingSignatureConfig{
			Receiver: "@receiver", Rest: "@rest", Returns: "@returns",
			Effects: []AliasingEffectConfig{
				{Kind: "Assign", From: "@receiver", Into: "@returns"},
				{Kind: "Mutate", Value: "@receiver"},
				{Kind: "Capture", From: "@rest", Into: "@receiver"},
			},
		})),
		prop("clear", fn(r, storePrimitive(nil))),
		prop("delete", fn(r, storePrimitive([]Effect{EffectRead}))),
		prop("has", fn(r, readOnePrimitive())),
		prop("size", primitiveType),
		prop("difference", fn(r, captureOneReturning(BuiltInSetId))),
		prop("union", fn(r, captureOneReturning(BuiltInSetId))),
		prop("symmetricalDifference", fn(r, captureOneReturning(BuiltInSetId))),
		prop("isSubsetOf", fn(r, readOnePrimitive())),
		prop("isSupersetOf", fn(r, readOnePrimitive())),
		prop("forEach", fn(r, forEach())),
		prop("entries", fn(r, capturingIterator())),
		prop("keys", fn(r, capturingIterator())),
		prop("values", fn(r, capturingIterator())),
	})

	AddObject(r, BuiltInMapId, []ShapeProperty{
		prop("clear", fn(r, storePrimitive(nil))),
		prop("delete", fn(r, storePrimitive([]Effect{EffectRead}))),
		prop("get", fn(r, getter())),
		prop("has", fn(r, readOnePrimitive())),
		prop("set", fn(r, FunctionSignature{
			PositionalParams: []Effect{EffectCapture, EffectCapture}, ReturnType: objectType(BuiltInMapId),
			CalleeEffect: EffectStore, ReturnValueKind: ValueKindMutable,
		})),
		prop("size", primitiveType),
		prop("forEach", fn(r, forEach())),
		prop("entries", fn(r, capturingIterator())),
		prop("keys", fn(r, capturingIterator())),
		prop("values", fn(r, capturingIterator())),
	})

	AddObject(r, BuiltInWeakSetId, []ShapeProperty{
		prop("add", fn(r, FunctionSignature{
			PositionalParams: []Effect{EffectCapture}, ReturnType: objectType(BuiltInWeakSetId),
			CalleeEffect: EffectStore, ReturnValueKind: ValueKindMutable,
		})),
		prop("delete", fn(r, storePrimitive([]Effect{EffectRead}))),
		prop("has", fn(r, readOnePrimitive())),
	})

	AddObject(r, BuiltInWeakMapId, []ShapeProperty{
		prop("delete", fn(r, storePrimitive([]Effect{EffectRead}))),
		prop("get", fn(r, getter())),
		prop("has", fn(r, readOnePrimitive())),
		prop("set", fn(r, FunctionSignature{
			PositionalParams: []Effect{EffectCapture, EffectCapture}, ReturnType: objectType(BuiltInWeakMapId),
			CalleeEffect: EffectStore, ReturnValueKind: ValueKindMutable,
		})),
	})

	AddObject(r, BuiltInUseStateId, []ShapeProperty{
		prop("0", &PolyType{}),
		setterOf(BuiltInSetStateId, EffectFreeze),
	})
	AddObject(r, BuiltInUseTransitionId, []ShapeProperty{
		prop("0", &PrimitiveType{}),
		setterOf(BuiltInStartTransitionId, ""),
	})
	AddObject(r, BuiltInUseOptimisticId, []ShapeProperty{
		prop("0", &PolyType{}),
		setterOf(BuiltInSetOptimisticId, EffectFreeze),
	})
	AddObject(r, BuiltInUseActionStateId, []ShapeProperty{
		prop("0", &PolyType{}),
		setterOf(BuiltInSetActionStateId, EffectFreeze),
	})
	AddObject(r, BuiltInUseReducerId, []ShapeProperty{
		prop("0", &PolyType{}),
		setterOf(BuiltInDispatchId, EffectFreeze),
	})
	AddObject(r, BuiltInUseRefId, []ShapeProperty{prop("current", objectType(BuiltInRefValueId))})
	AddObject(r, BuiltInRefValueId, []ShapeProperty{prop("*", objectType(BuiltInRefValueId))})
	AddObject(r, ReanimatedSharedValueId, nil)

	AddFunction(r, nil, FunctionSignature{
		RestParam: EffectConditionallyMutate, ReturnType: &PolyType{}, CalleeEffect: EffectConditionallyMutate,
		ReturnValueKind: ValueKindMutable,
	}, nil, BuiltInEffectEventId, false)

	AddObject(r, BuiltInMixedReadonlyId, []ShapeProperty{
		prop("toString", fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: primitiveType, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindPrimitive,
		})),
		prop("indexOf", fn(r, readPrimitive())),
		prop("includes", fn(r, readPrimitive())),
		prop("at", fn(r, FunctionSignature{
			PositionalParams: []Effect{EffectRead}, ReturnType: objectType(BuiltInMixedReadonlyId),
			CalleeEffect: EffectCapture, ReturnValueKind: ValueKindFrozen,
		})),
		prop("map", fn(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, false))),
		prop("flatMap", fn(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, false))),
		prop("filter", fn(r, conditionallyMutating(objectType(BuiltInArrayId), ValueKindMutable, false))),
		prop("concat", fn(r, FunctionSignature{
			RestParam: EffectCapture, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		})),
		prop("slice", fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectCapture,
			ReturnValueKind: ValueKindMutable,
		})),
		prop("every", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("some", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("find", fn(r, conditionallyMutating(objectType(BuiltInMixedReadonlyId), ValueKindFrozen, true))),
		prop("findIndex", fn(r, conditionallyMutating(&PrimitiveType{}, ValueKindPrimitive, true))),
		prop("join", fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: primitiveType, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindPrimitive,
		})),
		prop("*", objectType(BuiltInMixedReadonlyId)),
	})

	AddObject(r, BuiltInJsxId, nil)
	AddObject(r, BuiltInFunctionId, nil)

	DefaultMutatingHook = AddHook(r, FunctionSignature{
		RestParam: EffectConditionallyMutate, ReturnType: &PolyType{}, CalleeEffect: EffectRead,
		HookKind: HookKindCustom, ReturnValueKind: ValueKindMutable,
	}, nil, "DefaultMutatingHook")

	DefaultNonmutatingHook = AddHook(r, FunctionSignature{
		RestParam: EffectFreeze, ReturnType: &PolyType{}, CalleeEffect: EffectRead,
		HookKind: HookKindCustom, ReturnValueKind: ValueKindFrozen,
	}, &AliasingSignatureConfig{
		Receiver: "@receiver", Rest: "@rest", Returns: "@returns",
		Effects: []AliasingEffectConfig{
			{Kind: "Freeze", Value: "@rest", Reason: ValueReasonHookCaptured},
			{Kind: "Create", Into: "@returns", ValueKind: ValueKindFrozen, Reason: ValueReasonHookReturn},
			{Kind: "Alias", From: "@rest", Into: "@returns"},
		},
	}, "DefaultNonmutatingHook")
}
