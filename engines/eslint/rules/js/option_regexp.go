package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// optionRegExp compiles a regular expression from a rule option as
// new RegExp(source, flags) does, and throws (panics) with a message like
// the SyntaxError of new RegExp when the pattern is invalid. An invalid
// pattern is an invalid configuration, which stops the run in ESLint.
func optionRegExp(source, flags string) *jsregex.RegExp {
	re, err := jsregex.New(source, flags)
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/" + flags + ": " + err.Error()))
	}
	return re
}
