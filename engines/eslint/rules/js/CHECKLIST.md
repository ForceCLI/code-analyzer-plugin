# ESLint Core Rules Checklist

Ports of the `eslint` plugin rules (eslint-base rule mappings) of ESLint
9.39.5 in this package. Cases are the RuleTester cases of
`tests/lib/rules/<rule>.js`, recorded with
`../generate/extract-rule-cases.js`; skipped cases use a parser other
than espree (typically `@typescript-eslint/parser`).

Group: the file of the registration map (`<group>_rules.go`).

## Recommended

| Rule | Group | Infrastructure | State | Cases passed | Skipped |
|---|---|---|---|---|---|
| `constructor-super` | codepath | codePath | ported | 82 of 82 | 0 |
| `for-direction` | eslintutils | scope, tokens | ported | 72 of 72 | 0 |
| `getter-return` | codepath | codePath | ported | 70 of 70 | 0 |
| `no-async-promise-executor` | core | tokens | ported | 6 of 6 | 0 |
| `no-case-declarations` | core | AST | ported | 19 of 19 | 0 |
| `no-class-assign` | core | scope | ported | 18 of 18 | 0 |
| `no-compare-neg-zero` | core | AST | ported | 39 of 39 | 0 |
| `no-cond-assign` | core | tokens | ported | 45 of 45 | 0 |
| `no-const-assign` | core | scope | ported | 33 of 33 | 0 |
| `no-constant-condition` | core | scope | ported | 307 of 307 | 0 |
| `no-control-regex` | regex | AST | ported | 36 of 36 | 0 |
| `no-debugger` | core | AST | ported | 2 of 2 | 0 |
| `no-delete-var` | core | AST | ported | 2 of 2 | 0 |
| `no-dupe-args` | core | scope, tokens | ported | 13 of 13 | 0 |
| `no-dupe-class-members` | core | AST | ported | 57 of 57 | 21 |
| `no-dupe-else-if` | core | tokens | ported | 89 of 89 | 0 |
| `no-dupe-keys` | core | AST | ported | 50 of 50 | 0 |
| `no-duplicate-case` | core | tokens | ported | 29 of 29 | 0 |
| `no-empty` | core | comments, tokens | ported | 35 of 35 | 0 |
| `no-empty-character-class` | regex | AST | ported | 42 of 42 | 0 |
| `no-empty-pattern` | core | AST | ported | 31 of 31 | 0 |
| `no-ex-assign` | core | scope | ported | 8 of 8 | 0 |
| `no-extra-boolean-cast` | eslintutils | comments, tokens | ported | 500 of 500 | 1 |
| `no-fallthrough` | codepath | codePath, comments, tokens | ported | 87 of 87 | 0 |
| `no-func-assign` | core | scope | ported | 15 of 15 | 0 |
| `no-global-assign` | core | scope | ported | 18 of 18 | 0 |
| `no-import-assign` | eslintutils | scope | ported | 116 of 116 | 0 |
| `no-inner-declarations` | core | scope | ported | 68 of 68 | 0 |
| `no-invalid-regexp` | regex | AST | ported | 109 of 109 | 0 |
| `no-irregular-whitespace` | core | comments | ported | 280 of 280 | 0 |
| `no-loss-of-precision` | core | AST | ported | 115 of 115 | 10 |
| `no-misleading-character-class` | regex | scope, tokens | ported | 190 of 190 | 0 |
| `no-nonoctal-decimal-escape` | core | AST | ported | 84 of 84 | 0 |
| `no-obj-calls` | eslintutils | scope | ported | 107 of 107 | 0 |
| `no-octal` | core | AST | ported | 17 of 17 | 0 |
| `no-prototype-builtins` | core | scope, tokens | ported | 47 of 47 | 0 |
| `no-redeclare` | variable | scope | ported | 75 of 75 | 0 |
| `no-regex-spaces` | regex | scope | ported | 73 of 73 | 0 |
| `no-self-assign` | core | AST | ported | 85 of 85 | 0 |
| `no-setter-return` | core | scope | ported | 164 of 164 | 0 |
| `no-shadow-restricted-names` | core | scope | ported | 44 of 44 | 0 |
| `no-sparse-arrays` | core | tokens | ported | 6 of 6 | 0 |
| `no-this-before-super` | codepath | codePath | ported | 63 of 63 | 0 |
| `no-undef` | core | scope | ported | 94 of 94 | 0 |
| `no-unexpected-multiline` | core | tokens | ported | 52 of 52 | 4 |
| `no-unreachable` | codepath | codePath, tokens | ported | 67 of 67 | 0 |
| `no-unsafe-finally` | core | AST | ported | 28 of 28 | 0 |
| `no-unsafe-negation` | core | tokens | ported | 29 of 29 | 0 |
| `no-unsafe-optional-chaining` | core | AST | ported | 187 of 187 | 0 |
| `no-unused-labels` | core | comments, tokens | ported | 26 of 26 | 0 |
| `no-unused-vars` | variable | scope, tokens | ported | 436 of 436 | 0 |
| `no-useless-backreference` | regex | scope | ported | 190 of 190 | 0 |
| `no-useless-catch` | core | AST | ported | 16 of 16 | 0 |
| `no-useless-escape` | regex | AST | ported | 288 of 288 | 0 |
| `no-var` | variable | scope, tokens | ported | 48 of 48 | 4 |
| `no-with` | core | AST | ported | 2 of 2 | 0 |
| `prefer-const` | variable | scope, tokens | ported | 136 of 136 | 2 |
| `prefer-rest-params` | core | scope | ported | 11 of 11 | 0 |
| `prefer-spread` | core | AST | ported | 33 of 33 | 0 |
| `require-yield` | core | AST | ported | 15 of 15 | 0 |
| `use-isnan` | core | AST | ported | 214 of 214 | 0 |
| `valid-typeof` | core | scope | ported | 54 of 54 | 0 |

