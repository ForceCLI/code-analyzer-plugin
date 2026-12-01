package reactcompiler

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is lowerStatement of HIR/BuildHIR.ts.

// lowerStatement lowers a statement; label "" is null.
func lowerStatement(builder *HIRBuilder, stmtPath *babel.NodePath, label string) {
	stmtNode := stmtPath.Node
	switch stmtNode.Type {
	case "ThrowStatement":
		value := lowerExpressionToTemporary(builder, stmtPath.Get("argument"))
		if handler := builder.ResolveThrowHandler(); handler != nil {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerStatement) Support ThrowStatement inside of try/catch",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(stmtNode),
			}))
		}
		builder.Terminate(&ThrowTerminal{
			Value: value,
			Id:    MakeInstructionId(0),
			Loc:   LocOrGenerated(stmtNode),
		}, BlockKindBlock)
		return
	case "ReturnStatement":
		argument := stmtPath.Get("argument")
		var value *Place
		if argument.Node == nil {
			value = LowerValueToTemporary(builder, &Primitive{Value: babel.Undefined, Loc: GeneratedSource})
		} else {
			value = lowerExpressionToTemporary(builder, argument)
		}
		builder.Terminate(&ReturnTerminal{
			ReturnVariant: ReturnVariantExplicit,
			Loc:           LocOrGenerated(stmtNode),
			Value:         value,
			Id:            MakeInstructionId(0),
			Effects:       nil,
		}, BlockKindBlock)
		return
	case "IfStatement":
		continuationBlock := builder.Reserve(BlockKindBlock)
		consequentBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
			consequent := stmtPath.Get("consequent")
			lowerStatement(builder, consequent, "")
			return &GotoTerminal{
				Block:   continuationBlock.Id,
				Variant: GotoVariantBreak,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(consequent.Node),
			}
		})
		var alternateBlock BlockId
		alternate := stmtPath.Get("alternate")
		if alternate.Node != nil {
			alternateBlock = builder.Enter(BlockKindBlock, func(BlockId) Terminal {
				lowerStatement(builder, alternate, "")
				return &GotoTerminal{
					Block:   continuationBlock.Id,
					Variant: GotoVariantBreak,
					Id:      MakeInstructionId(0),
					Loc:     LocOrGenerated(alternate.Node),
				}
			})
		} else {
			alternateBlock = continuationBlock.Id
		}
		test := lowerExpressionToTemporary(builder, stmtPath.Get("test"))
		builder.TerminateWithContinuation(&IfTerminal{
			Test:        test,
			Consequent:  consequentBlock,
			Alternate:   alternateBlock,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         LocOrGenerated(stmtNode),
		}, continuationBlock)
		return
	case "BlockStatement":
		stmtLowerBlockStatement(builder, stmtPath)
		return
	case "BreakStatement":
		block := builder.LookupBreak(stmtLabelName(stmtNode))
		builder.Terminate(&GotoTerminal{
			Block:   block,
			Variant: GotoVariantBreak,
			Id:      MakeInstructionId(0),
			Loc:     LocOrGenerated(stmtNode),
		}, BlockKindBlock)
		return
	case "ContinueStatement":
		block := builder.LookupContinue(stmtLabelName(stmtNode))
		builder.Terminate(&GotoTerminal{
			Block:   block,
			Variant: GotoVariantContinue,
			Id:      MakeInstructionId(0),
			Loc:     LocOrGenerated(stmtNode),
		}, BlockKindBlock)
		return
	case "ForStatement":
		stmtLowerForStatement(builder, stmtPath, label)
		return
	case "WhileStatement":
		conditionalBlock := builder.Reserve(BlockKindLoop)
		continuationBlock := builder.Reserve(BlockKindBlock)
		loopBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
			var terminal Terminal
			builder.Loop(label, conditionalBlock.Id, continuationBlock.Id, func() {
				body := stmtPath.Get("body")
				lowerStatement(builder, body, "")
				terminal = &GotoTerminal{
					Block:   conditionalBlock.Id,
					Variant: GotoVariantContinue,
					Id:      MakeInstructionId(0),
					Loc:     LocOrGenerated(body.Node),
				}
			})
			return terminal
		})
		loc := LocOrGenerated(stmtNode)
		builder.TerminateWithContinuation(&WhileTerminal{
			Loc:         loc,
			Test:        conditionalBlock.Id,
			Loop:        loopBlock,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
		}, conditionalBlock)
		test := lowerExpressionToTemporary(builder, stmtPath.Get("test"))
		builder.TerminateWithContinuation(&BranchTerminal{
			Test:        test,
			Consequent:  loopBlock,
			Alternate:   continuationBlock.Id,
			Fallthrough: conditionalBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         LocOrGenerated(stmtNode),
		}, continuationBlock)
		return
	case "LabeledStatement":
		label := stmtNode.Child("label").Name()
		body := stmtPath.Get("body")
		switch body.Node.Type {
		case "ForInStatement", "ForOfStatement", "ForStatement", "WhileStatement", "DoWhileStatement":
			// Labeled loops pass the label down, because of continue.
			lowerStatement(builder, stmtPath.Get("body"), label)
		default:
			// Other statements get a continuation block that break can
			// target; the label is not passed down.
			continuationBlock := builder.Reserve(BlockKindBlock)
			block := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
				body := stmtPath.Get("body")
				builder.Label(label, continuationBlock.Id, func() {
					lowerStatement(builder, body, "")
				})
				return &GotoTerminal{
					Block:   continuationBlock.Id,
					Variant: GotoVariantBreak,
					Id:      MakeInstructionId(0),
					Loc:     LocOrGenerated(body.Node),
				}
			})
			builder.TerminateWithContinuation(&LabelTerminal{
				Block:       block,
				Fallthrough: continuationBlock.Id,
				Id:          MakeInstructionId(0),
				Loc:         LocOrGenerated(stmtNode),
			}, continuationBlock)
		}
		return
	case "SwitchStatement":
		stmtLowerSwitchStatement(builder, stmtPath, label)
		return
	case "VariableDeclaration":
		stmtLowerVariableDeclaration(builder, stmtPath)
		return
	case "ExpressionStatement":
		lowerExpressionToTemporary(builder, stmtPath.Get("expression"))
		return
	case "DoWhileStatement":
		conditionalBlock := builder.Reserve(BlockKindLoop)
		continuationBlock := builder.Reserve(BlockKindBlock)
		loopBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
			var terminal Terminal
			builder.Loop(label, conditionalBlock.Id, continuationBlock.Id, func() {
				body := stmtPath.Get("body")
				lowerStatement(builder, body, "")
				terminal = &GotoTerminal{
					Block:   conditionalBlock.Id,
					Variant: GotoVariantContinue,
					Id:      MakeInstructionId(0),
					Loc:     LocOrGenerated(body.Node),
				}
			})
			return terminal
		})
		loc := LocOrGenerated(stmtNode)
		builder.TerminateWithContinuation(&DoWhileTerminal{
			Loc:         loc,
			Test:        conditionalBlock.Id,
			Loop:        loopBlock,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
		}, conditionalBlock)
		test := lowerExpressionToTemporary(builder, stmtPath.Get("test"))
		builder.TerminateWithContinuation(&BranchTerminal{
			Test:        test,
			Consequent:  loopBlock,
			Alternate:   continuationBlock.Id,
			Fallthrough: conditionalBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         loc,
		}, continuationBlock)
		return
	case "FunctionDeclaration":
		stmtPath.Skip()
		Invariant(stmtPath.Get("id").Type == "Identifier", InvariantOptions{
			Reason: "function declarations must have a name",
			Loc:    LocOrGenerated(stmtNode),
		})
		id := stmtPath.Get("id")
		fn := LowerValueToTemporary(builder, lowerFunctionToValue(builder, stmtPath))
		lowerAssignment(builder, LocOrGenerated(stmtNode), InstructionKindFunction, id, fn, "Assignment")
		return
	case "ForOfStatement":
		stmtLowerForOfStatement(builder, stmtPath, label)
		return
	case "ForInStatement":
		stmtLowerForInStatement(builder, stmtPath, label)
		return
	case "DebuggerStatement":
		loc := LocOrGenerated(stmtNode)
		builder.Push(&Instruction{
			Id:      MakeInstructionId(0),
			Lvalue:  buildTemporaryPlace(builder, loc),
			Value:   &Debugger{Loc: loc},
			Effects: nil,
			Loc:     loc,
		})
		return
	case "EmptyStatement":
		return
	case "TryStatement":
		stmtLowerTryStatement(builder, stmtPath)
		return
	case "WithStatement":
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "JavaScript 'with' syntax is not supported",
			Description: Str("'with' syntax is considered deprecated and removed from JavaScript standards, consider alternatives"),
			Category:    ErrorCategoryUnsupportedSyntax,
			Loc:         LocOf(stmtNode),
		}))
		LowerValueToTemporary(builder, &UnsupportedNode{Loc: LocOrGenerated(stmtNode), Node: stmtNode})
		return
	case "ClassDeclaration":
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "Inline `class` declarations are not supported",
			Description: Str("Move class declarations outside of components/hooks"),
			Category:    ErrorCategoryUnsupportedSyntax,
			Loc:         LocOf(stmtNode),
		}))
		LowerValueToTemporary(builder, &UnsupportedNode{Loc: LocOrGenerated(stmtNode), Node: stmtNode})
		return
	case "EnumDeclaration", "TSEnumDeclaration":
		LowerValueToTemporary(builder, &UnsupportedNode{Loc: LocOrGenerated(stmtNode), Node: stmtNode})
		return
	case "ExportAllDeclaration", "ExportDefaultDeclaration", "ExportNamedDeclaration", "ImportDeclaration",
		"TSExportAssignment", "TSImportEqualsDeclaration":
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "JavaScript `import` and `export` statements may only appear at the top level of a module",
			Category: ErrorCategorySyntax,
			Loc:      LocOf(stmtNode),
		}))
		LowerValueToTemporary(builder, &UnsupportedNode{Loc: LocOrGenerated(stmtNode), Node: stmtNode})
		return
	case "TSNamespaceExportDeclaration":
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "TypeScript `namespace` statements may only appear at the top level of a module",
			Category: ErrorCategorySyntax,
			Loc:      LocOf(stmtNode),
		}))
		LowerValueToTemporary(builder, &UnsupportedNode{Loc: LocOrGenerated(stmtNode), Node: stmtNode})
		return
	case "DeclareClass", "DeclareExportAllDeclaration", "DeclareExportDeclaration", "DeclareFunction",
		"DeclareInterface", "DeclareModule", "DeclareModuleExports", "DeclareOpaqueType", "DeclareTypeAlias",
		"DeclareVariable", "InterfaceDeclaration", "OpaqueType", "TSDeclareFunction", "TSInterfaceDeclaration",
		"TSModuleDeclaration", "TSTypeAliasDeclaration", "TypeAlias":
		// Type declarations are not kept.
		return
	}
	// assertExhaustive throws a plain Error, which is not a CompilerError.
	panic(fmt.Errorf("Unsupported statement kind '%s'", stmtNode.Type))
}

