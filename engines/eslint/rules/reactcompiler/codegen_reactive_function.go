package reactcompiler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is ReactiveScopes/CodegenReactiveFunction.ts: it builds the
// Babel AST of the compiled function from the reactive function, with the
// builders of the plugin's copy of @babel/types. Lint mode discards the
// result, but codegen raises Todo and Invariant errors, a builder whose
// check fails throws a TypeError (a PipelineError, which drops the
// function's diagnostics), and the memo cache import changes the program's
// names for the functions compiled after this one.

// MemoCacheSentinel and EarlyReturnSentinel are the Symbol.for keys that
// the generated code compares cache slots and early return values with.
const (
	MemoCacheSentinel   = "react.memo_cache_sentinel"
	EarlyReturnSentinel = "react.early_return_sentinel"
)

// CodegenFunction is a compiled function. Id is nil for null; NameHint is
// nil for null.
type CodegenFunction struct {
	Loc       *SourceLocation
	Id        *babel.Node
	NameHint  *string
	Params    []*babel.Node
	Body      *babel.Node
	Generator bool
	Async     bool
	// MemoSlotsUsed is the size of the memo cache. MemoBlocks and
	// MemoValues count the reactive scopes and their declarations,
	// PrunedMemoBlocks and PrunedMemoValues those of the pruned scopes.
	MemoSlotsUsed    int
	MemoBlocks       int
	MemoValues       int
	PrunedMemoBlocks int
	PrunedMemoValues int
	// Outlined holds the functions that OutlineFunctions and OutlineJSX
	// moved out of the compiled function.
	Outlined []OutlinedCodegenFunction
}

// OutlinedCodegenFunction is an outlined function of a CodegenFunction;
// Type is "" for null.
type OutlinedCodegenFunction struct {
	Fn   *CodegenFunction
	Type ReactFunctionType
}

// GuardKind is GuardKind of Utils/RuntimeDiagnosticConstants.ts: the
// argument of the hook guard calls of enableEmitHookGuards.
type GuardKind int

const (
	GuardKindPushHookGuard GuardKind = 0
	GuardKindPopHookGuard  GuardKind = 1
	GuardKindAllowHook     GuardKind = 2
	GuardKindDisallowHook  GuardKind = 3
)

// codegenGeneratedLoc stands for the compiler's GeneratedSource symbol as
// the loc of a node: codegenPlace gives an identifier the location of its
// place, which can be GeneratedSource. The symbol is truthy and has no
// fields, and JSON.stringify leaves it out.
var codegenGeneratedLoc = &babel.SourceLocation{}

// must returns the node a builder built, or panics with the TypeError of
// its check, as the builder throws it.
func must(node *babel.Node, err error) *babel.Node {
	if err != nil {
		panic(err)
	}
	return node
}

// babelLoc returns the Babel location of a compiler location: the Babel
// object it was converted from when it has one, codegenGeneratedLoc for
// GeneratedSource and nil for nil.
func babelLoc(loc *SourceLocation) *babel.SourceLocation {
	switch {
	case loc == nil:
		return nil
	case loc.IsGenerated():
		return codegenGeneratedLoc
	case loc.babelLoc != nil && Position(loc.babelLoc.Start) == loc.Start && Position(loc.babelLoc.End) == loc.End &&
		loc.babelLoc.Filename == loc.Filename && loc.babelLoc.IdentifierName == loc.IdentifierName:
		return loc.babelLoc
	}
	return &babel.SourceLocation{
		Start:          babel.Position(loc.Start),
		End:            babel.Position(loc.End),
		Filename:       loc.Filename,
		IdentifierName: loc.IdentifierName,
	}
}

// withLoc is withLoc of CodegenReactiveFunction.ts: it sets the node's
// location unless loc is null or GeneratedSource.
func withLoc(loc *SourceLocation, node *babel.Node) *babel.Node {
	if loc != nil && !loc.IsGenerated() {
		node.Loc = babelLoc(loc)
	}
	return node
}

// withNodeLoc is withLoc with the loc of another node.
func withNodeLoc(loc *babel.SourceLocation, node *babel.Node) *babel.Node {
	if loc != nil && loc != codegenGeneratedLoc {
		node.Loc = loc
	}
	return node
}

// nodeLoc is node.loc as a compiler location: nil for none, GeneratedSource
// for codegenGeneratedLoc.
func nodeLoc(node *babel.Node) *SourceLocation {
	switch {
	case node == nil || node.Loc == nil:
		return nil
	case node.Loc == codegenGeneratedLoc:
		return GeneratedSource
	}
	return ConvertLoc(node.Loc)
}

// nodeLocOrGenerated is node.loc ?? GeneratedSource.
func nodeLocOrGenerated(node *babel.Node) *SourceLocation {
	if loc := nodeLoc(node); loc != nil {
		return loc
	}
	return GeneratedSource
}

func isBabelType(node *babel.Node, typ string) bool {
	return babel.Bundled.Is(typ, node)
}

// codegenFunction is codegenFunction: it generates the compiled function,
// the memo cache it uses and its outlined functions.
func codegenFunction(fn *ReactiveFunction, uniqueIdentifiers *JSSet[string], fbtOperands *JSSet[IdentifierId]) *CodegenFunction {
	fnName := "[[ anonymous ]]"
	if fn.Id != nil {
		fnName = *fn.Id
	}
	cx := newCodegenContext(fn.Env, fnName, uniqueIdentifiers, fbtOperands, nil)

	// With enableResetCacheOnSourceFileChanges, a cache slot holds a hash
	// of the source, and the generated code resets the cache when the
	// source changes (Fast Refresh keeps component instances across
	// changes of their code).
	fastRefreshCacheIndex, fastRefreshHash, fastRefresh := 0, "", false
	if reset := fn.Env.Config.EnableResetCacheOnSourceFileChanges; reset != nil && *reset && fn.Env.Code != nil {
		mac := hmac.New(sha256.New, []byte(*fn.Env.Code))
		fastRefreshHash = hex.EncodeToString(mac.Sum(nil))
		fastRefreshCacheIndex = cx.nextCacheIndex()
		fastRefresh = true
	}

	compiled := codegenReactiveFunction(cx, fn)

	if hookGuard := fn.Env.Config.EnableEmitHookGuards; hookGuard != nil && fn.Env.OutputMode == OutputModeClient {
		compiled.Body = must(babel.BlockStatement([]*babel.Node{
			createHookGuard(*hookGuard, fn.Env.ProgramContext, compiled.Body.Children("body"), GuardKindPushHookGuard, GuardKindPopHookGuard),
		}))
	}

	cacheCount := compiled.MemoSlotsUsed
	if cacheCount != 0 {
		var preface []*babel.Node
		useMemoCacheIdentifier := fn.Env.ProgramContext.AddMemoCacheImport().Name
		// The import declaration of the memo cache function is added by
		// the Babel plugin.
		preface = append(preface, must(babel.VariableDeclaration("const", []*babel.Node{
			must(babel.VariableDeclarator(
				must(babel.Identifier(cx.synthesizeName("$"))),
				must(babel.CallExpression(must(babel.Identifier(useMemoCacheIdentifier)), []*babel.Node{
					must(babel.NumericLiteral(cacheCount)),
				})),
			)),
		})))
		if fastRefresh {
			index := cx.synthesizeName("$i")
			preface = append(preface, must(babel.IfStatement(
				must(babel.BinaryExpression(
					"!==",
					must(babel.MemberExpression(
						must(babel.Identifier(cx.synthesizeName("$"))),
						must(babel.NumericLiteral(fastRefreshCacheIndex)),
						true,
					)),
					must(babel.StringLiteral(fastRefreshHash)),
				)),
				must(babel.BlockStatement([]*babel.Node{
					must(babel.ForStatement(
						must(babel.VariableDeclaration("let", []*babel.Node{
							must(babel.VariableDeclarator(must(babel.Identifier(index)), must(babel.NumericLiteral(0)))),
						})),
						must(babel.BinaryExpression("<", must(babel.Identifier(index)), must(babel.NumericLiteral(cacheCount)))),
						must(babel.AssignmentExpression("+=", must(babel.Identifier(index)), must(babel.NumericLiteral(1)))),
						must(babel.BlockStatement([]*babel.Node{
							must(babel.ExpressionStatement(must(babel.AssignmentExpression(
								"=",
								must(babel.MemberExpression(
									must(babel.Identifier(cx.synthesizeName("$"))),
									must(babel.Identifier(index)),
									true,
								)),
								must(babel.CallExpression(
									must(babel.MemberExpression(must(babel.Identifier("Symbol")), must(babel.Identifier("for")))),
									[]*babel.Node{must(babel.StringLiteral(MemoCacheSentinel))},
								)),
							)))),
						})),
					)),
					must(babel.ExpressionStatement(must(babel.AssignmentExpression(
						"=",
						must(babel.MemberExpression(
							must(babel.Identifier(cx.synthesizeName("$"))),
							must(babel.NumericLiteral(fastRefreshCacheIndex)),
							true,
						)),
						must(babel.StringLiteral(fastRefreshHash)),
					)))),
				})),
			)))
		}
		compiled.Body.Set("body", append(preface, compiled.Body.Children("body")...))
	}

	if instrument := fn.Env.Config.EnableEmitInstrumentForget; instrument != nil && fn.Id != nil && fn.Env.OutputMode == OutputModeClient {
		// This is a conditional hook call, but __DEV__ and the gating
		// identifier are expected to be runtime constants.
		var gating, globalGating *babel.Node
		if instrument.Gating != nil {
			gating = must(babel.Identifier(fn.Env.ProgramContext.AddImportSpecifier(*instrument.Gating, nil).Name))
		}
		if instrument.GlobalGating != nil {
			globalGating = must(babel.Identifier(*instrument.GlobalGating))
		}
		if instrument.GlobalGating != nil {
			if err := fn.Env.ProgramContext.AssertGlobalBinding(*instrument.GlobalGating, nil); err != nil {
				fn.Env.RecordErrors(err)
			}
		}
		var ifTest *babel.Node
		switch {
		case gating != nil && globalGating != nil:
			ifTest = must(babel.LogicalExpression("&&", globalGating, gating))
		case gating != nil:
			ifTest = gating
		default:
			Invariant(globalGating != nil, InvariantOptions{
				Reason: "Bad config not caught! Expected at least one of gating or globalGating",
				Loc:    GeneratedSource,
			})
			ifTest = globalGating
		}
		instrumentFnIdentifier := fn.Env.ProgramContext.AddImportSpecifier(instrument.Fn, nil).Name
		filename := ""
		if fn.Env.Filename != nil {
			filename = *fn.Env.Filename
		}
		test := must(babel.IfStatement(
			ifTest,
			must(babel.ExpressionStatement(must(babel.CallExpression(must(babel.Identifier(instrumentFnIdentifier)), []*babel.Node{
				must(babel.StringLiteral(*fn.Id)),
				must(babel.StringLiteral(filename)),
			})))),
		))
		compiled.Body.Set("body", append([]*babel.Node{test}, compiled.Body.Children("body")...))
	}

	outlined := []OutlinedCodegenFunction{}
	for _, o := range cx.env.GetOutlinedFunctions() {
		reactiveFunction := BuildReactiveFunction(o.Fn)
		PruneUnusedLabels(reactiveFunction)
		PruneUnusedLValues(reactiveFunction)
		PruneHoistedContexts(reactiveFunction)

		identifiers := RenameVariables(reactiveFunction)
		name := "[[ anonymous ]]"
		if reactiveFunction.Id != nil {
			name = *reactiveFunction.Id
		}
		codegen := codegenReactiveFunction(newCodegenContext(cx.env, name, identifiers, cx.fbtOperands, nil), reactiveFunction)
		outlined = append(outlined, OutlinedCodegenFunction{Fn: codegen, Type: o.Type})
	}
	compiled.Outlined = outlined
	return compiled
}

