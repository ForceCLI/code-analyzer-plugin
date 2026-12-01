package reactcompiler

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is HIR/HIRBuilder.ts.

// WipBlock is a block under construction, without a terminal yet.
type WipBlock struct {
	Id           BlockId
	Instructions []*Instruction
	Kind         BlockKind
}

// builderScope is a loop, label or switch in which break and continue
// resolve. Label "" is null (labels are never empty).
type builderScope struct {
	kind          string
	label         string
	continueBlock BlockId
	breakBlock    BlockId
}

func newWipBlock(id BlockId, kind BlockKind) *WipBlock {
	return &WipBlock{Id: id, Kind: kind}
}

// BindingEntry is an entry of Bindings: the declaring Babel identifier and
// the HIR identifier for it.
type BindingEntry struct {
	Node       *babel.Node
	Identifier *Identifier
}

// Bindings maps the (possibly renamed) names of the variables of a
// function, and of the functions nested in it, which share the map.
type Bindings = JSMap[string, *BindingEntry]

// HIRBuilder builds the control-flow graph of a function.
type HIRBuilder struct {
	completed             *JSMap[BlockId, *BasicBlock]
	current               *WipBlock
	entry                 BlockId
	scopes                []builderScope
	context               *JSMap[*babel.Node, *SourceLocation]
	bindings              *Bindings
	env                   *Environment
	exceptionHandlerStack []BlockId
	// FbtDepth counts the fbt tags among the ancestors of the Babel node
	// being lowered.
	FbtDepth int
}

// HIRBuilderOptions are the options of the HIRBuilder constructor; nil
// fields take the defaults (new maps, entry block kind "block").
type HIRBuilderOptions struct {
	Bindings       *Bindings
	Context        *JSMap[*babel.Node, *SourceLocation]
	EntryBlockKind BlockKind
}

// NewHIRBuilder is new HIRBuilder(env, options).
func NewHIRBuilder(env *Environment, options HIRBuilderOptions) *HIRBuilder {
	b := &HIRBuilder{
		completed: NewJSMap[BlockId, *BasicBlock](),
		env:       env,
		bindings:  options.Bindings,
		context:   options.Context,
	}
	if b.bindings == nil {
		b.bindings = NewJSMap[string, *BindingEntry]()
	}
	if b.context == nil {
		b.context = NewJSMap[*babel.Node, *SourceLocation]()
	}
	b.entry = MakeBlockId(int(env.NextBlockId()))
	kind := options.EntryBlockKind
	if kind == "" {
		kind = BlockKindBlock
	}
	b.current = newWipBlock(b.entry, kind)
	return b
}

// NextIdentifierId returns a new identifier id of the environment.
func (b *HIRBuilder) NextIdentifierId() IdentifierId {
	return b.env.NextIdentifierId()
}

// Context is the map of captured context variables to their locations.
func (b *HIRBuilder) Context() *JSMap[*babel.Node, *SourceLocation] {
	return b.context
}

// Bindings is the map of the function's variables.
func (b *HIRBuilder) Bindings() *Bindings {
	return b.bindings
}

// Environment is the builder's environment.
func (b *HIRBuilder) Environment() *Environment {
	return b.env
}

// RecordError records an error on the environment (an Invariant panics).
func (b *HIRBuilder) RecordError(err ErrorDetail) {
	b.env.RecordError(err)
}

// CurrentBlockKind is the kind of the block under construction.
func (b *HIRBuilder) CurrentBlockKind() BlockKind {
	return b.current.Kind
}

// Push appends an instruction to the current block. Inside a try block
// the block then ends in a maybe-throw terminal to the handler.
func (b *HIRBuilder) Push(instruction *Instruction) {
	b.current.Instructions = append(b.current.Instructions, instruction)
	if n := len(b.exceptionHandlerStack); n > 0 {
		handler := b.exceptionHandlerStack[n-1]
		continuationBlock := b.Reserve(b.CurrentBlockKind())
		b.TerminateWithContinuation(&MaybeThrowTerminal{
			Continuation: continuationBlock.Id,
			Handler:      &handler,
			Id:           MakeInstructionId(0),
			Loc:          instruction.Loc,
			Effects:      nil,
		}, continuationBlock)
	}
}