## Not Recommended

| Rule | Group | Infrastructure | State | Cases passed | Skipped |
|---|---|---|---|---|---|
| `accessor-pairs` | style | tokens | ported | 280 of 280 | 22 |
| `array-callback-return` | codepath | codePath, tokens | ported | 216 of 216 | 0 |
| `arrow-body-style` | style | comments, tokens | ported | 87 of 87 | 0 |
| `block-scoped-var` | variable | scope | ported | 106 of 106 | 0 |
| `camelcase` | variable | scope | ported | 204 of 204 | 0 |
| `capitalized-comments` | style | comments, tokens | ported | 170 of 178 (8 skipped: unused-directive messages of the harness) | 0 |
| `class-methods-use-this` | codepath | tokens | ported | 45 of 45 | 111 |
| `complexity` | codepath | codePath, tokens | ported | 165 of 165 | 0 |
| `consistent-return` | codepath | codePath, tokens | ported | 44 of 44 | 0 |
| `consistent-this` | variable | scope | ported | 26 of 26 | 0 |
| `curly` | style | comments, tokens | ported | 216 of 216 | 0 |
| `default-case` | codepath | comments | ported | 23 of 23 | 0 |
| `default-case-last` | core | AST | ported | 37 of 37 | 0 |
| `default-param-last` | core | AST | ported | 24 of 24 | 72 |
| `dot-notation` | style | comments, tokens | ported | 69 of 69 | 0 |
| `eqeqeq` | style | tokens | ported | 68 of 68 | 0 |
| `func-name-matching` | core | AST | ported | 193 of 193 | 0 |
| `func-names` | style | scope, tokens | ported | 109 of 109 | 0 |
| `func-style` | core | AST | ported | 59 of 59 | 61 |
| `grouped-accessor-pairs` | style | tokens | ported | 136 of 136 | 14 |
| `guard-for-in` | core | AST | ported | 12 of 12 | 0 |
| `id-denylist` | variable | scope | ported | 143 of 143 | 0 |
| `id-length` | variable | AST | ported | 181 of 181 | 0 |
| `id-match` | variable | scope | ported | 98 of 98 | 0 |
| `init-declarations` | variable | AST | ported | 47 of 47 | 34 |
| `logical-assignment-operators` | eslintutils | comments, scope, tokens | ported | 300 of 300 | 4 |
| `max-classes-per-file` | codepath | AST | ported | 17 of 17 | 0 |
| `max-depth` | codepath | AST | ported | 25 of 25 | 0 |
| `max-lines` | codepath | comments, tokens | ported | 47 of 47 | 0 |
| `max-lines-per-function` | codepath | comments | ported | 43 of 43 | 0 |
| `max-nested-callbacks` | codepath | AST | ported | 14 of 14 | 0 |
| `max-params` | codepath | tokens | ported | 15 of 15 | 30 |
| `max-statements` | codepath | AST | ported | 42 of 42 | 0 |
| `new-cap` | style | AST | ported | 80 of 80 | 0 |
| `no-alert` | eslintutils | scope | ported | 42 of 42 | 0 |
| `no-array-constructor` | eslintutils | comments, scope, tokens | ported | 96 of 96 | 50 |
| `no-await-in-loop` | core | AST | ported | 37 of 37 | 0 |
| `no-bitwise` | core | AST | ported | 26 of 26 | 0 |
| `no-caller` | core | AST | ported | 6 of 6 | 0 |
| `no-console` | core | scope, tokens | ported | 44 of 44 | 0 |
| `no-constant-binary-expression` | core | scope | ported | 260 of 260 | 0 |
| `no-constructor-return` | codepath | codePath | ported | 20 of 20 | 0 |
| `no-continue` | core | AST | ported | 6 of 6 | 0 |
| `no-div-regex` | regex | tokens | ported | 3 of 3 | 0 |
| `no-duplicate-imports` | core | AST | ported | 32 of 32 | 53 |
| `no-else-return` | codepath | scope, tokens | ported | 91 of 91 | 0 |
| `no-empty-function` | style | comments, tokens | ported | 618 of 618 | 1714 |
| `no-empty-static-block` | style | comments, tokens | ported | 10 of 10 | 0 |
| `no-eq-null` | core | AST | ported | 5 of 5 | 0 |
| `no-eval` | core | scope | ported | 101 of 101 | 0 |
| `no-extend-native` | core | scope | ported | 40 of 40 | 0 |
| `no-extra-bind` | eslintutils | comments, tokens | ported | 43 of 43 | 0 |
| `no-extra-label` | style | comments, tokens | ported | 34 of 34 | 0 |
| `no-implicit-coercion` | eslintutils | scope, tokens | ported | 134 of 134 | 0 |
| `no-implicit-globals` | variable | scope | ported | 245 of 245 | 0 |
| `no-implied-eval` | eslintutils | scope | ported | 138 of 138 | 0 |
| `no-inline-comments` | style | comments | ported | 47 of 49 (2 skipped: unused-directive messages of the harness) | 0 |
| `no-invalid-this` | codepath | codePath, comments, scope, tokens | ported | 466 of 466 | 96 |
| `no-iterator` | core | AST | ported | 9 of 9 | 0 |
| `no-label-var` | variable | scope | ported | 5 of 5 | 0 |
| `no-labels` | core | AST | ported | 29 of 29 | 0 |
| `no-lone-blocks` | variable | scope | ported | 48 of 48 | 2 |
| `no-lonely-if` | core | tokens | ported | 17 of 17 | 0 |
| `no-loop-func` | variable | scope | ported | 84 of 84 | 12 |
| `no-magic-numbers` | style | AST | ported | 121 of 121 | 84 |
| `no-multi-assign` | core | AST | ported | 31 of 31 | 0 |
| `no-multi-str` | core | AST | ported | 7 of 7 | 0 |
| `no-negated-condition` | core | AST | ported | 19 of 19 | 0 |
| `no-nested-ternary` | core | AST | ported | 4 of 4 | 0 |
| `no-new` | core | AST | ported | 3 of 3 | 0 |
| `no-new-func` | eslintutils | scope | ported | 23 of 23 | 0 |
| `no-new-native-nonconstructor` | eslintutils | scope | ported | 14 of 14 | 0 |
| `no-new-wrappers` | eslintutils | scope | ported | 11 of 11 | 0 |
| `no-object-constructor` | eslintutils | scope, tokens | ported | 56 of 56 | 0 |
| `no-octal-escape` | core | AST | ported | 94 of 94 | 0 |
| `no-param-reassign` | variable | scope | ported | 78 of 78 | 0 |
| `no-plusplus` | core | AST | ported | 23 of 23 | 0 |
| `no-promise-executor-return` | codepath | codePath, scope, tokens | ported | 124 of 124 | 0 |
| `no-proto` | core | AST | ported | 9 of 9 | 0 |
| `no-restricted-exports` | style | scope | ported | 183 of 183 | 0 |
| `no-restricted-globals` | variable | scope | ported | 101 of 101 | 65 |
| `no-restricted-imports` | style | tokens | ported | 177 of 177 | 77 |
| `no-restricted-properties` | style | AST | ported | 89 of 89 | 0 |
| `no-restricted-syntax` | style | AST | ported | 32 of 32 | 0 |
| `no-return-assign` | style | tokens | ported | 30 of 30 | 0 |
| `no-script-url` | core | AST | ported | 10 of 10 | 0 |
| `no-self-compare` | style | tokens | ported | 21 of 21 | 0 |
| `no-sequences` | style | tokens | ported | 42 of 42 | 0 |
| `no-shadow` | variable | scope | ported | 142 of 142 | 166 |
| `no-template-curly-in-string` | core | AST | ported | 22 of 22 | 0 |
| `no-ternary` | core | AST | ported | 4 of 4 | 0 |
| `no-throw-literal` | core | AST | ported | 41 of 41 | 0 |
| `no-unassigned-vars` | variable | scope | ported | 15 of 15 | 8 |
| `no-undef-init` | variable | comments, scope, tokens | ported | 28 of 28 | 0 |
| `no-undefined` | variable | scope | ported | 53 of 53 | 0 |
| `no-underscore-dangle` | variable | scope | ported | 116 of 116 | 0 |
| `no-unmodified-loop-condition` | eslintutils | scope | ported | 37 of 37 | 0 |
| `no-unneeded-ternary` | style | tokens | ported | 45 of 45 | 2 |
| `no-unreachable-loop` | codepath | codePath | ported | 1628 of 1628 | 0 |
| `no-unused-expressions` | variable | AST | ported | 78 of 82 (4 skipped: parser difference) | 42 |
| `no-unused-private-class-members` | variable | AST | ported | 39 of 39 | 0 |
| `no-use-before-define` | variable | scope | ported | 215 of 215 | 132 |
| `no-useless-assignment` | codepath | codePath, scope | ported | 85 of 85 | 0 |
| `no-useless-call` | eslintutils | AST | ported | 44 of 44 | 0 |
| `no-useless-computed-key` | style | comments, tokens | ported | 96 of 96 | 0 |
| `no-useless-concat` | style | tokens | ported | 20 of 20 | 0 |
| `no-useless-constructor` | style | tokens | ported | 26 of 26 | 22 |
| `no-useless-rename` | style | comments | ported | 162 of 162 | 1 |
| `no-useless-return` | codepath | codePath, comments, tokens | ported | 49 of 49 | 0 |
| `no-void` | core | AST | ported | 12 of 12 | 0 |
| `no-warning-comments` | style | comments | ported | 61 of 61 | 0 |
| `object-shorthand` | style | comments, scope, tokens | ported | 260 of 260 | 2 |
| `one-var` | variable | comments, tokens | ported | 296 of 296 | 0 |
| `operator-assignment` | style | comments, tokens | ported | 119 of 119 | 0 |
| `prefer-arrow-callback` | style | comments, scope, tokens | ported | 51 of 51 | 56 |
| `prefer-destructuring` | style | comments, tokens | ported | 103 of 103 | 0 |
| `prefer-exponentiation-operator` | eslintutils | comments, scope, tokens | ported | 164 of 164 | 3 |
| `prefer-named-capture-group` | regex | scope | ported | 57 of 57 | 0 |
| `prefer-numeric-literals` | style | comments, tokens | ported | 87 of 87 | 0 |
| `prefer-object-has-own` | eslintutils | comments, scope, tokens | ported | 92 of 92 | 0 |
| `prefer-object-spread` | eslintutils | comments, scope, tokens | ported | 85 of 85 | 2 |
| `prefer-promise-reject-errors` | eslintutils | scope | ported | 65 of 65 | 0 |
| `prefer-regex-literals` | regex | comments, scope, tokens | ported | 251 of 251 | 0 |
| `prefer-template` | style | tokens | ported | 78 of 78 | 0 |
| `preserve-caught-error` | eslintutils | scope, tokens | ported | 49 of 49 | 0 |
| `radix` | eslintutils | scope, tokens | ported | 52 of 52 | 0 |
| `require-atomic-updates` | codepath | codePath, scope | ported | 63 of 63 | 0 |
| `require-await` | style | comments, tokens | ported | 36 of 36 | 2 |
| `require-unicode-regexp` | regex | scope, tokens | ported | 79 of 79 | 0 |
| `sort-imports` | style | comments | ported | 61 of 61 | 0 |
| `sort-keys` | style | comments, tokens | ported | 215 of 215 | 0 |
| `sort-vars` | style | AST | ported | 61 of 61 | 0 |
| `strict` | style | AST | ported | 117 of 126 (9 parser differences) | 0 |
| `symbol-description` | eslintutils | scope | ported | 8 of 8 | 0 |
| `unicode-bom` | style | AST | ported | 7 of 7 | 0 |
| `vars-on-top` | variable | AST | ported | 61 of 61 | 0 |
| `yoda` | style | tokens | ported | 156 of 156 | 0 |

