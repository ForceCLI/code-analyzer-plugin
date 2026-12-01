package reactcompiler

import "fmt"

// GlobalRegistry maps global names to their types (BuiltInType | PolyType).
type GlobalRegistry = OrderedMap[Type]

var (
	// DefaultShapes is DEFAULT_SHAPES: the built-in shapes and those of the
	// typed globals.
	DefaultShapes *ShapeRegistry
	// DefaultGlobals is DEFAULT_GLOBALS: the types of the globals.
	DefaultGlobals *GlobalRegistry
)

// untypedGlobals are the globals typed Poly until they get shapes.
var untypedGlobals = []string{
	"Object", "Function", "RegExp", "Date", "Error", "TypeError", "RangeError", "ReferenceError",
	"SyntaxError", "URIError", "EvalError", "DataView", "Float32Array", "Float64Array", "Int8Array",
	"Int16Array", "Int32Array", "WeakMap", "Uint8Array", "Uint8ClampedArray", "Uint16Array",
	"Uint32Array", "ArrayBuffer", "JSON", "console", "eval",
}

// initialTypeCounter and initialAnonId are the type and shape id counters
// after the built-in shapes and globals are built, which the tests compare
// with upstream's.
var initialTypeCounter, initialAnonId int64

func init() {
	initBuiltinShapes()
	initDefaultGlobals()
	initialTypeCounter = typeCounter.Load()
	initialAnonId = nextAnonId.Load()
}

