# React Configuration Rules Checklist

The 132 rules of the `react` and `react-jsx-a11y` rule mappings
(catalog.json): eslint-plugin-react (99), eslint-plugin-react-hooks (2) and
eslint-plugin-jsx-a11y (31). (R) marks the 52 Recommended rules. Test cases
are recorded with `generate/extract-react-rule-cases.js` from the installed
packages of code analyzer 5.16.0 (5.17.0 installs the same versions), with @babel/eslint-parser (.js and .jsx
files) and @typescript-eslint/parser (.tsx files) as code analyzer
configures them. All 132 are ported: 40,494 of the 40,498 recorded
cases pass, 4 are skipped (PORT_NOTES.md, Tests), and the results equal
code analyzer's on the projects of PORT_NOTES.md's parity section.

## Shared utilities

- [x] jsx-ast-utils 3.3.5 (`rules/jsxastutils`; tests: `testdata/cases.json`, recorded by `generate/extract-jsx-ast-utils-cases.js`)
- [x] eslint-plugin-react `lib/util` other than component and prop type detection (`rules/reactutil`)
- [x] eslint-plugin-react `Components.js`, `propTypes.js`, `usedPropTypes.js`, `defaultProps.js`, `propTypesSort.js` (`rules/react`)
- [x] aria-query 5.3.2 and axobject-query 4.1.0 data (`rules/jsxa11y`, `generate/extract-aria-data.js`), damerau-levenshtein 1.0.8, and the autocomplete check of axe-core 4.12.1 (`jsxa11y/axe_autocomplete.go`, MPL-2.0)

## eslint-plugin-react 7.37.5: component detection and prop types (`rules/react`)

- [x] boolean-prop-naming
- [x] default-props-match-prop-types
- [x] destructuring-assignment
- [x] display-name (R)
- [x] forbid-prop-types
- [x] function-component-definition
- [x] hook-use-state
- [x] jsx-no-constructed-context-values
- [x] no-arrow-function-lifecycle
- [x] no-direct-mutation-state (R)
- [x] no-multi-comp
- [x] no-object-type-as-default-prop
- [x] no-set-state
- [x] no-this-in-sfc
- [x] no-typos
- [x] no-unstable-nested-components
- [x] no-unused-prop-types
- [x] prefer-exact-props
- [x] prefer-read-only-props
- [x] prefer-stateless-function
- [x] prop-types (R)
- [x] require-default-props
- [x] require-optimization
- [x] require-render-return (R)
- [x] sort-comp
- [x] sort-default-props
- [x] sort-prop-types
- [x] static-property-placement

## eslint-plugin-react 7.37.5: JSX rules (`rules/reactjsx`)

- [x] jsx-boolean-value
- [x] jsx-curly-brace-presence
- [x] jsx-filename-extension
- [x] jsx-fragments
- [x] jsx-handler-names
- [x] jsx-key (R)
- [x] jsx-max-depth
- [x] jsx-no-bind
- [x] jsx-no-comment-textnodes (R)
- [x] jsx-no-duplicate-props (R)
- [x] jsx-no-leaked-render
- [x] jsx-no-literals
- [x] jsx-no-script-url
- [x] jsx-no-target-blank (R)
- [x] jsx-no-undef (R)
- [x] jsx-no-useless-fragment
- [x] jsx-pascal-case
- [x] jsx-props-no-spread-multi
- [x] jsx-props-no-spreading
- [x] jsx-sort-props
- [x] jsx-uses-vars (R)

## eslint-plugin-react 7.37.5: JSX layout rules (`rules/reactlayout`)

- [x] jsx-child-element-spacing
- [x] jsx-closing-bracket-location
- [x] jsx-closing-tag-location
- [x] jsx-curly-newline
- [x] jsx-curly-spacing
- [x] jsx-equals-spacing
- [x] jsx-first-prop-new-line
- [x] jsx-indent-props
- [x] jsx-indent
- [x] jsx-max-props-per-line
- [x] jsx-newline
- [x] jsx-one-expression-per-line
- [x] jsx-props-no-multi-spaces
- [x] jsx-tag-spacing
- [x] jsx-wrap-multilines

## eslint-plugin-react 7.37.5: other rules (`rules/reactmisc`)

