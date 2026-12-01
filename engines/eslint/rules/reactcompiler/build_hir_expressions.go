package reactcompiler

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file holds lowerExpression and its helpers of HIR/BuildHIR.ts:
// lowerObjectPropertyKey, lowerArguments, isReorderableExpression and
// lowerReorderableExpression. The JSX, assignment, update, member and
// optional-chain lowering are in the other build_hir_*.go files.

// lowerObjectPropertyKey returns the key of an object property or method,
// or nil (null) after recording a Todo for an unsupported key.
func lowerObjectPropertyKey(builder *HIRBuilder, property *babel.NodePath) *ObjectPropertyKey {
	key := property.Get("key")
	if key.Is("StringLiteral") {
		return &ObjectPropertyKey{Kind: "string", Name: key.Node.Str("value")}
	} else if property.Node.Bool("computed") && key.IsExpression() {
		place := lowerExpressionToTemporary(builder, key)
		return &ObjectPropertyKey{Kind: "computed", Computed: place}
	} else if key.Is("Identifier") {
		return &ObjectPropertyKey{Kind: "identifier", Name: key.Node.Name()}
	} else if key.Is("NumericLiteral") {
		return &ObjectPropertyKey{Kind: "identifier", Name: babel.NumberToString(key.Node.Num("value"))}
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerExpression) Expected Identifier, got " + key.Type + " key in ObjectExpression",
		Category: ErrorCategoryTodo,
		Loc:      LocOf(key.Node),
	}))
	return nil
}

