package reactcompiler

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is the part of HIR/BuildHIR.ts that lowers functions: lower()
// and the helpers for nested functions, captured context, temporaries,
// identifiers and type annotations. The other parts are in the
// build_hir_*.go files.

// Lower converts a function into the HIR: a control-flow graph of
// instructions. bindings is nil (null) for the compiled function and the
// shared bindings of the outer function for a nested one; capturedRefs nil
// is a new empty map.
func Lower(fn *babel.NodePath, env *Environment, bindings *Bindings, capturedRefs *JSMap[*babel.Node, *SourceLocation]) *HIRFunction {
	if capturedRefs == nil {
		capturedRefs = NewJSMap[*babel.Node, *SourceLocation]()
	}
	builder := NewHIRBuilder(env, HIRBuilderOptions{Bindings: bindings, Context: capturedRefs})
	context := []*Place{}

	for ref, loc := range capturedRefs.All() {
		context = append(context, &Place{
			Identifier: builder.ResolveBinding(ref),
			Effect:     EffectUnknown,
			Reactive:   false,
			Loc:        loc,
		})
	}

	var id *string
	if fn.Is("FunctionDeclaration") || fn.Is("FunctionExpression") {
		if idNode := fn.Get("id"); idNode != nil && idNode.Node != nil {
			name := idNode.Node.Name()
			id = &name
		}
	}
	params := []Argument{}
	for _, param := range fn.GetList("params") {
		switch {
		case param.Is("Identifier"):
			binding := builder.ResolveIdentifier(param)
			if binding.Kind != "Identifier" {
				builder.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
					Category:    ErrorCategoryInvariant,
					Reason:      "Could not find binding",
					Description: Str("[BuildHIR] Could not find binding for param `" + param.Node.Name() + "`"),
				}).WithDetails(CompilerDiagnosticDetail{
					Kind:    DiagnosticDetailError,
					Loc:     LocOf(param.Node),
					Message: Str("Could not find binding"),
				}))
				continue
			}
			params = append(params, &Place{
				Identifier: binding.Identifier,
				Effect:     EffectUnknown,
				Reactive:   false,
				Loc:        LocOrGenerated(param.Node),
			})
		case param.Is("ObjectPattern") || param.Is("ArrayPattern") || param.Is("AssignmentPattern"):
			place := &Place{
				Identifier: builder.MakeTemporary(LocOrGenerated(param.Node)),
				Effect:     EffectUnknown,
				Reactive:   false,
				Loc:        LocOrGenerated(param.Node),
			}
			PromoteTemporary(place.Identifier)
			params = append(params, place)
			lowerAssignment(builder, LocOrGenerated(param.Node), InstructionKindLet, param, place, "Assignment")
		case param.Is("RestElement"):
			place := &Place{
				Identifier: builder.MakeTemporary(LocOrGenerated(param.Node)),
				Effect:     EffectUnknown,
				Reactive:   false,
				Loc:        LocOrGenerated(param.Node),
			}
			params = append(params, &SpreadPattern{Place: place})
			lowerAssignment(builder, LocOrGenerated(param.Node), InstructionKindLet, param.Get("argument"), place, "Assignment")
		default:
			builder.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
				Category:    ErrorCategoryTodo,
				Reason:      "Handle " + param.Node.Type + " parameters",
				Description: Str("[BuildHIR] Add support for " + param.Node.Type + " parameters"),
			}).WithDetails(CompilerDiagnosticDetail{
				Kind:    DiagnosticDetailError,
				Loc:     LocOf(param.Node),
				Message: Str("Unsupported parameter type"),
			}))
		}
	}

	directives := []string{}
	body := fn.Get("body")
	switch {
	case body.IsExpression():
		ft := builder.Reserve(BlockKindBlock)
		terminal := &ReturnTerminal{
			ReturnVariant: ReturnVariantImplicit,
			Loc:           GeneratedSource,
			Value:         lowerExpressionToTemporary(builder, body),
			Id:            MakeInstructionId(0),
			Effects:       nil,
		}
		builder.TerminateWithContinuation(terminal, ft)
	case body.Is("BlockStatement"):
		lowerStatement(builder, body, "")
		for _, d := range body.GetList("directives") {
			directives = append(directives, d.Node.Child("value").Str("value"))
		}
	default:
		builder.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategorySyntax,
			Reason:      "Unexpected function body kind",
			Description: Str("Expected function body to be an expression or a block statement, got `" + body.Type + "`"),
		}).WithDetails(CompilerDiagnosticDetail{
			Kind:    DiagnosticDetailError,
			Loc:     LocOf(body.Node),
			Message: Str("Expected a block statement or expression"),
		}))
	}

	var validatedId *string
	if id != nil {
		name, err := ValidateIdentifierName(*id)
		if err != nil {
			for _, detail := range err.Details {
				builder.RecordError(detail)
			}
		} else {
			value := name.Value
			validatedId = &value
		}
	}

	builder.Terminate(&ReturnTerminal{
		ReturnVariant: ReturnVariantVoid,
		Loc:           GeneratedSource,
		Value: LowerValueToTemporary(builder, &Primitive{
			Value: babel.Undefined,
			Loc:   GeneratedSource,
		}),
		Id:      MakeInstructionId(0),
		Effects: nil,
	}, "")

	hirBody := builder.Build()

	fnType := ReactFunctionOther
	if bindings == nil {
		fnType = env.FnType
	}
	return &HIRFunction{
		Id:                   validatedId,
		NameHint:             nil,
		Params:               params,
		FnType:               fnType,
		ReturnTypeAnnotation: nil,
		Returns:              CreateTemporaryPlace(env, LocOrGenerated(fn.Node)),
		Body:                 hirBody,
		Context:              context,
		Generator:            fn.Node.Bool("generator"),
		Async:                fn.Node.Bool("async"),
		Loc:                  LocOrGenerated(fn.Node),
		Env:                  env,
		AliasingEffects:      nil,
		Directives:           directives,
	}
}