func codegenReactiveFunction(cx *codegenContext, fn *ReactiveFunction) *CodegenFunction {
	for _, param := range fn.Params {
		place := paramPlace(param)
		cx.temp.Set(place.Identifier.DeclarationId, nil)
		cx.declare(place.Identifier)
	}

	params := make([]*babel.Node, 0, len(fn.Params))
	for _, param := range fn.Params {
		params = append(params, convertParameter(param))
	}
	body := codegenBlock(cx, fn.Body)
	directives := make([]*babel.Node, 0, len(fn.Directives))
	for _, d := range fn.Directives {
		directives = append(directives, must(babel.Directive(must(babel.DirectiveLiteral(d)))))
	}
	body.Set("directives", directives)
	if statements := body.Children("body"); len(statements) != 0 {
		last := statements[len(statements)-1]
		if last.Type == "ReturnStatement" && last.Child("argument") == nil {
			body.Set("body", statements[:len(statements)-1])
		}
	}

	counter := &countMemoBlockVisitor{}
	counter.SetSelf(counter)
	VisitReactiveFunction[struct{}](fn, counter, struct{}{})

	var id *babel.Node
	if fn.Id != nil {
		id = must(babel.Identifier(*fn.Id))
	}
	return &CodegenFunction{
		Loc:              fn.Loc,
		Id:               id,
		NameHint:         fn.NameHint,
		Params:           params,
		Body:             body,
		Generator:        fn.Generator,
		Async:            fn.Async,
		MemoSlotsUsed:    cx.cacheIndex,
		MemoBlocks:       counter.memoBlocks,
		MemoValues:       counter.memoValues,
		PrunedMemoBlocks: counter.prunedMemoBlocks,
		PrunedMemoValues: counter.prunedMemoValues,
		Outlined:         []OutlinedCodegenFunction{},
	}
}

func paramPlace(param Argument) *Place {
	if spread, ok := param.(*SpreadPattern); ok {
		return spread.Place
	}
	return param.(*Place)
}

// countMemoBlockVisitor counts the reactive scopes and pruned scopes of a
// function and their declarations.
type countMemoBlockVisitor struct {
	ReactiveVisitorBase[struct{}]
	memoBlocks, memoValues, prunedMemoBlocks, prunedMemoValues int
}

func (v *countMemoBlockVisitor) VisitScope(scope *ReactiveScopeBlock, state struct{}) {
	v.memoBlocks++
	v.memoValues += scope.Scope.Declarations.Len()
	v.TraverseScope(scope, state)
}

func (v *countMemoBlockVisitor) VisitPrunedScope(scope *PrunedReactiveScopeBlock, state struct{}) {
	v.prunedMemoBlocks++
	v.prunedMemoValues += scope.Scope.Declarations.Len()
	v.TraversePrunedScope(scope, state)
}

func convertParameter(param Argument) *babel.Node {
	if spread, ok := param.(*SpreadPattern); ok {
		return must(babel.RestElement(convertIdentifier(spread.Place.Identifier)))
	}
	return convertIdentifier(param.(*Place).Identifier)
}

// codegenContext is the Context class of codegen. temp maps the
// declaration of each temporary to the expression that computes it; a nil
// value stands for null (a declaration that is known but has no
// expression, such as a parameter).
type codegenContext struct {
	env    *Environment
	fnName string
	// cacheIndex is the next memo cache slot.
	cacheIndex int
	// declarations holds the named variables already declared, by
	// declaration id, to declare each one once.
	declarations      *JSSet[DeclarationId]
	temp              *JSMap[DeclarationId, *babel.Node]
	objectMethods     *JSMap[IdentifierId, *ObjectMethod]
	uniqueIdentifiers *JSSet[string]
	fbtOperands       *JSSet[IdentifierId]
	synthesizedNames  *JSMap[string, string]
}

// newCodegenContext is new Context(...); temporaries nil is null.
func newCodegenContext(env *Environment, fnName string, uniqueIdentifiers *JSSet[string], fbtOperands *JSSet[IdentifierId], temporaries *JSMap[DeclarationId, *babel.Node]) *codegenContext {
	temp := NewJSMap[DeclarationId, *babel.Node]()
	if temporaries != nil {
		temp = temporaries.Clone()
	}
	return &codegenContext{
		env:               env,
		fnName:            fnName,
		declarations:      NewJSSet[DeclarationId](),
		temp:              temp,
		objectMethods:     NewJSMap[IdentifierId, *ObjectMethod](),
		uniqueIdentifiers: uniqueIdentifiers,
		fbtOperands:       fbtOperands,
		synthesizedNames:  NewJSMap[string, string](),
	}
}

func (cx *codegenContext) recordError(detail *CompilerErrorDetail) {
	cx.env.RecordError(detail)
}

// nextCacheIndex is the nextCacheIndex getter: it returns the next memo
// cache slot and advances it.
func (cx *codegenContext) nextCacheIndex() int {
	i := cx.cacheIndex
	cx.cacheIndex++
	return i
}

func (cx *codegenContext) declare(identifier *Identifier) {
	cx.declarations.Add(identifier.DeclarationId)
}

func (cx *codegenContext) hasDeclared(identifier *Identifier) bool {
	return cx.declarations.Has(identifier.DeclarationId)
}

// synthesizeName returns a name for a variable that codegen adds, such as
// $ for the memo cache: name, or name followed by a number when a variable
// of the function already has it. The same name gives the same result.
func (cx *codegenContext) synthesizeName(name string) string {
	if previous, ok := cx.synthesizedNames.Get(name); ok {
		return previous
	}
	validated := MakeIdentifierName(name).Value
	for index := 0; cx.uniqueIdentifiers.Has(validated); index++ {
		validated = MakeIdentifierName(name + strconv.Itoa(index)).Value
	}
	cx.uniqueIdentifiers.Add(validated)
	cx.synthesizedNames.Set(name, validated)
	return validated
}

func codegenBlock(cx *codegenContext, block *ReactiveBlock) *babel.Node {
	temp := cx.temp.Clone()
	result := codegenBlockNoReset(cx, block)
	// The block may add temporaries but not change those that existed
	// before it.
	for key, value := range cx.temp.All() {
		if !temp.Has(key) {
			continue
		}
		before, _ := temp.Get(key)
		Invariant(before == value, InvariantOptions{
			Reason: "Expected temporary value to be unchanged",
			Loc:    GeneratedSource,
		})
	}
	cx.temp = temp
	return result
}

// codegenBlockNoReset generates the statements of a block without
// restoring the context's temporaries afterwards. Only sequence
// expressions use it, whose final value reads the temporaries of the
// instructions before it.
func codegenBlockNoReset(cx *codegenContext, block *ReactiveBlock) *babel.Node {
	if block == nil {
		panic(fmt.Errorf("TypeError: block is not iterable"))
	}
	statements := []*babel.Node{}
	for _, item := range *block {
		switch item := item.(type) {
		case *ReactiveInstructionStatement:
			if statement := codegenInstructionNullable(cx, item.Instruction); statement != nil {
				statements = append(statements, statement)
			}
		case *PrunedReactiveScopeBlock:
			scopeBlock := codegenBlockNoReset(cx, item.Instructions)
			statements = append(statements, scopeBlock.Children("body")...)
		case *ReactiveScopeBlock:
			temp := cx.temp.Clone()
			statements = codegenReactiveScope(cx, statements, item.Scope, item.Instructions)
			cx.temp = temp
		case *ReactiveTerminalStatement:
			statement := codegenTerminal(cx, item.Terminal)
			if statement == nil {
				break
			}
			if item.Label != nil && !item.Label.Implicit {
				labeled := statement
				if statement.Type == "BlockStatement" && len(statement.Children("body")) == 1 {
					labeled = statement.Children("body")[0]
				}
				statements = append(statements, must(babel.LabeledStatement(must(babel.Identifier(codegenLabel(item.Label.Id))), labeled)))
			} else if statement.Type == "BlockStatement" {
				statements = append(statements, statement.Children("body")...)
			} else {
				statements = append(statements, statement)
			}
		default:
			panic(fmt.Sprintf("Unexpected item kind `%s`", item.ReactiveStatementKind()))
		}
	}
	return must(babel.BlockStatement(statements))
}