// EnterTryCatch runs fn with handler as the exception handler.
func (b *HIRBuilder) EnterTryCatch(handler BlockId, fn func()) {
	b.exceptionHandlerStack = append(b.exceptionHandlerStack, handler)
	fn()
	b.exceptionHandlerStack = b.exceptionHandlerStack[:len(b.exceptionHandlerStack)-1]
}

// ResolveThrowHandler is the innermost exception handler, or nil.
func (b *HIRBuilder) ResolveThrowHandler() *BlockId {
	if n := len(b.exceptionHandlerStack); n > 0 {
		h := b.exceptionHandlerStack[n-1]
		return &h
	}
	return nil
}

// MakeTemporary returns a new temporary identifier.
func (b *HIRBuilder) MakeTemporary(loc *SourceLocation) *Identifier {
	id := b.NextIdentifierId()
	return MakeTemporaryIdentifier(id, loc)
}

func (b *HIRBuilder) resolveBabelBinding(path *babel.NodePath) *babel.Binding {
	return path.Scope.GetBinding(path.Node.Name())
}

// ResolveIdentifier maps an Identifier or JSXIdentifier path to the
// variable it references: a variable of the function (renamed, with a
// Babel rename of the binding, when another variable of the function has
// the same name), an import or declaration of the module, or a global.
func (b *HIRBuilder) ResolveIdentifier(path *babel.NodePath) VariableBinding {
	originalName := path.Node.Name()
	babelBinding := b.resolveBabelBinding(path)
	if babelBinding == nil {
		return VariableBinding{Kind: string(NonLocalGlobal), NonLocal: NonLocalBinding{Kind: NonLocalGlobal, Name: originalName}}
	}
	outerBinding := b.env.ParentFunction.Scope.Parent().GetBinding(originalName)
	if babelBinding == outerBinding {
		bpath := babelBinding.Path
		nonLocal := func(n NonLocalBinding) VariableBinding {
			return VariableBinding{Kind: string(n.Kind), NonLocal: n}
		}
		switch {
		case bpath.Is("ImportDefaultSpecifier"):
			return nonLocal(NonLocalBinding{Kind: NonLocalImportDefault, Name: originalName, Module: bpath.ParentPath.Node.Child("source").Str("value")})
		case bpath.Is("ImportSpecifier"):
			imported := bpath.Node.Child("imported")
			importedName := imported.Str("value")
			if imported.Type == "Identifier" {
				importedName = imported.Name()
			}
			return nonLocal(NonLocalBinding{Kind: NonLocalImportSpecifier, Name: originalName, Module: bpath.ParentPath.Node.Child("source").Str("value"), Imported: importedName})
		case bpath.Is("ImportNamespaceSpecifier"):
			return nonLocal(NonLocalBinding{Kind: NonLocalImportNamespace, Name: originalName, Module: bpath.ParentPath.Node.Child("source").Str("value")})
		default:
			return nonLocal(NonLocalBinding{Kind: NonLocalModuleLocal, Name: originalName})
		}
	}
	resolvedBinding := b.ResolveBinding(babelBinding.Identifier)
	if resolvedBinding.Name != nil && resolvedBinding.Name.Value != originalName {
		babelBinding.Scope.Rename(originalName, resolvedBinding.Name.Value)
	}
	return VariableBinding{Kind: "Identifier", Identifier: resolvedBinding, BindingKind: babelBinding.Kind}
}

// IsContextIdentifier reports whether the path references a context
// variable of the compiled function.
func (b *HIRBuilder) IsContextIdentifier(path *babel.NodePath) bool {
	binding := b.resolveBabelBinding(path)
	if binding == nil {
		return false
	}
	outerBinding := b.env.ParentFunction.Scope.Parent().GetBinding(path.Node.Name())
	if binding == outerBinding {
		return false
	}
	return b.env.IsContextIdentifier(binding.Identifier)
}

