package reactcompiler

// This file is Validation/ValidateHooksUsage.ts.

// hooksUsageKind is the kind of value that a place may hold during the
// abstract interpretation of ValidateHooksUsage. Earlier kinds take
// precedence over later ones in hooksUsageJoinKinds.
type hooksUsageKind string

const (
	// A potential or known hook that was already used in an invalid way.
	hooksUsageError hooksUsageKind = "Error"
	// A known hook: a global whose type is a hook, or a property or
	// destructured value of a known hook or of a global with a hook name.
	hooksUsageKnownHook hooksUsageKind = "KnownHook"
	// A potential hook: an lvalue with a hook name (other than of
	// LoadGlobal), or a property of a potential hook or with a hook name.
	hooksUsagePotentialHook hooksUsageKind = "PotentialHook"
	// A global whose type is not a hook.
	hooksUsageGlobal hooksUsageKind = "Global"
	// Any other value.
	hooksUsageLocal hooksUsageKind = "Local"
)

func hooksUsageJoinKinds(a, b hooksUsageKind) hooksUsageKind {
	switch {
	case a == hooksUsageError || b == hooksUsageError:
		return hooksUsageError
	case a == hooksUsageKnownHook || b == hooksUsageKnownHook:
		return hooksUsageKnownHook
	case a == hooksUsagePotentialHook || b == hooksUsagePotentialHook:
		return hooksUsagePotentialHook
	case a == hooksUsageGlobal || b == hooksUsageGlobal:
		return hooksUsageGlobal
	}
	return hooksUsageLocal
}

const (
	hooksUsageConditionalReason = "Hooks must always be called in a consistent order, and may not be called conditionally. See the Rules of Hooks (https://react.dev/warnings/invalid-hook-call-warning)"
	hooksUsageInvalidReason     = "Hooks may not be referenced as normal values, they must be called. See https://react.dev/reference/rules/react-calls-components-and-hooks#never-pass-around-hooks-as-regular-values"
	hooksUsageDynamicReason     = "Hooks must be the same function on every render, but this value may change over time to a different function. See https://react.dev/reference/rules/react-calls-components-and-hooks#dont-dynamically-use-hooks"
	hooksUsageNestedReason      = "Hooks must be called at the top level in the body of a function component or custom hook, and may not be called within function expressions. See the Rules of Hooks (https://react.dev/warnings/invalid-hook-call-warning)"
)

