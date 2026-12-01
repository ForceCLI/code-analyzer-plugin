package reactcompiler

import "slices"

// This file is ReactiveScopes/PruneUnusedLabels.ts.

// PruneUnusedLabels flattens label terminals whose label no break or
// continue targets, and marks the labels of other terminals that nothing
// targets as implicit.
func PruneUnusedLabels(fn *ReactiveFunction) {
	labels := NewJSSet[BlockId]()
	t := &pruneUnusedLabelsTransform{}
	t.SetSelf(t)
	VisitReactiveFunction[*JSSet[BlockId]](fn, t, labels)
}

type pruneUnusedLabelsTransform struct {
	ReactiveTransformBase[*JSSet[BlockId]]
}

func (t *pruneUnusedLabelsTransform) TransformTerminal(stmt *ReactiveTerminalStatement, state *JSSet[BlockId]) Transformed {
	t.TraverseTerminal(stmt, state)
	switch term := stmt.Terminal.(type) {
	case *ReactiveBreakTerminal:
		if term.TargetKind == TargetKindLabeled {
			state.Add(term.Target)
		}
	case *ReactiveContinueTerminal:
		if term.TargetKind == TargetKindLabeled {
			state.Add(term.Target)
		}
	}
	isReachableLabel := stmt.Label != nil && state.Has(stmt.Label.Id)
	if label, ok := stmt.Terminal.(*ReactiveLabelTerminal); ok && !isReachableLabel {
		// Upstream also drops a last statement that is a break whose target
		// is null; a break's target is never null, so that never happens.
		return Transformed{Kind: TransformReplaceMany, Values: slices.Clone(*label.Block)}
	}
	if !isReachableLabel && stmt.Label != nil {
		stmt.Label.Implicit = true
	}
	return Transformed{Kind: TransformKeep}
}