// stmtLabelName is stmt.node.label?.name ?? null, with "" for null.
func stmtLabelName(node *babel.Node) string {
	if l := node.Child("label"); l != nil {
		return l.Name()
	}
	return ""
}

func stmtLowerBlockStatement(builder *HIRBuilder, stmtPath *babel.NodePath) {
	statements := stmtPath.GetList("body")
	// The hoistable identifiers declared in this block's own scope.
	hoistableIdentifiers := NewJSSet[*babel.Node]()
	bindings := stmtPath.Scope.Bindings
	for _, name := range bindings.Keys() {
		binding, _ := bindings.Get(name)
		// References to parameters never need to be hoisted.
		if binding != nil && binding.Kind != "param" {
			hoistableIdentifiers.Add(binding.Identifier)
		}
	}

	for _, s := range statements {
		willHoist := NewJSSet[*babel.NodePath]()
		// A hoistable identifier seen before its declaration is hoisted
		// just before the statement that references it.
		fnDepth := 0
		if s.Is("FunctionDeclaration") {
			fnDepth = 1
		}
		enterFn := func(*babel.NodePath, any) { fnDepth++ }
		exitFn := func(*babel.NodePath, any) { fnDepth-- }
		visitor := babel.NewVisitor()
		for _, key := range []string{"FunctionExpression", "FunctionDeclaration", "ArrowFunctionExpression", "ObjectMethod"} {
			visitor.Enter(key, enterFn).Exit(key, exitFn)
		}
		visitor.Enter("Identifier", func(id *babel.NodePath, _ any) {
			// isReferencedIdentifier returns false for reassignments.
			if !id.IsReferencedIdentifier() && id.Parent.Type != "AssignmentExpression" {
				return
			}
			binding := id.Scope.GetBinding(id.Node.Name())
			// A declaration can be hoisted if the reference is inside an
			// inner function or the declaration itself is hoistable.
			if binding != nil && hoistableIdentifiers.Has(binding.Identifier) && (fnDepth > 0 || binding.Kind == "hoisted") {
				willHoist.Add(id)
			}
		})
		s.Traverse(visitor, nil)
		// Once the declaration is visited it needs no hoisting.
		s.Traverse(babel.NewVisitor().Enter("Identifier", func(path *babel.NodePath, _ any) {
			if hoistableIdentifiers.Has(path.Node) {
				hoistableIdentifiers.Delete(path.Node)
			}
		}), nil)

		for id := range willHoist.All() {
			binding := stmtPath.Scope.GetBinding(id.Node.Name())
			Invariant(binding != nil, InvariantOptions{
				Reason:      "Expected to find binding for hoisted identifier",
				Description: Str("Could not find a binding for " + id.Node.Name()),
				Loc:         LocOrGenerated(id.Node),
			})
			if builder.Environment().IsHoistedIdentifier(binding.Identifier) {
				continue
			}
			var kind InstructionKind
			switch {
			case binding.Kind == "const" || binding.Kind == "var":
				kind = InstructionKindHoistedConst
			case binding.Kind == "let":
				kind = InstructionKindHoistedLet
			case binding.Path.Is("FunctionDeclaration"):
				kind = InstructionKindHoistedFunction
			case !binding.Path.Is("VariableDeclarator"):
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Category:    ErrorCategoryTodo,
					Reason:      "Unsupported declaration type for hoisting",
					Description: Str("variable \"" + binding.Identifier.Name() + "\" declared with " + binding.Path.Type),
					Loc:         LocOrGenerated(id.ParentPath.Node),
				}))
				continue
			default:
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Category:    ErrorCategoryTodo,
					Reason:      "Handle non-const declarations for hoisting",
					Description: Str("variable \"" + binding.Identifier.Name() + "\" declared with " + binding.Kind),
					Loc:         LocOrGenerated(id.ParentPath.Node),
				}))
				continue
			}

			identifier := builder.ResolveIdentifier(id)
			Invariant(identifier.Kind == "Identifier", InvariantOptions{
				Reason: "Expected hoisted binding to be a local identifier, not a global",
				Loc:    LocOrGenerated(id.Node),
			})
			place := &Place{
				Effect:     EffectUnknown,
				Identifier: identifier.Identifier,
				Reactive:   false,
				Loc:        LocOrGenerated(id.Node),
			}
			LowerValueToTemporary(builder, &DeclareContext{
				Lvalue: LValue{Kind: kind, Place: place},
				Loc:    LocOrGenerated(id.Node),
			})
			builder.Environment().AddHoistedIdentifier(binding.Identifier)
		}
		lowerStatement(builder, s, "")
	}
}