// codegenReactiveScope appends the statements of a memoized scope to
// statements and returns them: the declarations of its outputs, an if
// statement that recomputes them when a dependency changed (or on the
// first render) and stores them in the cache, or loads them from the
// cache otherwise, and the early return of the scope.
func codegenReactiveScope(cx *codegenContext, statements []*babel.Node, scope *ReactiveScope, block *ReactiveBlock) []*babel.Node {
	var cacheStoreStatements, cacheLoadStatements []*babel.Node
	type cacheLoad struct {
		name  *babel.Node
		index int
		value *babel.Node
	}
	var cacheLoads []cacheLoad
	var changeExpressions []*babel.Node

	dependencies := scope.Dependencies.Values()
	exhaustiveDepsV8Sort(dependencies, compareScopeDependency)
	for _, dep := range dependencies {
		index := cx.nextCacheIndex()
		comparison := must(babel.BinaryExpression(
			"!==",
			must(babel.MemberExpression(must(babel.Identifier(cx.synthesizeName("$"))), must(babel.NumericLiteral(index)), true)),
			codegenDependency(cx, dep),
		))
		changeExpressions = append(changeExpressions, comparison)
		// A dependency has no load statement, so it goes to the store
		// statements directly.
		cacheStoreStatements = append(cacheStoreStatements, must(babel.ExpressionStatement(must(babel.AssignmentExpression(
			"=",
			must(babel.MemberExpression(must(babel.Identifier(cx.synthesizeName("$"))), must(babel.NumericLiteral(index)), true)),
			codegenDependency(cx, dep),
		)))))
	}
	firstOutputIndex := -1

	declarations := scope.Declarations.Values()
	exhaustiveDepsV8Sort(declarations, compareScopeDeclaration)
	for _, declaration := range declarations {
		identifier := declaration.Identifier
		index := cx.nextCacheIndex()
		if firstOutputIndex == -1 {
			firstOutputIndex = index
		}
		Invariant(identifier.Name != nil, InvariantOptions{
			Reason:      "Expected scope declaration identifier to be named",
			Description: Str("Declaration `" + PrintIdentifier(identifier) + "` is unnamed in scope @" + strconv.Itoa(int(scope.Id))),
			Loc:         GeneratedSource,
		})
		name := convertIdentifier(identifier)
		if !cx.hasDeclared(identifier) {
			statements = append(statements, must(babel.VariableDeclaration("let", []*babel.Node{createVariableDeclarator(name, nil)})))
		}
		cacheLoads = append(cacheLoads, cacheLoad{name: name, index: index, value: name})
		cx.declare(identifier)
	}
	for reassignment := range scope.Reassignments.All() {
		index := cx.nextCacheIndex()
		if firstOutputIndex == -1 {
			firstOutputIndex = index
		}
		name := convertIdentifier(reassignment)
		cacheLoads = append(cacheLoads, cacheLoad{name: name, index: index, value: name})
	}

	var testCondition *babel.Node
	for _, expression := range changeExpressions {
		if testCondition == nil {
			testCondition = expression
		} else {
			testCondition = must(babel.LogicalExpression("||", testCondition, expression))
		}
	}
	if testCondition == nil {
		Invariant(firstOutputIndex != -1, InvariantOptions{
			Reason:      "Expected scope to have at least one declaration",
			Description: Str("Scope '@" + strconv.Itoa(int(scope.Id)) + "' has no declarations"),
			Loc:         GeneratedSource,
		})
		testCondition = must(babel.BinaryExpression(
			"===",
			must(babel.MemberExpression(must(babel.Identifier(cx.synthesizeName("$"))), must(babel.NumericLiteral(firstOutputIndex)), true)),
			must(babel.CallExpression(
				must(babel.MemberExpression(must(babel.Identifier("Symbol")), must(babel.Identifier("for")))),
				[]*babel.Node{must(babel.StringLiteral(MemoCacheSentinel))},
			)),
		))
	}

	computationBlock := codegenBlock(cx, block)

	for _, load := range cacheLoads {
		cacheStoreStatements = append(cacheStoreStatements, must(babel.ExpressionStatement(must(babel.AssignmentExpression(
			"=",
			must(babel.MemberExpression(must(babel.Identifier(cx.synthesizeName("$"))), must(babel.NumericLiteral(load.index)), true)),
			load.value,
		)))))
		cacheLoadStatements = append(cacheLoadStatements, must(babel.ExpressionStatement(must(babel.AssignmentExpression(
			"=",
			load.name,
			must(babel.MemberExpression(must(babel.Identifier(cx.synthesizeName("$"))), must(babel.NumericLiteral(load.index)), true)),
		)))))
	}
	computationBlock.Set("body", append(computationBlock.Children("body"), cacheStoreStatements...))
	if cacheLoadStatements == nil {
		cacheLoadStatements = []*babel.Node{}
	}
	memoStatement := must(babel.IfStatement(testCondition, computationBlock, must(babel.BlockStatement(cacheLoadStatements))))
	statements = append(statements, memoStatement)

	if earlyReturnValue := scope.EarlyReturnValue; earlyReturnValue != nil {
		Invariant(earlyReturnValue.Value.Name != nil && earlyReturnValue.Value.Name.Kind == "named", InvariantOptions{
			Reason: "Expected early return value to be promoted to a named variable",
			Loc:    earlyReturnValue.Loc,
		})
		name := earlyReturnValue.Value.Name.Value
		statements = append(statements, must(babel.IfStatement(
			must(babel.BinaryExpression(
				"!==",
				must(babel.Identifier(name)),
				must(babel.CallExpression(
					must(babel.MemberExpression(must(babel.Identifier("Symbol")), must(babel.Identifier("for")))),
					[]*babel.Node{must(babel.StringLiteral(EarlyReturnSentinel))},
				)),
			)),
			must(babel.BlockStatement([]*babel.Node{must(babel.ReturnStatement(must(babel.Identifier(name))))})),
		)))
	}
	return statements
}

// forLoopDeclarationKind returns the declaration kind of the variable of a
// for..in or for..of loop.
func forLoopDeclarationKind(iterableItem *ReactiveInstruction, kind InstructionKind, loop string) string {
	switch kind {
	case InstructionKindConst:
		return "const"
	case InstructionKindLet:
		return "let"
	case InstructionKindReassign:
		if loop == "in" {
			Invariant(false, InvariantOptions{
				Reason: "Destructure should never be Reassign as it would be an Object/ArrayPattern",
				Loc:    iterableItem.Loc,
			})
		}
		fallthrough
	case InstructionKindCatch, InstructionKindHoistedConst, InstructionKindHoistedLet, InstructionKindHoistedFunction, InstructionKindFunction:
		Invariant(false, InvariantOptions{
			Reason: "Unexpected " + string(kind) + " variable in for.." + loop + " collection",
			Loc:    iterableItem.Loc,
		})
	}
	panic(fmt.Sprintf("Unhandled lvalue kind: %s", kind))
}

// codegenForLoopItem returns the declaration of the variable of a for..in
// or for..of loop from the instruction that assigns it, or nil after
// recording the Todo error for a context variable.
func codegenForLoopItem(cx *codegenContext, iterableItem *ReactiveInstruction, initLoc *SourceLocation, loop string) *babel.Node {
	var lval *babel.Node
	var kind InstructionKind
	switch v := iterableItem.Value.(type) {
	case *StoreLocal:
		lval = codegenLValue(cx, v.Lvalue.Place)
		kind = v.Lvalue.Kind
	case *Destructure:
		lval = codegenLValue(cx, v.Lvalue.Pattern)
		kind = v.Lvalue.Kind
	case *StoreContext:
		cx.recordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "Support non-trivial for.." + loop + " inits",
			Category: ErrorCategoryTodo,
			Loc:      initLoc,
		}))
		return nil
	default:
		Invariant(false, InvariantOptions{
			Reason:      "Expected a StoreLocal or Destructure to be assigned to the collection",
			Description: Str("Found " + iterableItem.Value.ValueKind()),
			Loc:         iterableItem.Value.GetLoc(),
		})
	}
	varDeclKind := forLoopDeclarationKind(iterableItem, kind, loop)
	// Only the declarator without an init is wanted here.
	return withLoc(iterableItem.Value.GetLoc(), must(babel.VariableDeclaration(varDeclKind, []*babel.Node{
		must(babel.VariableDeclarator(lval, nil)),
	})))
}