// initDefaultGlobals builds DEFAULT_SHAPES and DEFAULT_GLOBALS in the order
// of Globals.ts.
func initDefaultGlobals() {
	r := BuiltinShapes.Clone()
	DefaultShapes = r

	readPrimitiveGlobal := func() *FunctionType { return fn(r, readPrimitive()) }
	objectEntries := func(effect AliasingEffectConfig, positional Effect) *FunctionType {
		return fnAliasing(r, FunctionSignature{
			PositionalParams: []Effect{positional}, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindMutable,
		}, &AliasingSignatureConfig{
			Receiver: "@receiver", Params: []string{"@object"}, Returns: "@returns",
			Effects: []AliasingEffectConfig{
				{Kind: "Create", Into: "@returns", Reason: ValueReasonKnownReturnSignature, ValueKind: ValueKindMutable},
				effect,
			},
		})
	}
	impureNow := func(canonicalName string) *FunctionType {
		return fn(r, FunctionSignature{
			RestParam: EffectRead, ReturnType: &PolyType{}, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindMutable, Impure: true, CanonicalName: canonicalName,
		})
	}
	constructor := func(shapeId string) *FunctionType {
		return AddFunction(r, nil, FunctionSignature{
			PositionalParams: []Effect{EffectConditionallyMutateIterator}, ReturnType: objectType(shapeId),
			CalleeEffect: EffectRead, ReturnValueKind: ValueKindMutable,
		}, nil, "", true)
	}

	typedGlobals := []ShapeProperty{
		prop("Object", AddObject(r, "Object", []ShapeProperty{
			prop("keys", fn(r, FunctionSignature{
				PositionalParams: []Effect{EffectRead}, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectRead,
				ReturnValueKind: ValueKindMutable,
			})),
			prop("fromEntries", fn(r, FunctionSignature{
				PositionalParams: []Effect{EffectConditionallyMutate}, ReturnType: objectType(BuiltInObjectId),
				CalleeEffect: EffectRead, ReturnValueKind: ValueKindMutable,
			})),
			prop("entries", objectEntries(AliasingEffectConfig{Kind: "Capture", From: "@object", Into: "@returns"}, EffectCapture)),
			// Upstream defines "keys" twice; the Map keeps the first
			// position and the second value.
			prop("keys", objectEntries(AliasingEffectConfig{Kind: "ImmutableCapture", From: "@object", Into: "@returns"}, EffectRead)),
			prop("values", objectEntries(AliasingEffectConfig{Kind: "Capture", From: "@object", Into: "@returns"}, EffectCapture)),
		})),
		prop("Array", AddObject(r, "Array", []ShapeProperty{
			prop("isArray", fn(r, FunctionSignature{
				PositionalParams: []Effect{EffectRead}, ReturnType: &PrimitiveType{}, CalleeEffect: EffectRead,
				ReturnValueKind: ValueKindPrimitive,
			})),
			prop("from", fn(r, FunctionSignature{
				PositionalParams: []Effect{EffectConditionallyMutateIterator, EffectConditionallyMutate, EffectConditionallyMutate},
				RestParam:        EffectRead, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectRead,
				ReturnValueKind: ValueKindMutable,
			})),
			prop("of", fn(r, FunctionSignature{
				RestParam: EffectRead, ReturnType: objectType(BuiltInArrayId), CalleeEffect: EffectRead,
				ReturnValueKind: ValueKindMutable,
			})),
		})),
		prop("performance", AddObject(r, "performance", []ShapeProperty{
			prop("now", impureNow("performance.now")),
		})),
		prop("Date", AddObject(r, "Date", []ShapeProperty{
			prop("now", impureNow("Date.now")),
		})),
		prop("Math", AddObject(r, "Math", []ShapeProperty{
			prop("PI", &PrimitiveType{}),
			prop("max", readPrimitiveGlobal()),
			prop("min", readPrimitiveGlobal()),
			prop("trunc", readPrimitiveGlobal()),
			prop("ceil", readPrimitiveGlobal()),
			prop("floor", readPrimitiveGlobal()),
			prop("pow", readPrimitiveGlobal()),
			prop("random", impureNow("Math.random")),
		})),
		prop("Infinity", &PrimitiveType{}),
		prop("NaN", &PrimitiveType{}),
		prop("console", AddObject(r, "console", []ShapeProperty{
			prop("error", readPrimitiveGlobal()),
			prop("info", readPrimitiveGlobal()),
			prop("log", readPrimitiveGlobal()),
			prop("table", readPrimitiveGlobal()),
			prop("trace", readPrimitiveGlobal()),
			prop("warn", readPrimitiveGlobal()),
		})),
		prop("Boolean", readPrimitiveGlobal()),
		prop("Number", readPrimitiveGlobal()),
		prop("String", readPrimitiveGlobal()),
		prop("parseInt", readPrimitiveGlobal()),
		prop("parseFloat", readPrimitiveGlobal()),
		prop("isNaN", readPrimitiveGlobal()),
		prop("isFinite", readPrimitiveGlobal()),
		prop("encodeURI", readPrimitiveGlobal()),
		prop("encodeURIComponent", readPrimitiveGlobal()),
		prop("decodeURI", readPrimitiveGlobal()),
		prop("decodeURIComponent", readPrimitiveGlobal()),
		prop("Map", constructor(BuiltInMapId)),
		prop("Set", constructor(BuiltInSetId)),
		prop("WeakMap", constructor(BuiltInWeakMapId)),
		prop("WeakSet", constructor(BuiltInWeakSetId)),
	}

	frozenHook := func(hookKind HookKind, returnType Type, restParam Effect, reason ValueReason, id string) *FunctionType {
		return AddHook(r, FunctionSignature{
			RestParam: restParam, ReturnType: returnType, CalleeEffect: EffectRead, HookKind: hookKind,
			ReturnValueKind: ValueKindFrozen, ReturnValueReason: reason,
		}, nil, id)
	}
	reactAPIs := []ShapeProperty{
		prop("useContext", frozenHook(HookKindUseContext, &PolyType{}, EffectRead, ValueReasonContext, BuiltInUseContextHookId)),
		prop("useState", frozenHook(HookKindUseState, objectType(BuiltInUseStateId), EffectFreeze, ValueReasonState, "")),
		prop("useActionState", frozenHook(HookKindUseActionState, objectType(BuiltInUseActionStateId), EffectFreeze, ValueReasonState, "")),
		prop("useReducer", frozenHook(HookKindUseReducer, objectType(BuiltInUseReducerId), EffectFreeze, ValueReasonReducerState, "")),
		prop("useRef", AddHook(r, FunctionSignature{
			RestParam: EffectCapture, ReturnType: objectType(BuiltInUseRefId), CalleeEffect: EffectRead,
			HookKind: HookKindUseRef, ReturnValueKind: ValueKindMutable,
		}, nil, "")),
		prop("useImperativeHandle", frozenHook(HookKindUseImperativeHandle, &PrimitiveType{}, EffectFreeze, "", "")),
		prop("useMemo", frozenHook(HookKindUseMemo, &PolyType{}, EffectFreeze, "", "")),
		prop("useCallback", frozenHook(HookKindUseCallback, &PolyType{}, EffectFreeze, "", "")),
		prop("useEffect", AddHook(r, FunctionSignature{
			RestParam: EffectFreeze, ReturnType: &PrimitiveType{}, CalleeEffect: EffectRead,
			HookKind: HookKindUseEffect, ReturnValueKind: ValueKindFrozen,
		}, &AliasingSignatureConfig{
			Receiver: "@receiver", Rest: "@rest", Returns: "@returns", Temporaries: []string{"@effect"},
			Effects: []AliasingEffectConfig{
				{Kind: "Freeze", Value: "@rest", Reason: ValueReasonEffect},
				{Kind: "Create", Into: "@effect", ValueKind: ValueKindFrozen, Reason: ValueReasonKnownReturnSignature},
				{Kind: "Capture", From: "@rest", Into: "@effect"},
				{Kind: "Create", Into: "@returns", ValueKind: ValueKindPrimitive, Reason: ValueReasonKnownReturnSignature},
			},
		}, BuiltInUseEffectHookId)),
		prop("useLayoutEffect", frozenHook(HookKindUseLayoutEffect, &PolyType{}, EffectFreeze, "", BuiltInUseLayoutEffectHookId)),
		prop("useInsertionEffect", frozenHook(HookKindUseInsertionEffect, &PolyType{}, EffectFreeze, "", BuiltInUseInsertionEffectHookId)),
		prop("useTransition", frozenHook(HookKindUseTransition, objectType(BuiltInUseTransitionId), "", "", "")),
		prop("useOptimistic", frozenHook(HookKindUseOptimistic, objectType(BuiltInUseOptimisticId), EffectFreeze, ValueReasonState, "")),
		prop("use", AddFunction(r, nil, FunctionSignature{
			RestParam: EffectFreeze, ReturnType: &PolyType{}, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindFrozen,
		}, nil, BuiltInUseOperatorId, false)),
		prop("useEffectEvent", frozenHook(HookKindUseEffectEvent,
			&FunctionType{Return: &PolyType{}, ShapeId: BuiltInEffectEventId, IsConstructor: false},
			EffectFreeze, "", BuiltInUseEffectEventId)),
	}

	freezing := func(restParam Effect, returnType Type, kind ValueKind) FunctionSignature {
		return FunctionSignature{RestParam: restParam, ReturnType: returnType, CalleeEffect: EffectRead, ReturnValueKind: kind}
	}
	reactProperties := append(append([]ShapeProperty(nil), reactAPIs...),
		prop("createElement", fn(r, freezing(EffectFreeze, &PolyType{}, ValueKindFrozen))),
		prop("cloneElement", fn(r, freezing(EffectFreeze, &PolyType{}, ValueKindFrozen))),
		prop("createRef", fn(r, freezing(EffectCapture, objectType(BuiltInUseRefId), ValueKindMutable))),
	)
	typedGlobals = append(typedGlobals,
		prop("React", AddObject(r, "", reactProperties)),
		prop("_jsx", fn(r, freezing(EffectFreeze, &PolyType{}, ValueKindFrozen))),
	)

	g := NewOrderedMap[Type]()
	DefaultGlobals = g
	for _, p := range reactAPIs {
		g.Set(p.Name, p.Type)
	}
	for _, name := range untypedGlobals {
		g.Set(name, &PolyType{})
	}
	for _, p := range typedGlobals {
		g.Set(p.Name, p.Type)
	}
	g.Set("globalThis", AddObject(r, "globalThis", typedGlobals))
	g.Set("global", AddObject(r, "global", typedGlobals))
}

