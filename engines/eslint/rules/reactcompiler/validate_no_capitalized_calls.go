package reactcompiler

import (
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// This file is Validation/ValidateNoCapitalizedCalls.ts.

const noCapitalizedCallsReason = "Capitalized functions are reserved for components, which must be invoked with JSX. If this is a component, render it with JSX. Otherwise, ensure that it has no hook calls and rename it to begin with a lowercase letter. Alternatively, if you know for a fact that this function is not a component, you can allowlist it via the compiler config"

// ValidateNoCapitalizedCalls records an error for each call of a global
// whose name starts with a capital letter (other than names in capitals
// only and the allowed names: the default globals and the names of the
// validateNoCapitalizedCalls option), and for each method call of a
// property whose name starts with a capital letter.
func ValidateNoCapitalizedCalls(fn *HIRFunction) {
	allowList := NewJSSet[string](DefaultGlobals.Keys()...)
	if names := fn.Env.Config.ValidateNoCapitalizedCalls; names != nil {
		for _, name := range *names {
			allowList.Add(name)
		}
	}

	capitalLoadGlobals := NewJSMap[IdentifierId, string]()
	capitalizedProperties := NewJSMap[IdentifierId, string]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				name := value.Binding.Name
				if name != "" && noCapitalizedCallsStartsWithCapital(name) &&
					// CONSTANTS() are not reported.
					cases.Upper(language.Und).String(name) != name &&
					!allowList.Has(name) {
					capitalLoadGlobals.Set(instr.Lvalue.Identifier.Id, name)
				}
			case *CallExpression:
				if calleeName, ok := capitalLoadGlobals.Get(value.Callee.Identifier.Id); ok {
					fn.Env.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
						Category:    ErrorCategoryCapitalizedCalls,
						Reason:      noCapitalizedCallsReason,
						Description: Str(calleeName + " may be a component"),
						Loc:         value.Loc,
					}))
				}
			case *PropertyLoad:
				// All capitalized method calls are reported.
				if !value.Property.IsNumber && noCapitalizedCallsStartsWithCapital(value.Property.String) {
					capitalizedProperties.Set(instr.Lvalue.Identifier.Id, value.Property.String)
				}
			case *MethodCall:
				if propertyName, ok := capitalizedProperties.Get(value.Property.Identifier.Id); ok {
					fn.Env.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
						Category:    ErrorCategoryCapitalizedCalls,
						Reason:      noCapitalizedCallsReason,
						Description: Str(propertyName + " may be a component"),
						Loc:         value.Loc,
					}))
				}
			}
		}
	}
}

// noCapitalizedCallsStartsWithCapital is /^[A-Z]/.test(name).
func noCapitalizedCallsStartsWithCapital(name string) bool {
	return name != "" && name[0] >= 'A' && name[0] <= 'Z'
}