func codegenTerminal(cx *codegenContext, terminal ReactiveTerminal) *babel.Node {
	switch terminal := terminal.(type) {
	case *ReactiveBreakTerminal:
		if terminal.TargetKind == TargetKindImplicit {
			return nil
		}
		var label *babel.Node
		if terminal.TargetKind == TargetKindLabeled {
			label = must(babel.Identifier(codegenLabel(terminal.Target)))
		}
		return withLoc(terminal.Loc, must(babel.BreakStatement(label)))
	case *ReactiveContinueTerminal:
		if terminal.TargetKind == TargetKindImplicit {
			return nil
		}
		var label *babel.Node
		if terminal.TargetKind == TargetKindLabeled {
			label = must(babel.Identifier(codegenLabel(terminal.Target)))
		}
		return withLoc(terminal.Loc, must(babel.ContinueStatement(label)))
	case *ReactiveForTerminal:
		init := codegenForInit(cx, terminal.Init)
		test := codegenInstructionValueToExpression(cx, terminal.Test)
		var update *babel.Node
		if terminal.Update != nil {
			update = codegenInstructionValueToExpression(cx, terminal.Update)
		}
		return withLoc(terminal.Loc, must(babel.ForStatement(init, test, update, codegenBlock(cx, terminal.Loop))))
	case *ReactiveForInTerminal:
		init, ok := terminal.Init.(*ReactiveSequenceValue)
		Invariant(ok, InvariantOptions{
			Reason:      "Expected a sequence expression init for for..in",
			Description: Str("Got `" + terminal.Init.ValueKind() + "` expression instead"),
			Loc:         terminal.Init.GetLoc(),
		})
		if len(init.Instructions) != 2 {
			cx.recordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Support non-trivial for..in inits",
				Category: ErrorCategoryTodo,
				Loc:      init.Loc,
			}))
			return must(babel.EmptyStatement())
		}
		iterableCollection := init.Instructions[0]
		iterableItem := init.Instructions[1]
		declaration := codegenForLoopItem(cx, iterableItem, init.Loc, "in")
		if declaration == nil {
			return must(babel.EmptyStatement())
		}
		right := codegenInstructionValueToExpression(cx, iterableCollection.Value)
		return withLoc(terminal.Loc, must(babel.ForInStatement(declaration, right, codegenBlock(cx, terminal.Loop))))
	case *ReactiveForOfTerminal:
		init, ok := terminal.Init.(*ReactiveSequenceValue)
		valid := ok && len(init.Instructions) == 1
		if valid {
			_, valid = init.Instructions[0].Value.(*GetIterator)
		}
		Invariant(valid, InvariantOptions{
			Reason:      "Expected a single-expression sequence expression init for for..of",
			Description: Str("Got `" + terminal.Init.ValueKind() + "` expression instead"),
			Loc:         terminal.Init.GetLoc(),
		})
		iterableCollection := init.Instructions[0].Value

		test, ok := terminal.Test.(*ReactiveSequenceValue)
		Invariant(ok, InvariantOptions{
			Reason:      "Expected a sequence expression test for for..of",
			Description: Str("Got `" + terminal.Init.ValueKind() + "` expression instead"),
			Loc:         terminal.Test.GetLoc(),
		})
		if len(test.Instructions) != 2 {
			cx.recordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Support non-trivial for..of inits",
				Category: ErrorCategoryTodo,
				Loc:      init.Loc,
			}))
			return must(babel.EmptyStatement())
		}
		iterableItem := test.Instructions[1]
		declaration := codegenForLoopItem(cx, iterableItem, init.Loc, "of")
		if declaration == nil {
			return must(babel.EmptyStatement())
		}
		right := codegenInstructionValueToExpression(cx, iterableCollection)
		return withLoc(terminal.Loc, must(babel.ForOfStatement(declaration, right, codegenBlock(cx, terminal.Loop))))
	case *ReactiveIfTerminal:
		test := codegenPlaceToExpression(cx, terminal.Test)
		consequent := codegenBlock(cx, terminal.Consequent)
		var alternate *babel.Node
		if terminal.Alternate != nil {
			if block := codegenBlock(cx, terminal.Alternate); len(block.Children("body")) != 0 {
				alternate = block
			}
		}
		return withLoc(terminal.Loc, must(babel.IfStatement(test, consequent, alternate)))
	case *ReactiveReturnTerminal:
		value := codegenPlaceToExpression(cx, terminal.Value)
		if value.Type == "Identifier" && value.Name() == "undefined" {
			// The return of undefined is left implicit.
			return withLoc(terminal.Loc, must(babel.ReturnStatement()))
		}
		return withLoc(terminal.Loc, must(babel.ReturnStatement(value)))
	case *ReactiveSwitchTerminal:
		test := codegenPlaceToExpression(cx, terminal.Test)
		cases := make([]*babel.Node, 0, len(terminal.Cases))
		for _, c := range terminal.Cases {
			var caseTest *babel.Node
			if c.Test != nil {
				caseTest = codegenPlaceToExpression(cx, c.Test)
			}
			block := codegenBlock(cx, c.Block)
			consequent := []*babel.Node{}
			if len(block.Children("body")) != 0 {
				consequent = []*babel.Node{block}
			}
			cases = append(cases, must(babel.SwitchCase(caseTest, consequent)))
		}
		return withLoc(terminal.Loc, must(babel.SwitchStatement(test, cases)))
	case *ReactiveThrowTerminal:
		return withLoc(terminal.Loc, must(babel.ThrowStatement(codegenPlaceToExpression(cx, terminal.Value))))
	case *ReactiveDoWhileTerminal:
		test := codegenInstructionValueToExpression(cx, terminal.Test)
		return withLoc(terminal.Loc, must(babel.DoWhileStatement(test, codegenBlock(cx, terminal.Loop))))
	case *ReactiveWhileTerminal:
		test := codegenInstructionValueToExpression(cx, terminal.Test)
		return withLoc(terminal.Loc, must(babel.WhileStatement(test, codegenBlock(cx, terminal.Loop))))
	case *ReactiveLabelTerminal:
		return codegenBlock(cx, terminal.Block)
	case *ReactiveTryTerminal:
		var catchParam *babel.Node
		if terminal.HandlerBinding != nil {
			catchParam = convertIdentifier(terminal.HandlerBinding.Identifier)
			cx.temp.Set(terminal.HandlerBinding.Identifier.DeclarationId, nil)
		}
		block := codegenBlock(cx, terminal.Block)
		handler := must(babel.CatchClause(catchParam, codegenBlock(cx, terminal.Handler)))
		return withLoc(terminal.Loc, must(babel.TryStatement(block, handler)))
	}
	panic(fmt.Sprintf("Unexpected terminal kind `%s`", terminal.ReactiveTerminalKind()))
}

func codegenInstructionNullable(cx *codegenContext, instr *ReactiveInstruction) *babel.Node {
	switch v := instr.Value.(type) {
	case *StoreLocal, *StoreContext, *Destructure, *DeclareLocal, *DeclareContext:
		var kind InstructionKind
		var lvalue any
		var value *babel.Node
		switch v := v.(type) {
		case *StoreLocal:
			kind = v.Lvalue.Kind
			if cx.hasDeclared(v.Lvalue.Place.Identifier) {
				kind = InstructionKindReassign
			}
			lvalue = v.Lvalue.Place
			value = codegenPlaceToExpression(cx, v.Value)
		case *StoreContext:
			kind = v.Lvalue.Kind
			lvalue = v.Lvalue.Place
			value = codegenPlaceToExpression(cx, v.Value)
		case *DeclareLocal:
			if cx.hasDeclared(v.Lvalue.Place.Identifier) {
				return nil
			}
			kind = v.Lvalue.Kind
			lvalue = v.Lvalue.Place
		case *DeclareContext:
			if cx.hasDeclared(v.Lvalue.Place.Identifier) {
				return nil
			}
			kind = v.Lvalue.Kind
			lvalue = v.Lvalue.Place
		case *Destructure:
			kind = v.Lvalue.Kind
			lvalue = v.Lvalue.Pattern
			for place := range EachPatternOperand(v.Lvalue.Pattern) {
				if kind != InstructionKindReassign && place.Identifier.Name == nil {
					cx.temp.Set(place.Identifier.DeclarationId, nil)
				}
			}
			value = codegenPlaceToExpression(cx, v.Value)
		}
		switch kind {
		case InstructionKindConst, InstructionKindLet:
			Invariant(instr.Lvalue == nil, InvariantOptions{
				Reason:  "Const declaration cannot be referenced as an expression",
				Message: Str("this is " + string(kind)),
				Loc:     instr.Value.GetLoc(),
			})
			declKind := "const"
			if kind == InstructionKindLet {
				declKind = "let"
			}
			return withLoc(instr.Loc, must(babel.VariableDeclaration(declKind, []*babel.Node{
				createVariableDeclarator(codegenLValue(cx, lvalue), value),
			})))
		case InstructionKindFunction:
			Invariant(instr.Lvalue == nil, InvariantOptions{
				Reason: "Function declaration cannot be referenced as an expression",
				Loc:    instr.Value.GetLoc(),
			})
			genLvalue := codegenLValue(cx, lvalue)
			Invariant(genLvalue.Type == "Identifier", InvariantOptions{
				Reason: "Expected an identifier as a function declaration lvalue",
				Loc:    instr.Value.GetLoc(),
			})
			var got string
			if value == nil {
				got = "null"
			} else {
				got = value.Type
			}
			Invariant(value != nil && value.Type == "FunctionExpression", InvariantOptions{
				Reason:      "Expected a function as a function declaration value",
				Description: Str("Got " + got + " at " + PrintInstruction(instr)),
				Loc:         instr.Value.GetLoc(),
			})
			return withLoc(instr.Loc, must(babel.FunctionDeclaration(
				genLvalue,
				value.Children("params"),
				value.Child("body"),
				value.Bool("generator"),
				value.Bool("async"),
			)))
		case InstructionKindReassign:
			Invariant(value != nil, InvariantOptions{
				Reason: "Expected a value for reassignment",
				Loc:    instr.Value.GetLoc(),
			})
			expr := must(babel.AssignmentExpression("=", codegenLValue(cx, lvalue), value))
			if instr.Lvalue != nil {
				if _, ok := instr.Value.(*StoreContext); !ok {
					cx.temp.Set(instr.Lvalue.Identifier.DeclarationId, expr)
					return nil
				}
				// A chained reassignment of a context variable.
				statement := codegenInstruction(cx, instr, expr)
				if statement.Type == "EmptyStatement" {
					return nil
				}
				return statement
			}
			return withLoc(instr.Loc, must(babel.ExpressionStatement(expr)))
		case InstructionKindCatch:
			return must(babel.EmptyStatement())
		case InstructionKindHoistedLet, InstructionKindHoistedConst, InstructionKindHoistedFunction:
			Invariant(false, InvariantOptions{
				Reason: "Expected " + string(kind) + " to have been pruned in PruneHoistedContexts",
				Loc:    instr.Loc,
			})
		}
		panic(fmt.Sprintf("Unexpected instruction kind `%s`", kind))
	case *StartMemoize, *FinishMemoize:
		return nil
	case *Debugger:
		return must(babel.DebuggerStatement())
	case *ObjectMethod:
		Invariant(instr.Lvalue != nil, InvariantOptions{
			Reason: "Expected object methods to have a temp lvalue",
			Loc:    GeneratedSource,
		})
		cx.objectMethods.Set(instr.Lvalue.Identifier.Id, v)
		return nil
	}
	value := codegenInstructionValue(cx, instr.Value)
	statement := codegenInstruction(cx, instr, value)
	if statement.Type == "EmptyStatement" {
		return nil
	}
	return statement
}

