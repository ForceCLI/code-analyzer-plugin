package reactcompiler

// This file is HIR/Dominator.ts, for block ids (the only node type the
// compiler uses). The debug printers, which use pretty-format, are not
// ported.

// ComputeDominatorTree computes the immediate dominator of each block.
func ComputeDominatorTree(fn *HIRFunction) *Dominator {
	graph := buildDominatorGraph(fn)
	nodes := computeImmediateDominators(graph)
	return &Dominator{entry: graph.entry, nodes: nodes}
}

// ComputePostDominatorTree computes the immediate post-dominator of each
// block. With includeThrowsAsExitNode false, only returns reach the exit
// node, and a block that does not reach it post-dominates itself.
func ComputePostDominatorTree(fn *HIRFunction, includeThrowsAsExitNode bool) *PostDominator {
	graph := buildReverseDominatorGraph(fn, includeThrowsAsExitNode)
	nodes := computeImmediateDominators(graph)
	if !includeThrowsAsExitNode {
		for id := range fn.Body.Blocks.All() {
			if !nodes.Has(id) {
				nodes.Set(id, id)
			}
		}
	}
	return &PostDominator{exit: graph.entry, nodes: nodes}
}

type dominatorNode struct {
	id    BlockId
	index int
	preds *JSSet[BlockId]
	succs *JSSet[BlockId]
}

type dominatorGraph struct {
	entry BlockId
	nodes *JSMap[BlockId, *dominatorNode]
}

// Dominator is a dominator tree.
type Dominator struct {
	entry BlockId
	nodes *JSMap[BlockId, BlockId]
}

// Entry is the entry block.
func (d *Dominator) Entry() BlockId { return d.entry }

// Get is the immediate dominator of id; ok is false for the entry (null).
// It raises an invariant for an unknown block.
func (d *Dominator) Get(id BlockId) (BlockId, bool) {
	dominator, ok := d.nodes.Get(id)
	Invariant(ok, InvariantOptions{Reason: "Unknown node", Loc: GeneratedSource})
	if dominator == id {
		return 0, false
	}
	return dominator, true
}

// PostDominator is a post-dominator tree.
type PostDominator struct {
	exit  BlockId
	nodes *JSMap[BlockId, BlockId]
}

// Exit is the id of the exit node, which is not a block of the function.
func (d *PostDominator) Exit() BlockId { return d.exit }

// Get is the immediate post-dominator of id; ok is false when it is id
// itself (null). It raises an invariant for an unknown block.
func (d *PostDominator) Get(id BlockId) (BlockId, bool) {
	dominator, ok := d.nodes.Get(id)
	Invariant(ok, InvariantOptions{Reason: "Unknown node", Loc: GeneratedSource})
	if dominator == id {
		return 0, false
	}
	return dominator, true
}

func computeImmediateDominators(graph *dominatorGraph) *JSMap[BlockId, BlockId] {
	nodes := NewJSMap[BlockId, BlockId]()
	nodes.Set(graph.entry, graph.entry)
	changed := true
	for changed {
		changed = false
		for id, node := range graph.nodes.All() {
			if node.id == graph.entry {
				continue
			}
			var newIdom BlockId
			found := false
			for pred := range node.preds.All() {
				if nodes.Has(pred) {
					newIdom = pred
					found = true
					break
				}
			}
			Invariant(found, InvariantOptions{
				Reason: "At least one predecessor must have been visited for block " + itoa(int(id)),
				Loc:    GeneratedSource,
			})
			for pred := range node.preds.All() {
				if pred == newIdom {
					continue
				}
				if nodes.Has(pred) {
					newIdom = intersectDominators(pred, newIdom, graph, nodes)
				}
			}
			if current, ok := nodes.Get(id); !ok || current != newIdom {
				nodes.Set(id, newIdom)
				changed = true
			}
		}
	}
	return nodes
}

func intersectDominators(a, b BlockId, graph *dominatorGraph, nodes *JSMap[BlockId, BlockId]) BlockId {
	block1, _ := graph.nodes.Get(a)
	block2, _ := graph.nodes.Get(b)
	for block1 != block2 {
		for block1.index > block2.index {
			dom, _ := nodes.Get(block1.id)
			block1, _ = graph.nodes.Get(dom)
		}
		for block2.index > block1.index {
			dom, _ := nodes.Get(block2.id)
			block2, _ = graph.nodes.Get(dom)
		}
	}
	return block1.id
}

func buildDominatorGraph(fn *HIRFunction) *dominatorGraph {
	graph := &dominatorGraph{entry: fn.Body.Entry, nodes: NewJSMap[BlockId, *dominatorNode]()}
	index := 0
	for id, block := range fn.Body.Blocks.All() {
		graph.nodes.Set(id, &dominatorNode{
			id:    id,
			index: index,
			preds: block.Preds,
			succs: NewJSSet(EachTerminalSuccessor(block.Terminal)...),
		})
		index++
	}
	return graph
}

// buildReverseDominatorGraph builds the reversed graph with a new exit node
// (a new block id of the environment) as its entry, in reverse postorder
// from the exit.
func buildReverseDominatorGraph(fn *HIRFunction, includeThrowsAsExitNode bool) *dominatorGraph {
	nodes := NewJSMap[BlockId, *dominatorNode]()
	exitId := fn.Env.NextBlockId()
	exit := &dominatorNode{id: exitId, preds: NewJSSet[BlockId](), succs: NewJSSet[BlockId]()}
	nodes.Set(exitId, exit)
	for id, block := range fn.Body.Blocks.All() {
		node := &dominatorNode{
			id:    id,
			preds: NewJSSet(EachTerminalSuccessor(block.Terminal)...),
			succs: block.Preds.Clone(),
		}
		switch block.Terminal.(type) {
		case *ReturnTerminal:
			node.preds.Add(exitId)
			exit.succs.Add(id)
		case *ThrowTerminal:
			if includeThrowsAsExitNode {
				node.preds.Add(exitId)
				exit.succs.Add(id)
			}
		}
		nodes.Set(id, node)
	}
	visited := NewJSSet[BlockId]()
	var postorder []BlockId
	var visit func(id BlockId)
	visit = func(id BlockId) {
		if visited.Has(id) {
			return
		}
		visited.Add(id)
		node, _ := nodes.Get(id)
		for successor := range node.succs.All() {
			visit(successor)
		}
		postorder = append(postorder, id)
	}
	visit(exitId)
	rpo := &dominatorGraph{entry: exitId, nodes: NewJSMap[BlockId, *dominatorNode]()}
	index := 0
	for i := len(postorder) - 1; i >= 0; i-- {
		id := postorder[i]
		node, _ := nodes.Get(id)
		node.index = index
		index++
		rpo.nodes.Set(id, node)
	}
	return rpo
}
