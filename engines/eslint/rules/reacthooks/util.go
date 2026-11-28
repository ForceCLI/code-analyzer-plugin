package reacthooks

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// jsRegExp is a regular expression made with new RegExp(source), without
// flags.
type jsRegExp struct {
	re *jsregex.RegExp
}

// newJSRegExp compiles a pattern from options or settings. An invalid
// pattern throws a SyntaxError, as new RegExp does upstream.
func newJSRegExp(source string) *jsRegExp {
	re, err := jsregex.New(source, "")
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/: " + err.Error()))
	}
	return &jsRegExp{re: re}
}

func (r *jsRegExp) test(s string) bool {
	ok, err := r.re.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

// additionalEffectHooksFromSettings returns the regular expression of
// settings['react-hooks'].additionalEffectHooks when it is a string.
func additionalEffectHooksFromSettings(settings map[string]any) *jsRegExp {
	hooks, _ := settings["react-hooks"].(map[string]any)
	if s, ok := hooks["additionalEffectHooks"].(string); ok {
		return newJSRegExp(s)
	}
	return nil
}