func codegenForInit(cx *codegenContext, init ReactiveValue) *babel.Node {
	sequence, ok := init.(*ReactiveSequenceValue)
	if !ok {
		return codegenInstructionValueToExpression(cx, init)
	}
	block := NewReactiveBlock()
	for _, instruction := range sequence.Instructions {
		*block = append(*block, &ReactiveInstructionStatement{Instruction: instruction})
	}
	body := codegenBlock(cx, block).Children("body")
	var declarators []*babel.Node
	kind := "const"
	for _, instr := range body {
		if instr.Type == "ExpressionStatement" {
			expression := instr.Child("expression")
			if expression.Type == "AssignmentExpression" && expression.Str("operator") == "=" {
				left := expression.Child("left")
				if left.Type == "Identifier" && len(declarators) > 0 {
					top := declarators[len(declarators)-1]
					id := top.Child("id")
					if id.Type == "Identifier" && id.Name() == left.Name() && top.Child("init") == nil {
						top.Set("init", expression.Child("right"))
						continue
					}
				}
			}
		}
		Invariant(instr.Type == "VariableDeclaration" && (instr.Str("kind") == "let" || instr.Str("kind") == "const"), InvariantOptions{
			Reason:      "Expected a variable declaration",
			Description: Str("Got " + instr.Type),
			Loc:         init.GetLoc(),
		})
		if instr.Str("kind") == "let" {
			kind = "let"
		}
		declarators = append(declarators, instr.Children("declarations")...)
	}
	Invariant(len(declarators) > 0, InvariantOptions{
		Reason: "Expected a variable declaration",
		Loc:    init.GetLoc(),
	})
	return must(babel.VariableDeclaration(kind, declarators))
}

func codegenDependency(cx *codegenContext, dependency *ReactiveScopeDependency) *babel.Node {
	object := convertIdentifier(dependency.Identifier)
	if len(dependency.Path) != 0 {
		hasOptional := false
		for _, entry := range dependency.Path {
			if entry.Optional {
				hasOptional = true
			}
		}
		for _, entry := range dependency.Path {
			var property *babel.Node
			if entry.Property.IsNumber {
				property = must(babel.NumericLiteral(entry.Property.Number))
			} else {
				property = must(babel.Identifier(entry.Property.String))
			}
			isComputed := entry.Property.IsNumber
			if hasOptional {
				object = must(babel.OptionalMemberExpression(object, property, isComputed, entry.Optional))
			} else {
				object = must(babel.MemberExpression(object, property, isComputed))
			}
		}
	}
	return object
}

// createVariableDeclarator builds a declarator whose location goes from
// the start of id to the end of init (or of id without init): the HIR
// does not keep the declarator's own location.
func createVariableDeclarator(id, init *babel.Node) *babel.Node {
	node := must(babel.VariableDeclarator(id, init))
	if id.Loc != nil && id.Loc != codegenGeneratedLoc && (init == nil || init.Loc != nil) {
		end := id.Loc.End
		if init != nil && init.Loc != codegenGeneratedLoc {
			end = init.Loc.End
		}
		node.Loc = &babel.SourceLocation{Start: id.Loc.Start, End: end, Filename: id.Loc.Filename}
	}
	return node
}

func createHookGuard(guard ExternalFunction, context *ProgramContext, stmts []*babel.Node, before, after GuardKind) *babel.Node {
	guardFnName := context.AddImportSpecifier(guard, nil).Name
	createHookGuardImpl := func(kind GuardKind) *babel.Node {
		return must(babel.ExpressionStatement(must(babel.CallExpression(must(babel.Identifier(guardFnName)), []*babel.Node{
			must(babel.NumericLiteral(int(kind))),
		}))))
	}
	return must(babel.TryStatement(
		must(babel.BlockStatement(append([]*babel.Node{createHookGuardImpl(before)}, stmts...))),
		nil,
		must(babel.BlockStatement([]*babel.Node{createHookGuardImpl(after)})),
	))
}

// createCallExpression builds a call. With enableEmitHookGuards, a hook
// call is wrapped in a function that calls the hook between the guard
// calls that allow and disallow hooks:
//
//	(function () { try { $dispatcherGuard(AllowHook); return useHook(a); } finally { $dispatcherGuard(DisallowHook); } })()
func createCallExpression(env *Environment, callee *babel.Node, args []*babel.Node, loc *SourceLocation, isHook bool) *babel.Node {
	callExpr := must(babel.CallExpression(callee, args))
	if loc != nil && !loc.IsGenerated() {
		callExpr.Loc = babelLoc(loc)
	}
	if hookGuard := env.Config.EnableEmitHookGuards; hookGuard != nil && isHook && env.OutputMode == OutputModeClient {
		iife := must(babel.FunctionExpression(nil, []*babel.Node{}, must(babel.BlockStatement([]*babel.Node{
			createHookGuard(*hookGuard, env.ProgramContext, []*babel.Node{must(babel.ReturnStatement(callExpr))}, GuardKindAllowHook, GuardKindDisallowHook),
		}))))
		return must(babel.CallExpression(iife, []*babel.Node{}))
	}
	return callExpr
}

func codegenLabel(id BlockId) string {
	return "bb" + strconv.Itoa(int(id))
}

func codegenInstruction(cx *codegenContext, instr *ReactiveInstruction, value *babel.Node) *babel.Node {
	if isBabelType(value, "Statement") {
		return value
	}
	if instr.Lvalue == nil {
		return must(babel.ExpressionStatement(convertValueToExpression(value)))
	}
	if instr.Lvalue.Identifier.Name == nil {
		// A temporary.
		cx.temp.Set(instr.Lvalue.Identifier.DeclarationId, value)
		return must(babel.EmptyStatement())
	}
	expressionValue := convertValueToExpression(value)
	if cx.hasDeclared(instr.Lvalue.Identifier) {
		return withLoc(instr.Loc, must(babel.ExpressionStatement(must(babel.AssignmentExpression(
			"=",
			convertIdentifier(instr.Lvalue.Identifier),
			expressionValue,
		)))))
	}
	return withLoc(instr.Loc, must(babel.VariableDeclaration("const", []*babel.Node{
		createVariableDeclarator(convertIdentifier(instr.Lvalue.Identifier), expressionValue),
	})))
}

func convertValueToExpression(value *babel.Node) *babel.Node {
	if value.Type == "JSXText" {
		return withNodeLoc(value.Loc, must(babel.StringLiteral(value.Str("value"))))
	}
	return value
}

func codegenInstructionValueToExpression(cx *codegenContext, instrValue ReactiveValue) *babel.Node {
	return convertValueToExpression(codegenInstructionValue(cx, instrValue))
}

func codegenArguments(cx *codegenContext, args []Argument) []*babel.Node {
	out := make([]*babel.Node, 0, len(args))
	for _, arg := range args {
		out = append(out, codegenArgument(cx, arg))
	}
	return out
}