func stmtLowerForStatement(builder *HIRBuilder, stmtPath *babel.NodePath, label string) {
	stmtNode := stmtPath.Node
	testBlock := builder.Reserve(BlockKindLoop)
	continuationBlock := builder.Reserve(BlockKindBlock)

	initBlock := builder.Enter(BlockKindLoop, func(BlockId) Terminal {
		init := stmtPath.Get("init")
		if init.Node == nil {
			// A placeholder keeps the init block from being empty.
			LowerValueToTemporary(builder, &Primitive{Value: babel.Undefined, Loc: LocOrGenerated(stmtNode)})
			return &GotoTerminal{
				Block:   testBlock.Id,
				Variant: GotoVariantBreak,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(stmtNode),
			}
		}
		if !init.Is("VariableDeclaration") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerStatement) Handle non-variable initialization in ForStatement",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(stmtNode),
			}))
			if init.IsExpression() {
				lowerExpressionToTemporary(builder, init)
			}
			return &GotoTerminal{
				Block:   testBlock.Id,
				Variant: GotoVariantBreak,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(init.Node),
			}
		}
		lowerStatement(builder, init, "")
		return &GotoTerminal{
			Block:   testBlock.Id,
			Variant: GotoVariantBreak,
			Id:      MakeInstructionId(0),
			Loc:     LocOrGenerated(init.Node),
		}
	})

	var updateBlock *BlockId
	update := stmtPath.Get("update")
	if update.Node != nil {
		u := builder.Enter(BlockKindLoop, func(BlockId) Terminal {
			lowerExpressionToTemporary(builder, update)
			return &GotoTerminal{
				Block:   testBlock.Id,
				Variant: GotoVariantBreak,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(update.Node),
			}
		})
		updateBlock = &u
	}
	continueTarget := testBlock.Id
	if updateBlock != nil {
		continueTarget = *updateBlock
	}

	bodyBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
		var terminal Terminal
		builder.Loop(label, continueTarget, continuationBlock.Id, func() {
			body := stmtPath.Get("body")
			lowerStatement(builder, body, "")
			terminal = &GotoTerminal{
				Block:   continueTarget,
				Variant: GotoVariantContinue,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(body.Node),
			}
		})
		return terminal
	})

	builder.TerminateWithContinuation(&ForTerminal{
		Loc:         LocOrGenerated(stmtNode),
		Init:        initBlock,
		Test:        testBlock.Id,
		Update:      updateBlock,
		Loop:        bodyBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
	}, testBlock)

	test := stmtPath.Get("test")
	if test.Node == nil {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerStatement) Handle empty test in ForStatement",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(stmtNode),
		}))
		// for(;;) is lowered as while(true).
		builder.TerminateWithContinuation(&BranchTerminal{
			Test:        LowerValueToTemporary(builder, &Primitive{Value: true, Loc: LocOrGenerated(stmtNode)}),
			Consequent:  bodyBlock,
			Alternate:   continuationBlock.Id,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         LocOrGenerated(stmtNode),
		}, continuationBlock)
	} else {
		builder.TerminateWithContinuation(&BranchTerminal{
			Test:        lowerExpressionToTemporary(builder, test),
			Consequent:  bodyBlock,
			Alternate:   continuationBlock.Id,
			Fallthrough: continuationBlock.Id,
			Id:          MakeInstructionId(0),
			Loc:         LocOrGenerated(stmtNode),
		}, continuationBlock)
	}
}