// lowerExpression lowers an expression to an instruction value, emitting
// the instructions and blocks for its subexpressions.
func lowerExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	unsupported := func() InstructionValue {
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	}
	switch exprNode.Type {
	case "Identifier":
		place := lowerIdentifier(builder, exprPath)
		if getLoadKind(builder, exprPath) == "LoadContext" {
			return &LoadContext{Place: place, Loc: exprLoc}
		}
		return &LoadLocal{Place: place, Loc: exprLoc}
	case "NullLiteral":
		return &Primitive{Value: nil, Loc: exprLoc}
	case "BooleanLiteral", "NumericLiteral", "StringLiteral":
		value, _ := exprNode.Get("value")
		return &Primitive{Value: value, Loc: exprLoc}
	case "ObjectExpression":
		return exprLowerObjectExpression(builder, exprPath, exprLoc)
	case "ArrayExpression":
		elements := []Argument{}
		for _, element := range exprPath.GetList("elements") {
			if element.Node == nil {
				elements = append(elements, &Hole{})
				continue
			} else if element.IsExpression() {
				elements = append(elements, lowerExpressionToTemporary(builder, element))
			} else if element.Is("SpreadElement") {
				place := lowerExpressionToTemporary(builder, element.Get("argument"))
				elements = append(elements, &SpreadPattern{Place: place})
			} else {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Handle " + element.Type + " elements in ArrayExpression",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(element.Node),
				}))
				continue
			}
		}
		return &ArrayExpression{Elements: elements, Loc: exprLoc}
	case "NewExpression":
		calleePath := exprPath.Get("callee")
		if !calleePath.IsExpression() {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:      "Expected an expression as the `new` expression receiver (v8 intrinsics are not supported)",
				Description: Str("Got a `" + calleePath.Node.Type + "`"),
				Category:    ErrorCategorySyntax,
				Loc:         LocOf(calleePath.Node),
			}))
			return unsupported()
		}
		callee := lowerExpressionToTemporary(builder, calleePath)
		args := lowerArguments(builder, exprPath.GetList("arguments"))
		return &NewExpression{Callee: callee, Args: args, Loc: exprLoc}
	case "OptionalCallExpression":
		return lowerOptionalCallExpression(builder, exprPath, nil)
	case "CallExpression":
		calleePath := exprPath.Get("callee")
		if !calleePath.IsExpression() {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Expected Expression, got " + calleePath.Type + " in CallExpression (v8 intrinsics not supported). This error is likely caused by a bug in React Compiler. Please file an issue",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(calleePath.Node),
			}))
			return unsupported()
		}
		if calleePath.Is("MemberExpression") {
			memberExpr := lowerMemberExpression(builder, calleePath, nil)
			propertyPlace := LowerValueToTemporary(builder, memberExpr.Value)
			args := lowerArguments(builder, exprPath.GetList("arguments"))
			return &MethodCall{Receiver: memberExpr.Object, Property: CopyPlace(propertyPlace), Args: args, Loc: exprLoc}
		}
		callee := lowerExpressionToTemporary(builder, calleePath)
		args := lowerArguments(builder, exprPath.GetList("arguments"))
		return &CallExpression{Callee: callee, Args: args, Loc: exprLoc}
	case "BinaryExpression":
		leftPath := exprPath.Get("left")
		if !leftPath.IsExpression() {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Expected Expression, got " + leftPath.Type + " lval in BinaryExpression",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(leftPath.Node),
			}))
			return unsupported()
		}
		left := lowerExpressionToTemporary(builder, leftPath)
		right := lowerExpressionToTemporary(builder, exprPath.Get("right"))
		operator := exprNode.Str("operator")
		if operator == "|>" {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Pipe operator not supported",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(leftPath.Node),
			}))
			return unsupported()
		}
		return &BinaryExpression{Operator: operator, Left: left, Right: right, Loc: exprLoc}
	case "SequenceExpression":
		return exprLowerSequenceExpression(builder, exprPath)
	case "ConditionalExpression":
		return exprLowerConditionalExpression(builder, exprPath)
	case "LogicalExpression":
		return exprLowerLogicalExpression(builder, exprPath)
	case "AssignmentExpression":
		return lowerAssignmentExpression(builder, exprPath)
	case "OptionalMemberExpression":
		_, value := lowerOptionalMemberExpression(builder, exprPath, nil)
		return &LoadLocal{Place: value, Loc: value.Loc}
	case "MemberExpression":
		lowered := lowerMemberExpression(builder, exprPath, nil)
		place := LowerValueToTemporary(builder, lowered.Value)
		return &LoadLocal{Place: place, Loc: place.Loc}
	case "JSXElement":
		return lowerJsxElementExpression(builder, exprPath)
	case "JSXFragment":
		return lowerJsxFragmentExpression(builder, exprPath)
	case "ArrowFunctionExpression", "FunctionExpression":
		return lowerFunctionToValue(builder, exprPath)
	case "TaggedTemplateExpression":
		quasi := exprPath.Get("quasi")
		if len(quasi.GetList("expressions")) != 0 {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Handle tagged template with interpolations",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(exprPath.Node),
			}))
			return unsupported()
		}
		quasis := quasi.GetList("quasis")
		Invariant(len(quasis) == 1, InvariantOptions{
			Reason: "there should be only one quasi as we don't support interpolations yet",
			Loc:    LocOrGenerated(exprNode),
		})
		value := exprTemplateQuasi(quasis[0].Node)
		if value.Cooked == nil || value.Raw != *value.Cooked {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Handle tagged template where cooked value is different from raw value",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(exprPath.Node),
			}))
			return unsupported()
		}
		return &TaggedTemplateExpression{
			Tag:   lowerExpressionToTemporary(builder, exprPath.Get("tag")),
			Value: value,
			Loc:   exprLoc,
		}
	case "TemplateLiteral":
		subexprs := exprPath.GetList("expressions")
		quasis := exprPath.GetList("quasis")
		if len(subexprs) != len(quasis)-1 {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Unexpected quasi and subexpression lengths in template literal",
				Category: ErrorCategorySyntax,
				Loc:      LocOf(exprPath.Node),
			}))
			return unsupported()
		}
		for _, e := range subexprs {
			if !e.IsExpression() {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerAssignment) Handle TSType in TemplateLiteral.",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(exprPath.Node),
				}))
				return unsupported()
			}
		}
		subexprPlaces := make([]*Place, len(subexprs))
		for i, e := range subexprs {
			subexprPlaces[i] = lowerExpressionToTemporary(builder, e)
		}
		values := make([]TemplateQuasi, len(quasis))
		for i, q := range quasis {
			values[i] = exprTemplateQuasi(q.Node)
		}
		return &TemplateLiteral{Subexprs: subexprPlaces, Quasis: values, Loc: exprLoc}
	case "UnaryExpression":
		return exprLowerUnaryExpression(builder, exprPath, exprLoc)
	case "AwaitExpression":
		return &Await{Value: lowerExpressionToTemporary(builder, exprPath.Get("argument")), Loc: exprLoc}
	case "TypeCastExpression":
		typeAnnotation := exprPath.Get("typeAnnotation").Get("typeAnnotation")
		return &TypeCastExpression{
			Value:              lowerExpressionToTemporary(builder, exprPath.Get("expression")),
			TypeAnnotation:     typeAnnotation.Node,
			TypeAnnotationKind: "cast",
			Type:               LowerType(typeAnnotation.Node),
			Loc:                exprLoc,
		}
	case "TSSatisfiesExpression", "TSAsExpression":
		kind := "as"
		if exprNode.Type == "TSSatisfiesExpression" {
			kind = "satisfies"
		}
		typeAnnotation := exprPath.Get("typeAnnotation")
		return &TypeCastExpression{
			Value:              lowerExpressionToTemporary(builder, exprPath.Get("expression")),
			TypeAnnotation:     typeAnnotation.Node,
			TypeAnnotationKind: kind,
			Type:               LowerType(typeAnnotation.Node),
			Loc:                exprLoc,
		}
	case "UpdateExpression":
		return lowerUpdateExpression(builder, exprPath)
	case "RegExpLiteral":
		return &RegExpLiteral{Pattern: exprNode.Str("pattern"), Flags: exprNode.Str("flags"), Loc: LocOrGenerated(exprNode)}
	case "TSInstantiationExpression", "TSNonNullExpression":
		return lowerExpression(builder, exprPath.Get("expression"))
	case "MetaProperty":
		meta := exprNode.Child("meta").Name()
		property := exprNode.Child("property").Name()
		if meta == "import" && property == "meta" {
			return &MetaProperty{Meta: meta, Property: property, Loc: LocOrGenerated(exprNode)}
		}
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerExpression) Handle MetaProperty expressions other than import.meta",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(exprPath.Node),
		}))
		return unsupported()
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerExpression) Handle " + exprPath.Type + " expressions",
		Category: ErrorCategoryTodo,
		Loc:      LocOf(exprPath.Node),
	}))
	return unsupported()
}

