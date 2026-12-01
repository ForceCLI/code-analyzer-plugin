package reactcompiler

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"

// This file holds lowerAssignment and the assignment helpers of
// HIR/BuildHIR.ts, and the AssignmentExpression and UpdateExpression cases
// of lowerExpression.

// assignFollowup is a nested pattern or reassignment that lowerAssignment
// lowers after the destructuring, from the temporary that receives it.
type assignFollowup struct {
	place *Place
	path  *babel.NodePath
}

// lowerAssignment lowers an assignment of value to the lvalue: an
// identifier, a member expression, or an array, object or assignment
// pattern. assignmentKind is "Destructure" or "Assignment".
func lowerAssignment(builder *HIRBuilder, loc *SourceLocation, kind InstructionKind, lvaluePath *babel.NodePath, value *Place, assignmentKind string) InstructionValue {
	lvalueNode := lvaluePath.Node
	switch lvalueNode.Type {
	case "Identifier":
		lvalue := lvaluePath
		place, global := lowerIdentifierForAssignment(builder, loc, kind, lvalue)
		if place == nil && global == nil {
			return &UnsupportedNode{Loc: LocOrGenerated(lvalue.Node), Node: lvalue.Node}
		} else if global != nil {
			temporary := LowerValueToTemporary(builder, &StoreGlobal{Name: *global, Value: value, Loc: loc})
			return &LoadLocal{Place: temporary, Loc: temporary.Loc}
		}
		isHoistedIdentifier := builder.Environment().IsHoistedIdentifier(lvalue.Node)

		var temporary *Place
		if builder.IsContextIdentifier(lvalue) {
			if kind == InstructionKindConst && !isHoistedIdentifier {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "Expected `const` declaration not to be reassigned",
					Category: ErrorCategorySyntax,
					Loc:      LocOf(lvalue.Node),
				}))
			}
			if kind != InstructionKindConst && kind != InstructionKindReassign && kind != InstructionKindLet && kind != InstructionKindFunction {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "Unexpected context variable kind",
					Category: ErrorCategorySyntax,
					Loc:      LocOf(lvalue.Node),
				}))
				temporary = LowerValueToTemporary(builder, &UnsupportedNode{Node: lvalueNode, Loc: LocOrGenerated(lvalueNode)})
			} else {
				temporary = LowerValueToTemporary(builder, &StoreContext{
					Lvalue: LValue{Place: CopyPlace(place), Kind: kind},
					Value:  value,
					Loc:    loc,
				})
			}
		} else {
			typeAnnotation := lvalue.Get("typeAnnotation")
			var typ *babel.Node
			if typeAnnotation.Is("TSTypeAnnotation") {
				typ = typeAnnotation.Get("typeAnnotation").Node
			} else if typeAnnotation.Is("TypeAnnotation") {
				typ = typeAnnotation.Get("typeAnnotation").Node
			}
			temporary = LowerValueToTemporary(builder, &StoreLocal{
				Lvalue: LValue{Place: CopyPlace(place), Kind: kind},
				Value:  value,
				Type:   typ,
				Loc:    loc,
			})
		}
		return &LoadLocal{Place: temporary, Loc: temporary.Loc}
	case "MemberExpression":
		// Parsers allow a member expression only as the target of an
		// assignment expression.
		Invariant(kind == InstructionKindReassign, InvariantOptions{
			Reason: "MemberExpression may only appear in an assignment expression",
			Loc:    LocOrGenerated(lvaluePath.Node),
		})
		lvalue := lvaluePath
		property := lvalue.Get("property")
		object := lowerExpressionToTemporary(builder, lvalue.Get("object"))
		if !lvalue.Node.Bool("computed") || lvalue.Get("property").Is("NumericLiteral") {
			var temporary *Place
			if property.Is("Identifier") {
				temporary = LowerValueToTemporary(builder, &PropertyStore{
					Object:   object,
					Property: MakeStringPropertyLiteral(property.Node.Name()),
					Value:    value,
					Loc:      loc,
				})
			} else if property.Is("NumericLiteral") {
				temporary = LowerValueToTemporary(builder, &PropertyStore{
					Object:   object,
					Property: MakeNumberPropertyLiteral(property.Node.Num("value")),
					Value:    value,
					Loc:      loc,
				})
			} else {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerAssignment) Handle " + property.Type + " properties in MemberExpression",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(property.Node),
				}))
				return &UnsupportedNode{Node: lvalueNode, Loc: loc}
			}
			return &LoadLocal{Place: temporary, Loc: temporary.Loc}
		}
		if !property.IsExpression() {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerAssignment) Expected private name to appear as a non-computed property",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(property.Node),
			}))
			return &UnsupportedNode{Node: lvalueNode, Loc: loc}
		}
		propertyPlace := lowerExpressionToTemporary(builder, property)
		temporary := LowerValueToTemporary(builder, &ComputedStore{
			Object:   object,
			Property: propertyPlace,
			Value:    value,
			Loc:      loc,
		})
		return &LoadLocal{Place: temporary, Loc: temporary.Loc}
	case "ArrayPattern":
		return assignArrayPattern(builder, loc, kind, lvaluePath, value, assignmentKind)
	case "ObjectPattern":
		return assignObjectPattern(builder, loc, kind, lvaluePath, value, assignmentKind)
	case "AssignmentPattern":
		return assignAssignmentPattern(builder, kind, lvaluePath, value, assignmentKind)
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerAssignment) Handle " + lvaluePath.Type + " assignments",
		Category: ErrorCategoryTodo,
		Loc:      LocOf(lvaluePath.Node),
	}))
	return &UnsupportedNode{Node: lvalueNode, Loc: loc}
}

