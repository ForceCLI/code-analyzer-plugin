package reactcompiler

import (
	"regexp"
	"strings"
)

// ssaAndConstantPropagationReasons matches the reasons of the errors that EnterSSA,
// EliminateRedundantPhi and ConstantPropagation raise.
var ssaAndConstantPropagationReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`we need to be in a block to access state!`,
	`\[hoisting\] EnterSSA: Expected identifier to be defined before being used`,
	`found a cycle! visiting bb.*? again`,
	`Expected function context to be empty for outer function declarations`,
	`Expected function expression entry block to have zero predecessors`,
	`Expected phis to be non-empty`,
	`\[EliminateRedundantPhis\]: rewrite not complete`,
	`value kind expected to be Primitive`,
	`value kind expected to be LoadGlobal`,
}, "|") + `)$`)
