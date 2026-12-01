package reactcompiler

// This file is ReactiveScopes/MemoizeFbtAndMacroOperandsInSameScope.ts.

// macroInlineLevel says whether a macro requires its arguments to be
// inlined transitively (fbt) or only keeps its top-level values from
// becoming variables (fbt.param).
type macroInlineLevel string

const (
	macroInlineTransitive macroInlineLevel = "Transitive"
	macroInlineShallow    macroInlineLevel = "Shallow"
)

type macroDefinition struct {
	level macroInlineLevel
	// properties is nil for null. The pass only looks keys up.
	properties map[string]*macroDefinition
}

var (
	shallowMacro    = &macroDefinition{level: macroInlineShallow}
	transitiveMacro = &macroDefinition{level: macroInlineTransitive}
	fbtMacro        = func() *macroDefinition {
		m := &macroDefinition{level: macroInlineTransitive, properties: map[string]*macroDefinition{"*": shallowMacro}}
		m.properties["enum"] = m
		return m
	}()
)

// fbtTags are FBT_TAGS, in upstream's order.
var fbtTags = []struct {
	name       string
	definition *macroDefinition
}{
	{"fbt", fbtMacro},
	{"fbt:param", shallowMacro},
	{"fbt:enum", fbtMacro},
	{"fbt:plural", shallowMacro},
	{"fbs", fbtMacro},
	{"fbs:param", shallowMacro},
	{"fbs:enum", fbtMacro},
	{"fbs:plural", shallowMacro},
}

// MemoizeFbtAndMacroOperandsInSameScope puts the operands of fbt tags and
// calls, and of the custom macros of the configuration, in the scope of
// the tag or call, so that they are not turned into variables. It returns
// the identifiers of the macro values and their operands.
func MemoizeFbtAndMacroOperandsInSameScope(fn *HIRFunction) *JSSet[IdentifierId] {
	macroKinds := map[string]*macroDefinition{}
	for _, tag := range fbtTags {
		macroKinds[tag.name] = tag.definition
	}
	if fn.Env.Config.CustomMacros != nil {
		for _, name := range *fn.Env.Config.CustomMacros {
			macroKinds[name] = transitiveMacro
		}
	}
	// A forward data flow finds all macro tags, including things like
	// fbt.foo.bar(...).
	macroTags := populateMacroTags(fn, macroKinds)
	// A reverse data flow merges the arguments of macro invocations by the
	// kind of the macro.
	return mergeMacroArguments(fn, macroTags, macroKinds)
}

func populateMacroTags(fn *HIRFunction, macroKinds map[string]*macroDefinition) *JSMap[IdentifierId, *macroDefinition] {
	macroTags := NewJSMap[IdentifierId, *macroDefinition]()
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *Primitive:
				if s, ok := value.Value.(string); ok {
					// Tag names and strings are not distinguished, so every
					// fbt string literal is recorded in case it is used as a
					// JSX tag.
					if definition, ok := macroKinds[s]; ok {
						macroTags.Set(lvalue.Identifier.Id, definition)
					}
				}
			case *LoadGlobal:
				if definition, ok := macroKinds[value.Binding.Name]; ok {
					macroTags.Set(lvalue.Identifier.Id, definition)
				}
			case *PropertyLoad:
				if !value.Property.IsNumber {
					if definition, ok := macroTags.Get(value.Object.Identifier.Id); ok {
						var propertyDefinition *macroDefinition
						if definition.properties != nil {
							propertyDefinition = definition.properties[value.Property.String]
							if propertyDefinition == nil {
								propertyDefinition = definition.properties["*"]
							}
						}
						if propertyDefinition == nil {
							propertyDefinition = definition
						}
						macroTags.Set(lvalue.Identifier.Id, propertyDefinition)
					}
				}
			}
		}
	}
	return macroTags
}

func mergeMacroArguments(fn *HIRFunction, macroTags *JSMap[IdentifierId, *macroDefinition], macroKinds map[string]*macroDefinition) *JSSet[IdentifierId] {
	macroValues := NewJSSet(macroTags.Keys()...)
	blocks := fn.Body.Blocks.Values()
	for b := len(blocks) - 1; b >= 0; b-- {
		block := blocks[b]
		for i := len(block.Instructions) - 1; i >= 0; i-- {
			instr := block.Instructions[i]
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *DeclareContext, *DeclareLocal, *Destructure, *LoadContext, *LoadLocal, *PostfixUpdate, *PrefixUpdate, *StoreContext, *StoreLocal:
				// These instructions never need to be merged.
			case *CallExpression, *MethodCall:
				scope := lvalue.Identifier.Scope
				if scope == nil {
					continue
				}
				var callee *Place
				if call, ok := value.(*CallExpression); ok {
					callee = call.Callee
				} else {
					callee = value.(*MethodCall).Property
				}
				definition, ok := macroTags.Get(callee.Identifier.Id)
				if !ok {
					definition, ok = macroTags.Get(lvalue.Identifier.Id)
				}
				if ok {
					visitMacroOperands(definition, scope, lvalue, instr.Value, macroValues, macroTags)
				}
			case *JsxExpression:
				scope := lvalue.Identifier.Scope
				if scope == nil {
					continue
				}
				var definition *macroDefinition
				switch tag := value.Tag.(type) {
				case *Place:
					definition, _ = macroTags.Get(tag.Identifier.Id)
				case *BuiltinTag:
					definition = macroKinds[tag.Name]
				}
				if definition == nil {
					definition, _ = macroTags.Get(lvalue.Identifier.Id)
				}
				if definition != nil {
					visitMacroOperands(definition, scope, lvalue, value, macroValues, macroTags)
				}
			default:
				scope := lvalue.Identifier.Scope
				if scope == nil {
					continue
				}
				if definition, ok := macroTags.Get(lvalue.Identifier.Id); ok {
					visitMacroOperands(definition, scope, lvalue, value, macroValues, macroTags)
				}
			}
		}
		for phi := range block.Phis.All() {
			scope := phi.Place.Identifier.Scope
			if scope == nil {
				continue
			}
			definition, ok := macroTags.Get(phi.Place.Identifier.Id)
			if !ok || definition.level == macroInlineShallow {
				continue
			}
			macroValues.Add(phi.Place.Identifier.Id)
			for _, operand := range phi.Operands.All() {
				operand.Identifier.Scope = scope
				expandFbtScopeRange(scope.Range, operand.Identifier.MutableRange)
				macroTags.Set(operand.Identifier.Id, definition)
				macroValues.Add(operand.Identifier.Id)
			}
		}
	}
	return macroValues
}

func expandFbtScopeRange(fbtRange, extendWith *MutableRange) {
	if extendWith.Start != 0 {
		fbtRange.Start = MakeInstructionId(min(int(fbtRange.Start), int(extendWith.Start)))
	}
}

func visitMacroOperands(definition *macroDefinition, scope *ReactiveScope, lvalue *Place, value InstructionValue, macroValues *JSSet[IdentifierId], macroTags *JSMap[IdentifierId, *macroDefinition]) {
	macroValues.Add(lvalue.Identifier.Id)
	for operand := range EachInstructionValueOperand(value) {
		if definition.level == macroInlineTransitive {
			operand.Identifier.Scope = scope
			expandFbtScopeRange(scope.Range, operand.Identifier.MutableRange)
			macroTags.Set(operand.Identifier.Id, definition)
		}
		macroValues.Add(operand.Identifier.Id)
	}
}