func stmtLowerSwitchStatement(builder *HIRBuilder, stmtPath *babel.NodePath, label string) {
	continuationBlock := builder.Reserve(BlockKindBlock)
	// The goto target of a case that falls through: the continuation for
	// the last case, then each case's block as the cases are lowered in
	// reverse order.
	ft := continuationBlock.Id
	var cases []*Case
	hasDefault := false
	casePaths := stmtPath.GetList("cases")
	for ii := len(casePaths) - 1; ii >= 0; ii-- {
		case_ := stmtPath.GetList("cases")[ii]
		testExpr := case_.Get("test")
		if testExpr.Node == nil {
			if hasDefault {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "Expected at most one `default` branch in a switch statement, this code should have failed to parse",
					Category: ErrorCategorySyntax,
					Loc:      LocOf(case_.Node),
				}))
				break
			}
			hasDefault = true
		}
		target := ft
		block := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
			var terminal Terminal
			builder.Switch(label, continuationBlock.Id, func() {
				for _, consequent := range case_.GetList("consequent") {
					lowerStatement(builder, consequent, "")
				}
				// Every case ends in a goto to the next block; after an
				// explicit break it is dead code, which is pruned later.
				terminal = &GotoTerminal{
					Block:   target,
					Variant: GotoVariantBreak,
					Id:      MakeInstructionId(0),
					Loc:     LocOrGenerated(case_.Node),
				}
			})
			return terminal
		})
		var test *Place
		if testExpr.Node != nil {
			test = lowerReorderableExpression(builder, testExpr)
		}
		cases = append(cases, &Case{Test: test, Block: block})
		ft = block
	}
	// Put the cases back in source order.
	for i, j := 0, len(cases)-1; i < j; i, j = i+1, j-1 {
		cases[i], cases[j] = cases[j], cases[i]
	}
	// Without a default case, execution may skip every case.
	if !hasDefault {
		cases = append(cases, &Case{Test: nil, Block: continuationBlock.Id})
	}
	test := lowerExpressionToTemporary(builder, stmtPath.Get("discriminant"))
	builder.TerminateWithContinuation(&SwitchTerminal{
		Test:        test,
		Cases:       cases,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
		Loc:         LocOrGenerated(stmtPath.Node),
	}, continuationBlock)
}