// InstallTypeConfig adds the shapes of a module's type configuration to
// shapes and returns the module's type. It panics with a Config error when
// an object property's name says hook and its type does not, or the
// reverse.
func InstallTypeConfig(globals *GlobalRegistry, shapes *ShapeRegistry, config TypeConfig, moduleName string, loc *SourceLocation) Type {
	switch c := config.(type) {
	case *TypeReferenceConfig:
		switch c.Name {
		case "Array":
			return objectType(BuiltInArrayId)
		case "MixedReadonly":
			return objectType(BuiltInMixedReadonlyId)
		case "Primitive":
			return &PrimitiveType{}
		case "Ref":
			return objectType(BuiltInUseRefId)
		case "Any":
			return &PolyType{}
		}
		panic(fmt.Errorf("Unexpected type '%s'", c.Name))
	case *FunctionTypeConfig:
		var aliasing *AliasingSignatureConfig
		if c.Aliasing != nil {
			aliasing = c.Aliasing
		}
		return AddFunction(shapes, nil, FunctionSignature{
			PositionalParams:                c.PositionalParams,
			RestParam:                       c.RestParam,
			CalleeEffect:                    c.CalleeEffect,
			ReturnType:                      InstallTypeConfig(globals, shapes, c.ReturnType, moduleName, loc),
			ReturnValueKind:                 c.ReturnValueKind,
			NoAlias:                         c.NoAlias,
			MutableOnlyIfOperandsAreMutable: c.MutableOnlyIfOperandsAreMutable,
			KnownIncompatible:               c.KnownIncompatible,
		}, aliasing, "", false)
	case *HookTypeConfig:
		positionalParams := c.PositionalParams
		if positionalParams == nil {
			positionalParams = []Effect{}
		}
		restParam := c.RestParam
		if restParam == "" {
			restParam = EffectFreeze
		}
		returnValueKind := c.ReturnValueKind
		if returnValueKind == "" {
			returnValueKind = ValueKindFrozen
		}
		return AddHook(shapes, FunctionSignature{
			HookKind:          HookKindCustom,
			PositionalParams:  positionalParams,
			RestParam:         restParam,
			CalleeEffect:      EffectRead,
			ReturnType:        InstallTypeConfig(globals, shapes, c.ReturnType, moduleName, loc),
			ReturnValueKind:   returnValueKind,
			NoAlias:           c.NoAlias,
			KnownIncompatible: c.KnownIncompatible,
		}, c.Aliasing, "")
	case *ObjectTypeConfig:
		properties := make([]ShapeProperty, 0, len(c.Properties))
		for _, p := range c.Properties {
			t := InstallTypeConfig(globals, shapes, p.Type, moduleName, loc)
			expectHook := IsHookName(p.Name)
			isHook := false
			if f, ok := t.(*FunctionType); ok && f.ShapeId != "" {
				// Upstream tests functionType?.functionType?.hookKind !==
				// null, which is also true for a shape without a
				// signature; a function's shape always has one.
				shape, found := shapes.Get(f.ShapeId)
				if !found || shape.FunctionType == nil || shape.FunctionType.HookKind != "" {
					isHook = true
				}
			}
			if expectHook != isHook {
				expectation := "not to be a hook"
				if expectHook {
					expectation = "to be a hook"
				}
				ThrowInvalidConfig(CompilerErrorDetailOptions{
					Reason:      "Invalid type configuration for module",
					Description: Str("Expected type for object property '" + p.Name + "' from module '" + moduleName + "' " + expectation + " based on the property name"),
					Loc:         loc,
				})
			}
			properties = append(properties, ShapeProperty{Name: p.Name, Type: t})
		}
		return AddObject(shapes, "", properties)
	}
	panic(fmt.Errorf("Unexpected type kind '%s'", config.TypeConfigKind()))
}