func codegenInstructionValue(cx *codegenContext, instrValue ReactiveValue) *babel.Node {
	var value *babel.Node
	switch v := instrValue.(type) {
	case *ArrayExpression:
		elements := make([]*babel.Node, 0, len(v.Elements))
		for _, element := range v.Elements {
			switch element := element.(type) {
			case *Place:
				elements = append(elements, codegenPlaceToExpression(cx, element))
			case *SpreadPattern:
				elements = append(elements, must(babel.SpreadElement(codegenPlaceToExpression(cx, element.Place))))
			default:
				elements = append(elements, nil)
			}
		}
		value = must(babel.ArrayExpression(elements))
	case *BinaryExpression:
		left := codegenPlaceToExpression(cx, v.Left)
		right := codegenPlaceToExpression(cx, v.Right)
		value = withLoc(v.Loc, must(babel.BinaryExpression(v.Operator, left, right)))
	case *UnaryExpression:
		value = must(babel.UnaryExpression(v.Operator, codegenPlaceToExpression(cx, v.Value)))
	case *Primitive:
		value = codegenValue(v.Loc, v.Value)
	case *CallExpression:
		if cx.env.Config.EnableForest {
			callee := codegenPlaceToExpression(cx, v.Callee)
			args := codegenArguments(cx, v.Args)
			value = must(babel.CallExpression(callee, args))
			if v.TypeArguments != nil {
				value.Set("typeArguments", must(babel.TypeParameterInstantiation(v.TypeArguments)))
			}
			break
		}
		isHook := GetHookKind(cx.env, v.Callee.Identifier) != ""
		callee := codegenPlaceToExpression(cx, v.Callee)
		args := codegenArguments(cx, v.Args)
		value = createCallExpression(cx.env, callee, args, v.Loc, isHook)
	case *ReactiveOptionalCallValue:
		optionalValue := codegenInstructionValueToExpression(cx, v.Value)
		switch optionalValue.Type {
		case "OptionalCallExpression", "CallExpression":
			callee := optionalValue.Child("callee")
			Invariant(isBabelType(callee, "Expression"), InvariantOptions{
				Reason: "v8 intrinsics are validated during lowering",
				Loc:    nodeLocOrGenerated(callee),
			})
			value = must(babel.OptionalCallExpression(callee, optionalValue.Children("arguments"), v.Optional))
		case "OptionalMemberExpression", "MemberExpression":
			property := optionalValue.Child("property")
			Invariant(isBabelType(property, "Expression"), InvariantOptions{
				Reason: "Private names are validated during lowering",
				Loc:    nodeLocOrGenerated(property),
			})
			value = must(babel.OptionalMemberExpression(optionalValue.Child("object"), property, optionalValue.Bool("computed"), v.Optional))
		default:
			Invariant(false, InvariantOptions{
				Reason:      "Expected an optional value to resolve to a call expression or member expression",
				Description: Str("Got a `" + optionalValue.Type + "`"),
				Loc:         v.Loc,
			})
		}
	case *MethodCall:
		isHook := GetHookKind(cx.env, v.Property.Identifier) != ""
		memberExpr := codegenPlaceToExpression(cx, v.Property)
		Invariant(isBabelType(memberExpr, "MemberExpression") || isBabelType(memberExpr, "OptionalMemberExpression"), InvariantOptions{
			Reason:  "[Codegen] Internal error: MethodCall::property must be an unpromoted + unmemoized MemberExpression",
			Message: Str("Got: '" + memberExpr.Type + "'"),
			Loc:     nodeLocOrGenerated(memberExpr),
		})
		equivalent := babel.IsNodesEquivalent(memberExpr.Child("object"), codegenPlaceToExpression(cx, v.Receiver))
		Invariant(equivalent, InvariantOptions{
			Reason: "[Codegen] Internal error: Forget should always generate MethodCall::property " +
				"as a MemberExpression of MethodCall::receiver",
			Loc: nodeLocOrGenerated(memberExpr),
		})
		args := codegenArguments(cx, v.Args)
		value = createCallExpression(cx.env, memberExpr, args, v.Loc, isHook)
	case *NewExpression:
		callee := codegenPlaceToExpression(cx, v.Callee)
		args := codegenArguments(cx, v.Args)
		value = must(babel.NewExpression(callee, args))
	case *ObjectExpression:
		properties := []*babel.Node{}
		for _, property := range v.Properties {
			switch property := property.(type) {
			case *ObjectProperty:
				key := codegenObjectPropertyKey(cx, property.Key)
				switch property.Type {
				case "property":
					value := codegenPlaceToExpression(cx, property.Place)
					shorthand := key.Type == "Identifier" && value.Type == "Identifier" && value.Name() == key.Name()
					properties = append(properties, must(babel.ObjectProperty(key, value, property.Key.Kind == "computed", shorthand)))
				case "method":
					method, ok := cx.objectMethods.Get(property.Place.Identifier.Id)
					Invariant(ok, InvariantOptions{
						Reason: "Expected ObjectMethod instruction",
						Loc:    GeneratedSource,
					})
					reactiveFunction := BuildReactiveFunction(method.LoweredFunc.Func)
					PruneUnusedLabels(reactiveFunction)
					PruneUnusedLValues(reactiveFunction)
					fn := codegenReactiveFunction(newCodegenContext(cx.env, reactiveFunctionName(reactiveFunction), cx.uniqueIdentifiers, cx.fbtOperands, cx.temp), reactiveFunction)
					// Upstream passes false for computed, so that a method
					// with a computed key loses its brackets, or, for a
					// key that is not an identifier or a literal, fails
					// the builder's check; the port passes whether the key
					// is computed, as the property case does
					// (testdata/differences.json, bug
					// objectMethodComputed).
					computed := property.Key.Kind == "computed" && !reproduceObjectMethodComputed
					babelNode := must(babel.ObjectMethod("method", key, fn.Params, fn.Body, computed))
					babelNode.Set("async", fn.Async)
					babelNode.Set("generator", fn.Generator)
					properties = append(properties, babelNode)
				default:
					panic(fmt.Sprintf("Unexpected property type: %s", property.Type))
				}
			case *SpreadPattern:
				properties = append(properties, must(babel.SpreadElement(codegenPlaceToExpression(cx, property.Place))))
			}
		}
		value = must(babel.ObjectExpression(properties))
	case *JSXText:
		value = withLoc(v.Loc, must(babel.JSXText(v.Value)))
	case *JsxExpression:
		value = codegenJsxExpression(cx, v)
	case *JsxFragment:
		children := make([]*babel.Node, 0, len(v.Children))
		for _, child := range v.Children {
			children = append(children, codegenJsxElement(cx, child))
		}
		value = must(babel.JSXFragment(must(babel.JSXOpeningFragment()), must(babel.JSXClosingFragment()), children))
	case *UnsupportedNode:
		if !isBabelType(v.Node, "Expression") {
			return v.Node
		}
		value = v.Node
	case *PropertyStore, *PropertyLoad, *PropertyDelete:
		var object *Place
		var property PropertyLiteral
		switch v := v.(type) {
		case *PropertyStore:
			object, property = v.Object, v.Property
		case *PropertyLoad:
			object, property = v.Object, v.Property
		case *PropertyDelete:
			object, property = v.Object, v.Property
		}
		// Only single chains of optional member expressions are lowered
		// (see BuildHIR.ts).
		var memberExpr *babel.Node
		if !property.IsNumber {
			memberExpr = must(babel.MemberExpression(codegenPlaceToExpression(cx, object), must(babel.Identifier(property.String))))
		} else {
			memberExpr = must(babel.MemberExpression(codegenPlaceToExpression(cx, object), must(babel.NumericLiteral(property.Number)), true))
		}
		switch v := v.(type) {
		case *PropertyStore:
			value = must(babel.AssignmentExpression("=", memberExpr, codegenPlaceToExpression(cx, v.Value)))
		case *PropertyLoad:
			value = memberExpr
		default:
			value = must(babel.UnaryExpression("delete", memberExpr))
		}
	case *ComputedStore:
		value = must(babel.AssignmentExpression(
			"=",
			must(babel.MemberExpression(codegenPlaceToExpression(cx, v.Object), codegenPlaceToExpression(cx, v.Property), true)),
			codegenPlaceToExpression(cx, v.Value),
		))
	case *ComputedLoad:
		object := codegenPlaceToExpression(cx, v.Object)
		property := codegenPlaceToExpression(cx, v.Property)
		value = must(babel.MemberExpression(object, property, true))
	case *ComputedDelete:
		value = must(babel.UnaryExpression("delete", must(babel.MemberExpression(
			codegenPlaceToExpression(cx, v.Object),
			codegenPlaceToExpression(cx, v.Property),
			true,
		))))
	case *LoadLocal:
		value = codegenPlaceToExpression(cx, v.Place)
	case *LoadContext:
		value = codegenPlaceToExpression(cx, v.Place)
	case *FunctionExpression:
		value = codegenFunctionExpression(cx, v)
	case *TaggedTemplateExpression:
		tag := codegenPlaceToExpression(cx, v.Tag)
		quasi := must(babel.TemplateLiteral([]*babel.Node{must(babel.TemplateElement(templateQuasiObject(v.Value)))}, []*babel.Node{}))
		value = withLoc(v.Loc, must(babel.TaggedTemplateExpression(tag, quasi)))
	case *TypeCastExpression:
		if isBabelType(v.TypeAnnotation, "TSType") {
			if v.TypeAnnotationKind == "satisfies" {
				value = must(babel.TSSatisfiesExpression(codegenPlaceToExpression(cx, v.Value), v.TypeAnnotation))
			} else {
				value = must(babel.TSAsExpression(codegenPlaceToExpression(cx, v.Value), v.TypeAnnotation))
			}
		} else {
			value = must(babel.TypeCastExpression(codegenPlaceToExpression(cx, v.Value), must(babel.TypeAnnotation(v.TypeAnnotation))))
		}
	case *ReactiveLogicalValue:
		left := codegenInstructionValueToExpression(cx, v.Left)
		right := codegenInstructionValueToExpression(cx, v.Right)
		value = withLoc(v.Loc, must(babel.LogicalExpression(v.Operator, left, right)))
	case *ReactiveTernaryValue:
		test := codegenInstructionValueToExpression(cx, v.Test)
		consequent := codegenInstructionValueToExpression(cx, v.Consequent)
		alternate := codegenInstructionValueToExpression(cx, v.Alternate)
		value = withLoc(v.Loc, must(babel.ConditionalExpression(test, consequent, alternate)))
	case *ReactiveSequenceValue:
		block := NewReactiveBlock()
		for _, instruction := range v.Instructions {
			*block = append(*block, &ReactiveInstructionStatement{Instruction: instruction})
		}
		body := codegenBlockNoReset(cx, block).Children("body")
		expressions := make([]*babel.Node, 0, len(body)+1)
		for _, stmt := range body {
			expressions = append(expressions, codegenSequenceItem(cx, stmt))
		}
		if len(expressions) == 0 {
			value = codegenInstructionValueToExpression(cx, v.Value)
		} else {
			expressions = append(expressions, codegenInstructionValueToExpression(cx, v.Value))
			value = withLoc(v.Loc, must(babel.SequenceExpression(expressions)))
		}
	case *TemplateLiteral:
		quasis := make([]*babel.Node, 0, len(v.Quasis))
		for _, q := range v.Quasis {
			quasis = append(quasis, must(babel.TemplateElement(templateQuasiObject(q))))
		}
		subexprs := make([]*babel.Node, 0, len(v.Subexprs))
		for _, p := range v.Subexprs {
			subexprs = append(subexprs, codegenPlaceToExpression(cx, p))
		}
		value = withLoc(v.Loc, must(babel.TemplateLiteral(quasis, subexprs)))
	case *LoadGlobal:
		value = must(babel.Identifier(v.Binding.Name))
	case *RegExpLiteral:
		value = must(babel.RegExpLiteral(v.Pattern, v.Flags))
	case *MetaProperty:
		value = must(babel.MetaProperty(must(babel.Identifier(v.Meta)), must(babel.Identifier(v.Property))))
	case *Await:
		value = must(babel.AwaitExpression(codegenPlaceToExpression(cx, v.Value)))
	case *GetIterator:
		value = codegenPlaceToExpression(cx, v.Collection)
	case *IteratorNext:
		value = codegenPlaceToExpression(cx, v.Iterator)
	case *NextPropertyOf:
		value = codegenPlaceToExpression(cx, v.Value)
	case *PostfixUpdate:
		value = must(babel.UpdateExpression(v.Operation, codegenPlaceToExpression(cx, v.Lvalue), false))
	case *PrefixUpdate:
		value = must(babel.UpdateExpression(v.Operation, codegenPlaceToExpression(cx, v.Lvalue), true))
	case *StoreLocal:
		Invariant(v.Lvalue.Kind == InstructionKindReassign, InvariantOptions{
			Reason: "Unexpected StoreLocal in codegenInstructionValue",
			Loc:    v.Loc,
		})
		value = must(babel.AssignmentExpression("=", codegenLValue(cx, v.Lvalue.Place), codegenPlaceToExpression(cx, v.Value)))
	case *StoreGlobal:
		value = must(babel.AssignmentExpression("=", must(babel.Identifier(v.Name)), codegenPlaceToExpression(cx, v.Value)))
	case *StartMemoize, *FinishMemoize, *Debugger, *DeclareLocal, *DeclareContext, *Destructure, *ObjectMethod, *StoreContext:
		Invariant(false, InvariantOptions{
			Reason: "Unexpected " + instrValue.ValueKind() + " in codegenInstructionValue",
			Loc:    instrValue.GetLoc(),
		})
	default:
		panic(fmt.Sprintf("Unexpected instruction value kind `%s`", instrValue.ValueKind()))
	}
	if loc := instrValue.GetLoc(); loc != nil && !loc.IsGenerated() {
		value.Loc = babelLoc(loc)
	}
	return value
}