// assignGlobalReassignmentError records the error for a reassignment of a
// global inside a pattern that does not use temporaries.
func assignGlobalReassignmentError(builder *HIRBuilder, node *babel.Node) {
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Category: ErrorCategoryTodo,
		Reason:   "Expected reassignment of globals to enable forceTemporaries",
		Loc:      LocOrGenerated(node),
	}))
}

// assignFollowups lowers the nested assignments of a destructuring.
func assignFollowups(builder *HIRBuilder, loc *SourceLocation, kind InstructionKind, followups []assignFollowup, assignmentKind string) {
	for _, f := range followups {
		followupLoc := LocOf(f.path.Node)
		if followupLoc == nil {
			followupLoc = loc
		}
		lowerAssignment(builder, followupLoc, kind, f.path, f.place, assignmentKind)
	}
}

// assignArrayPattern is the ArrayPattern case of lowerAssignment.
//
// A destructuring holds only declarations or only reassignments (the
// parser enforces it), but nested patterns are lowered as assignments to
// temporaries. So when a reassignment has a nested pattern, or a target
// that is not a local stored with StoreLocal, every item goes through a
// temporary and the reassignments follow the destructuring.
func assignArrayPattern(builder *HIRBuilder, loc *SourceLocation, kind InstructionKind, lvalue *babel.NodePath, value *Place, assignmentKind string) InstructionValue {
	elements := lvalue.GetList("elements")
	items := []Argument{}
	var followups []assignFollowup
	forceTemporaries := false
	if kind == InstructionKindReassign {
		for _, element := range elements {
			if !element.Is("Identifier") {
				forceTemporaries = true
				break
			}
		}
		if !forceTemporaries {
			for _, element := range elements {
				if element.Is("Identifier") &&
					(getStoreKind(builder, element) != "StoreLocal" || builder.ResolveIdentifier(element).Kind != "Identifier") {
					forceTemporaries = true
					break
				}
			}
		}
	}
	for _, element := range elements {
		if element.Node == nil {
			items = append(items, &Hole{})
			continue
		}
		if element.Is("RestElement") {
			argument := element.Get("argument")
			if argument.Is("Identifier") && !forceTemporaries &&
				(assignmentKind == "Assignment" || getStoreKind(builder, argument) == "StoreLocal") {
				identifier, global := lowerIdentifierForAssignment(builder, LocOrGenerated(element.Node), kind, argument)
				if identifier == nil && global == nil {
					continue
				} else if global != nil {
					assignGlobalReassignmentError(builder, element.Node)
					continue
				}
				items = append(items, &SpreadPattern{Place: identifier})
			} else {
				temp := buildTemporaryPlace(builder, LocOrGenerated(element.Node))
				PromoteTemporary(temp.Identifier)
				items = append(items, &SpreadPattern{Place: CopyPlace(temp)})
				followups = append(followups, assignFollowup{place: temp, path: argument})
			}
		} else if element.Is("Identifier") && !forceTemporaries &&
			(assignmentKind == "Assignment" || getStoreKind(builder, element) == "StoreLocal") {
			identifier, global := lowerIdentifierForAssignment(builder, LocOrGenerated(element.Node), kind, element)
			if identifier == nil && global == nil {
				continue
			} else if global != nil {
				assignGlobalReassignmentError(builder, element.Node)
				continue
			}
			items = append(items, identifier)
		} else {
			temp := buildTemporaryPlace(builder, LocOrGenerated(element.Node))
			PromoteTemporary(temp.Identifier)
			items = append(items, CopyPlace(temp))
			followups = append(followups, assignFollowup{place: temp, path: element})
		}
	}
	temporary := LowerValueToTemporary(builder, &Destructure{
		Lvalue: LValuePattern{
			Kind:    kind,
			Pattern: &ArrayPattern{Items: items, Loc: LocOrGenerated(lvalue.Node)},
		},
		Value: value,
		Loc:   loc,
	})
	assignFollowups(builder, loc, kind, followups, assignmentKind)
	return &LoadLocal{Place: temporary, Loc: value.Loc}
}

