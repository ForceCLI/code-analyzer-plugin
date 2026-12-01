package reactcompiler

// This file is ReactiveScopes/AssertWellFormedBreakTargets.ts.

// AssertWellFormedBreakTargets checks that every break and continue of the
// function's top-level terminals targets a label seen before it. Its
// visitTerminal does not traverse the terminal, so the terminals nested in
// other terminals are not checked, as upstream.
func AssertWellFormedBreakTargets(fn *ReactiveFunction) {
	v := &wellFormedBreakTargetsVisitor{}
	v.SetSelf(v)
	VisitReactiveFunction[map[BlockId]bool](fn, v, map[BlockId]bool{})
}

type wellFormedBreakTargetsVisitor struct {
	ReactiveVisitorBase[map[BlockId]bool]
}

func (v *wellFormedBreakTargetsVisitor) VisitTerminal(stmt *ReactiveTerminalStatement, seenLabels map[BlockId]bool) {
	if stmt.Label != nil {
		seenLabels[stmt.Label.Id] = true
	}
	var target BlockId
	switch t := stmt.Terminal.(type) {
	case *ReactiveBreakTerminal:
		target = t.Target
	case *ReactiveContinueTerminal:
		target = t.Target
	default:
		return
	}
	Invariant(seenLabels[target], InvariantOptions{
		Reason: "Unexpected break to invalid label",
		Loc:    stmt.Terminal.GetLoc(),
	})
}
