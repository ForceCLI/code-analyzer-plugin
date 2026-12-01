package reactcompiler

import "slices"

// This file is Optimization/OutlineJsx.ts.

// OutlineJSX moves each group of nested JSX elements of a callback (not of
// a component) into a new component, an outlined function of the
// environment, and replaces the group with an element of that component
// whose props are the values the group read.
func OutlineJSX(fn *HIRFunction) {
	var outlinedFns []*HIRFunction
	outlineJsxImpl(fn, &outlinedFns)
	for _, outlinedFn := range outlinedFns {
		fn.Env.OutlineFunction(outlinedFn, ReactFunctionComponent)
	}
}

type outlineJsxState struct {
	jsx      []*Instruction
	children *JSSet[IdentifierId]
}

func outlineJsxImpl(fn *HIRFunction, outlinedFns *[]*HIRFunction) {
	globals := NewJSMap[IdentifierId, *Instruction]()

	processAndOutlineJSX := func(state *outlineJsxState, rewriteInstr *JSMap[InstructionId, []*Instruction]) {
		if len(state.jsx) <= 1 {
			return
		}
		sorted := slices.Clone(state.jsx)
		slices.SortStableFunc(sorted, func(a, b *Instruction) int { return int(a.Id) - int(b.Id) })
		instrs, outlined := outlineJsxProcess(fn, sorted, globals)
		if outlined != nil {
			*outlinedFns = append(*outlinedFns, outlined)
			rewriteInstr.Set(state.jsx[0].Id, instrs)
		}
	}

	for _, block := range fn.Body.Blocks.All() {
		rewriteInstr := NewJSMap[InstructionId, []*Instruction]()
		state := &outlineJsxState{children: NewJSSet[IdentifierId]()}

		for i := len(block.Instructions) - 1; i >= 0; i-- {
			instr := block.Instructions[i]
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				globals.Set(instr.Lvalue.Identifier.Id, instr)
			case *FunctionExpression:
				outlineJsxImpl(value.LoweredFunc.Func, outlinedFns)
			case *JsxExpression:
				if !state.children.Has(instr.Lvalue.Identifier.Id) {
					processAndOutlineJSX(state, rewriteInstr)
					state = &outlineJsxState{children: NewJSSet[IdentifierId]()}
				}
				state.jsx = append(state.jsx, instr)
				if value.Children != nil {
					for _, child := range value.Children {
						state.children.Add(child.Identifier.Id)
					}
				}
			}
		}
		processAndOutlineJSX(state, rewriteInstr)

		if rewriteInstr.Len() > 0 {
			// Upstream looks the rewrites up by the instruction's index plus
			// one, which is its id only in a function's first block; the
			// port looks them up by the instruction's id (CHECKLIST.md,
			// phase 8 notes).
			var newInstrs []*Instruction
			for i, instr := range block.Instructions {
				key := instr.Id
				if reproduceOutlineJsxRewriteIndex {
					key = InstructionId(i + 1)
				}
				if instrs, ok := rewriteInstr.Get(key); ok {
					newInstrs = append(newInstrs, instrs...)
				} else {
					newInstrs = append(newInstrs, instr)
				}
			}
			block.Instructions = newInstrs
		}
		DeadCodeElimination(fn)
	}
}

// reproduceOutlineJsxRewriteIndex makes OutlineJSX look the rewrites up
// by index + 1, as upstream does. Only a test sets it, to show that the
// documented difference (bug outlineJsxRewriteIndex) comes from that
// lookup.
var reproduceOutlineJsxRewriteIndex = false

// outlineJsxProcess is process of OutlineJsx.ts: it returns the
// instructions that replace the group and the outlined component, or a nil
// function when the group is not outlined.
func outlineJsxProcess(fn *HIRFunction, jsx []*Instruction, globals *JSMap[IdentifierId, *Instruction]) ([]*Instruction, *HIRFunction) {
	// Only the JSX of callbacks is outlined; outlining the JSX in loops of
	// a component would need a check for back edges.
	if fn.FnType == ReactFunctionComponent {
		return nil, nil
	}

	props := collectOutlinedJsxProps(fn.Env, jsx)
	if props == nil {
		return nil, nil
	}

	outlinedTag := fn.Env.GenerateGloballyUniqueIdentifierName(nil).Value
	newInstrs := emitOutlinedJsx(fn.Env, jsx, props, outlinedTag)

	outlinedFn := emitOutlinedFn(fn.Env, jsx, props, globals)
	if outlinedFn == nil {
		return nil, nil
	}
	outlinedFn.Id = &outlinedTag
	return newInstrs, outlinedFn
}