// assignObjectPattern is the ObjectPattern case of lowerAssignment; see
// assignArrayPattern for the use of temporaries.
func assignObjectPattern(builder *HIRBuilder, loc *SourceLocation, kind InstructionKind, lvalue *babel.NodePath, value *Place, assignmentKind string) InstructionValue {
	propertiesPaths := lvalue.GetList("properties")
	properties := []ObjectPropertyOrSpread{}
	var followups []assignFollowup
	forceTemporaries := false
	if kind == InstructionKindReassign {
		for _, property := range propertiesPaths {
			if property.Is("RestElement") ||
				property.Is("ObjectProperty") &&
					(!property.Get("value").Is("Identifier") ||
						builder.ResolveIdentifier(property.Get("value")).Kind != "Identifier") {
				forceTemporaries = true
				break
			}
		}
	}
	for _, property := range propertiesPaths {
		if property.Is("RestElement") {
			argument := property.Get("argument")
			if !argument.Is("Identifier") {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerAssignment) Handle " + argument.Node.Type + " rest element in ObjectPattern",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(argument.Node),
				}))
				continue
			}
			if forceTemporaries || getStoreKind(builder, argument) == "StoreContext" {
				temp := buildTemporaryPlace(builder, LocOrGenerated(property.Node))
				PromoteTemporary(temp.Identifier)
				properties = append(properties, &SpreadPattern{Place: CopyPlace(temp)})
				followups = append(followups, assignFollowup{place: temp, path: argument})
			} else {
				identifier, global := lowerIdentifierForAssignment(builder, LocOrGenerated(property.Node), kind, argument)
				if identifier == nil && global == nil {
					continue
				} else if global != nil {
					assignGlobalReassignmentError(builder, property.Node)
					continue
				}
				properties = append(properties, &SpreadPattern{Place: identifier})
			}
			continue
		}
		if !property.Is("ObjectProperty") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerAssignment) Handle " + property.Type + " properties in ObjectPattern",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(property.Node),
			}))
			continue
		}
		if property.Node.Bool("computed") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerAssignment) Handle computed properties in ObjectPattern",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(property.Node),
			}))
			continue
		}
		loweredKey := lowerObjectPropertyKey(builder, property)
		if loweredKey == nil {
			continue
		}
		element := property.Get("value")
		if !element.Is("LVal") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerAssignment) Expected object property value to be an LVal, got: " + element.Type,
				Category: ErrorCategoryTodo,
				Loc:      LocOf(element.Node),
			}))
			continue
		}
		if element.Is("Identifier") && !forceTemporaries &&
			(assignmentKind == "Assignment" || getStoreKind(builder, element) == "StoreLocal") {
			identifier, global := lowerIdentifierForAssignment(builder, LocOrGenerated(element.Node), kind, element)
			if identifier == nil && global == nil {
				continue
			} else if global != nil {
				assignGlobalReassignmentError(builder, element.Node)
				continue
			}
			properties = append(properties, &ObjectProperty{Type: "property", Place: identifier, Key: *loweredKey})
		} else {
			temp := buildTemporaryPlace(builder, LocOrGenerated(element.Node))
			PromoteTemporary(temp.Identifier)
			properties = append(properties, &ObjectProperty{Type: "property", Place: CopyPlace(temp), Key: *loweredKey})
			followups = append(followups, assignFollowup{place: temp, path: element})
		}
	}
	temporary := LowerValueToTemporary(builder, &Destructure{
		Lvalue: LValuePattern{
			Kind:    kind,
			Pattern: &ObjectPattern{Properties: properties, Loc: LocOrGenerated(lvalue.Node)},
		},
		Value: value,
		Loc:   loc,
	})
	assignFollowups(builder, loc, kind, followups, assignmentKind)
	return &LoadLocal{Place: temporary, Loc: value.Loc}
}

