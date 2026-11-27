package js

// codePathRules are the rules that use code path analysis, and the
// non-Recommended rules ported with them.
var codePathRules = map[string]CreateFunc{
	"array-callback-return":      arrayCallbackReturn,
	"class-methods-use-this":     classMethodsUseThis,
	"complexity":                 complexity,
	"consistent-return":          consistentReturn,
	"constructor-super":          constructorSuper,
	"default-case":               defaultCase,
	"getter-return":              getterReturn,
	"max-classes-per-file":       maxClassesPerFile,
	"max-depth":                  maxDepth,
	"max-lines":                  maxLines,
	"max-lines-per-function":     maxLinesPerFunction,
	"max-nested-callbacks":       maxNestedCallbacks,
	"max-params":                 maxParams,
	"max-statements":             maxStatements,
	"no-constructor-return":      noConstructorReturn,
	"no-invalid-this":            noInvalidThis,
	"no-else-return":             noElseReturn,
	"no-fallthrough":             noFallthrough,
	"no-promise-executor-return": noPromiseExecutorReturn,
	"no-this-before-super":       noThisBeforeSuper,
	"no-unreachable":             noUnreachable,
	"no-unreachable-loop":        noUnreachableLoop,
	"no-useless-assignment":      noUselessAssignment,
	"no-useless-return":          noUselessReturn,
	"require-atomic-updates":     requireAtomicUpdates,
}