func stmtLowerVariableDeclaration(builder *HIRBuilder, stmtPath *babel.NodePath) {
	stmtNode := stmtPath.Node
	nodeKind := stmtNode.Str("kind")
	if nodeKind == "var" {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerStatement) Handle " + nodeKind + " kinds in VariableDeclaration",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(stmtNode),
		}))
		// var is lowered as let so that references to the variable work.
	}
	kind := InstructionKindConst
	if nodeKind == "let" || nodeKind == "var" {
		kind = InstructionKindLet
	}
	for _, declaration := range stmtPath.GetList("declarations") {
		id := declaration.Get("id")
		init := declaration.Get("init")
		if init.Node != nil {
			value := lowerExpressionToTemporary(builder, init)
			assignmentKind := "Assignment"
			if id.Is("ObjectPattern") || id.Is("ArrayPattern") {
				assignmentKind = "Destructure"
			}
			lowerAssignment(builder, LocOrGenerated(stmtNode), kind, id, value, assignmentKind)
		} else if id.Is("Identifier") {
			binding := builder.ResolveIdentifier(id)
			if binding.Kind != "Identifier" {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerAssignment) Could not find binding for declaration.",
					Category: ErrorCategoryInvariant,
					Loc:      LocOf(id.Node),
				}))
				continue
			}
			place := &Place{
				Effect:     EffectUnknown,
				Identifier: binding.Identifier,
				Reactive:   false,
				Loc:        LocOrGenerated(id.Node),
			}
			if builder.IsContextIdentifier(id) {
				if kind == InstructionKindConst {
					declRangeStart := declaration.ParentPath.Node.Start
					builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
						Reason:   "Expect `const` declaration not to be reassigned",
						Category: ErrorCategorySyntax,
						Loc:      LocOf(id.Node),
						Suggestions: []CompilerSuggestion{{
							Description: "Change to a `let` declaration",
							Op:          CompilerSuggestionReplace,
							// "const".length
							Range: [2]int{declRangeStart, declRangeStart + 5},
							Text:  "let",
						}},
					}))
				}
				LowerValueToTemporary(builder, &DeclareContext{
					Lvalue: LValue{Kind: InstructionKindLet, Place: place},
					Loc:    LocOrGenerated(id.Node),
				})
			} else {
				typeAnnotation := id.Get("typeAnnotation")
				var typ *babel.Node
				if typeAnnotation.Is("TSTypeAnnotation") || typeAnnotation.Is("TypeAnnotation") {
					typ = typeAnnotation.Get("typeAnnotation").Node
				}
				LowerValueToTemporary(builder, &DeclareLocal{
					Lvalue: LValue{Kind: kind, Place: place},
					Type:   typ,
					Loc:    LocOrGenerated(id.Node),
				})
			}
		} else {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:      "Expected variable declaration to be an identifier if no initializer was provided",
				Description: Str("Got a `" + id.Type + "`"),
				Category:    ErrorCategorySyntax,
				Loc:         LocOf(stmtNode),
			}))
		}
	}
}

