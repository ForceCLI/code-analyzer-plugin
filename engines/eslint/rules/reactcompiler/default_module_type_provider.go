package reactcompiler

// ModuleTypeProvider returns the type configuration of a module, or nil
// when it has none.
type ModuleTypeProvider func(moduleName string) TypeConfig

// DefaultModuleTypeProvider describes the APIs of libraries that are known
// to be incompatible with memoization (HIR/DefaultModuleTypeProvider.ts).
func DefaultModuleTypeProvider(moduleName string) TypeConfig {
	switch moduleName {
	case "react-hook-form":
		return &ObjectTypeConfig{Properties: []TypeConfigProperty{
			{Name: "useForm", Type: &HookTypeConfig{
				ReturnType: &ObjectTypeConfig{Properties: []TypeConfigProperty{
					{Name: "watch", Type: &FunctionTypeConfig{
						PositionalParams:  []Effect{},
						RestParam:         EffectRead,
						CalleeEffect:      EffectRead,
						ReturnType:        &TypeReferenceConfig{Name: "Any"},
						ReturnValueKind:   ValueKindMutable,
						KnownIncompatible: "React Hook Form's `useForm()` API returns a `watch()` function which cannot be memoized safely.",
					}},
				}},
			}},
		}}
	case "@tanstack/react-table":
		return &ObjectTypeConfig{Properties: []TypeConfigProperty{
			{Name: "useReactTable", Type: &HookTypeConfig{
				PositionalParams:  []Effect{},
				RestParam:         EffectRead,
				ReturnType:        &TypeReferenceConfig{Name: "Any"},
				KnownIncompatible: "TanStack Table's `useReactTable()` API returns functions that cannot be memoized safely",
			}},
		}}
	case "@tanstack/react-virtual":
		return &ObjectTypeConfig{Properties: []TypeConfigProperty{
			{Name: "useVirtualizer", Type: &HookTypeConfig{
				PositionalParams:  []Effect{},
				RestParam:         EffectRead,
				ReturnType:        &TypeReferenceConfig{Name: "Any"},
				KnownIncompatible: "TanStack Virtual's `useVirtualizer()` API returns functions that cannot be memoized safely",
			}},
		}}
	}
	return nil
}