// GetReanimatedModuleType adds the shapes of react-native-reanimated's
// API to registry and returns the module's type.
func GetReanimatedModuleType(registry *ShapeRegistry) *ObjectType {
	var reanimatedType []ShapeProperty
	for _, hook := range []string{"useFrameCallback", "useAnimatedStyle", "useAnimatedProps",
		"useAnimatedScrollHandler", "useAnimatedReaction", "useWorkletCallback"} {
		reanimatedType = append(reanimatedType, prop(hook, AddHook(registry, FunctionSignature{
			RestParam: EffectFreeze, ReturnType: &PolyType{}, ReturnValueKind: ValueKindFrozen, NoAlias: true,
			CalleeEffect: EffectRead, HookKind: HookKindCustom,
		}, nil, "")))
	}
	for _, hook := range []string{"useSharedValue", "useDerivedValue"} {
		reanimatedType = append(reanimatedType, prop(hook, AddHook(registry, FunctionSignature{
			RestParam: EffectFreeze, ReturnType: objectType(ReanimatedSharedValueId), ReturnValueKind: ValueKindMutable,
			NoAlias: true, CalleeEffect: EffectRead, HookKind: HookKindCustom,
		}, nil, "")))
	}
	for _, f := range []string{"withTiming", "withSpring", "createAnimatedPropAdapter", "withDecay",
		"withRepeat", "runOnUI", "executeOnUIRuntimeSync"} {
		reanimatedType = append(reanimatedType, prop(f, AddFunction(registry, nil, FunctionSignature{
			RestParam: EffectRead, ReturnType: &PolyType{}, CalleeEffect: EffectRead,
			ReturnValueKind: ValueKindMutable, NoAlias: true,
		}, nil, "", false)))
	}
	return AddObject(registry, "", reanimatedType)
}
