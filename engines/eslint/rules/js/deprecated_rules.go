package js

// deprecatedRules are deprecated rules of ESLint 9.39.5 that the base
// configurations do not turn on; upstream runs them when a user's
// configuration turns them on.
var deprecatedRules = map[string]CreateFunc{
	"handle-callback-err": handleCallbackErr,
	"no-confusing-arrow":  noConfusingArrow,
	"no-floating-decimal": noFloatingDecimal,
	"no-new-object":       noNewObject,
	"no-new-symbol":       noNewSymbol,
	"no-return-await":     noReturnAwait,
	"wrap-iife":           wrapIIFE,
}