// ResolveBinding returns the identifier for a declaring Babel identifier,
// creating it (with a name made unique among the function's bindings by a
// _<n> suffix) on first use.
func (b *HIRBuilder) ResolveBinding(node *babel.Node) *Identifier {
	if node.Name() == "fbt" {
		b.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Category:    ErrorCategoryTodo,
			Reason:      "Support local variables named `fbt`",
			Description: Str("Local variables named `fbt` may conflict with the fbt plugin and are not yet supported"),
			Loc:         LocOrGenerated(node),
		}))
	}
	if node.Name() == "this" {
		b.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
			Category:    ErrorCategoryUnsupportedSyntax,
			Reason:      "`this` is not supported syntax",
			Description: Str("React Compiler does not support compiling functions that use `this`"),
			Loc:         LocOrGenerated(node),
		}))
	}
	originalName := node.Name()
	name := originalName
	index := 0
	for {
		mapping, ok := b.bindings.Get(name)
		if !ok {
			id := b.NextIdentifierId()
			identifier := &Identifier{
				Id:            id,
				DeclarationId: MakeDeclarationId(int(id)),
				Name:          MakeIdentifierName(name),
				MutableRange:  &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)},
				Scope:         nil,
				Type:          MakeType(),
				Loc:           LocOrGenerated(node),
			}
			b.env.ProgramContext.AddNewReference(name)
			b.bindings.Set(name, &BindingEntry{Node: node, Identifier: identifier})
			return identifier
		} else if mapping.Node == node {
			return mapping.Identifier
		}
		name = originalName + "_" + itoa(index)
		index++
	}
}

// Build returns the finished graph: blocks in reverse postorder without
// unreachable blocks, instruction ids and predecessors set.
func (b *HIRBuilder) Build() *HIR {
	ir := &HIR{Blocks: b.completed, Entry: b.entry}
	rpoBlocks := getReversePostorderedBlocks(ir)
	for id, block := range ir.Blocks.All() {
		if rpoBlocks.Has(id) {
			continue
		}
		hasFunction := false
		for _, instr := range block.Instructions {
			if _, ok := instr.Value.(*FunctionExpression); ok {
				hasFunction = true
				break
			}
		}
		if hasFunction {
			loc := block.Terminal.GetLoc()
			if len(block.Instructions) > 0 && block.Instructions[0].Loc != nil {
				loc = block.Instructions[0].Loc
			}
			b.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Support functions with unreachable code that may contain hoisted declarations",
				Loc:      loc,
				Category: ErrorCategoryTodo,
			}))
		}
	}
	ir.Blocks = rpoBlocks
	RemoveUnreachableForUpdates(ir)
	RemoveDeadDoWhileStatements(ir)
	RemoveUnnecessaryTryCatch(ir)
	MarkInstructionIds(ir)
	MarkPredecessors(ir)
	return ir
}

func (b *HIRBuilder) completeBlock(wip *WipBlock, terminal Terminal) {
	b.completed.Set(wip.Id, &BasicBlock{
		Kind:         wip.Kind,
		Id:           wip.Id,
		Instructions: wip.Instructions,
		Terminal:     terminal,
		Preds:        NewJSSet[BlockId](),
		Phis:         NewJSSet[*Phi](),
	})
}

// Terminate ends the current block with terminal and, unless
// nextBlockKind is "" (null), starts a new block of that kind. It returns
// the id of the terminated block.
func (b *HIRBuilder) Terminate(terminal Terminal, nextBlockKind BlockKind) BlockId {
	blockId := b.current.Id
	b.completeBlock(b.current, terminal)
	if nextBlockKind != "" {
		nextId := b.env.NextBlockId()
		b.current = newWipBlock(nextId, nextBlockKind)
	}
	return blockId
}