type outlinedJsxAttribute struct {
	originalName string
	newName      string
	place        *Place
}

// collectOutlinedJsxProps returns the props of the outlined component, or
// nil (null) when an element has a spread attribute.
func collectOutlinedJsxProps(env *Environment, instructions []*Instruction) []*outlinedJsxAttribute {
	id := 1
	seen := NewJSSet[string]()
	generateName := func(oldName string) string {
		newName := oldName
		for seen.Has(newName) {
			newName = oldName + itoa(id)
			id++
		}
		seen.Add(newName)
		env.ProgramContext.AddNewReference(newName)
		return newName
	}

	attributes := []*outlinedJsxAttribute{}
	jsxIds := NewJSSet[IdentifierId]()
	for _, instr := range instructions {
		jsxIds.Add(instr.Lvalue.Identifier.Id)
	}

	for _, instr := range instructions {
		value := instr.Value.(*JsxExpression)
		for _, at := range value.Props {
			if at.Kind == "JsxSpreadAttribute" {
				return nil
			}
			if at.Kind == "JsxAttribute" {
				newName := generateName(at.Name)
				attributes = append(attributes, &outlinedJsxAttribute{originalName: at.Name, newName: newName, place: at.Place})
			}
		}

		if value.Children != nil {
			for _, child := range value.Children {
				if jsxIds.Has(child.Identifier.Id) {
					continue
				}
				PromoteTemporary(child.Identifier)
				newName := generateName("t")
				attributes = append(attributes, &outlinedJsxAttribute{originalName: child.Identifier.Name.Value, newName: newName, place: child})
			}
		}
	}
	return attributes
}

func emitOutlinedJsx(env *Environment, instructions []*Instruction, outlinedProps []*outlinedJsxAttribute, outlinedTag string) []*Instruction {
	props := make([]*JsxAttribute, len(outlinedProps))
	for i, p := range outlinedProps {
		props[i] = &JsxAttribute{Kind: "JsxAttribute", Name: p.newName, Place: p.place}
	}

	loadJsx := &Instruction{
		Id:     MakeInstructionId(0),
		Loc:    GeneratedSource,
		Lvalue: CreateTemporaryPlace(env, GeneratedSource),
		Value: &LoadGlobal{
			Binding: NonLocalBinding{Kind: NonLocalModuleLocal, Name: outlinedTag},
			Loc:     GeneratedSource,
		},
	}
	PromoteTemporaryJsxTag(loadJsx.Lvalue.Identifier)
	jsxExpr := &Instruction{
		Id:     MakeInstructionId(0),
		Loc:    GeneratedSource,
		Lvalue: instructions[len(instructions)-1].Lvalue,
		Value: &JsxExpression{
			Tag:        CopyPlace(loadJsx.Lvalue),
			Props:      props,
			Children:   nil,
			Loc:        GeneratedSource,
			OpeningLoc: GeneratedSource,
			ClosingLoc: GeneratedSource,
		},
	}
	return []*Instruction{loadJsx, jsxExpr}
}

func emitOutlinedFn(env *Environment, jsx []*Instruction, oldProps []*outlinedJsxAttribute, globals *JSMap[IdentifierId, *Instruction]) *HIRFunction {
	var instructions []*Instruction
	oldToNewProps := createOldToNewPropsMapping(env, oldProps)

	propsObj := CreateTemporaryPlace(env, GeneratedSource)
	PromoteTemporary(propsObj.Identifier)

	instructions = append(instructions, emitDestructureProps(env, propsObj, oldToNewProps))

	updatedJsxInstructions := emitUpdatedJsx(jsx, oldToNewProps)
	loadGlobalInstrs := emitLoadGlobals(jsx, globals)
	if loadGlobalInstrs == nil {
		return nil
	}
	instructions = append(instructions, loadGlobalInstrs...)
	instructions = append(instructions, updatedJsxInstructions...)

	block := &BasicBlock{
		Kind:         BlockKindBlock,
		Id:           MakeBlockId(0),
		Instructions: instructions,
		Terminal: &ReturnTerminal{
			Id:            MakeInstructionId(0),
			ReturnVariant: ReturnVariantExplicit,
			Loc:           GeneratedSource,
			Value:         instructions[len(instructions)-1].Lvalue,
		},
		Preds: NewJSSet[BlockId](),
		Phis:  NewJSSet[*Phi](),
	}

	blocks := NewJSMap[BlockId, *BasicBlock]()
	blocks.Set(block.Id, block)
	return &HIRFunction{
		Loc:             GeneratedSource,
		FnType:          ReactFunctionOther,
		Env:             env,
		Params:          []Argument{propsObj},
		Returns:         CreateTemporaryPlace(env, GeneratedSource),
		Context:         []*Place{},
		Body:            &HIR{Entry: block.Id, Blocks: blocks},
		Directives:      []string{},
		AliasingEffects: []AliasingEffect{},
	}
}

