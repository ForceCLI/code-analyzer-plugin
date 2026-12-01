package importplugin

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
)

// importMinimatch ports minimatch(path, pattern, options) of minimatch
// 3.1.5, which eslint-plugin-import uses, for the options dot, nocomment,
// nonegate, matchBase and flipNegate, on top of rules/minimatch, which
// follows minimatch 9. The other options of minimatch are ignored.
func importMinimatch(path, pattern string, options map[string]any) bool {
	nocomment := jsTruthy(options["nocomment"])
	nonegate := jsTruthy(options["nonegate"])
	matchBase := jsTruthy(options["matchBase"])
	flipNegate := jsTruthy(options["flipNegate"])
	if !nocomment && strings.HasPrefix(pattern, "#") {
		return false
	}
	pattern = jsvalue.Trim(pattern)
	if !nocomment && strings.HasPrefix(pattern, "#") {
		return false
	}
	if pattern == "" {
		return path == ""
	}
	negate := false
	if !nonegate {
		for strings.HasPrefix(pattern, "!") {
			negate = !negate
			pattern = pattern[1:]
		}
	}
	// The pattern without its negation, with a leading "#" or "!" that is
	// literal escaped for the port's minimatch.
	if strings.HasPrefix(pattern, "#") || (strings.HasPrefix(pattern, "!") && !strings.HasPrefix(pattern, "!(")) {
		pattern = `\` + pattern
	}
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	if matchBase && !strings.Contains(pattern, "/") {
		parts := strings.Split(path, "/")
		path = ""
		for i := len(parts) - 1; i >= 0; i-- {
			if parts[i] != "" {
				path = parts[i]
				break
			}
		}
	}
	hit := minimatch.Match(path, pattern, minimatch.Options{Dot: jsTruthy(options["dot"])})
	if hit {
		if flipNegate {
			return true
		}
		return !negate
	}
	if flipNegate {
		return false
	}
	return negate
}
