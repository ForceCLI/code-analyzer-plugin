package reactcompiler

import "regexp"

// The reasons of the errors that the passes of phase 9 of CHECKLIST.md
// raise, with each ${...} of a template literal matching any text.

// reactiveFunctionReasons are those of BuildReactiveFunction, the two
// assertions on the reactive function and its printer.
var reactiveFunctionReasons = regexp.MustCompile("^(?:" +
	"Expected non-empty instructions in extractValueBlockResult" +
	"|Cannot emit the same block twice: bb.*?" +
	"|Unexpected 'if' where the consequent is already scheduled" +
	"|Unexpected 'if' where the alternate is already scheduled" +
	"|Unexpected 'switch' where a case is already scheduled and block is not the fallthrough" +
	"|Unexpected '(?:do-while|while|for|for-of|for-in)' where the loop is already scheduled" +
	"|Unexpected 'branch' where the alternate is already scheduled" +
	"|Unexpected '(?:label|scope)' where the block is already scheduled" +
	"|Unexpected unsupported terminal" +
	"|Did not expect to reach the fallthrough of a value block" +
	"|Unexpected empty block with `goto` terminal" +
	"|Expected a branch terminal for .*? test block" +
	"|Unexpected maybe-throw in visitValueBlockTerminal - should be handled in visitValueBlock" +
	"|Support labeled statements combined with value blocks \\(conditional, logical, optional chaining, etc\\)" +
	"|Support `.*?` as a value block terminal \\(conditional, logical, optional chaining, etc\\)" +
	"|Expected a break target" +
	"|Expected reactive scope to implicitly break to fallthrough" +
	"|Expected continue target to be scheduled for bb.*?" +
	"|Break block is already scheduled: bb.*?" +
	"|Continue block is already scheduled: bb.*?" +
	"|Can only unschedule the last target" +
	"|Unexpected break to invalid label" +
	"|Encountered an instruction that should be part of a scope, but where that scope has already completed" +
	"|Expected case to have a block" +
	")$")

// reactivePruningReasons are those of PruneUnusedLabels,
// PruneNonEscapingScopes, PruneNonReactiveDependencies and
// PruneUnusedScopes.
var reactivePruningReasons = regexp.MustCompile("^(?:" +
	"Expected identifier to be initialized" +
	"|Expected a node for all identifiers, none found for `.*?`" +
	"|Expected a node for all scopes" +
	")$")

// reactiveScopeMergingReasons are those of
// MergeReactiveScopesThatInvalidateTogether, PruneAlwaysInvalidatingScopes
// and PropagateEarlyReturns.
var reactiveScopeMergingReasons = regexp.MustCompile("^(?:" +
	"MergeConsecutiveScopes: expected current scope to be non-null if reset\\(\\)" +
	"|MergeConsecutiveScopes: Expected scope starting index to be a scope" +
	")$")

// reactiveRenamingReasons are those of PruneUnusedLValues,
// PromoteUsedTemporaries, ExtractScopeDeclarationsFromDestructuring,
// StabilizeBlockIds, RenameVariables and PruneHoistedContexts.
var reactiveRenamingReasons = regexp.MustCompile("^(?:" +
	"PromoteInterposedTemporaries: Assignment targets not expected to be temporaries" +
	"|promoteTemporary: Expected to be called only for temporary variables" +
	"|Mismatch push/pop calls" +
	"|\\[PruneHoistedContexts\\] Rewrite hoisted function references" +
	"|\\[PruneHoistedContexts\\] Unexpected hoisted function" +
	"|\\[PruneHoistedContexts\\] Unexpected kind" +
	")$")

// preservedManualMemoizationReasons are those of
// ValidatePreservedManualMemoization and of printManualMemoDependency,
// which it calls.
var preservedManualMemoizationReasons = regexp.MustCompile("^(?:" +
	"ValidatePreservedManualMemoization: expected scope dependency to be named" +
	"|Existing memoization could not be preserved" +
	"|Unexpected nested StartMemoize instructions" +
	"|Unexpected mismatch between StartMemoize and FinishMemoize" +
	"|DepsValidation: expected named local variable in depslist" +
	")$")