// assignAssignmentPattern is the AssignmentPattern case of lowerAssignment:
// a temporary receives `value === undefined ? default : value`, and the
// temporary is assigned to the left side.
func assignAssignmentPattern(builder *HIRBuilder, kind InstructionKind, lvalue *babel.NodePath, value *Place, assignmentKind string) InstructionValue {
	loc := LocOrGenerated(lvalue.Node)
	temp := buildTemporaryPlace(builder, loc)

	testBlock := builder.Reserve(BlockKindValue)
	continuationBlock := builder.Reserve(builder.CurrentBlockKind())

	consequent := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		// Evaluation is reordered, so the default value must be one whose
		// evaluation order cannot be observed.
		defaultValue := lowerReorderableExpression(builder, lvalue.Get("right"))
		LowerValueToTemporary(builder, &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(temp)},
			Value:  CopyPlace(defaultValue),
			Type:   nil,
			Loc:    loc,
		})
		return &GotoTerminal{Variant: GotoVariantBreak, Block: continuationBlock.Id, Id: MakeInstructionId(0), Loc: loc}
	})

	alternate := builder.Enter(BlockKindValue, func(BlockId) Terminal {
		LowerValueToTemporary(builder, &StoreLocal{
			Lvalue: LValue{Kind: InstructionKindConst, Place: CopyPlace(temp)},
			Value:  CopyPlace(value),
			Type:   nil,
			Loc:    loc,
		})
		return &GotoTerminal{Variant: GotoVariantBreak, Block: continuationBlock.Id, Id: MakeInstructionId(0), Loc: loc}
	})
	builder.TerminateWithContinuation(&TernaryTerminal{
		Test:        testBlock.Id,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         loc,
	}, testBlock)
	undef := LowerValueToTemporary(builder, &Primitive{Value: babel.Undefined, Loc: loc})
	test := LowerValueToTemporary(builder, &BinaryExpression{
		Left:     CopyPlace(value),
		Operator: "===",
		Right:    CopyPlace(undef),
		Loc:      loc,
	})
	builder.TerminateWithContinuation(&BranchTerminal{
		Test:        CopyPlace(test),
		Consequent:  consequent,
		Alternate:   alternate,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         loc,
	}, continuationBlock)

	return lowerAssignment(builder, loc, kind, lvalue.Get("left"), temp, assignmentKind)
}

// lowerIdentifierForAssignment returns the place, or the name of a global
// (Place | {kind: 'Global', name}); both are nil for null.
func lowerIdentifierForAssignment(builder *HIRBuilder, loc *SourceLocation, kind InstructionKind, path *babel.NodePath) (*Place, *string) {
	binding := builder.ResolveIdentifier(path)
	if binding.Kind != "Identifier" {
		if kind == InstructionKindReassign {
			name := path.Node.Name()
			return nil, &name
		}
		// An internal error: the declaration has no binding.
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerAssignment) Could not find binding for declaration.",
			Category: ErrorCategoryInvariant,
			Loc:      LocOf(path.Node),
		}))
		return nil, nil
	} else if binding.BindingKind == "const" && kind == InstructionKindReassign {
		var description *string
		if binding.Identifier.Name != nil {
			description = Str("`" + binding.Identifier.Name.Value + "` is declared as const")
		}
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "Cannot reassign a `const` variable",
			Category:    ErrorCategorySyntax,
			Loc:         LocOf(path.Node),
			Description: description,
		}))
		return nil, nil
	}
	return &Place{
		Identifier: binding.Identifier,
		Effect:     EffectUnknown,
		Reactive:   false,
		Loc:        loc,
	}, nil
}

