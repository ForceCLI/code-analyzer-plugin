package eslint

// notYetPorted are the rules of the catalog that have no Go implementation
// yet: the rules of ESLint and of the plugins of the base configurations
// that those configurations do not name. A user's configuration file or a
// directive comment can turn them on; until they are ported, the engine
// reports them as not ported (RulesNotPorted) and does not run them.
var notYetPorted = map[string]bool{
	"react-hooks/capitalized-calls":              true,
	"react-hooks/config":                         true,
	"react-hooks/error-boundaries":               true,
	"react-hooks/exhaustive-effect-dependencies": true,
	"react-hooks/fbt":                            true,
	"react-hooks/gating":                         true,
	"react-hooks/globals":                        true,
	"react-hooks/hooks":                          true,
	"react-hooks/immutability":                   true,
	"react-hooks/incompatible-library":           true,
	"react-hooks/invariant":                      true,
	"react-hooks/memo-dependencies":              true,
	"react-hooks/memoized-effect-dependencies":   true,
	"react-hooks/no-deriving-state-in-effects":   true,
	"react-hooks/preserve-manual-memoization":    true,
	"react-hooks/purity":                         true,
	"react-hooks/refs":                           true,
	"react-hooks/rule-suppression":               true,
	"react-hooks/set-state-in-effect":            true,
	"react-hooks/set-state-in-render":            true,
	"react-hooks/static-components":              true,
	"react-hooks/syntax":                         true,
	"react-hooks/todo":                           true,
	"react-hooks/unsupported-syntax":             true,
	"react-hooks/use-memo":                       true,
	"react-hooks/void-use-memo":                  true,
}
