# typescript-eslint Rules Checklist

The 64 rules of the `typescript-eslint` rule mappings (catalog.json) that
do not require type information, ported from @typescript-eslint/eslint-plugin
8.74.0 into `rules/tseslint`. Test cases are recorded with
`generate/extract-tseslint-rule-cases.js` from typescript-eslint's
`packages/eslint-plugin/tests/rules` at tag v8.74.0 with the installed
packages of code analyzer 5.17.0 and its TypeScript parser options.

## Infrastructure

- [x] Recording script `generate/extract-tseslint-rule-cases.js` (5293 cases of the 64 rules)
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

## Deprecated rules (9)

Rules no base configuration names; they run when a configuration file or
a directive comment turns them on, or when RunRules selects them. Their
cases are recorded by the same script from the tests at tag v8.74.0, and
the cases written for the port from `tseslint/testdata/cases/extra-cases.js`.

- [x] no-empty-interface (15 of 15; plus 6 cases written for the port)
- [x] no-loop-func (68 of 68; plus 4 cases written for the port). Unlike
      ESLint's rule, it treats type references as safe and repeats a
      variable's name in its message for each unsafe reference.
- [x] no-loss-of-precision (10 of 10; runs ESLint's rule)
- [x] no-restricted-imports (64 of 64; plus 12 cases written for the
      port). It runs ESLint's rule; for the gitignore patterns of a group
      with allowTypeImports it asks ESLint's rule's matcher (the port of
      the ignore package in `rules/js`).
- [x] no-type-alias (240 of 240; plus 4 cases written for the port)
- [x] no-var-requires (28 of 28; plus 6 cases written for the port)
- [x] prefer-ts-expect-error (20 of 20; plus 6 cases written for the port)
- [x] sort-type-constituents (62 of 62; plus 16 cases written for the
      port). Intl.Collator("en", {numeric: true, sensitivity: "base"}) is
      golang.org/x/text/collate's English collation with the Numeric and
      Loose options; the cases written for the port compare it with ICU
      on case, accents, digits, punctuation, CJK and emoji.
- [x] typedef (102 of 102; plus 4 cases written for the port)

609 recorded cases and 58 cases written for the port, all of which pass;
none skipped, no upstream bugs or errors found.

## Results

- Recorded cases: 5293, all of which pass, none skipped; 1 case of
  consistent-type-assertions with another parser is not recorded.
- Cases written for this port: 4 (`tseslint/testdata/cases`), 3 of them
  documented differences (`tseslint/testdata/differences`).

## Rules That Require Type Information (64 of 64)

A trial with TypeScript 7's Go checker (`typeinfo`, `tseslint/typeutil`;
see Type Information in PORT_NOTES.md). The cases are recorded by the same
script, with createRuleTesterWithTypes's parser options on the fixtures
folder `tseslint/testdata/typed/fixtures` (a copy of the checkout's
`tests/fixtures`), and run with a program of that folder's
tsconfig.json, or of the tsconfig file the case names, for each case.
The fifteen rules after no-unnecessary-type-assertion are batch A of
PORT_CHECKLIST.md (any and unknown), the ten after them batch B
(conditions and nullish values), the eighteen after them batch C
(declarations and types), and the fourteen after them batch D
(functions, arrays and strings).