// getStoreKind is "StoreContext" for a context variable and "StoreLocal"
// otherwise.
func getStoreKind(builder *HIRBuilder, identifier *babel.NodePath) string {
	if builder.IsContextIdentifier(identifier) {
		return "StoreContext"
	}
	return "StoreLocal"
}

// getLoadKind is "LoadContext" for a context variable and "LoadLocal"
// otherwise.
func getLoadKind(builder *HIRBuilder, identifier *babel.NodePath) string {
	if builder.IsContextIdentifier(identifier) {
		return "LoadContext"
	}
	return "LoadLocal"
}

// assignCompoundOperators maps the compound assignment operators to their
// binary operators.
var assignCompoundOperators = map[string]string{
	"+=":   "+",
	"-=":   "-",
	"/=":   "/",
	"%=":   "%",
	"*=":   "*",
	"**=":  "**",
	"&=":   "&",
	"|=":   "|",
	">>=":  ">>",
	">>>=": ">>>",
	"<<=":  "<<",
	"^=":   "^",
}

// lowerAssignmentExpression is the AssignmentExpression case of
// lowerExpression.
func lowerAssignmentExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	expr := exprPath
	operator := expr.Node.Str("operator")

	if operator == "=" {
		left := expr.Get("left")
		if left.Is("LVal") {
			assignmentKind := "Assignment"
			if left.Is("ArrayPattern") || left.Is("ObjectPattern") {
				assignmentKind = "Destructure"
			}
			return lowerAssignment(builder, LocOrGenerated(left.Node), InstructionKindReassign, left,
				lowerExpressionToTemporary(builder, expr.Get("right")), assignmentKind)
		}
		// An optional member expression on the left side of an assignment
		// is a stage 1 proposal that the compiler does not support.
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "(BuildHIR::lowerExpression) Unsupported syntax on the left side of an AssignmentExpression",
			Description: Str("Expected an LVal, got: " + left.Type),
			Category:    ErrorCategoryTodo,
			Loc:         LocOf(left.Node),
		}))
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	}

	binaryOperator, ok := assignCompoundOperators[operator]
	if !ok {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerExpression) Handle " + operator + " operators in AssignmentExpression",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(expr.Node),
		}))
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	}
	left := expr.Get("left")
	leftNode := left.Node
	switch leftNode.Type {
	case "Identifier":
		leftExpr := left
		leftPlace := lowerExpressionToTemporary(builder, leftExpr)
		right := lowerExpressionToTemporary(builder, expr.Get("right"))
		binaryPlace := LowerValueToTemporary(builder, &BinaryExpression{
			Operator: binaryOperator,
			Left:     leftPlace,
			Right:    right,
			Loc:      exprLoc,
		})
		binding := builder.ResolveIdentifier(leftExpr)
		if binding.Kind == "Identifier" {
			identifier := lowerIdentifier(builder, leftExpr)
			if getStoreKind(builder, leftExpr) == "StoreLocal" {
				LowerValueToTemporary(builder, &StoreLocal{
					Lvalue: LValue{Place: CopyPlace(identifier), Kind: InstructionKindReassign},
					Value:  CopyPlace(binaryPlace),
					Type:   nil,
					Loc:    exprLoc,
				})
				return &LoadLocal{Place: identifier, Loc: exprLoc}
			}
			LowerValueToTemporary(builder, &StoreContext{
				Lvalue: LValue{Place: CopyPlace(identifier), Kind: InstructionKindReassign},
				Value:  CopyPlace(binaryPlace),
				Loc:    exprLoc,
			})
			return &LoadContext{Place: identifier, Loc: exprLoc}
		}
		temporary := LowerValueToTemporary(builder, &StoreGlobal{
			Name:  leftExpr.Node.Name(),
			Value: CopyPlace(binaryPlace),
			Loc:   exprLoc,
		})
		return &LoadLocal{Place: temporary, Loc: temporary.Loc}
	case "MemberExpression":
		// a.b.c += <right>
		leftExpr := left
		lowered := lowerMemberExpression(builder, leftExpr, nil)

		previousValuePlace := LowerValueToTemporary(builder, lowered.Value)
		newValuePlace := LowerValueToTemporary(builder, &BinaryExpression{
			Operator: binaryOperator,
			Left:     CopyPlace(previousValuePlace),
			Right:    lowerExpressionToTemporary(builder, expr.Get("right")),
			Loc:      LocOrGenerated(leftExpr.Node),
		})

		if lowered.PropertyPlace == nil {
			return &PropertyStore{
				Object:   CopyPlace(lowered.Object),
				Property: lowered.Property,
				Value:    CopyPlace(newValuePlace),
				Loc:      LocOrGenerated(leftExpr.Node),
			}
		}
		return &ComputedStore{
			Object:   CopyPlace(lowered.Object),
			Property: CopyPlace(lowered.PropertyPlace),
			Value:    CopyPlace(newValuePlace),
			Loc:      LocOrGenerated(leftExpr.Node),
		}
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerExpression) Expected Identifier or MemberExpression, got " + expr.Type + " lval in AssignmentExpression",
		Category: ErrorCategoryTodo,
		Loc:      LocOf(expr.Node),
	}))
	return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
}