func stmtLowerForOfStatement(builder *HIRBuilder, stmtPath *babel.NodePath, label string) {
	stmtNode := stmtPath.Node
	continuationBlock := builder.Reserve(BlockKindBlock)
	initBlock := builder.Reserve(BlockKindLoop)
	testBlock := builder.Reserve(BlockKindLoop)

	if stmtNode.Bool("await") {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerStatement) Handle for-await loops",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(stmtNode),
		}))
		return
	}

	loopBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
		var terminal Terminal
		builder.Loop(label, initBlock.Id, continuationBlock.Id, func() {
			body := stmtPath.Get("body")
			lowerStatement(builder, body, "")
			terminal = &GotoTerminal{
				Block:   initBlock.Id,
				Variant: GotoVariantContinue,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(body.Node),
			}
		})
		return terminal
	})

	loc := LocOrGenerated(stmtNode)
	value := lowerExpressionToTemporary(builder, stmtPath.Get("right"))
	builder.TerminateWithContinuation(&ForOfTerminal{
		Loc:         loc,
		Init:        initBlock.Id,
		Test:        testBlock.Id,
		Loop:        loopBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
	}, initBlock)

	// The init of a for-of combines the left side and the right side: an
	// iterator is created here and advanced in the test block.
	iterator := LowerValueToTemporary(builder, &GetIterator{
		Loc:        value.Loc,
		Collection: CopyPlace(value),
	})
	builder.TerminateWithContinuation(&GotoTerminal{
		Id:      MakeInstructionId(0),
		Block:   testBlock.Id,
		Variant: GotoVariantBreak,
		Loc:     LocOrGenerated(stmtNode),
	}, testBlock)

	left := stmtPath.Get("left")
	leftLoc := LocOrGenerated(left.Node)
	var test *Place
	advanceIterator := LowerValueToTemporary(builder, &IteratorNext{
		Loc:        leftLoc,
		Iterator:   CopyPlace(iterator),
		Collection: CopyPlace(value),
	})
	if left.Is("VariableDeclaration") {
		declarations := left.GetList("declarations")
		Invariant(len(declarations) == 1, InvariantOptions{
			Reason: "Expected only one declaration in the init of a ForOfStatement, got " + itoa(len(declarations)),
			Loc:    LocOrGenerated(left.Node),
		})
		id := declarations[0].Get("id")
		assign := lowerAssignment(builder, leftLoc, InstructionKindLet, id, advanceIterator, "Assignment")
		test = LowerValueToTemporary(builder, assign)
	} else {
		Invariant(left.Is("LVal"), InvariantOptions{
			Reason: "Expected ForOf init to be a variable declaration or lval",
			Loc:    leftLoc,
		})
		assign := lowerAssignment(builder, leftLoc, InstructionKindReassign, left, advanceIterator, "Assignment")
		test = LowerValueToTemporary(builder, assign)
	}
	builder.TerminateWithContinuation(&BranchTerminal{
		Id:          MakeInstructionId(0),
		Test:        test,
		Consequent:  loopBlock,
		Alternate:   continuationBlock.Id,
		Loc:         LocOrGenerated(stmtNode),
		Fallthrough: continuationBlock.Id,
	}, continuationBlock)
}