// reproduceObjectMethodComputed makes codegen build every object method
// with computed false, as upstream does. Only a test sets it, to show that
// the documented difference (bug objectMethodComputed) comes from it.
var reproduceObjectMethodComputed = false

func reactiveFunctionName(fn *ReactiveFunction) string {
	if fn.Id != nil {
		return *fn.Id
	}
	return "[[ anonymous ]]"
}

// templateQuasiObject is the {raw, cooked} object of a template element;
// the TemplateElement builder sets its cooked value.
func templateQuasiObject(q TemplateQuasi) *babel.Object {
	var cooked any
	if q.Cooked != nil {
		cooked = *q.Cooked
	}
	return babel.NewObject("raw", q.Raw, "cooked", cooked)
}

// codegenSequenceItem converts a statement of a sequence expression to an
// expression, recording a Todo error for a statement that is not an
// expression statement.
func codegenSequenceItem(cx *codegenContext, stmt *babel.Node) *babel.Node {
	if stmt.Type == "ExpressionStatement" {
		return stmt.Child("expression")
	}
	if isBabelType(stmt, "VariableDeclaration") {
		declarator := stmt.Children("declarations")[0]
		name := "undefined"
		if id := declarator.Child("id"); id.Type == "Identifier" {
			name = id.Name()
		}
		cx.recordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Reason:   "(CodegenReactiveFunction::codegenInstructionValue) Cannot declare variables in a value block, tried to declare '" + name + "'",
			Category: ErrorCategoryTodo,
			Loc:      nodeLoc(declarator),
		}))
		// The node is an object, which a template literal prints as
		// [object Object].
		return must(babel.StringLiteral("TODO handle [object Object]"))
	}
	cx.recordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(CodegenReactiveFunction::codegenInstructionValue) Handle conversion of " + stmt.Type + " to expression",
		Category: ErrorCategoryTodo,
		Loc:      nodeLoc(stmt),
	}))
	return must(babel.StringLiteral("TODO handle " + stmt.Type))
}

func codegenFunctionExpression(cx *codegenContext, v *FunctionExpression) *babel.Node {
	loweredFunc := v.LoweredFunc.Func
	reactiveFunction := BuildReactiveFunction(loweredFunc)
	PruneUnusedLabels(reactiveFunction)
	PruneUnusedLValues(reactiveFunction)
	PruneHoistedContexts(reactiveFunction)
	fn := codegenReactiveFunction(newCodegenContext(cx.env, reactiveFunctionName(reactiveFunction), cx.uniqueIdentifiers, cx.fbtOperands, cx.temp), reactiveFunction)

	var value *babel.Node
	if v.Type == "ArrowFunctionExpression" {
		body := fn.Body
		if statements := body.Children("body"); len(statements) == 1 && len(loweredFunc.Directives) == 0 {
			if stmt := statements[0]; stmt.Type == "ReturnStatement" && stmt.Child("argument") != nil {
				body = stmt.Child("argument")
			}
		}
		value = must(babel.ArrowFunctionExpression(fn.Params, body, fn.Async))
	} else {
		var id *babel.Node
		if v.Name != nil {
			id = must(babel.Identifier(*v.Name))
		}
		value = must(babel.FunctionExpression(id, fn.Params, fn.Body, fn.Generator, fn.Async))
	}
	if cx.env.Config.EnableNameAnonymousFunctions && v.Name == nil && v.NameHint != nil {
		name := *v.NameHint
		value = must(babel.MemberExpression(
			must(babel.ObjectExpression([]*babel.Node{must(babel.ObjectProperty(must(babel.StringLiteral(name)), value))})),
			must(babel.StringLiteral(name)),
			true,
			false,
		))
	}
	return value
}

func jsxTagLoc(tag JsxTag) *SourceLocation {
	switch tag := tag.(type) {
	case *Place:
		return tag.Loc
	case *BuiltinTag:
		return tag.Loc
	}
	return nil
}

// splitJsxName is name.split(':', 2): the parts before and after the
// first colon, without anything after a second colon.
func splitJsxName(name string) (string, string) {
	parts := strings.Split(name, ":")
	return parts[0], parts[1]
}

func codegenJsxExpression(cx *codegenContext, v *JsxExpression) *babel.Node {
	attributes := make([]*babel.Node, 0, len(v.Props))
	for _, attribute := range v.Props {
		attributes = append(attributes, codegenJsxAttribute(cx, attribute))
	}
	var tagValue *babel.Node
	switch tag := v.Tag.(type) {
	case *Place:
		tagValue = codegenPlaceToExpression(cx, tag)
	case *BuiltinTag:
		tagValue = must(babel.StringLiteral(tag.Name))
	}
	tagLoc := jsxTagLoc(v.Tag)
	var tag *babel.Node
	switch tagValue.Type {
	case "Identifier":
		tag = withLoc(tagLoc, must(babel.JSXIdentifier(tagValue.Name())))
	case "MemberExpression":
		tag = convertMemberExpressionToJsx(tagValue)
	default:
		Invariant(tagValue.Type == "StringLiteral", InvariantOptions{
			Reason: "Expected JSX tag to be an identifier or string, got `" + tagValue.Type + "`",
			Loc:    nodeLocOrGenerated(tagValue),
		})
		if name := tagValue.Str("value"); strings.Contains(name, ":") {
			namespace, local := splitJsxName(name)
			tag = withLoc(tagLoc, must(babel.JSXNamespacedName(
				withLoc(tagLoc, must(babel.JSXIdentifier(namespace))),
				withLoc(tagLoc, must(babel.JSXIdentifier(local))),
			)))
		} else {
			tag = withLoc(v.Loc, must(babel.JSXIdentifier(name)))
		}
	}
	var children []*babel.Node
	if tagValue.Type == "StringLiteral" && singleChildFbtTags[tagValue.Str("value")] {
		Invariant(v.Children != nil, InvariantOptions{
			Reason: "Expected fbt element to have children",
			Loc:    v.Loc,
		})
		children = make([]*babel.Node, 0, len(v.Children))
		for _, child := range v.Children {
			children = append(children, codegenJsxFbtChildElement(cx, child))
		}
	} else {
		children = make([]*babel.Node, 0, len(v.Children))
		for _, child := range v.Children {
			children = append(children, codegenJsxElement(cx, child))
		}
	}
	selfClosing := v.Children == nil
	opening := withLoc(v.OpeningLoc, must(babel.JSXOpeningElement(tag, attributes, selfClosing)))
	var closing *babel.Node
	if v.Children != nil {
		closing = withLoc(v.ClosingLoc, must(babel.JSXClosingElement(tag)))
	}
	return withLoc(v.Loc, must(babel.JSXElement(opening, closing, children, selfClosing)))
}

// singleChildFbtTags is SINGLE_CHILD_FBT_TAGS of
// MemoizeFbtAndMacroOperandsInSameScope.ts.
var singleChildFbtTags = map[string]bool{"fbt:param": true, "fbs:param": true}

// stringRequiresExprContainer is STRING_REQUIRES_EXPR_CONTAINER_PATTERN:
// a JSX attribute string with a control character, a character outside
// ASCII, a double quote or a backslash is put in an expression container,
// because older versions of Babel escape such strings. In UTF-8 (or the
// WTF-8 of lone surrogates) every character outside ASCII has a byte of
// 0x80 or more.
func stringRequiresExprContainer(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= 0x1F || b >= 0x7F || b == '"' || b == '\\' {
			return true
		}
	}
	return false
}