## Deprecated

Deprecated rules that the base configurations do not turn on, so upstream
does not describe them; upstream runs them when a user's configuration
turns them on.

| Rule | Group | Infrastructure | State | Cases passed | Skipped |
|---|---|---|---|---|---|
| `array-bracket-newline` | deprecated | comments, tokens | ported | 209 of 209 | 0 |
| `array-bracket-spacing` | deprecated | tokens | ported | 139 of 139 | 4 |
| `array-element-newline` | deprecated | comments, tokens | ported | 155 of 155 | 0 |
| `arrow-parens` | deprecated | comments, tokens | ported | 88 of 88 | 21 |
| `arrow-spacing` | deprecated | tokens | ported | 42 of 42 | 0 |
| `block-spacing` | deprecated | tokens | ported | 101 of 101 | 0 |
| `brace-style` | deprecated | comments, tokens | ported | 168 of 168 | 0 |
| `callback-return` | deprecated | AST | ported | 78 of 78 | 0 |
| `comma-dangle` | deprecated | tokens | ported | 259 of 259 | 8 |
| `comma-spacing` | deprecated | comments, tokens | ported | 173 of 173 | 0 |
| `comma-style` | deprecated | comments, tokens | ported | 96 of 96 | 0 |
| `computed-property-spacing` | deprecated | tokens | ported | 125 of 125 | 0 |
| `dot-location` | deprecated | tokens | ported | 78 of 78 | 0 |
| `eol-last` | deprecated | AST | ported | 35 of 35 | 0 |
| `func-call-spacing` | deprecated | comments, tokens | ported | 151 of 151 | 0 |
| `function-call-argument-newline` | deprecated | comments, tokens | ported | 58 of 58 | 0 |
| `function-paren-newline` | deprecated | tokens | ported | 175 of 175 | 2 |
| `generator-star-spacing` | deprecated | tokens | ported | 201 of 201 | 0 |
| `global-require` | deprecated | scope | ported | 22 of 22 | 0 |
| `handle-callback-err` | deprecated | scope | ported | 45 of 45 | 0 |
| `id-blacklist` | deprecated | scope | ported | 131 of 131 | 0 |
| `implicit-arrow-linebreak` | deprecated | comments, tokens | ported | 62 of 62 | 0 |
| `indent` | deprecated | comments, tokens | ported | 1076 of 1076 | 14 |
| `indent-legacy` | deprecated | tokens | ported | 317 of 317 | 0 |
| `jsx-quotes` | deprecated | AST | ported | 18 of 18 | 0 |
| `key-spacing` | deprecated | comments, tokens | ported | 153 of 153 | 0 |
| `keyword-spacing` | deprecated | tokens | ported | 1069 of 1069 | 9 |
| `line-comment-position` | deprecated | comments | ported | 38 of 38 | 0 |
| `linebreak-style` | deprecated | AST | ported | 12 of 12 | 0 |
| `lines-around-comment` | deprecated | comments | ported | 199 of 199 | 0 |
| `lines-around-directive` | deprecated | comments, tokens | ported | 239 of 239 | 0 |
| `lines-between-class-members` | deprecated | comments, tokens | ported | 112 of 112 | 0 |
| `max-len` | deprecated | comments, tokens | ported | 108 of 108 | 0 |
| `max-statements-per-line` | deprecated | tokens | ported | 96 of 96 | 0 |
| `multiline-comment-style` | deprecated | comments | ported | 110 of 110 | 0 |
| `multiline-ternary` | deprecated | comments, tokens | ported | 144 of 144 | 0 |
| `new-parens` | deprecated | tokens | ported | 41 of 41 | 1 |
| `newline-after-var` | deprecated | comments, tokens | ported | 117 of 117 | 0 |
| `newline-before-return` | deprecated | comments, tokens | ported | 93 of 93 | 0 |
| `newline-per-chained-call` | deprecated | tokens | ported | 37 of 37 | 0 |
| `no-buffer-constructor` | deprecated | AST | ported | 13 of 13 | 0 |
| `no-catch-shadow` | deprecated | scope | ported | 8 of 8 | 0 |
| `no-confusing-arrow` | deprecated | tokens | ported | 30 of 30 | 0 |
| `no-extra-parens` | deprecated | comments, tokens | ported | 1070 of 1071 (1 skipped: parser difference) | 1 |
| `no-extra-semi` | deprecated | tokens | ported | 53 of 53 | 0 |
| `no-floating-decimal` | deprecated | tokens | ported | 8 of 8 | 0 |
| `no-mixed-operators` | deprecated | tokens | ported | 40 of 40 | 0 |
| `no-mixed-requires` | deprecated | AST | ported | 23 of 23 | 0 |
| `no-mixed-spaces-and-tabs` | deprecated | comments | ported | 61 of 61 | 0 |
| `no-multi-spaces` | deprecated | comments, tokens | ported | 130 of 130 | 0 |
| `no-multiple-empty-lines` | deprecated | AST | ported | 46 of 46 | 0 |
| `no-native-reassign` | deprecated | scope | ported | 18 of 18 | 0 |
| `no-negated-in-lhs` | deprecated | AST | ported | 3 of 3 | 0 |
| `no-new-object` | deprecated | scope | ported | 10 of 10 | 0 |
| `no-new-require` | deprecated | AST | ported | 5 of 5 | 0 |
| `no-new-symbol` | deprecated | scope | ported | 7 of 7 | 0 |
| `no-path-concat` | deprecated | AST | ported | 8 of 8 | 0 |
| `no-process-env` | deprecated | AST | ported | 7 of 7 | 0 |
| `no-process-exit` | deprecated | AST | ported | 6 of 6 | 0 |
| `no-restricted-modules` | deprecated | AST | ported | 44 of 44 | 0 |
| `no-return-await` | deprecated | tokens | ported | 71 of 71 | 0 |
| `no-spaced-func` | deprecated | tokens | ported | 28 of 28 | 0 |
| `no-sync` | deprecated | AST | ported | 10 of 10 | 0 |
| `no-tabs` | deprecated | AST | ported | 11 of 11 | 0 |
| `no-trailing-spaces` | deprecated | comments | ported | 54 of 54 | 0 |
| `no-whitespace-before-property` | deprecated | comments, tokens | ported | 192 of 192 | 0 |
| `nonblock-statement-body-position` | deprecated | comments, tokens | ported | 48 of 48 | 0 |
| `object-curly-newline` | deprecated | comments, tokens | ported | 136 of 136 | 8 |
| `object-curly-spacing` | deprecated | tokens | ported | 176 of 176 | 2 |
| `object-property-newline` | deprecated | tokens | ported | 75 of 75 | 0 |
| `one-var-declaration-per-line` | deprecated | tokens | ported | 38 of 38 | 0 |
| `operator-linebreak` | deprecated | comments, tokens | ported | 104 of 104 | 0 |
| `padded-blocks` | deprecated | comments, tokens | ported | 133 of 133 | 0 |
| `padding-line-between-statements` | deprecated | comments, tokens | ported | 624 of 624 | 0 |
| `prefer-reflect` | deprecated | AST | ported | 49 of 49 | 0 |
| `quote-props` | deprecated | AST | ported | 104 of 104 | 0 |
| `quotes` | deprecated | tokens | ported | 113 of 113 | 0 |
| `rest-spread-spacing` | deprecated | tokens | ported | 82 of 82 | 0 |
| `semi` | deprecated | tokens | ported | 308 of 308 | 0 |
| `semi-spacing` | deprecated | tokens | ported | 62 of 62 | 0 |
| `semi-style` | deprecated | comments, tokens | ported | 81 of 81 | 0 |
| `space-before-blocks` | deprecated | tokens | ported | 159 of 159 | 2 |
| `space-before-function-paren` | deprecated | tokens | ported | 74 of 74 | 1 |
| `space-in-parens` | deprecated | tokens | ported | 139 of 139 | 0 |
| `space-infix-ops` | deprecated | tokens | ported | 67 of 67 | 7 |
| `space-unary-ops` | deprecated | tokens | ported | 112 of 112 | 0 |
| `spaced-comment` | deprecated | comments | ported | 99 of 99 | 0 |
| `switch-colon-spacing` | deprecated | comments, tokens | ported | 46 of 46 | 0 |
| `template-curly-spacing` | deprecated | comments, tokens | ported | 57 of 57 | 0 |
| `template-tag-spacing` | deprecated | comments, tokens | ported | 63 of 63 | 0 |
| `wrap-iife` | deprecated | tokens | ported | 128 of 128 | 0 |
| `wrap-regex` | deprecated | tokens | ported | 8 of 8 | 0 |
| `yield-star-spacing` | deprecated | tokens | ported | 48 of 48 | 0 |