func lowerObjectMethod(builder *HIRBuilder, property *babel.NodePath) InstructionValue {
	loc := LocOrGenerated(property.Node)
	loweredFunc := lowerFunction(builder, property)
	return &ObjectMethod{Loc: loc, LoweredFunc: loweredFunc}
}

func lowerFunctionToValue(builder *HIRBuilder, expr *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(expr.Node)
	loweredFunc := lowerFunction(builder, expr)
	return &FunctionExpression{
		Name:        loweredFunc.Func.Id,
		NameHint:    nil,
		Type:        expr.Node.Type,
		Loc:         exprLoc,
		LoweredFunc: loweredFunc,
	}
}

// lowerFunction lowers a nested function with the bindings of the
// enclosing function and, as its context, the context of the enclosing
// function followed by the variables that the nested function captures.
func lowerFunction(builder *HIRBuilder, expr *babel.NodePath) *LoweredFunction {
	componentScope := builder.Environment().ParentFunction.Scope
	capturedContext := gatherCapturedContext(expr, componentScope)
	context := builder.Context().Clone()
	for k, v := range capturedContext.All() {
		context.Set(k, v)
	}
	loweredFunc := Lower(expr, builder.Environment(), builder.Bindings(), context)
	return &LoweredFunction{Func: loweredFunc}
}

func lowerExpressionToTemporary(builder *HIRBuilder, exprPath *babel.NodePath) *Place {
	value := lowerExpression(builder, exprPath)
	return LowerValueToTemporary(builder, value)
}

// LowerValueToTemporary pushes an instruction that stores value in a new
// temporary and returns the temporary's place. For a load of a temporary
// it returns the loaded place and pushes nothing.
func LowerValueToTemporary(builder *HIRBuilder, value InstructionValue) *Place {
	if load, ok := value.(*LoadLocal); ok && load.Place.Identifier.Name == nil {
		return load.Place
	}
	place := buildTemporaryPlace(builder, value.GetLoc())
	builder.Push(&Instruction{
		Id:      MakeInstructionId(0),
		Lvalue:  CopyPlace(place),
		Value:   value,
		Effects: nil,
		Loc:     value.GetLoc(),
	})
	return place
}

func lowerIdentifier(builder *HIRBuilder, exprPath *babel.NodePath) *Place {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	binding := builder.ResolveIdentifier(exprPath)
	if binding.Kind == "Identifier" {
		return &Place{
			Identifier: binding.Identifier,
			Effect:     EffectUnknown,
			Reactive:   false,
			Loc:        exprLoc,
		}
	}
	if binding.NonLocal.Kind == NonLocalGlobal && binding.NonLocal.Name == "eval" {
		builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:      "The 'eval' function is not supported",
			Description: Str("Eval is an anti-pattern in JavaScript, and the code executed cannot be evaluated by React Compiler"),
			Category:    ErrorCategoryUnsupportedSyntax,
			Loc:         LocOf(exprPath.Node),
		}))
	}
	return LowerValueToTemporary(builder, &LoadGlobal{Binding: binding.NonLocal, Loc: exprLoc})
}