func stmtLowerForInStatement(builder *HIRBuilder, stmtPath *babel.NodePath, label string) {
	stmtNode := stmtPath.Node
	continuationBlock := builder.Reserve(BlockKindBlock)
	initBlock := builder.Reserve(BlockKindLoop)

	loopBlock := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
		var terminal Terminal
		builder.Loop(label, initBlock.Id, continuationBlock.Id, func() {
			body := stmtPath.Get("body")
			lowerStatement(builder, body, "")
			terminal = &GotoTerminal{
				Block:   initBlock.Id,
				Variant: GotoVariantContinue,
				Id:      MakeInstructionId(0),
				Loc:     LocOrGenerated(body.Node),
			}
		})
		return terminal
	})

	loc := LocOrGenerated(stmtNode)
	value := lowerExpressionToTemporary(builder, stmtPath.Get("right"))
	builder.TerminateWithContinuation(&ForInTerminal{
		Loc:         loc,
		Init:        initBlock.Id,
		Loop:        loopBlock,
		Fallthrough: continuationBlock.Id,
		Id:          MakeInstructionId(0),
	}, initBlock)

	left := stmtPath.Get("left")
	leftLoc := LocOrGenerated(left.Node)
	var test *Place
	nextPropertyTemp := LowerValueToTemporary(builder, &NextPropertyOf{
		Loc:   leftLoc,
		Value: value,
	})
	if left.Is("VariableDeclaration") {
		declarations := left.GetList("declarations")
		Invariant(len(declarations) == 1, InvariantOptions{
			Reason: "Expected only one declaration in the init of a ForInStatement, got " + itoa(len(declarations)),
			Loc:    LocOrGenerated(left.Node),
		})
		id := declarations[0].Get("id")
		assign := lowerAssignment(builder, leftLoc, InstructionKindLet, id, nextPropertyTemp, "Assignment")
		test = LowerValueToTemporary(builder, assign)
	} else {
		Invariant(left.Is("LVal"), InvariantOptions{
			Reason: "Expected ForIn init to be a variable declaration or lval",
			Loc:    leftLoc,
		})
		assign := lowerAssignment(builder, leftLoc, InstructionKindReassign, left, nextPropertyTemp, "Assignment")
		test = LowerValueToTemporary(builder, assign)
	}
	builder.TerminateWithContinuation(&BranchTerminal{
		Id:          MakeInstructionId(0),
		Test:        test,
		Consequent:  loopBlock,
		Alternate:   continuationBlock.Id,
		Fallthrough: continuationBlock.Id,
		Loc:         LocOrGenerated(stmtNode),
	}, continuationBlock)
}

