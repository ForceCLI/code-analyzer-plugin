package reactcompiler

// This file is Validation/ValidateContextVariableLValues.ts.

type contextVariableLValueKind string

const (
	contextVariableLValueLocal       contextVariableLValueKind = "local"
	contextVariableLValueContext     contextVariableLValueKind = "context"
	contextVariableLValueDestructure contextVariableLValueKind = "destructure"
)

type contextVariableLValueEntry struct {
	place *Place
	kind  contextVariableLValueKind
}

// ValidateContextVariableLValues checks that every store and load of a
// named variable has the kind of the variable: a context variable is not
// loaded or stored with StoreLocal, LoadLocal or Destructure.
func ValidateContextVariableLValues(fn *HIRFunction) {
	identifierKinds := NewJSMap[IdentifierId, contextVariableLValueEntry]()
	validateContextVariableLValuesImpl(fn, identifierKinds, fn.Env)
}

func validateContextVariableLValuesImpl(fn *HIRFunction, identifierKinds *JSMap[IdentifierId, contextVariableLValueEntry], env *Environment) {
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *DeclareContext:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue.Place, contextVariableLValueContext, env)
			case *StoreContext:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue.Place, contextVariableLValueContext, env)
			case *LoadContext:
				contextVariableLValuesVisit(identifierKinds, value.Place, contextVariableLValueContext, env)
			case *StoreLocal:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue.Place, contextVariableLValueLocal, env)
			case *DeclareLocal:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue.Place, contextVariableLValueLocal, env)
			case *LoadLocal:
				contextVariableLValuesVisit(identifierKinds, value.Place, contextVariableLValueLocal, env)
			case *PostfixUpdate:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue, contextVariableLValueLocal, env)
			case *PrefixUpdate:
				contextVariableLValuesVisit(identifierKinds, value.Lvalue, contextVariableLValueLocal, env)
			case *Destructure:
				for lvalue := range EachPatternOperand(value.Lvalue.Pattern) {
					contextVariableLValuesVisit(identifierKinds, lvalue, contextVariableLValueDestructure, env)
				}
			case *ObjectMethod:
				validateContextVariableLValuesImpl(value.LoweredFunc.Func, identifierKinds, env)
			case *FunctionExpression:
				validateContextVariableLValuesImpl(value.LoweredFunc.Func, identifierKinds, env)
			default:
				for range EachInstructionValueLValue(value) {
					fn.Env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
						Category:    ErrorCategoryTodo,
						Reason:      "ValidateContextVariableLValues: unhandled instruction variant",
						Description: Str("Handle '" + value.ValueKind() + " lvalues"),
					}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: value.GetLoc()}))
				}
			}
		}
	}
}

func contextVariableLValuesVisit(identifiers *JSMap[IdentifierId, contextVariableLValueEntry], place *Place, kind contextVariableLValueKind, env *Environment) {
	if prev, ok := identifiers.Get(place.Identifier.Id); ok {
		wasContext := prev.kind == contextVariableLValueContext
		isContext := kind == contextVariableLValueContext
		if wasContext != isContext {
			if prev.kind == contextVariableLValueDestructure || kind == contextVariableLValueDestructure {
				loc := prev.place.Loc
				if kind == contextVariableLValueDestructure {
					loc = place.Loc
				}
				env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category: ErrorCategoryTodo,
					Reason:   "Support destructuring of context variables",
				}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc}))
				return
			}
			Invariant(false, InvariantOptions{
				Reason:      "Expected all references to a variable to be consistently local or context references",
				Description: Str("Identifier " + PrintPlace(place) + " is referenced as a " + string(kind) + " variable, but was previously referenced as a " + string(prev.kind) + " variable"),
				Message:     Str("this is " + string(prev.kind)),
				Loc:         place.Loc,
			})
		}
	}
	identifiers.Set(place.Identifier.Id, contextVariableLValueEntry{place: place, kind: kind})
}