// exprTemplateQuasi is the value ({raw, cooked}) of a TemplateElement.
func exprTemplateQuasi(element *babel.Node) TemplateQuasi {
	value := element.Obj("value")
	raw, _ := value.Get("raw")
	q := TemplateQuasi{}
	q.Raw, _ = raw.(string)
	if cooked, ok := value.Get("cooked"); ok {
		if s, ok := cooked.(string); ok {
			q.Cooked = &s
		}
	}
	return q
}

func exprLowerObjectExpression(builder *HIRBuilder, exprPath *babel.NodePath, exprLoc *SourceLocation) InstructionValue {
	properties := []ObjectPropertyOrSpread{}
	for _, propertyPath := range exprPath.GetList("properties") {
		if propertyPath.Is("ObjectProperty") {
			loweredKey := lowerObjectPropertyKey(builder, propertyPath)
			if loweredKey == nil {
				continue
			}
			valuePath := propertyPath.Get("value")
			if !valuePath.IsExpression() {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Handle " + valuePath.Type + " values in ObjectExpression",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(valuePath.Node),
				}))
				continue
			}
			value := lowerExpressionToTemporary(builder, valuePath)
			properties = append(properties, &ObjectProperty{Type: "property", Place: value, Key: *loweredKey})
		} else if propertyPath.Is("SpreadElement") {
			place := lowerExpressionToTemporary(builder, propertyPath.Get("argument"))
			properties = append(properties, &SpreadPattern{Place: place})
		} else if propertyPath.Is("ObjectMethod") {
			if kind := propertyPath.Node.Str("kind"); kind != "method" {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Handle " + kind + " functions in ObjectExpression",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(propertyPath.Node),
				}))
				continue
			}
			method := lowerObjectMethod(builder, propertyPath)
			place := LowerValueToTemporary(builder, method)
			loweredKey := lowerObjectPropertyKey(builder, propertyPath)
			if loweredKey == nil {
				continue
			}
			properties = append(properties, &ObjectProperty{Type: "method", Place: place, Key: *loweredKey})
		} else {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Handle " + propertyPath.Type + " properties in ObjectExpression",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(propertyPath.Node),
			}))
			continue
		}
	}
	return &ObjectExpression{Properties: properties, Loc: exprLoc}
}

