package reactcompiler

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"

// This file holds the lowering of member expressions and optional chains of
// HIR/BuildHIR.ts: lowerOptionalMemberExpression,
// lowerOptionalCallExpression and lowerMemberExpression.

// memberStoreUndefinedAlternate builds the block that an optional chain
// enters when the object or callee is null or undefined: it stores
// undefined into place and jumps to the continuation.
func memberStoreUndefinedAlternate(builder *HIRBuilder, place *Place, continuationBlock *WipBlock, loc *SourceLocation) BlockId {
	return builder.Enter(BlockKindValue, func(BlockId) Terminal {
		temp := LowerValueToTemporary(builder, &Primitive{Value: babel.Undefined, Loc: loc})
		LowerValueToTemporary(builder, &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(place)},
			Value:  CopyPlace(temp),
			Type:   nil,
			Loc:    loc,
		})
		return &GotoTerminal{Variant: GotoVariantBreak, Block: continuationBlock.Id, Id: MakeInstructionId(0), Loc: loc}
	})
}

// lowerOptionalMemberExpression returns the object and the value;
// parentAlternate nil is null.
func lowerOptionalMemberExpression(builder *HIRBuilder, expr *babel.NodePath, parentAlternate *BlockId) (object *Place, value *Place) {
	optional := expr.Node.Bool("optional")
	loc := LocOrGenerated(expr.Node)
	place := buildTemporaryPlace(builder, loc)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())
	consequent := builder.Reserve(BlockKindValue)

	// The alternate is created only when entering an optional subtree; a
	// child of an optional node uses the alternate of its parent.
	var alternate BlockId
	if parentAlternate != nil {
		alternate = *parentAlternate
	} else {
		alternate = memberStoreUndefinedAlternate(builder, place, continuationBlock, loc)
	}

	testBlock := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		objectPath := expr.Get("object")
		if objectPath.Is("OptionalMemberExpression") {
			_, v := lowerOptionalMemberExpression(builder, objectPath, &alternate)
			object = v
		} else if objectPath.Is("OptionalCallExpression") {
			v := lowerOptionalCallExpression(builder, objectPath, &alternate)
			object = LowerValueToTemporary(builder, v)
		} else {
			object = lowerExpressionToTemporary(builder, objectPath)
		}
		return &BranchTerminal{
			Test:        CopyPlace(object),
			Consequent:  consequent.Id,
			Alternate:   alternate,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         loc,
		}
	})
	Invariant(object != nil, InvariantOptions{Reason: "Satisfy type checker", Loc: GeneratedSource})

	// The member access is lowered in the consequent, which runs only when
	// the object is neither null nor undefined.
	builder.EnterReserved(consequent, func() Terminal {
		lowered := lowerMemberExpression(builder, expr, object)
		temp := LowerValueToTemporary(builder, lowered.Value)
		LowerValueToTemporary(builder, &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(place)},
			Value:  CopyPlace(temp),
			Type:   nil,
			Loc:    loc,
		})
		return &GotoTerminal{Variant: GotoVariantBreak, Block: continuationBlock.Id, Id: MakeInstructionId(0), Loc: loc}
	})

	builder.TerminateWithContinuation(&OptionalTerminal{
		Optional:    optional,
		Test:        testBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         loc,
	}, continuationBlock)

	return object, place
}