// buildTemporaryPlace creates a temporary identifier and a place for it.
func buildTemporaryPlace(builder *HIRBuilder, loc *SourceLocation) *Place {
	return &Place{
		Identifier: builder.MakeTemporary(loc),
		Effect:     EffectUnknown,
		Reactive:   false,
		Loc:        loc,
	}
}

// captureScopes returns the scopes from from up to and including to.
func captureScopes(from, to *babel.Scope) *JSSet[*babel.Scope] {
	scopes := NewJSSet[*babel.Scope]()
	for from != nil {
		scopes.Add(from)
		if from == to {
			break
		}
		from = from.Parent()
	}
	return scopes
}

// gatherCapturedContext returns the variables of the enclosing scopes, up
// to and including the compiled function's scope, that fn references, each
// with the location of its first reference in fn.
func gatherCapturedContext(fn *babel.NodePath, componentScope *babel.Scope) *JSMap[*babel.Node, *SourceLocation] {
	capturedIds := NewJSMap[*babel.Node, *SourceLocation]()
	pureScopes := captureScopes(fn.Scope.Parent(), componentScope)

	handleMaybeDependency := func(path *babel.NodePath) {
		var baseIdentifier *babel.NodePath
		if path.Is("JSXOpeningElement") {
			name := path.Get("name")
			if !(name.Is("JSXMemberExpression") || name.Is("JSXIdentifier")) {
				return
			}
			current := name
			for current.Is("JSXMemberExpression") {
				current = current.Get("object")
			}
			if !current.Is("JSXIdentifier") {
				panic(fmt.Errorf("Invalid logic in gatherCapturedDeps"))
			}
			baseIdentifier = current
		} else {
			baseIdentifier = path
		}

		// The whole dependency is handled here, so its subexpressions are
		// not visited.
		path.Skip()

		binding := baseIdentifier.Scope.GetBinding(baseIdentifier.Node.Name())
		if binding != nil && pureScopes.Has(binding.Scope) && !capturedIds.Has(binding.Identifier) {
			loc := LocOf(path.Node)
			if loc == nil {
				loc = LocOrGenerated(binding.Identifier)
			}
			capturedIds.Set(binding.Identifier, loc)
		}
	}

	skip := func(path *babel.NodePath, _ any) { path.Skip() }
	visitor := babel.NewVisitor().
		Enter("TypeAnnotation", skip).
		Enter("TSTypeAnnotation", skip).
		Enter("TypeAlias", skip).
		Enter("TSTypeAliasDeclaration", skip).
		Enter("Expression", func(path *babel.NodePath, _ any) {
			switch {
			case path.Is("AssignmentExpression"):
				// Babel does not visit the left side of an assignment when it
				// is an identifier, so it is handled here.
				left := path.Get("left")
				if left.Is("Identifier") {
					handleMaybeDependency(left)
				}
			case path.Is("JSXElement"):
				handleMaybeDependency(path.Get("openingElement"))
			case path.Is("Identifier"):
				handleMaybeDependency(path)
			}
		})
	fn.Traverse(visitor, nil)
	return capturedIds
}

// LowerType is the type of a Flow or TypeScript type annotation: Array
// types are arrays, the keyword types of primitives are primitives, and
// other types are new type variables.
func LowerType(node *babel.Node) Type {
	switch node.Type {
	case "GenericTypeAnnotation":
		id := node.Child("id")
		if id.Type == "Identifier" && id.Name() == "Array" {
			return &ObjectType{ShapeId: BuiltInArrayId}
		}
		return MakeType()
	case "TSTypeReference":
		typeName := node.Child("typeName")
		if typeName.Type == "Identifier" && typeName.Name() == "Array" {
			return &ObjectType{ShapeId: BuiltInArrayId}
		}
		return MakeType()
	case "ArrayTypeAnnotation", "TSArrayType":
		return &ObjectType{ShapeId: BuiltInArrayId}
	case "BooleanLiteralTypeAnnotation", "BooleanTypeAnnotation", "NullLiteralTypeAnnotation",
		"NumberLiteralTypeAnnotation", "NumberTypeAnnotation", "StringLiteralTypeAnnotation",
		"StringTypeAnnotation", "TSBooleanKeyword", "TSNullKeyword", "TSNumberKeyword",
		"TSStringKeyword", "TSSymbolKeyword", "TSUndefinedKeyword", "TSVoidKeyword",
		"VoidTypeAnnotation":
		return &PrimitiveType{}
	}
	return MakeType()
}
