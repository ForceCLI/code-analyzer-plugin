package reactcompiler

// This file is ReactiveScopes/FlattenScopesWithHooksOrUseHIR.ts.

// FlattenScopesWithHooksOrUseHIR removes the memoization of every scope
// that transitively contains a call of a hook or of `use`: memoizing such
// a scope would make the call conditional. A scope whose block holds only
// the call becomes a label, which PruneUnusedLabels removes later; the
// other scopes are pruned.
func FlattenScopesWithHooksOrUseHIR(fn *HIRFunction) {
	type activeScope struct {
		block, fallthroughId BlockId
	}
	var activeScopes []activeScope
	var prune []BlockId

	for _, block := range fn.Body.Blocks.All() {
		RetainWhere(&activeScopes, func(current activeScope, _ int) bool { return current.fallthroughId != block.Id })

		for _, instr := range block.Instructions {
			var callee *Place
			switch value := instr.Value.(type) {
			case *MethodCall:
				callee = value.Property
			case *CallExpression:
				callee = value.Callee
			default:
				continue
			}
			if GetHookKind(fn.Env, callee.Identifier) != "" || IsUseOperator(callee.Identifier) {
				for _, entry := range activeScopes {
					prune = append(prune, entry.block)
				}
				activeScopes = activeScopes[:0]
			}
		}
		if terminal, ok := block.Terminal.(*ReactiveScopeTerminal); ok {
			activeScopes = append(activeScopes, activeScope{block: block.Id, fallthroughId: terminal.Fallthrough})
		}
	}

	for _, id := range prune {
		block, _ := fn.Body.Blocks.Get(id)
		terminal, ok := block.Terminal.(*ReactiveScopeTerminal)
		Invariant(ok, InvariantOptions{
			Reason:      "Expected block to have a scope terminal",
			Description: Str("Expected block bb" + itoa(int(block.Id)) + " to end in a scope terminal"),
			Loc:         block.Terminal.GetLoc(),
		})
		body, _ := fn.Body.Blocks.Get(terminal.Block)
		if gotoTerminal, ok := body.Terminal.(*GotoTerminal); ok && len(body.Instructions) == 1 && gotoTerminal.Block == terminal.Fallthrough {
			// The scope only holds the hook call, which needs no memoization;
			// PruneUnusedLabels removes the label.
			block.Terminal = &LabelTerminal{
				Block:       terminal.Block,
				Fallthrough: terminal.Fallthrough,
				Id:          terminal.Id,
				Loc:         terminal.Loc,
			}
			continue
		}
		block.Terminal = &PrunedScopeTerminal{
			Block:       terminal.Block,
			Fallthrough: terminal.Fallthrough,
			Id:          terminal.Id,
			Loc:         terminal.Loc,
			Scope:       terminal.Scope,
		}
	}
}