func codegenJsxAttribute(cx *codegenContext, attribute *JsxAttribute) *babel.Node {
	switch attribute.Kind {
	case "JsxAttribute":
		var propName *babel.Node
		if !strings.Contains(attribute.Name, ":") {
			propName = withLoc(attribute.Place.Loc, must(babel.JSXIdentifier(attribute.Name)))
		} else {
			namespace, name := splitJsxName(attribute.Name)
			propName = withLoc(attribute.Place.Loc, must(babel.JSXNamespacedName(
				withLoc(attribute.Place.Loc, must(babel.JSXIdentifier(namespace))),
				withLoc(attribute.Place.Loc, must(babel.JSXIdentifier(name))),
			)))
		}
		innerValue := codegenPlaceToExpression(cx, attribute.Place)
		var value *babel.Node
		if innerValue.Type == "StringLiteral" {
			value = innerValue
			if stringRequiresExprContainer(value.Str("value")) && !cx.fbtOperands.Has(attribute.Place.Identifier.Id) {
				value = withNodeLoc(value.Loc, must(babel.JSXExpressionContainer(value)))
			}
		} else {
			// A fragment is allowed as an attribute value, but many tools
			// do not support it, so it is put in an expression container
			// as well.
			value = withLoc(attribute.Place.Loc, must(babel.JSXExpressionContainer(innerValue)))
		}
		return withLoc(attribute.Place.Loc, must(babel.JSXAttribute(propName, value)))
	case "JsxSpreadAttribute":
		return must(babel.JSXSpreadAttribute(codegenPlaceToExpression(cx, attribute.Argument)))
	}
	panic(fmt.Sprintf("Unexpected attribute kind `%s`", attribute.Kind))
}

// jsxTextRequiresExprContainer is
// JSX_TEXT_CHILD_REQUIRES_EXPR_CONTAINER_PATTERN.
func jsxTextRequiresExprContainer(s string) bool {
	return strings.ContainsAny(s, "<>&{}")
}

func codegenJsxElement(cx *codegenContext, place *Place) *babel.Node {
	value := codegenPlace(cx, place)
	switch value.Type {
	case "JSXText":
		if text := value.Str("value"); jsxTextRequiresExprContainer(text) {
			return withLoc(place.Loc, must(babel.JSXExpressionContainer(withLoc(place.Loc, must(babel.StringLiteral(text))))))
		}
		return withLoc(place.Loc, must(babel.JSXText(value.Str("value"))))
	case "JSXElement", "JSXFragment":
		return value
	}
	return withLoc(place.Loc, must(babel.JSXExpressionContainer(value)))
}

func codegenJsxFbtChildElement(cx *codegenContext, place *Place) *babel.Node {
	value := codegenPlace(cx, place)
	switch value.Type {
	// fbt:param only allows a JSX element or an expression container as
	// children.
	case "JSXText", "JSXElement":
		return value
	}
	return withLoc(place.Loc, must(babel.JSXExpressionContainer(value)))
}

func convertMemberExpressionToJsx(expr *babel.Node) *babel.Node {
	Invariant(expr.Child("property").Type == "Identifier", InvariantOptions{
		Reason: "Expected JSX member expression property to be a string",
		Loc:    nodeLocOrGenerated(expr),
	})
	property := must(babel.JSXIdentifier(expr.Child("property").Name()))
	object := expr.Child("object")
	if object.Type == "Identifier" {
		return must(babel.JSXMemberExpression(must(babel.JSXIdentifier(object.Name())), property))
	}
	Invariant(object.Type == "MemberExpression", InvariantOptions{
		Reason: "Expected JSX member expression to be an identifier or nested member expression",
		Loc:    nodeLocOrGenerated(object),
	})
	return must(babel.JSXMemberExpression(convertMemberExpressionToJsx(object), property))
}

func codegenObjectPropertyKey(cx *codegenContext, key ObjectPropertyKey) *babel.Node {
	switch key.Kind {
	case "string":
		return must(babel.StringLiteral(key.Name))
	case "identifier":
		return must(babel.Identifier(key.Name))
	case "computed":
		expr := codegenPlace(cx, key.Computed)
		Invariant(isBabelType(expr, "Expression"), InvariantOptions{
			Reason: "Expected object property key to be an expression",
			Loc:    key.Computed.Loc,
		})
		return expr
	case "number":
		return must(babel.NumericLiteral(key.Number))
	}
	// Upstream's switch has no default and returns undefined.
	return nil
}

func codegenArrayPattern(cx *codegenContext, pattern *ArrayPattern) *babel.Node {
	hasHoles := false
	for _, item := range pattern.Items {
		if _, ok := item.(*Hole); ok {
			hasHoles = true
		}
	}
	if hasHoles {
		// The elements are added after the node is built: older versions
		// of Babel reject null elements of an array pattern.
		result := withLoc(pattern.Loc, must(babel.ArrayPattern([]*babel.Node{})))
		elements := []*babel.Node{}
		for _, item := range pattern.Items {
			if _, ok := item.(*Hole); ok {
				elements = append(elements, nil)
			} else {
				elements = append(elements, codegenLValue(cx, item))
			}
		}
		result.Set("elements", elements)
		return result
	}
	elements := make([]*babel.Node, 0, len(pattern.Items))
	for _, item := range pattern.Items {
		elements = append(elements, codegenLValue(cx, item))
	}
	return withLoc(pattern.Loc, must(babel.ArrayPattern(elements)))
}

// codegenLValue generates a pattern: pattern is a *Place, *SpreadPattern,
// *ArrayPattern or *ObjectPattern.
func codegenLValue(cx *codegenContext, pattern any) *babel.Node {
	switch pattern := pattern.(type) {
	case *ArrayPattern:
		return codegenArrayPattern(cx, pattern)
	case *ObjectPattern:
		properties := make([]*babel.Node, 0, len(pattern.Properties))
		for _, property := range pattern.Properties {
			switch property := property.(type) {
			case *ObjectProperty:
				key := codegenObjectPropertyKey(cx, property.Key)
				value := codegenLValue(cx, property.Place)
				shorthand := key.Type == "Identifier" && value.Type == "Identifier" && value.Name() == key.Name()
				properties = append(properties, must(babel.ObjectProperty(key, value, property.Key.Kind == "computed", shorthand)))
			case *SpreadPattern:
				properties = append(properties, must(babel.RestElement(codegenLValue(cx, property.Place))))
			}
		}
		return withLoc(pattern.Loc, must(babel.ObjectPattern(properties)))
	case *SpreadPattern:
		return must(babel.RestElement(codegenLValue(cx, pattern.Place)))
	case *Place:
		return convertIdentifier(pattern.Identifier)
	}
	panic(fmt.Sprintf("Unexpected pattern kind `%T`", pattern))
}

// codegenValue generates a primitive: a float64, bool, string, nil (null)
// or babel.Undefined.
func codegenValue(loc *SourceLocation, value any) *babel.Node {
	switch v := value.(type) {
	case float64:
		if v < 0 {
			// Babel's generator prints invalid code for a negative
			// number literal with { compact: true }.
			return must(babel.UnaryExpression("-", must(babel.NumericLiteral(-v)), false))
		}
		return must(babel.NumericLiteral(v))
	case bool:
		return must(babel.BooleanLiteral(v))
	case string:
		return withLoc(loc, must(babel.StringLiteral(v)))
	case nil:
		return must(babel.NullLiteral())
	}
	if value == babel.Undefined {
		return must(babel.Identifier("undefined"))
	}
	panic("Unexpected primitive value kind")
}

func codegenArgument(cx *codegenContext, arg Argument) *babel.Node {
	if spread, ok := arg.(*SpreadPattern); ok {
		return must(babel.SpreadElement(codegenPlaceToExpression(cx, spread.Place)))
	}
	return codegenPlaceToExpression(cx, arg.(*Place))
}

func codegenPlaceToExpression(cx *codegenContext, place *Place) *babel.Node {
	return convertValueToExpression(codegenPlace(cx, place))
}

func codegenPlace(cx *codegenContext, place *Place) *babel.Node {
	tmp, known := cx.temp.Get(place.Identifier.DeclarationId)
	if tmp != nil {
		return tmp
	}
	Invariant(place.Identifier.Name != nil || known, InvariantOptions{
		Reason:      "[Codegen] No value found for temporary",
		Description: Str("Value for '" + PrintPlace(place) + "' was not set in the codegen context"),
		Loc:         place.Loc,
	})
	identifier := convertIdentifier(place.Identifier)
	identifier.Loc = babelLoc(place.Loc)
	return identifier
}

func convertIdentifier(identifier *Identifier) *babel.Node {
	Invariant(identifier.Name != nil && identifier.Name.Kind == "named", InvariantOptions{
		Reason:      "Expected temporaries to be promoted to named identifiers in an earlier pass",
		Description: Str("identifier " + strconv.Itoa(int(identifier.Id)) + " is unnamed"),
		Loc:         GeneratedSource,
	})
	return withLoc(identifier.Loc, must(babel.Identifier(identifier.Name.Value)))
}

// scopeDependencyName is the name that dependencies are sorted by: the
// identifier's name and the path, joined by dots, with ? before an
// optional property.
func scopeDependencyName(dependency *ReactiveScopeDependency) string {
	parts := []string{dependency.Identifier.Name.Value}
	for _, entry := range dependency.Path {
		prefix := ""
		if entry.Optional {
			prefix = "?"
		}
		parts = append(parts, prefix+entry.Property.Text())
	}
	return strings.Join(parts, ".")
}

func compareScopeDependency(a, b *ReactiveScopeDependency) int {
	Invariant(a.Identifier.Name != nil && a.Identifier.Name.Kind == "named" && b.Identifier.Name != nil && b.Identifier.Name.Kind == "named", InvariantOptions{
		Reason: "[Codegen] Expected named identifier for dependency",
		Loc:    a.Identifier.Loc,
	})
	return compareJSStrings(scopeDependencyName(a), scopeDependencyName(b))
}

func compareScopeDeclaration(a, b *ReactiveScopeDeclaration) int {
	Invariant(a.Identifier.Name != nil && a.Identifier.Name.Kind == "named" && b.Identifier.Name != nil && b.Identifier.Name.Kind == "named", InvariantOptions{
		Reason: "[Codegen] Expected named identifier for declaration",
		Loc:    a.Identifier.Loc,
	})
	return compareJSStrings(a.Identifier.Name.Value, b.Identifier.Name.Value)
}

// compareJSStrings compares two strings as JavaScript's < and > do, by
// UTF-16 code units.
func compareJSStrings(a, b string) int {
	switch c := babel.CompareUTF16(a, b); {
	case c < 0:
		return -1
	case c > 0:
		return 1
	}
	return 0
}
