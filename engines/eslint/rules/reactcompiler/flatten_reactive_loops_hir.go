package reactcompiler

// This file is ReactiveScopes/FlattenReactiveLoopsHIR.ts.

// FlattenReactiveLoopsHIR prunes the reactive scopes inside loops, which
// cannot be memoized.
func FlattenReactiveLoopsHIR(fn *HIRFunction) {
	var activeLoops []BlockId
	for _, block := range fn.Body.Blocks.All() {
		RetainWhere(&activeLoops, func(id BlockId, _ int) bool { return id != block.Id })
		switch terminal := block.Terminal.(type) {
		case *DoWhileTerminal:
			activeLoops = append(activeLoops, terminal.Fallthrough)
		case *ForTerminal:
			activeLoops = append(activeLoops, terminal.Fallthrough)
		case *ForInTerminal:
			activeLoops = append(activeLoops, terminal.Fallthrough)
		case *ForOfTerminal:
			activeLoops = append(activeLoops, terminal.Fallthrough)
		case *WhileTerminal:
			activeLoops = append(activeLoops, terminal.Fallthrough)
		case *ReactiveScopeTerminal:
			if len(activeLoops) != 0 {
				block.Terminal = &PrunedScopeTerminal{
					Block:       terminal.Block,
					Fallthrough: terminal.Fallthrough,
					Id:          terminal.Id,
					Loc:         terminal.Loc,
					Scope:       terminal.Scope,
				}
			}
		case *BranchTerminal, *GotoTerminal, *IfTerminal, *LabelTerminal, *LogicalTerminal, *MaybeThrowTerminal,
			*OptionalTerminal, *PrunedScopeTerminal, *ReturnTerminal, *SequenceTerminal, *SwitchTerminal,
			*TernaryTerminal, *ThrowTerminal, *TryTerminal, *UnreachableTerminal, *UnsupportedTerminal:
		default:
			panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
		}
	}
}
