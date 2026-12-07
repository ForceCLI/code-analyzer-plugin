package reactutil

import (
	"errors"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

var jsxAnnotationRegex = regexp.MustCompile(`@jsx[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+([^\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+)`)

var jsIdentifierRegex = regexp.MustCompile(`^[_$a-zA-Z][_$a-zA-Z0-9]*$`)

// ReactSettings returns settings.react, or nil.
func ReactSettings(ctx *linter.RuleContext) map[string]any {
	react, _ := ctx.Settings["react"].(map[string]any)
	return react
}

// settingString returns a setting of settings.react when it is truthy, as
// a string.
func settingString(ctx *linter.RuleContext, name string) (string, bool) {
	v, ok := ReactSettings(ctx)[name]
	if !ok || !truthy(v) {
		return "", false
	}
	return jsvalue.ToString(v), true
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	}
	return true
}

// GetCreateClassFromContext returns the name of the createClass function:
// settings.react.createClass or "createReactClass". An invalid name throws,
// as upstream does.
func GetCreateClassFromContext(ctx *linter.RuleContext) string {
	pragma := "createReactClass"
	if s, ok := settingString(ctx, "createClass"); ok {
		pragma = s
	}
	if !jsIdentifierRegex.MatchString(pragma) {
		panic(errors.New("createClass pragma " + pragma + " is not a valid function name"))
	}
	return pragma
}

// GetFragmentFromContext returns the name of the Fragment component:
// settings.react.fragment or "Fragment". An invalid name throws, as
// upstream does.
func GetFragmentFromContext(ctx *linter.RuleContext) string {
	pragma := "Fragment"
	if s, ok := settingString(ctx, "fragment"); ok {
		pragma = s
	}
	if !jsIdentifierRegex.MatchString(pragma) {
		panic(errors.New("Fragment pragma " + pragma + " is not a valid identifier"))
	}
	return pragma
}

type jsxAnnotationKey struct{}

type jsxAnnotationResult struct {
	pragma string
	found  bool
}

// jsxAnnotation returns the object of the first @jsx comment's value, and
// whether a comment has one.
func jsxAnnotation(source *linter.SourceCode) (string, bool) {
	r := source.Memo(jsxAnnotationKey{}, func() any {
		for _, comment := range source.GetAllComments() {
			// The annotation starts with the text @jsx.
			if !strings.Contains(comment.Value, "@jsx") {
				continue
			}
			if m := jsxAnnotationRegex.FindStringSubmatch(comment.Value); m != nil {
				return jsxAnnotationResult{pragma: strings.SplitN(m[1], ".", 2)[0], found: true}
			}
		}
		return jsxAnnotationResult{}
	}).(jsxAnnotationResult)
	return r.pragma, r.found
}

// GetFromContext returns the React pragma: the object of the first @jsx
// comment's value, settings.react.pragma, or "React". An invalid name
// gives "React".
func GetFromContext(ctx *linter.RuleContext) string {
	pragma, found := jsxAnnotation(ctx.SourceCode)
	if !found {
		pragma = "React"
		if s, ok := settingString(ctx, "pragma"); ok {
			pragma = s
		}
	}
	if !jsIdentifierRegex.MatchString(pragma) {
		return "React"
	}
	return pragma
}