// TerminateWithContinuation ends the current block with terminal and makes
// the reserved block continuation the current block.
func (b *HIRBuilder) TerminateWithContinuation(terminal Terminal, continuation *WipBlock) {
	b.completeBlock(b.current, terminal)
	b.current = continuation
}

// Reserve returns a new block that can be referenced before it is built.
func (b *HIRBuilder) Reserve(kind BlockKind) *WipBlock {
	return newWipBlock(MakeBlockId(int(b.env.NextBlockId())), kind)
}

// Complete saves a reserved block with its terminal without making it
// current.
func (b *HIRBuilder) Complete(block *WipBlock, terminal Terminal) {
	b.completeBlock(block, terminal)
}

// EnterReserved builds the reserved block wip with fn, which returns its
// terminal, and then restores the current block.
func (b *HIRBuilder) EnterReserved(wip *WipBlock, fn func() Terminal) {
	current := b.current
	b.current = wip
	terminal := fn()
	b.completeBlock(b.current, terminal)
	b.current = current
}

// Enter builds a new block of the given kind with fn, which receives the
// block's id and returns its terminal, and returns the block's id.
func (b *HIRBuilder) Enter(nextBlockKind BlockKind, fn func(blockId BlockId) Terminal) BlockId {
	wip := b.Reserve(nextBlockKind)
	b.EnterReserved(wip, func() Terminal {
		return fn(wip.Id)
	})
	return wip.Id
}

// Label runs fn with a label scope in which break label resolves to
// breakBlock.
func (b *HIRBuilder) Label(label string, breakBlock BlockId, fn func()) {
	b.scopes = append(b.scopes, builderScope{kind: "label", breakBlock: breakBlock, label: label})
	fn()
	last := b.popScope()
	Invariant(last != nil && last.kind == "label" && last.label == label && last.breakBlock == breakBlock,
		InvariantOptions{Reason: "Mismatched label", Loc: GeneratedSource})
}

// Switch runs fn with a switch scope; label "" is null.
func (b *HIRBuilder) Switch(label string, breakBlock BlockId, fn func()) {
	b.scopes = append(b.scopes, builderScope{kind: "switch", breakBlock: breakBlock, label: label})
	fn()
	last := b.popScope()
	Invariant(last != nil && last.kind == "switch" && last.label == label && last.breakBlock == breakBlock,
		InvariantOptions{Reason: "Mismatched label", Loc: GeneratedSource})
}

// Loop runs fn with a loop scope: continue jumps to continueBlock and break
// to breakBlock. label "" is null.
func (b *HIRBuilder) Loop(label string, continueBlock, breakBlock BlockId, fn func()) {
	b.scopes = append(b.scopes, builderScope{kind: "loop", label: label, continueBlock: continueBlock, breakBlock: breakBlock})
	fn()
	last := b.popScope()
	Invariant(last != nil && last.kind == "loop" && last.label == label && last.continueBlock == continueBlock && last.breakBlock == breakBlock,
		InvariantOptions{Reason: "Mismatched loops", Loc: GeneratedSource})
}

func (b *HIRBuilder) popScope() *builderScope {
	n := len(b.scopes)
	if n == 0 {
		return nil
	}
	last := b.scopes[n-1]
	b.scopes = b.scopes[:n-1]
	return &last
}

// LookupBreak is the target of break with the label ("" for none).
func (b *HIRBuilder) LookupBreak(label string) BlockId {
	for i := len(b.scopes) - 1; i >= 0; i-- {
		scope := b.scopes[i]
		if label == "" && (scope.kind == "loop" || scope.kind == "switch") || label != "" && label == scope.label {
			return scope.breakBlock
		}
	}
	Invariant(false, InvariantOptions{Reason: "Expected a loop or switch to be in scope", Loc: GeneratedSource})
	return 0
}