Notes on the deprecated rules:

- No upstream rule bugs were found in the 93 deprecated rules, so
  `testdata/differences*.json` (documented differences from upstream,
  which the table test loads) has no entries for them.
- `no-extra-parens` case 721 is skipped as a parser difference: for
  `function *a() {\n    yield\n    (b);\n}` skyfire parses `yield`, the
  line break and `(b)` as a call whose callee is the yield expression.
  espree ends the yield expression at the line break, inserts a semicolon
  and parses `(b);` as an expression statement, whose parentheses the rule
  reports.
- Several rules keep upstream's results for options that leave values
  undefined, since the results come from JavaScript arithmetic and not
  from wrong code: `key-spacing` with a `multiLine.align` object without
  `beforeColon` or `afterColon` (NaN widths, no alignment reports),
  `indent-legacy` with a `VariableDeclarator` kind that is not configured
  ("NaN spaces", an empty fix), `indent` with a per-kind `"off"` (NaN
  repeated as 0), and `comma-spacing` and `yield-star-spacing` with an
  object option that leaves out `before` or `after`.
- `quote-props` does not run espree's tokenizer on the key's value; it
  treats quotes as redundant when the value is exactly one ES5 identifier
  name (BMP characters, `\uXXXX` escapes decoded) or a number whose
  `String(+value)` equals the value, which are the cases where upstream's
  single-token check succeeds.
- `id-blacklist` is `id-denylist` as ESLint 7.5.0 left it: it checks only
  `Identifier` nodes, does not check the key of a renamed destructuring
  property (`a` in `({ a: b } = c)`), and reports a reference to an
  undeclared global in a shorthand property of an object literal.
