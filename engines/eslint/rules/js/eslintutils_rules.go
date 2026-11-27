package js

// eslintUtilsRules are the rules that use the eslint-utils port (getStaticValue, ReferenceTracker).
var eslintUtilsRules = map[string]CreateFunc{
	"for-direction":                  forDirection,
	"no-extra-boolean-cast":          noExtraBooleanCast,
	"no-import-assign":               noImportAssign,
	"no-obj-calls":                   noObjCalls,
	"no-alert":                       noAlert,
	"no-implied-eval":                noImpliedEval,
	"no-new-func":                    noNewFunc,
	"no-new-native-nonconstructor":   noNewNativeNonconstructor,
	"no-new-wrappers":                noNewWrappers,
	"prefer-promise-reject-errors":   preferPromiseRejectErrors,
	"radix":                          radix,
	"symbol-description":             symbolDescription,
	"no-array-constructor":           noArrayConstructor,
	"no-extra-bind":                  noExtraBind,
	"no-object-constructor":          noObjectConstructor,
	"no-useless-call":                noUselessCall,
	"prefer-exponentiation-operator": preferExponentiationOperator,
	"prefer-object-has-own":          preferObjectHasOwn,
	"no-implicit-coercion":           noImplicitCoercion,
	"prefer-object-spread":           preferObjectSpread,
	"no-unmodified-loop-condition":   noUnmodifiedLoopCondition,
	"preserve-caught-error":          preserveCaughtError,
	"logical-assignment-operators":   logicalAssignmentOperators,
}