// ValidateHooksUsage checks that fn follows the Rules of Hooks: known
// hooks are only called, and unconditionally; potential hooks may be used
// as values but not called conditionally; hooks are not called inside
// function expressions.
//
// Errors are keyed by the identity of the place's location, as upstream's
// Map<t.SourceLocation, ...> is, so places lowered from the same Babel node
// share an entry.
func ValidateHooksUsage(fn *HIRFunction) {
	unconditionalBlocks := ComputeUnconditionalBlocks(fn)
	errorsByPlace := NewJSMap[any, *CompilerErrorDetail]()

	trackError := func(loc *SourceLocation, detail *CompilerErrorDetail) {
		if loc.IsGenerated() {
			fn.Env.RecordError(detail)
		} else {
			errorsByPlace.Set(loc.Identity(), detail)
		}
	}
	previousError := func(place *Place) (*CompilerErrorDetail, bool) {
		if place.Loc.IsGenerated() {
			return nil, false
		}
		return errorsByPlace.Get(place.Loc.Identity())
	}
	hookError := func(reason string, loc *SourceLocation) *CompilerErrorDetail {
		return NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Category: ErrorCategoryHooks,
			Reason:   reason,
			Loc:      loc,
		})
	}

	valueKinds := NewJSMap[IdentifierId, hooksUsageKind]()
	setKind := func(place *Place, kind hooksUsageKind) {
		valueKinds.Set(place.Identifier.Id, kind)
	}
	getKindForPlace := func(place *Place) hooksUsageKind {
		knownKind, ok := valueKinds.Get(place.Identifier.Id)
		if !ok {
			knownKind = hooksUsageLocal
		}
		if place.Identifier.Name != nil && IsHookName(place.Identifier.Name.Value) {
			return hooksUsageJoinKinds(knownKind, hooksUsagePotentialHook)
		}
		return knownKind
	}

	recordConditionalHookError := func(place *Place) {
		// Once a hook has a conditional call error, no further errors are
		// reported for it.
		setKind(place, hooksUsageError)
		// An earlier "may not be referenced as normal values" error for
		// the same place (as with optional calls) is replaced.
		previous, ok := previousError(place)
		if !ok || previous.Reason() != hooksUsageConditionalReason {
			trackError(place.Loc, hookError(hooksUsageConditionalReason, place.Loc))
		}
	}
	recordInvalidHookUsageError := func(place *Place) {
		if _, ok := previousError(place); !ok {
			trackError(place.Loc, hookError(hooksUsageInvalidReason, place.Loc))
		}
	}
	recordDynamicHookUsageError := func(place *Place) {
		if _, ok := previousError(place); !ok {
			trackError(place.Loc, hookError(hooksUsageDynamicReason, place.Loc))
		}
	}
	visitPlace := func(place *Place) {
		if kind, ok := valueKinds.Get(place.Identifier.Id); ok && kind == hooksUsageKnownHook {
			recordInvalidHookUsageError(place)
		}
	}

	for _, param := range fn.Params {
		var place *Place
		switch p := param.(type) {
		case *Place:
			place = p
		case *SpreadPattern:
			place = p.Place
		}
		setKind(place, getKindForPlace(place))
	}

	for _, block := range fn.Body.Blocks.All() {
		for phi := range block.Phis.All() {
			kind := hooksUsageLocal
			if phi.Place.Identifier.Name != nil && IsHookName(phi.Place.Identifier.Name.Value) {
				kind = hooksUsagePotentialHook
			}
			for _, operand := range phi.Operands.All() {
				// Operands whose value is not known yet (only in loops) are
				// skipped, as upstream does.
				if operandKind, ok := valueKinds.Get(operand.Identifier.Id); ok {
					kind = hooksUsageJoinKinds(kind, operandKind)
				}
			}
			valueKinds.Set(phi.Place.Identifier.Id, kind)
		}
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				if GetHookKind(fn.Env, instr.Lvalue.Identifier) != "" {
					setKind(instr.Lvalue, hooksUsageKnownHook)
				} else {
					setKind(instr.Lvalue, hooksUsageGlobal)
				}
			case *LoadContext:
				visitPlace(value.Place)
				setKind(instr.Lvalue, getKindForPlace(value.Place))
			case *LoadLocal:
				visitPlace(value.Place)
				setKind(instr.Lvalue, getKindForPlace(value.Place))
			case *StoreLocal:
				visitPlace(value.Value)
				kind := hooksUsageJoinKinds(getKindForPlace(value.Value), getKindForPlace(value.Lvalue.Place))
				setKind(value.Lvalue.Place, kind)
				setKind(instr.Lvalue, kind)
			case *StoreContext:
				visitPlace(value.Value)
				kind := hooksUsageJoinKinds(getKindForPlace(value.Value), getKindForPlace(value.Lvalue.Place))
				setKind(value.Lvalue.Place, kind)
				setKind(instr.Lvalue, kind)
			case *ComputedLoad:
				visitPlace(value.Object)
				kind := getKindForPlace(value.Object)
				setKind(instr.Lvalue, hooksUsageJoinKinds(getKindForPlace(instr.Lvalue), kind))
			case *PropertyLoad:
				objectKind := getKindForPlace(value.Object)
				isHookProperty := !value.Property.IsNumber && IsHookName(value.Property.String)
				var kind hooksUsageKind
				switch objectKind {
				case hooksUsageError:
					kind = hooksUsageError
				case hooksUsageKnownHook:
					kind = hooksUsageLocal
					if isHookProperty {
						kind = hooksUsageKnownHook
					}
				case hooksUsagePotentialHook:
					kind = hooksUsagePotentialHook
				case hooksUsageGlobal:
					kind = hooksUsageGlobal
					if isHookProperty {
						kind = hooksUsageKnownHook
					}
				case hooksUsageLocal:
					kind = hooksUsageLocal
					if isHookProperty {
						kind = hooksUsagePotentialHook
					}
				default:
					panic("Unexpected kind `" + string(objectKind) + "`")
				}
				setKind(instr.Lvalue, kind)
			case *CallExpression:
				calleeKind := getKindForPlace(value.Callee)
				isHookCallee := calleeKind == hooksUsageKnownHook || calleeKind == hooksUsagePotentialHook
				if isHookCallee && !unconditionalBlocks.Has(block.Id) {
					recordConditionalHookError(value.Callee)
				} else if calleeKind == hooksUsagePotentialHook {
					recordDynamicHookUsageError(value.Callee)
				}
				// The callee was validated above.
				for operand := range EachInstructionOperand(instr) {
					if operand == value.Callee {
						continue
					}
					visitPlace(operand)
				}
			case *MethodCall:
				calleeKind := getKindForPlace(value.Property)
				isHookCallee := calleeKind == hooksUsageKnownHook || calleeKind == hooksUsagePotentialHook
				if isHookCallee && !unconditionalBlocks.Has(block.Id) {
					recordConditionalHookError(value.Property)
				} else if calleeKind == hooksUsagePotentialHook {
					recordDynamicHookUsageError(value.Property)
				}
				// The property was validated above.
				for operand := range EachInstructionOperand(instr) {
					if operand == value.Property {
						continue
					}
					visitPlace(operand)
				}
			case *Destructure:
				visitPlace(value.Value)
				objectKind := getKindForPlace(value.Value)
				for lvalue := range EachInstructionLValue(instr) {
					isHookProperty := lvalue.Identifier.Name != nil && IsHookName(lvalue.Identifier.Name.Value)
					var kind hooksUsageKind
					switch objectKind {
					case hooksUsageError:
						kind = hooksUsageError
					case hooksUsageKnownHook:
						kind = hooksUsageKnownHook
					case hooksUsagePotentialHook:
						kind = hooksUsagePotentialHook
					case hooksUsageGlobal:
						kind = hooksUsageGlobal
						if isHookProperty {
							kind = hooksUsageKnownHook
						}
					case hooksUsageLocal:
						kind = hooksUsageLocal
						if isHookProperty {
							kind = hooksUsagePotentialHook
						}
					default:
						panic("Unexpected kind `" + string(objectKind) + "`")
					}
					setKind(lvalue, kind)
				}
			case *ObjectMethod:
				hooksUsageVisitFunctionExpression(fn.Env, value.LoweredFunc.Func)
			case *FunctionExpression:
				hooksUsageVisitFunctionExpression(fn.Env, value.LoweredFunc.Func)
			default:
				// Check the uses of the operands, but do not carry their
				// kinds into the lvalues: `let x = identity(y)` does not
				// make x a potential hook when y is one.
				for operand := range EachInstructionOperand(instr) {
					visitPlace(operand)
				}
				for lvalue := range EachInstructionLValue(instr) {
					setKind(lvalue, getKindForPlace(lvalue))
				}
			}
		}
		for operand := range EachTerminalOperand(block.Terminal) {
			visitPlace(operand)
		}
	}

	for _, detail := range errorsByPlace.All() {
		fn.Env.RecordError(detail)
	}
}

func hooksUsageVisitFunctionExpression(env *Environment, fn *HIRFunction) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			var callee *Place
			switch value := instr.Value.(type) {
			case *ObjectMethod:
				hooksUsageVisitFunctionExpression(env, value.LoweredFunc.Func)
			case *FunctionExpression:
				hooksUsageVisitFunctionExpression(env, value.LoweredFunc.Func)
			case *CallExpression:
				callee = value.Callee
			case *MethodCall:
				callee = value.Property
			}
			if callee == nil {
				continue
			}
			hookKind := GetHookKind(fn.Env, callee.Identifier)
			if hookKind == "" {
				continue
			}
			name := string(hookKind)
			if hookKind == HookKindCustom {
				name = "hook"
			}
			env.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Category:    ErrorCategoryHooks,
				Reason:      hooksUsageNestedReason,
				Loc:         callee.Loc,
				Description: Str("Cannot call " + name + " within a function expression"),
			}))
		}
	}
}