func exprGoto(block BlockId, loc *SourceLocation) *GotoTerminal {
	return &GotoTerminal{Block: block, Variant: GotoVariantBreak, Id: MakeInstructionId(0), Loc: loc}
}

func exprStoreConst(place, value *Place, loc *SourceLocation) *StoreLocal {
	return &StoreLocal{
		Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(place)},
		Value:  value,
		Type:   nil,
		Loc:    loc,
	}
}

func exprLowerSequenceExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(exprPath.Node)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())
	place := buildTemporaryPlace(builder, exprLoc)
	sequenceBlock := builder.Enter(BlockKindSequence, func(BlockId) Terminal {
		var last *Place
		for _, item := range exprPath.GetList("expressions") {
			last = lowerExpressionToTemporary(builder, item)
		}
		if last == nil {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Expected sequence expression to have at least one expression",
				Category: ErrorCategorySyntax,
				Loc:      LocOf(exprPath.Node),
			}))
		} else {
			LowerValueToTemporary(builder, exprStoreConst(place, last, exprLoc))
		}
		return exprGoto(continuationBlock.Id, exprLoc)
	})
	builder.TerminateWithContinuation(&SequenceTerminal{
		Block:       sequenceBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         exprLoc,
	}, continuationBlock)
	return &LoadLocal{Place: place, Loc: place.Loc}
}

func exprLowerConditionalExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(exprPath.Node)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())
	testBlock := builder.Reserve(BlockKindValue)
	place := buildTemporaryPlace(builder, exprLoc)
	consequentBlock := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		consequentPath := exprPath.Get("consequent")
		consequent := lowerExpressionToTemporary(builder, consequentPath)
		LowerValueToTemporary(builder, exprStoreConst(place, consequent, exprLoc))
		return exprGoto(continuationBlock.Id, LocOrGenerated(consequentPath.Node))
	})
	alternateBlock := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		alternatePath := exprPath.Get("alternate")
		alternate := lowerExpressionToTemporary(builder, alternatePath)
		LowerValueToTemporary(builder, exprStoreConst(place, alternate, exprLoc))
		return exprGoto(continuationBlock.Id, LocOrGenerated(alternatePath.Node))
	})
	builder.TerminateWithContinuation(&TernaryTerminal{
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Test:        testBlock.Id,
		Loc:         exprLoc,
	}, testBlock)
	testPlace := lowerExpressionToTemporary(builder, exprPath.Get("test"))
	builder.TerminateWithContinuation(&BranchTerminal{
		Test:        CopyPlace(testPlace),
		Consequent:  consequentBlock,
		Alternate:   alternateBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         exprLoc,
	}, continuationBlock)
	return &LoadLocal{Place: place, Loc: place.Loc}
}

func exprLowerLogicalExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(exprPath.Node)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())
	testBlock := builder.Reserve(BlockKindValue)
	place := buildTemporaryPlace(builder, exprLoc)
	leftPlace := buildTemporaryPlace(builder, LocOrGenerated(exprPath.Get("left").Node))
	consequent := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		LowerValueToTemporary(builder, exprStoreConst(place, CopyPlace(leftPlace), leftPlace.Loc))
		return exprGoto(continuationBlock.Id, leftPlace.Loc)
	})
	alternate := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		right := lowerExpressionToTemporary(builder, exprPath.Get("right"))
		LowerValueToTemporary(builder, exprStoreConst(place, CopyPlace(right), right.Loc))
		return exprGoto(continuationBlock.Id, right.Loc)
	})
	builder.TerminateWithContinuation(&LogicalTerminal{
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Test:        testBlock.Id,
		Operator:    exprPath.Node.Str("operator"),
		Loc:         exprLoc,
	}, testBlock)
	leftValue := lowerExpressionToTemporary(builder, exprPath.Get("left"))
	builder.Push(&Instruction{
		Id:      MakeInstructionId(0),
		Lvalue:  CopyPlace(leftPlace),
		Value:   &LoadLocal{Place: leftValue, Loc: exprLoc},
		Effects: nil,
		Loc:     exprLoc,
	})
	builder.TerminateWithContinuation(&BranchTerminal{
		Test:        CopyPlace(leftPlace),
		Consequent:  consequent,
		Alternate:   alternate,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         exprLoc,
	}, continuationBlock)
	return &LoadLocal{Place: place, Loc: place.Loc}
}

func exprRemoveLineSuggestion(node *babel.Node) []CompilerSuggestion {
	return []CompilerSuggestion{{
		Description: "Remove this line",
		Range:       [2]int{node.Start, node.End},
		Op:          CompilerSuggestionRemove,
	}}
}

func exprLowerUnaryExpression(builder *HIRBuilder, exprPath *babel.NodePath, exprLoc *SourceLocation) InstructionValue {
	switch exprPath.Node.Str("operator") {
	case "delete":
		argument := exprPath.Get("argument")
		if argument.Is("MemberExpression") {
			lowered := lowerMemberExpression(builder, argument, nil)
			if lowered.PropertyPlace == nil {
				return &PropertyDelete{Object: lowered.Object, Property: lowered.Property, Loc: exprLoc}
			}
			return &ComputedDelete{Object: lowered.Object, Property: lowered.PropertyPlace, Loc: exprLoc}
		}
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "Only object properties can be deleted",
			Category:    ErrorCategorySyntax,
			Loc:         LocOf(exprPath.Node),
			Suggestions: exprRemoveLineSuggestion(exprPath.Node),
		}))
		return &UnsupportedNode{Node: exprPath.Node, Loc: exprLoc}
	case "throw":
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "Throw expressions are not supported",
			Category:    ErrorCategorySyntax,
			Loc:         LocOf(exprPath.Node),
			Suggestions: exprRemoveLineSuggestion(exprPath.Node),
		}))
		return &UnsupportedNode{Node: exprPath.Node, Loc: exprLoc}
	}
	return &UnaryExpression{
		Operator: exprPath.Node.Str("operator"),
		Value:    lowerExpressionToTemporary(builder, exprPath.Get("argument")),
		Loc:      exprLoc,
	}
}

// lowerReorderableExpression lowers an expression that is moved before
// other code (default values, switch case tests), recording a Todo when it
// cannot be reordered safely.
func lowerReorderableExpression(builder *HIRBuilder, expr *babel.NodePath) *Place {
	if !isReorderableExpression(builder, expr, true) {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::node.lowerReorderableExpression) Expression type `" + expr.Type + "` cannot be safely reordered",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(expr.Node),
		}))
	}
	return lowerExpressionToTemporary(builder, expr)
}

