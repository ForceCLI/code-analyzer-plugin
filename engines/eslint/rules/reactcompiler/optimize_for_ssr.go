package reactcompiler

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Optimization/OptimizeForSSR.ts, which runs when the
// outputMode option is "ssr".

// OptimizeForSSR rewrites a function for server rendering, where state is
// never set during the first render: it inlines the initial value of a
// useState or useReducer whose result is only destructured, drops effects,
// replaces function expressions that set state or start a transition with
// undefined, and removes event handler and ref props of built-in JSX
// elements.
func OptimizeForSSR(fn *HIRFunction) {
	inlinedState := map[IdentifierId]InstructionValue{}
	for _, block := range fn.Body.Blocks.Values() {
		for _, instr := range block.Instructions {
			value := instr.Value
			switch v := value.(type) {
			case *Destructure:
				if _, ok := inlinedState[v.Value.Identifier.Id]; ok && isInlinedStatePattern(v.Lvalue.Pattern) {
					continue
				}
			case *CallExpression, *MethodCall:
				var callee *Place
				var args []Argument
				var loc *SourceLocation
				if call, ok := v.(*CallExpression); ok {
					callee, args, loc = call.Callee, call.Args, call.Loc
				} else {
					method := v.(*MethodCall)
					callee, args, loc = method.Property, method.Args, method.Loc
				}
				switch GetHookKind(fn.Env, callee.Identifier) {
				case HookKindUseReducer:
					if len(args) == 2 && isIdentifierArgument(args[1]) {
						arg := args[1].(*Place)
						inlinedState[instr.Lvalue.Identifier.Id] = &LoadLocal{Place: arg, Loc: arg.Loc}
					} else if len(args) == 3 && isIdentifierArgument(args[1]) && isIdentifierArgument(args[2]) {
						arg := args[1].(*Place)
						initializer := args[2].(*Place)
						inlinedState[instr.Lvalue.Identifier.Id] = &CallExpression{Callee: initializer, Args: []Argument{arg}, Loc: loc}
					}
				case HookKindUseState:
					if len(args) == 1 && isIdentifierArgument(args[0]) {
						arg := args[0].(*Place)
						if IsPrimitiveType(arg.Identifier) || IsPlainObjectType(arg.Identifier) || IsArrayType(arg.Identifier) {
							inlinedState[instr.Lvalue.Identifier.Id] = &LoadLocal{Place: arg, Loc: arg.Loc}
						}
					}
				}
			}
			// A use of the result of useState or useReducer other than
			// destructuring prevents inlining.
			if len(inlinedState) != 0 {
				for operand := range EachInstructionValueOperand(value) {
					delete(inlinedState, operand.Identifier.Id)
				}
			}
		}
		if len(inlinedState) != 0 {
			for operand := range EachTerminalOperand(block.Terminal) {
				delete(inlinedState, operand.Identifier.Id)
			}
		}
	}
	for _, block := range fn.Body.Blocks.Values() {
		for _, instr := range block.Instructions {
			switch v := instr.Value.(type) {
			case *FunctionExpression:
				if hasKnownNonRenderCall(v.LoweredFunc.Func) {
					instr.Value = &Primitive{Value: babel.Undefined, Loc: v.Loc}
				}
			case *JsxExpression:
				if tag, ok := v.Tag.(*BuiltinTag); ok && !strings.Contains(tag.Name, "-") {
					RetainWhere(&v.Props, func(prop *JsxAttribute, _ int) bool {
						return prop.Kind == "JsxSpreadAttribute" || !isKnownEventHandler(tag.Name, prop.Name) && prop.Name != "ref"
					})
				}
			case *Destructure:
				if _, ok := inlinedState[v.Value.Identifier.Id]; ok {
					Invariant(isInlinedStatePattern(v.Lvalue.Pattern), InvariantOptions{
						Reason:  "Expected a valid destructuring pattern for inlined state",
						Message: Str("Expected a valid destructuring pattern"),
						Loc:     v.Loc,
					})
					instr.Value = &StoreLocal{
						Loc:    v.Loc,
						Lvalue: LValue{Kind: v.Lvalue.Kind, Place: v.Lvalue.Pattern.(*ArrayPattern).Items[0].(*Place)},
						Value:  v.Value,
					}
				}
			case *CallExpression, *MethodCall:
				var callee *Place
				var args []Argument
				var loc *SourceLocation
				if call, ok := v.(*CallExpression); ok {
					callee, args, loc = call.Callee, call.Args, call.Loc
				} else {
					method := v.(*MethodCall)
					callee, args, loc = method.Property, method.Args, method.Loc
				}
				switch GetHookKind(fn.Env, callee.Identifier) {
				case HookKindUseEffectEvent:
					if len(args) == 1 && isIdentifierArgument(args[0]) {
						instr.Value = &LoadLocal{Place: args[0].(*Place), Loc: loc}
					}
				case HookKindUseEffect, HookKindUseLayoutEffect, HookKindUseInsertionEffect:
					instr.Value = &Primitive{Value: babel.Undefined, Loc: loc}
				case HookKindUseReducer, HookKindUseState:
					if replace, ok := inlinedState[instr.Lvalue.Identifier.Id]; ok && replace != nil {
						instr.Value = replace
					}
				}
			}
		}
	}
}

// isInlinedStatePattern reports whether a destructuring pattern is
// [state, ...] with an identifier first.
func isInlinedStatePattern(pattern Pattern) bool {
	array, ok := pattern.(*ArrayPattern)
	return ok && len(array.Items) >= 1 && isIdentifierArgument(array.Items[0])
}

func isIdentifierArgument(arg Argument) bool {
	_, ok := arg.(*Place)
	return ok
}

func hasKnownNonRenderCall(fn *HIRFunction) bool {
	for _, block := range fn.Body.Blocks.Values() {
		for _, instr := range block.Instructions {
			if call, ok := instr.Value.(*CallExpression); ok &&
				(IsSetStateType(call.Callee.Identifier) || IsStartTransitionType(call.Callee.Identifier)) {
				return true
			}
		}
	}
	return false
}

var eventHandlerPattern = regexp.MustCompile(`^on[A-Z]`)

func isKnownEventHandler(_ string, prop string) bool {
	return eventHandlerPattern.MatchString(prop)
}