- [x] await-thenable (143 of 143 cases pass)
- [x] no-floating-promises (230 of 230; 1 case marked skip upstream is not recorded)
- [x] no-misused-promises (261 of 261)
- [x] no-unnecessary-type-assertion (281 of 281)
- [x] no-base-to-string (317 of 317)
- [x] no-implied-eval (128 of 128)
- [x] no-unsafe-argument (45 of 45)
- [x] no-unsafe-assignment (91 of 91)
- [x] no-unsafe-call (41 of 41)
- [x] no-unsafe-enum-comparison (90 of 90)
- [x] no-unsafe-member-access (38 of 38)
- [x] no-unsafe-return (68 of 68)
- [x] no-unsafe-type-assertion (102 of 102; plus 2 cases written for the port)
- [x] no-unsafe-unary-minus (23 of 23)
- [x] only-throw-error (89 of 89; plus 3 cases written for the port, 2 of them upstream rule errors the port does not reproduce)
- [x] prefer-promise-reject-errors (162 of 162)
- [x] restrict-plus-operands (119 of 119)
- [x] restrict-template-expressions (86 of 86)
- [x] use-unknown-in-catch-callback-variable (59 of 59; plus 2 cases written for the port, 1 of them an upstream rule error the port does not reproduce)
- [x] no-confusing-void-expression (123 of 123; plus the 108 cases that call console with console declared, since the fixture project does not declare it)
- [x] no-meaningless-void-operator (43 of 43)
- [x] no-unnecessary-boolean-literal-compare (72 of 72)
- [x] no-unnecessary-condition (387 of 387)
- [x] no-useless-default-assignment (91 of 91)
- [x] non-nullable-type-assertion-style (26 of 26)
- [x] prefer-nullish-coalescing (637 of 637)
- [x] prefer-optional-chain (1119 of 1119; plus 4 cases written for the port, 3 of them an upstream bug in a fix that the port does not reproduce)
- [x] strict-boolean-expressions (217 of 217; 1 case marked skip upstream is not recorded)
- [x] switch-exhaustiveness-check (all cases; since 8.74.0 the missing cases are sorted by name, so the order of a union's constituents in TypeScript 7 no longer matters)
- [x] consistent-type-exports (49 of 49; plus 3 cases written for the port)
- [x] naming-convention (16189 of 16189; the cases of the files of `tests/rules/naming-convention/cases` included; the 16112 cases without a `project` run without a program, as RuleTester runs them)
- [x] no-deprecated (306 of 306; plus 13 cases written for the port)
- [x] no-duplicate-type-constituents (82 of 82)
- [x] no-mixed-enums (64 of 64)
- [x] no-redundant-type-constituents (104 of 104; plus 6 cases written for the port, 3 of them documented differences of TypeScript 7's order of union constituents)
- [x] no-unnecessary-qualifier (17 of 17)
- [x] no-unnecessary-template-expression (184 of 184)
- [x] no-unnecessary-type-arguments (71 of 71)
- [x] no-unnecessary-type-conversion (70 of 70)
- [x] no-unnecessary-type-parameters (180 of 180)
- [x] prefer-readonly (165 of 165)
- [x] prefer-readonly-parameter-types (154 of 154, 1 of them a documented TypeScript 7 difference: a function that assigns properties of `this` in a JavaScript file is not a constructor, so a JSDoc type naming it is the error type)
- [x] prefer-reduce-type-parameter (31 of 31)
- [x] prefer-return-this-type (21 of 21)
- [x] related-getter-setter-pairs (23 of 23)
- [x] strict-void-return (240 of 240)
- [x] unbound-method (all cases; since 8.74.0 the order of a union's constituents in TypeScript 7 no longer changes the message)
- [x] consistent-return (30 of 30)
- [x] dot-notation (63 of 63)
- [x] no-array-delete (31 of 31)
- [x] no-for-in-array (24 of 24)
- [x] no-misused-spread (134 of 134)
- [x] prefer-destructuring (92 of 92; plus 2 cases written for the port)
- [x] prefer-find (47 of 47; plus 4 cases written for the port)
- [x] prefer-includes (42 of 42; plus 3 cases written for the port, 1 of them an upstream bug the port does not reproduce)
- [x] prefer-regexp-exec (38 of 38)
- [x] prefer-string-starts-ends-with (all cases; plus 5 cases written for the port)
- [x] promise-function-async (67 of 67)
- [x] require-array-sort-compare (50 of 50)
- [x] require-await (87 of 87)
- [x] return-await (114 of 114)

Added in typescript-eslint 8.74.0:

- [x] no-generated-empty-object-type (27 of 27)
- [x] no-unsafe-class-instance-assignment (137 of 137)
- [x] no-unsafe-enum-assignment (259 of 259)