// LookupContinue is the target of continue with the label ("" for none).
func (b *HIRBuilder) LookupContinue(label string) BlockId {
	for i := len(b.scopes) - 1; i >= 0; i-- {
		scope := b.scopes[i]
		if scope.kind == "loop" {
			if label == "" || label == scope.label {
				return scope.continueBlock
			}
		} else if label != "" && scope.label == label {
			Invariant(false, InvariantOptions{Reason: "Continue may only refer to a labeled loop", Loc: GeneratedSource})
		}
	}
	Invariant(false, InvariantOptions{Reason: "Expected a loop to be in scope", Loc: GeneratedSource})
	return 0
}

// RemoveUnreachableForUpdates clears the update block of for terminals
// whose update block was removed.
func RemoveUnreachableForUpdates(fn *HIR) {
	for _, block := range fn.Blocks.All() {
		if t, ok := block.Terminal.(*ForTerminal); ok && t.Update != nil && !fn.Blocks.Has(*t.Update) {
			t.Update = nil
		}
	}
}

// RemoveDeadDoWhileStatements replaces a do-while whose test block is
// unreachable by a goto to its loop block.
func RemoveDeadDoWhileStatements(fn *HIR) {
	visited := NewJSSet[BlockId]()
	for _, block := range fn.Blocks.All() {
		visited.Add(block.Id)
	}
	for _, block := range fn.Blocks.All() {
		if t, ok := block.Terminal.(*DoWhileTerminal); ok && !visited.Has(t.Test) {
			block.Terminal = &GotoTerminal{Block: t.Loop, Variant: GotoVariantBreak, Id: t.Id, Loc: t.Loc}
		}
	}
}

// ReversePostorderBlocks puts the blocks in reverse postorder and removes
// the unreachable ones.
func ReversePostorderBlocks(fn *HIR) {
	fn.Blocks = getReversePostorderedBlocks(fn)
}

// getReversePostorderedBlocks returns the blocks in reverse postorder,
// predecessors before successors except for back edges. Fallthrough blocks
// are visited first (not yet used) so that their ids keep the order of the
// program; a ft that is never reached becomes an empty block with
// an unreachable terminal, and other unreachable blocks are dropped.
func getReversePostorderedBlocks(fn *HIR) *JSMap[BlockId, *BasicBlock] {
	visited := NewJSSet[BlockId]()
	used := NewJSSet[BlockId]()
	usedFallthroughs := NewJSSet[BlockId]()
	var postorder []BlockId
	var visit func(blockId BlockId, isUsed bool)
	visit = func(blockId BlockId, isUsed bool) {
		wasUsed := used.Has(blockId)
		wasVisited := visited.Has(blockId)
		visited.Add(blockId)
		if isUsed {
			used.Add(blockId)
		}
		if wasVisited && (wasUsed || !isUsed) {
			return
		}
		block, _ := fn.Blocks.Get(blockId)
		Invariant(block != nil, InvariantOptions{
			Reason:      "[HIRBuilder] Unexpected null block",
			Description: Str("expected block " + itoa(int(blockId)) + " to exist"),
			Loc:         GeneratedSource,
		})
		successors := EachTerminalSuccessor(block.Terminal)
		if ft, ok := TerminalFallthrough(block.Terminal); ok {
			if isUsed {
				usedFallthroughs.Add(ft)
			}
			visit(ft, false)
		}
		for i := len(successors) - 1; i >= 0; i-- {
			visit(successors[i], isUsed)
		}
		if !wasVisited {
			postorder = append(postorder, blockId)
		}
	}
	visit(fn.Entry, true)
	blocks := NewJSMap[BlockId, *BasicBlock]()
	for i := len(postorder) - 1; i >= 0; i-- {
		blockId := postorder[i]
		block, _ := fn.Blocks.Get(blockId)
		if used.Has(blockId) {
			blocks.Set(blockId, block)
		} else if usedFallthroughs.Has(blockId) {
			c := *block
			c.Instructions = nil
			c.Terminal = &UnreachableTerminal{Id: block.Terminal.GetId(), Loc: block.Terminal.GetLoc()}
			blocks.Set(blockId, &c)
		}
	}
	return blocks
}