- [x] button-has-type
- [x] checked-requires-onchange-or-readonly
- [x] forbid-component-props
- [x] forbid-dom-props
- [x] forbid-elements
- [x] forbid-foreign-prop-types
- [x] forward-ref-uses-ref
- [x] iframe-missing-sandbox
- [x] no-access-state-in-setstate
- [x] no-adjacent-inline-elements
- [x] no-array-index-key
- [x] no-children-prop (R)
- [x] no-danger-with-children (R)
- [x] no-danger
- [x] no-deprecated (R)
- [x] no-did-mount-set-state
- [x] no-did-update-set-state
- [x] no-find-dom-node (R)
- [x] no-invalid-html-attribute
- [x] no-is-mounted (R)
- [x] no-namespace
- [x] no-redundant-should-component-update
- [x] no-render-return-value (R)
- [x] no-string-refs (R)
- [x] no-unescaped-entities (R)
- [x] no-unknown-property (R)
- [x] no-unsafe
- [x] no-unused-class-component-methods
- [x] no-unused-state
- [x] no-will-update-set-state
- [x] prefer-es6-class
- [x] self-closing-comp
- [x] state-in-constructor
- [x] style-prop-object
- [x] void-dom-elements-no-children

## eslint-plugin-react-hooks 7.1.1 (`rules/reacthooks`)

- [x] exhaustive-deps (R)
- [x] rules-of-hooks (R)

## eslint-plugin-jsx-a11y 6.10.2 (`rules/jsxa11y`)

- [x] alt-text (R)
- [x] anchor-has-content (R)
- [x] anchor-is-valid (R)
- [x] aria-activedescendant-has-tabindex (R)
- [x] aria-props (R)
- [x] aria-proptypes (R)
- [x] aria-role (R)
- [x] aria-unsupported-elements (R)
- [x] autocomplete-valid (R)
- [x] click-events-have-key-events (R)
- [x] heading-has-content (R)
- [x] html-has-lang (R)
- [x] iframe-has-title (R)
- [x] img-redundant-alt (R)
- [x] interactive-supports-focus (R)
- [x] label-has-associated-control (R)
- [x] media-has-caption (R)
- [x] mouse-events-have-key-events (R)
- [x] no-access-key (R)
- [x] no-autofocus (R)
- [x] no-distracting-elements (R)
- [x] no-interactive-element-to-noninteractive-role (R)
- [x] no-noninteractive-element-interactions (R)
- [x] no-noninteractive-element-to-interactive-role (R)
- [x] no-noninteractive-tabindex (R)
- [x] no-redundant-roles (R)
- [x] no-static-element-interactions (R)
- [x] role-has-required-aria-props (R)
- [x] role-supports-aria-props (R)
- [x] scope (R)
- [x] tabindex-no-positive (R)

## Rules of the catalog that upstream does not describe

The base configurations turn these 4 rules off (eslint-plugin-react's
`jsx-runtime` configuration turns off `jsx-uses-react` and
`react-in-jsx-scope`; jsx-a11y's `strict` configuration turns off
`control-has-associated-label` and the deprecated `label-has-for`), so the
rule mappings leave them out and upstream does not describe them. A user
flat configuration file can turn them on, and upstream then runs them.

| Rule | Package | Cases passed | Skipped |
|---|---|---|---|
| `react/jsx-uses-react` | `rules/reactjsx` | 22 of 22 (`testdata/jsx-uses-react--no-unused-vars.json`: no-unused-vars with the rule turned on by directive comments, as upstream's tests check it) | 0 |
| `react/react-in-jsx-scope` | `rules/reactjsx` | 34 of 34 | 0 |
| `jsx-a11y/control-has-associated-label` | `rules/jsxa11y` | 492 of 492, and 10 of 10 in `testdata/extra` (6 of them documented differences) | 0 |
| `jsx-a11y/label-has-for` | `rules/jsxa11y` | 166 of 166, and 10 of 10 in `testdata/extra` (4 of them documented differences) | 0 |

- [x] jsx-uses-react
- [x] react-in-jsx-scope
- [x] control-has-associated-label: upstream throws for an `<input>` whose
      `type` has a literal value that is not a string
      (`lib/util/isHiddenFromScreenReader.js:18`); the port treats the
      input as not hidden (`jsxa11y/testdata/differences.json`)
- [x] label-has-for: with `allowChildren`, upstream throws for a child
      `<input>` whose `type` has a literal value that is not a string
      (`lib/util/hasAccessibleChild.js:19` calls `isHiddenFromScreenReader`);
      the port treats the input as not hidden

## Rules of the catalog that no base configuration names

No base configuration names these 8 rules. Upstream describes and runs the
4 that are not deprecated when a user's flat configuration file turns them
on; the 4 deprecated rules run when a configuration or a directive comment
turns them on, or when RunRules selects them. Cases are recorded from the
plugins' tests (eslint-plugin-jsx-a11y at tag v6.10.2, eslint-plugin-react
at tag v7.37.5) and from case files written for the port
(`testdata/cases/<rule>-test.js`, recorded in `testdata/extra`).