// lowerOptionalCallExpression lowers an optional call; parentAlternate nil
// is null.
func lowerOptionalCallExpression(builder *HIRBuilder, expr *babel.NodePath, parentAlternate *BlockId) InstructionValue {
	optional := expr.Node.Bool("optional")
	calleePath := expr.Get("callee")
	loc := LocOrGenerated(expr.Node)
	place := buildTemporaryPlace(builder, loc)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())
	consequent := builder.Reserve(BlockKindValue)

	var alternate BlockId
	if parentAlternate != nil {
		alternate = *parentAlternate
	} else {
		alternate = memberStoreUndefinedAlternate(builder, place, continuationBlock, loc)
	}

	// The callee is lowered in the test block. It is the callee of a
	// CallExpression (calleePlace) or the receiver and property of a
	// MethodCall (isMethod).
	var calleePlace, receiver, property *Place
	isMethod := false
	testBlock := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		switch {
		case calleePath.Is("OptionalCallExpression"):
			v := lowerOptionalCallExpression(builder, calleePath, &alternate)
			calleePlace = LowerValueToTemporary(builder, v)
		case calleePath.Is("OptionalMemberExpression"):
			receiver, property = lowerOptionalMemberExpression(builder, calleePath, &alternate)
			isMethod = true
		case calleePath.Is("MemberExpression"):
			memberExpr := lowerMemberExpression(builder, calleePath, nil)
			propertyPlace := LowerValueToTemporary(builder, memberExpr.Value)
			receiver, property = memberExpr.Object, propertyPlace
			isMethod = true
		default:
			calleePlace = lowerExpressionToTemporary(builder, calleePath)
		}
		testPlace := calleePlace
		if isMethod {
			testPlace = property
		}
		return &BranchTerminal{
			Test:        CopyPlace(testPlace),
			Consequent:  consequent.Id,
			Alternate:   alternate,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         loc,
		}
	})

	// The arguments are lowered in the consequent, which runs only when the
	// callee is neither null nor undefined.
	builder.EnterReserved(consequent, func() Terminal {
		args := lowerArguments(builder, expr.GetList("arguments"))
		temp := buildTemporaryPlace(builder, loc)
		var value InstructionValue
		if !isMethod {
			value = &CallExpression{Callee: CopyPlace(calleePlace), Args: args, Loc: loc}
		} else {
			value = &MethodCall{Receiver: CopyPlace(receiver), Property: CopyPlace(property), Args: args, Loc: loc}
		}
		builder.Push(&Instruction{
			Id:      MakeInstructionId(0),
			Lvalue:  CopyPlace(temp),
			Value:   value,
			Effects: nil,
			Loc:     loc,
		})
		LowerValueToTemporary(builder, &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(place)},
			Value:  CopyPlace(temp),
			Type:   nil,
			Loc:    loc,
		})
		return &GotoTerminal{Variant: GotoVariantBreak, Block: continuationBlock.Id, Id: MakeInstructionId(0), Loc: loc}
	})

	builder.TerminateWithContinuation(&OptionalTerminal{
		Optional:    optional,
		Test:        testBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         loc,
	}, continuationBlock)

	return &LoadLocal{Place: place, Loc: place.Loc}
}

// lowerMemberExpression lowers a member expression (or the member access
// of an optional member expression) to a PropertyLoad or ComputedLoad;
// loweredObject nil is null, in which case the object is lowered here.
func lowerMemberExpression(builder *HIRBuilder, expr *babel.NodePath, loweredObject *Place) LoweredMemberExpression {
	exprNode := expr.Node
	exprLoc := LocOrGenerated(exprNode)
	objectNode := expr.Get("object")
	propertyNode := expr.Get("property")
	object := loweredObject
	if object == nil {
		object = lowerExpressionToTemporary(builder, objectNode)
	}

	if !exprNode.Bool("computed") || exprNode.Child("property").Type == "NumericLiteral" {
		var property PropertyLiteral
		if propertyNode.Is("Identifier") {
			property = MakeStringPropertyLiteral(propertyNode.Node.Name())
		} else if propertyNode.Is("NumericLiteral") {
			property = MakeNumberPropertyLiteral(propertyNode.Node.Num("value"))
		} else {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerMemberExpression) Handle " + propertyNode.Type + " property",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(propertyNode.Node),
			}))
			// Upstream uses propertyNode.toString(), the code that
			// @babel/generator prints for the node. The source text is the
			// same for the nodes that reach here (private names such as
			// #x) unless they contain comments or unusual spacing.
			return LoweredMemberExpression{
				Object:   object,
				Property: MakeStringPropertyLiteral(nodeText(builder.Environment(), propertyNode.Node)),
				Value:    &UnsupportedNode{Node: exprNode, Loc: exprLoc},
			}
		}
		value := &PropertyLoad{Object: CopyPlace(object), Property: property, Loc: exprLoc}
		return LoweredMemberExpression{Object: object, Property: property, Value: value}
	}
	if !propertyNode.IsExpression() {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerMemberExpression) Expected Expression, got " + propertyNode.Type + " property",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(propertyNode.Node),
		}))
		// The source text stands for propertyNode.toString(), as above.
		return LoweredMemberExpression{
			Object:   object,
			Property: MakeStringPropertyLiteral(nodeText(builder.Environment(), propertyNode.Node)),
			Value:    &UnsupportedNode{Node: exprNode, Loc: exprLoc},
		}
	}
	property := lowerExpressionToTemporary(builder, propertyNode)
	value := &ComputedLoad{Object: CopyPlace(object), Property: CopyPlace(property), Loc: exprLoc}
	return LoweredMemberExpression{Object: object, PropertyPlace: property, Value: value}
}
