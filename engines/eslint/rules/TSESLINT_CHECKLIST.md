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