// emitLoadGlobals returns the LoadGlobal instructions of the elements'
// tags, or nil (null) when a tag is not a global loaded in the function.
func emitLoadGlobals(jsx []*Instruction, globals *JSMap[IdentifierId, *Instruction]) []*Instruction {
	instructions := []*Instruction{}
	for _, instr := range jsx {
		if tag, ok := instr.Value.(*JsxExpression).Tag.(*Place); ok {
			loadGlobalInstr, ok := globals.Get(tag.Identifier.Id)
			if !ok {
				return nil
			}
			instructions = append(instructions, loadGlobalInstr)
		}
	}
	return instructions
}

func emitUpdatedJsx(jsx []*Instruction, oldToNewProps *JSMap[IdentifierId, *outlinedJsxAttribute]) []*Instruction {
	var newInstrs []*Instruction
	jsxIds := NewJSSet[IdentifierId]()
	for _, instr := range jsx {
		jsxIds.Add(instr.Lvalue.Identifier.Id)
	}

	for _, instr := range jsx {
		value := instr.Value.(*JsxExpression)
		newProps := []*JsxAttribute{}
		// The props now read the destructured props parameter.
		for _, prop := range value.Props {
			if prop.Kind != "JsxAttribute" {
				panic("Invariant Violation: Expected only attributes but found " + prop.Kind)
			}
			if prop.Name == "key" {
				continue
			}
			newProp, ok := oldToNewProps.Get(prop.Place.Identifier.Id)
			if !ok {
				panic("Invariant Violation: Expected a new property for " + PrintIdentifier(prop.Place.Identifier))
			}
			newProps = append(newProps, &JsxAttribute{Kind: "JsxAttribute", Name: newProp.originalName, Place: newProp.place})
		}

		var newChildren []*Place
		if value.Children != nil {
			newChildren = []*Place{}
			for _, child := range value.Children {
				if jsxIds.Has(child.Identifier.Id) {
					newChildren = append(newChildren, CopyPlace(child))
					continue
				}
				newChild, ok := oldToNewProps.Get(child.Identifier.Id)
				if !ok {
					panic("Invariant Violation: Expected a new prop for " + PrintIdentifier(child.Identifier))
				}
				newChildren = append(newChildren, CopyPlace(newChild.place))
			}
		}

		newValue := *value
		newValue.Props = newProps
		newValue.Children = newChildren
		newInstr := *instr
		newInstr.Value = &newValue
		newInstrs = append(newInstrs, &newInstr)
	}
	return newInstrs
}

func createOldToNewPropsMapping(env *Environment, oldProps []*outlinedJsxAttribute) *JSMap[IdentifierId, *outlinedJsxAttribute] {
	oldToNewProps := NewJSMap[IdentifierId, *outlinedJsxAttribute]()
	for _, oldProp := range oldProps {
		// The outlined component does not read the key prop.
		if oldProp.originalName == "key" {
			continue
		}
		newProp := &outlinedJsxAttribute{
			originalName: oldProp.originalName,
			newName:      oldProp.newName,
			place:        CreateTemporaryPlace(env, GeneratedSource),
		}
		newProp.place.Identifier.Name = MakeIdentifierName(oldProp.newName)
		oldToNewProps.Set(oldProp.place.Identifier.Id, newProp)
	}
	return oldToNewProps
}

func emitDestructureProps(env *Environment, propsObj *Place, oldToNewProps *JSMap[IdentifierId, *outlinedJsxAttribute]) *Instruction {
	properties := []ObjectPropertyOrSpread{}
	for _, prop := range oldToNewProps.All() {
		properties = append(properties, &ObjectProperty{
			Key:   ObjectPropertyKey{Kind: "string", Name: prop.newName},
			Type:  "property",
			Place: prop.place,
		})
	}
	return &Instruction{
		Id:     MakeInstructionId(0),
		Lvalue: CreateTemporaryPlace(env, GeneratedSource),
		Loc:    GeneratedSource,
		Value: &Destructure{
			Lvalue: LValuePattern{
				Pattern: &ObjectPattern{Properties: properties, Loc: GeneratedSource},
				Kind:    InstructionKindLet,
			},
			Loc:   GeneratedSource,
			Value: propsObj,
		},
	}
}