| Rule | Package | Cases passed | Skipped |
|---|---|---|---|
| `jsx-a11y/accessible-emoji` (deprecated) | `rules/jsxa11y` | 50 of 50, and 10 of 10 in `testdata/extra` (6 of them documented differences) | 0 |
| `jsx-a11y/anchor-ambiguous-text` | `rules/jsxa11y` | 78 of 78, and 24 of 24 in `testdata/extra` (14 of them documented differences) | 0 |
| `jsx-a11y/lang` | `rules/jsxa11y` | 38 of 38, and 112 of 112 in `testdata/extra` (14 of them documented differences) | 0 |
| `jsx-a11y/no-aria-hidden-on-focusable` | `rules/jsxa11y` | 26 of 26 | 0 |
| `jsx-a11y/no-onchange` (deprecated) | `rules/jsxa11y` | 34 of 34 | 0 |
| `jsx-a11y/prefer-tag-over-role` | `rules/jsxa11y` | 28 of 28, and 24 of 24 in `testdata/extra` (8 of them documented differences) | 0 |
| `react/jsx-sort-default-props` (deprecated) | `rules/react` | 60 of 60 | 0 |
| `react/jsx-space-before-closing` (deprecated) | `rules/reactlayout` | 40 of 40 | 0 |

The data of emoji-regex 9.2.2, language-tags 1.0.9 (with
language-subtag-registry 0.3.23) and aria-query's `roleElements` is
written to `jsxa11y/rule_data_gen.go` by
`generate/extract-jsx-a11y-rule-data.js`, which also checks that the
emoji-regex pattern the rule uses (without the `u` flag) and the pattern
of the package's ES2015 build, which the port compiles, agree on every
code point.

- [x] accessible-emoji: upstream tests the text with emoji-regex's global
      regular expression through safe-regex-test, so after a match the
      next test in the same file starts at the expression's `lastIndex`
      and misses an emoji before that position; the port tests each text
      from its start (`bug` differences)
- [x] anchor-ambiguous-text: upstream throws for an `aria-label`, or the
      `alt` of an `<img>`, whose literal value is truthy and not a string
      (`lib/util/getAccessibleChildText.js` calls `trim` on it); the port
      converts the value to a string
- [x] lang: upstream throws for a literal value that is not a string (a
      number, a boolean, an array, or `true` for an attribute without a
      value; language-tags' `Tag` constructor calls `trim` on it); the
      port reports the value as not a valid language tag. language-tags
      looks up the registry index as a JavaScript object, so the subtags
      `constructor` and `__proto__` (names of `Object.prototype` that are
      already lowercase) count as known and `en-constructor` is valid
      upstream; the port treats them as unknown (`bug` differences)
- [x] no-aria-hidden-on-focusable
- [x] no-onchange
- [x] prefer-tag-over-role: upstream throws for a truthy `role` value that
      is not a string (`getLastPropValue` calls `lastIndexOf` on a number,
      `true` or an object, and `substring` on an array with a `" "` item);
      the port leaves the value unchecked, as upstream does for other
      arrays, which no role equals
- [x] jsx-sort-default-props: the create function of sort-default-props
      (upstream's two rules differ only in metadata and in the deprecation
      notice the deprecated one logs once per process)
- [x] jsx-space-before-closing: the deprecation notice upstream logs once
      per process is not part of the results and is not reproduced