// isReorderableExpression reports whether evaluating the expression
// earlier than written cannot change the program's behavior.
func isReorderableExpression(builder *HIRBuilder, expr *babel.NodePath, allowLocalIdentifiers bool) bool {
	switch expr.Node.Type {
	case "Identifier":
		binding := builder.ResolveIdentifier(expr)
		if binding.Kind == "Identifier" {
			return allowLocalIdentifiers
		}
		return true
	case "TSInstantiationExpression":
		return isReorderableExpression(builder, expr.Get("expression"), allowLocalIdentifiers)
	case "RegExpLiteral", "StringLiteral", "NumericLiteral", "NullLiteral", "BooleanLiteral", "BigIntLiteral":
		return true
	case "UnaryExpression":
		switch expr.Node.Str("operator") {
		case "!", "+", "-":
			return isReorderableExpression(builder, expr.Get("argument"), allowLocalIdentifiers)
		}
		return false
	case "TSAsExpression", "TSNonNullExpression", "TypeCastExpression":
		return isReorderableExpression(builder, expr.Get("expression"), allowLocalIdentifiers)
	case "LogicalExpression":
		return isReorderableExpression(builder, expr.Get("left"), allowLocalIdentifiers) &&
			isReorderableExpression(builder, expr.Get("right"), allowLocalIdentifiers)
	case "ConditionalExpression":
		return isReorderableExpression(builder, expr.Get("test"), allowLocalIdentifiers) &&
			isReorderableExpression(builder, expr.Get("consequent"), allowLocalIdentifiers) &&
			isReorderableExpression(builder, expr.Get("alternate"), allowLocalIdentifiers)
	case "ArrayExpression":
		for _, element := range expr.GetList("elements") {
			if !(element.IsExpression() && isReorderableExpression(builder, element, allowLocalIdentifiers)) {
				return false
			}
		}
		return true
	case "ObjectExpression":
		for _, property := range expr.GetList("properties") {
			if !property.Is("ObjectProperty") || property.Node.Bool("computed") {
				return false
			}
			value := property.Get("value")
			if !(value.IsExpression() && isReorderableExpression(builder, value, allowLocalIdentifiers)) {
				return false
			}
		}
		return true
	case "MemberExpression":
		// Loads from a global (for example `case Options.A:`) are allowed;
		// other member expressions are not.
		innerObject := expr
		for innerObject.Is("MemberExpression") {
			innerObject = innerObject.Get("object")
		}
		return innerObject.Is("Identifier") && builder.ResolveIdentifier(innerObject).Kind != "Identifier"
	case "ArrowFunctionExpression":
		body := expr.Get("body")
		if body.Node.Type == "BlockStatement" {
			return len(body.Node.Children("body")) == 0
		}
		if !body.IsExpression() {
			// Upstream's invariant package throws a plain Error here.
			panic("Expected an expression")
		}
		return isReorderableExpression(builder, body, false)
	case "CallExpression", "NewExpression":
		callee := expr.Get("callee")
		if !(callee.IsExpression() && isReorderableExpression(builder, callee, allowLocalIdentifiers)) {
			return false
		}
		for _, arg := range expr.GetList("arguments") {
			if !(arg.IsExpression() && isReorderableExpression(builder, arg, allowLocalIdentifiers)) {
				return false
			}
		}
		return true
	}
	return false
}

// lowerArguments lowers the arguments of a call to places and spreads,
// recording a Todo for other arguments.
func lowerArguments(builder *HIRBuilder, args []*babel.NodePath) []Argument {
	out := []Argument{}
	for _, argPath := range args {
		if argPath.Is("SpreadElement") {
			out = append(out, &SpreadPattern{Place: lowerExpressionToTemporary(builder, argPath.Get("argument"))})
		} else if argPath.IsExpression() {
			out = append(out, lowerExpressionToTemporary(builder, argPath))
		} else {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Handle " + argPath.Type + " arguments in CallExpression",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(argPath.Node),
			}))
		}
	}
	return out
}
