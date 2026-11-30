# typescript-eslint Rules Checklist

The 64 rules of the `typescript-eslint` rule mappings (catalog.json) that
do not require type information, ported from @typescript-eslint/eslint-plugin
8.68.0 into `rules/tseslint`. Test cases are recorded with
`generate/extract-tseslint-rule-cases.js` from typescript-eslint's
`packages/eslint-plugin/tests/rules` at tag v8.68.0 with the installed
packages of code analyzer 5.16.0 and its TypeScript parser options.

## Infrastructure

- [x] Recording script `generate/extract-tseslint-rule-cases.js` (5031 cases of the 64 rules)
- [x] `ruletest.RunTS`, `ruletest.VerifyTS` (`ruletest/typescript.go`): cases parsed with skyfire's typescript-estree flavor
- [x] `tseslint/tsutil`: shared helpers of the plugin's `dist/util` and `@typescript-eslint/utils` ast-utils
- [x] Rules merged into `rules/tseslint` and registered in `rules/rules.go`
- [x] Parity with `sf code-analyzer run` on TypeScript projects (6602 of 6602 violations equal on five projects; see PORT_NOTES.md)

## Recommended (20)

- [x] no-extra-non-null-assertion
- [x] prefer-namespace-keyword
- [x] ban-ts-comment
- [x] no-array-constructor
- [x] no-duplicate-enum-values
- [x] no-empty-object-type
- [x] no-explicit-any
- [x] no-misused-new
- [x] no-namespace
- [x] no-non-null-asserted-optional-chain
- [x] no-require-imports
- [x] no-this-alias
- [x] no-unnecessary-type-constraint
- [x] no-unsafe-declaration-merging
- [x] no-unsafe-function-type
- [x] no-unused-expressions
- [x] no-unused-vars
- [x] no-wrapper-object-types
- [x] prefer-as-const
- [x] triple-slash-reference

## Other rules (44)

- [x] adjacent-overload-signatures
- [x] array-type
- [x] ban-tslint-comment
- [x] class-literal-property-style
- [x] class-methods-use-this
- [x] consistent-generic-constructors
- [x] consistent-indexed-object-style
- [x] consistent-type-assertions
- [x] consistent-type-definitions
- [x] consistent-type-imports
- [x] default-param-last
- [x] explicit-function-return-type
- [x] explicit-member-accessibility
- [x] explicit-module-boundary-types
- [x] init-declarations
- [x] max-params
- [x] member-ordering
- [x] method-signature-style
- [x] no-confusing-non-null-assertion
- [x] no-dupe-class-members
- [x] no-dynamic-delete
- [x] no-empty-function
- [x] no-extraneous-class
- [x] no-import-type-side-effects
- [x] no-inferrable-types
- [x] no-invalid-this
- [x] no-invalid-void-type
- [x] no-magic-numbers
- [x] no-non-null-asserted-nullish-coalescing
- [x] no-non-null-assertion
- [x] no-redeclare
- [x] no-restricted-types
- [x] no-shadow
- [x] no-unnecessary-parameter-property-assignment
- [x] no-unused-private-class-members
- [x] no-use-before-define
- [x] no-useless-constructor
- [x] no-useless-empty-export
- [x] parameter-properties
- [x] prefer-enum-initializers
- [x] prefer-for-of
- [x] prefer-function-type
- [x] prefer-literal-enum-member
- [x] unified-signatures

## Results

- Recorded cases: 5031, all of which pass, none skipped; 1 case of
  consistent-type-assertions with another parser is not recorded.
- Cases written for this port: 4 (`tseslint/testdata/cases`), 3 of them
  documented differences (`tseslint/testdata/differences`).

## Rules That Require Type Information (4 of 61)

A trial with TypeScript 7's Go checker (`typeinfo`, `tseslint/typeutil`;
see Type Information in PORT_NOTES.md). The cases are recorded by the same
script, with createRuleTesterWithTypes's parser options on the fixtures
folder `tseslint/testdata/typed/fixtures` (a copy of the checkout's
`tests/fixtures`), and run with a program of that folder's
tsconfig.json for each case.

- [x] await-thenable (122 of 122 cases pass)
- [x] no-floating-promises (180 of 180; 1 case marked skip upstream is not recorded)
- [x] no-misused-promises (221 of 221)
- [x] no-unnecessary-type-assertion (256 of 256)
- [ ] consistent-return
- [ ] consistent-type-exports
- [ ] dot-notation
- [ ] naming-convention
- [ ] no-array-delete
- [ ] no-base-to-string
- [ ] no-confusing-void-expression
- [ ] no-deprecated
- [ ] no-duplicate-type-constituents
- [ ] no-for-in-array
- [ ] no-implied-eval
- [ ] no-meaningless-void-operator
- [ ] no-misused-spread
- [ ] no-mixed-enums
- [ ] no-redundant-type-constituents
- [ ] no-unnecessary-boolean-literal-compare
- [ ] no-unnecessary-condition
- [ ] no-unnecessary-qualifier
- [ ] no-unnecessary-template-expression
- [ ] no-unnecessary-type-arguments
- [ ] no-unnecessary-type-conversion
- [ ] no-unnecessary-type-parameters
- [ ] no-unsafe-argument
- [ ] no-unsafe-assignment
- [ ] no-unsafe-call
- [ ] no-unsafe-enum-comparison
- [ ] no-unsafe-member-access
- [ ] no-unsafe-return
- [ ] no-unsafe-type-assertion
- [ ] no-unsafe-unary-minus
- [ ] no-useless-default-assignment
- [ ] non-nullable-type-assertion-style
- [ ] only-throw-error
- [ ] prefer-destructuring
- [ ] prefer-find
- [ ] prefer-includes
- [ ] prefer-nullish-coalescing
- [ ] prefer-optional-chain
- [ ] prefer-promise-reject-errors
- [ ] prefer-readonly
- [ ] prefer-readonly-parameter-types
- [ ] prefer-reduce-type-parameter
- [ ] prefer-regexp-exec
- [ ] prefer-return-this-type
- [ ] prefer-string-starts-ends-with
- [ ] promise-function-async
- [ ] related-getter-setter-pairs
- [ ] require-array-sort-compare
- [ ] require-await
- [ ] restrict-plus-operands
- [ ] restrict-template-expressions
- [ ] return-await
- [ ] strict-boolean-expressions
- [ ] strict-void-return
- [ ] switch-exhaustiveness-check
- [ ] unbound-method
- [ ] use-unknown-in-catch-callback-variable
