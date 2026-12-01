// Package js ports rules of ESLint 9.39.5 (@eslint/js, lib/rules). Each
// rule's metadata (messages, default options, fixable, hasSuggestions)
// comes from the engine's rule catalog, which was extracted from the
// rules themselves.
package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// CreateFunc creates the listeners of a rule for a file.
type CreateFunc = func(*linter.RuleContext) linter.Listeners

// Rules maps the names of the ported rules to their create functions.
var Rules = func() map[string]CreateFunc {
	all := map[string]CreateFunc{}
	for _, group := range []map[string]CreateFunc{coreRules, regexRules, codePathRules, variableRules, eslintUtilsRules, styleRules, deprecatedRules} {
		for name, create := range group {
			all[name] = create
		}
	}
	return all
}()

// coreRules are the rules that need neither regular expression parsing,
// code path analysis, eslint-utils nor variable tracking beyond scope
// lookups.
var coreRules = map[string]CreateFunc{
	"no-compare-neg-zero":           noCompareNegZero,
	"no-debugger":                   noDebugger,
	"no-dupe-else-if":               noDupeElseIf,
	"no-dupe-keys":                  noDupeKeys,
	"no-empty":                      noEmpty,
	"no-lonely-if":                  noLonelyIf,
	"no-undef":                      noUndef,
	"use-isnan":                     useIsNaN,
	"no-async-promise-executor":     noAsyncPromiseExecutor,
	"no-case-declarations":          noCaseDeclarations,
	"no-delete-var":                 noDeleteVar,
	"no-with":                       noWith,
	"no-octal":                      noOctal,
	"no-empty-pattern":              noEmptyPattern,
	"no-useless-catch":              noUselessCatch,
	"no-sparse-arrays":              noSparseArrays,
	"no-unsafe-finally":             noUnsafeFinally,
	"require-yield":                 requireYield,
	"no-class-assign":               noClassAssign,
	"no-const-assign":               noConstAssign,
	"no-ex-assign":                  noExAssign,
	"no-func-assign":                noFuncAssign,
	"no-global-assign":              noGlobalAssign,
	"no-dupe-args":                  noDupeArgs,
	"no-dupe-class-members":         noDupeClassMembers,
	"no-duplicate-case":             noDuplicateCase,
	"no-self-assign":                noSelfAssign,
	"no-setter-return":              noSetterReturn,
	"no-shadow-restricted-names":    noShadowRestrictedNames,
	"prefer-rest-params":            preferRestParams,
	"prefer-spread":                 preferSpread,
	"valid-typeof":                  validTypeof,
	"no-cond-assign":                noCondAssign,
	"no-unsafe-negation":            noUnsafeNegation,
	"no-unexpected-multiline":       noUnexpectedMultiline,
	"no-unused-labels":              noUnusedLabels,
	"no-inner-declarations":         noInnerDeclarations,
	"no-prototype-builtins":         noPrototypeBuiltins,
	"no-constant-condition":         noConstantCondition,
	"no-loss-of-precision":          noLossOfPrecision,
	"no-irregular-whitespace":       noIrregularWhitespace,
	"no-nonoctal-decimal-escape":    noNonoctalDecimalEscape,
	"no-unsafe-optional-chaining":   noUnsafeOptionalChaining,
	"default-case-last":             defaultCaseLast,
	"default-param-last":            defaultParamLast,
	"guard-for-in":                  guardForIn,
	"no-caller":                     noCaller,
	"no-continue":                   noContinue,
	"no-eq-null":                    noEqNull,
	"no-iterator":                   noIterator,
	"no-labels":                     noLabels,
	"no-multi-assign":               noMultiAssign,
	"no-multi-str":                  noMultiStr,
	"no-negated-condition":          noNegatedCondition,
	"no-nested-ternary":             noNestedTernary,
	"no-new":                        noNew,
	"no-octal-escape":               noOctalEscape,
	"no-proto":                      noProto,
	"no-script-url":                 noScriptURL,
	"no-template-curly-in-string":   noTemplateCurlyInString,
	"no-ternary":                    noTernary,
	"no-void":                       noVoid,
	"no-await-in-loop":              noAwaitInLoop,
	"no-bitwise":                    noBitwise,
	"no-plusplus":                   noPlusplus,
	"no-throw-literal":              noThrowLiteral,
	"func-style":                    funcStyle,
	"no-extend-native":              noExtendNative,
	"no-console":                    noConsole,
	"no-eval":                       noEval,
	"no-duplicate-imports":          noDuplicateImports,
	"no-constant-binary-expression": noConstantBinaryExpression,
	"func-name-matching":            funcNameMatching,
}