func stmtLowerTryStatement(builder *HIRBuilder, stmtPath *babel.NodePath) {
	stmtNode := stmtPath.Node
	continuationBlock := builder.Reserve(BlockKindBlock)

	handlerPath := stmtPath.Get("handler")
	if handlerPath.Node == nil {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerStatement) Handle TryStatement without a catch clause",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(stmtNode),
		}))
		return
	}
	if stmtPath.Get("finalizer").Node != nil {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(BuildHIR::lowerStatement) Handle TryStatement with a finalizer ('finally') clause",
			Category: ErrorCategoryTodo,
			Loc:      LocOf(stmtNode),
		}))
	}

	handlerBindingPath := handlerPath.Get("param")
	var handlerBindingPlace *Place
	if handlerBindingPath.Node != nil {
		place := &Place{
			Identifier: builder.MakeTemporary(LocOrGenerated(handlerBindingPath.Node)),
			Effect:     EffectUnknown,
			Reactive:   false,
			Loc:        LocOrGenerated(handlerBindingPath.Node),
		}
		PromoteTemporary(place.Identifier)
		LowerValueToTemporary(builder, &DeclareLocal{
			Lvalue: LValue{Kind: InstructionKindCatch, Place: CopyPlace(place)},
			Type:   nil,
			Loc:    LocOrGenerated(handlerBindingPath.Node),
		})
		handlerBindingPlace = place
	}

	handler := builder.Enter(BlockKindCatch, func(BlockId) Terminal {
		if handlerBindingPlace != nil {
			lowerAssignment(builder, LocOrGenerated(handlerBindingPath.Node), InstructionKindCatch,
				handlerBindingPath, CopyPlace(handlerBindingPlace), "Assignment")
		}
		lowerStatement(builder, handlerPath.Get("body"), "")
		return &GotoTerminal{
			Block:   continuationBlock.Id,
			Variant: GotoVariantBreak,
			Id:      MakeInstructionId(0),
			Loc:     LocOrGenerated(handlerPath.Node),
		}
	})

	block := builder.Enter(BlockKindBlock, func(BlockId) Terminal {
		block := stmtPath.Get("block")
		builder.EnterTryCatch(handler, func() {
			lowerStatement(builder, block, "")
		})
		return &GotoTerminal{
			Block:   continuationBlock.Id,
			Variant: GotoVariantTry,
			Id:      MakeInstructionId(0),
			Loc:     LocOrGenerated(block.Node),
		}
	})

	var handlerBinding *Place
	if handlerBindingPlace != nil {
		handlerBinding = CopyPlace(handlerBindingPlace)
	}
	builder.TerminateWithContinuation(&TryTerminal{
		Block:          block,
		HandlerBinding: handlerBinding,
		Handler:        handler,
		Fallthrough:    continuationBlock.Id,
		Id:             MakeInstructionId(0),
		Loc:            LocOrGenerated(stmtNode),
	}, continuationBlock)
}