// MarkInstructionIds numbers the instructions and terminals in block
// order, from 1.
func MarkInstructionIds(fn *HIR) {
	id := 0
	visited := map[*Instruction]bool{}
	for _, block := range fn.Blocks.All() {
		for _, instr := range block.Instructions {
			if visited[instr] {
				Invariant(false, InvariantOptions{Reason: PrintInstruction(instr) + " already visited!", Loc: instr.Loc})
			}
			visited[instr] = true
			id++
			instr.Id = MakeInstructionId(id)
		}
		id++
		block.Terminal.SetId(MakeInstructionId(id))
	}
}

// MarkPredecessors recomputes the predecessors of the reachable blocks.
func MarkPredecessors(fn *HIR) {
	for _, block := range fn.Blocks.All() {
		block.Preds.Clear()
	}
	visited := NewJSSet[BlockId]()
	var visit func(blockId BlockId, prevBlock *BasicBlock)
	visit = func(blockId BlockId, prevBlock *BasicBlock) {
		block, _ := fn.Blocks.Get(blockId)
		if block == nil {
			return
		}
		if prevBlock != nil {
			block.Preds.Add(prevBlock.Id)
		}
		if visited.Has(blockId) {
			return
		}
		visited.Add(blockId)
		for _, successor := range EachTerminalSuccessor(block.Terminal) {
			visit(successor, block)
		}
	}
	visit(fn.Entry, nil)
}

// RemoveUnnecessaryTryCatch turns a try whose handler block was removed
// into a goto to its block.
func RemoveUnnecessaryTryCatch(fn *HIR) {
	for _, block := range fn.Blocks.All() {
		t, ok := block.Terminal.(*TryTerminal)
		if !ok || fn.Blocks.Has(t.Handler) {
			continue
		}
		handlerId := t.Handler
		fallthroughId := t.Fallthrough
		ft, _ := fn.Blocks.Get(fallthroughId)
		block.Terminal = &GotoTerminal{Block: t.Block, Id: MakeInstructionId(0), Loc: t.Loc, Variant: GotoVariantBreak}
		if ft != nil {
			if ft.Preds.Len() == 1 && ft.Preds.Has(handlerId) {
				fn.Blocks.Delete(fallthroughId)
			} else {
				ft.Preds.Delete(handlerId)
			}
		}
	}
}

// CreateTemporaryPlace returns a place for a new temporary identifier.
func CreateTemporaryPlace(env *Environment, loc *SourceLocation) *Place {
	return &Place{
		Identifier: MakeTemporaryIdentifier(env.NextIdentifierId(), loc),
		Reactive:   false,
		Effect:     EffectUnknown,
		Loc:        GeneratedSource,
	}
}

// ClonePlaceToTemporary returns a place for a new temporary identifier
// with the effect, reactivity and type of place.
func ClonePlaceToTemporary(env *Environment, place *Place) *Place {
	temp := CreateTemporaryPlace(env, place.Loc)
	temp.Effect = place.Effect
	temp.Identifier.Type = place.Identifier.Type
	temp.Reactive = place.Reactive
	return temp
}

// FixScopeAndIdentifierRanges aligns the ranges of the scopes of scope
// terminals to the renumbered instructions.
func FixScopeAndIdentifierRanges(fn *HIR) {
	for _, block := range fn.Blocks.All() {
		var scope *ReactiveScope
		var ft BlockId
		switch t := block.Terminal.(type) {
		case *ReactiveScopeTerminal:
			scope, ft = t.Scope, t.Fallthrough
		case *PrunedScopeTerminal:
			scope, ft = t.Scope, t.Fallthrough
		default:
			continue
		}
		fallthroughBlock, _ := fn.Blocks.Get(ft)
		firstId := fallthroughBlock.Terminal.GetId()
		if len(fallthroughBlock.Instructions) > 0 {
			firstId = fallthroughBlock.Instructions[0].Id
		}
		scope.Range.Start = block.Terminal.GetId()
		scope.Range.End = firstId
	}
}

func itoa(i int) string {
	return babel.NumberToString(float64(i))
}
