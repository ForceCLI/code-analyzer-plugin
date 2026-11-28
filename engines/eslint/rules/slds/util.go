package slds

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

func mustRegexp(pattern string) *regexp.Regexp { return regexp.MustCompile(pattern) }

// trimJS is String.prototype.trim.
func trimJS(s string) string { return jsvalue.Trim(s) }