// lowerUpdateExpression is the UpdateExpression case of lowerExpression.
func lowerUpdateExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	expr := exprPath
	argument := expr.Get("argument")
	if argument.Is("MemberExpression") {
		binaryOperator := "-"
		if expr.Node.Str("operator") == "++" {
			binaryOperator = "+"
		}
		leftExpr := argument
		lowered := lowerMemberExpression(builder, leftExpr, nil)

		previousValuePlace := LowerValueToTemporary(builder, lowered.Value)
		updatedValue := LowerValueToTemporary(builder, &BinaryExpression{
			Operator: binaryOperator,
			Left:     CopyPlace(previousValuePlace),
			Right:    LowerValueToTemporary(builder, &Primitive{Value: float64(1), Loc: GeneratedSource}),
			Loc:      LocOrGenerated(leftExpr.Node),
		})

		var newValuePlace *Place
		if lowered.PropertyPlace == nil {
			newValuePlace = LowerValueToTemporary(builder, &PropertyStore{
				Object:   CopyPlace(lowered.Object),
				Property: lowered.Property,
				Value:    CopyPlace(updatedValue),
				Loc:      LocOrGenerated(leftExpr.Node),
			})
		} else {
			newValuePlace = LowerValueToTemporary(builder, &ComputedStore{
				Object:   CopyPlace(lowered.Object),
				Property: CopyPlace(lowered.PropertyPlace),
				Value:    CopyPlace(updatedValue),
				Loc:      LocOrGenerated(leftExpr.Node),
			})
		}

		place := CopyPlace(previousValuePlace)
		if expr.Node.Bool("prefix") {
			place = CopyPlace(newValuePlace)
		}
		return &LoadLocal{Place: place, Loc: exprLoc}
	}
	if !argument.Is("Identifier") {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerExpression) Handle UpdateExpression with " + argument.Type + " argument",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(exprPath.Node),
		}))
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	} else if builder.IsContextIdentifier(argument) {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerExpression) Handle UpdateExpression to variables captured within lambdas.",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(exprPath.Node),
		}))
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	}
	lvalue, global := lowerIdentifierForAssignment(builder, LocOrGenerated(argument.Node), InstructionKindReassign, argument)
	if lvalue == nil && global == nil {
		// lowerIdentifierForAssignment records an error when it returns
		// null; this checks that it did.
		if !builder.Environment().HasErrors() {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Found an invalid UpdateExpression without a previously reported error",
				Category: ErrorCategoryInvariant,
				Loc:      exprLoc,
			}))
		}
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	} else if global != nil {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerExpression) Support UpdateExpression where argument is a global",
			Category: ErrorCategoryTodo,
			Loc:      exprLoc,
		}))
		return &UnsupportedNode{Node: exprNode, Loc: exprLoc}
	}
	value := lowerIdentifier(builder, argument)
	if expr.Node.Bool("prefix") {
		return &PrefixUpdate{Lvalue: lvalue, Operation: expr.Node.Str("operator"), Value: value, Loc: exprLoc}
	}
	return &PostfixUpdate{Lvalue: lvalue, Operation: expr.Node.Str("operator"), Value: value, Loc: exprLoc}
}
