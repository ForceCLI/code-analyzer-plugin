package reactcompiler

import (
	"regexp"
	"strings"
)

// reactiveScopeTerminalReasons match the reasons of the errors that the
// passes from AlignMethodCallScopes to FlattenScopesWithHooksOrUseHIR
// raise, with those of the assertions that the pipeline runs among them.
var reactiveScopeTerminalReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Internal error: Expected all ObjectExpressions and ObjectMethods to have non-null scope."),
	regexp.QuoteMeta("Unexpected phis when merging label blocks"),
	regexp.QuoteMeta("Unexpected block predecessors when merging label blocks"),
	regexp.QuoteMeta("Expect hir blocks to have unique fallthroughs"),
	regexp.QuoteMeta("Expected a fallthrough for value block"),
	regexp.QuoteMeta("Invalid nesting in program blocks or scopes"),
	regexp.QuoteMeta("Expected scope to exist"),
	regexp.QuoteMeta("Expected block to have a scope terminal"),
	regexp.QuoteMeta("Terminal successor references unknown block"),
	regexp.QuoteMeta("Expected predecessor block to exist"),
	regexp.QuoteMeta("Terminal successor does not reference correct predecessor"),
}, "|") + `)$`)
