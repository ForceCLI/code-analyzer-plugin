# @eslint/css Rules Checklist

The 9 rules of @eslint/css 0.9.0 (`rules/css`), the plugin whose CSS
language code analyzer gives .css and .scss files (language "css/css" with
`{tolerant: true}`). No base configuration turns them on; a user's
configuration file can. Test cases are recorded with
`generate/extract-css-rule-cases.js` from the plugin's tests (eslint/css at
tag css-v0.9.0, tests/rules) and the cases of `rules/css/testdata/cases`,
with code analyzer's CSS language options. The tests' cases with the
`customSyntax` language option are not recorded, since code analyzer does
not accept `customSyntax` in a configuration (13 cases: 1 of no-important,
10 of no-invalid-at-rules, 2 of no-invalid-properties).

## Infrastructure

- [x] CSS tree, CSS language and directives: skyfire's `csstree` and
      `linter/languages.go`, as for the SLDS rules (SLDS_CHECKLIST.md); no
      linter change was needed
- [x] The prelude nodes of @media, @container, @layer, @nest and the
      media queries of @import (MediaQueryList, MediaQuery, Condition,
      Feature, FeatureRange, Ratio, GeneralEnclosed, LayerList, Layer),
      built by skyfire's csstree as CSSTree builds them; the token
      generator (`tokens.go`) covers FeatureRange and Ratio
- [x] CSSTree 3.6.9's tokenizer on UTF-16 code units (`tokenizer.go`)
- [x] CSSTree's value definition syntax parser and generator
      (`syntax.go`); all 1,209 syntaxes of the lexer's data parse, and
      their generated text equals CSSTree's
- [x] The match graph (`matchgraph.go`), including `&&` and `||` groups
      of more than 5 terms (MatchOnce), multipliers with commas and
      `<boolean-expr[ ]>`
- [x] The matcher (`match.go`): the then and else stacks, the stash of
      low priority types (`<custom-ident>`, `<length>` for 0), the IE hacks
      `\0` and `\9`, the iteration limit
- [x] The generic types (`generic.go`): token types, numbers, integers,
      percentages, dimensions with the unit groups and ranges, math
      functions, `<custom-ident>`, `<dashed-ident>`, `<hex-color>`,
      `<an-plus-b>`, `<urange>`, `<declaration-value>`, `<any-value>`
- [x] The lexer (`lexer.go`): the tokens of a value given as a node
      (CSSTree's generator in safe mode, each token with the node that
      emits it) or as text, matchProperty, matchAtrulePrelude,
      matchAtruleDescriptor, vendor and hack prefixes of names, the
      CSS-wide keywords, the location, text and offset of a mismatch
- [x] The lexer's data: the syntaxes of @eslint/css-tree 3.6.9's data.js
      (mdn-data 2.23.0 with CSSTree's patch), written to `lexer_data.json`
      by `generate/extract-css-data.js`
- [x] use-baseline's data (from web-features, in the plugin's dist file),
      written to `baseline_data.json` by `generate/extract-css-data.js`

## Rules

Cases: recorded from upstream's tests / written for the port.

- [x] no-duplicate-imports: 7 / 6; 3 upstream errors
- [x] no-empty-blocks: 8 / 1
- [x] no-important: 34 / 6; 1 upstream error, 1 upstream bug
- [x] no-invalid-at-rules: 15 / 19
- [x] no-invalid-properties: 30 / 12
- [x] prefer-logical-properties: 13 / 10; 1 upstream error, 1 upstream
      bug
- [x] relative-font-units: 86 / 3
- [x] use-baseline: 49 / 12; 2 upstream errors
- [x] use-layers: 28 / 16; 2 upstream errors

## Tests and parity

- [x] 355 cases (270 recorded from upstream's tests, 85 written): 344 pass
      as recorded, 11 are upstream errors and bugs the port does not
      reproduce (`rules/css/testdata/differences.json`)
- [x] Corpus comparison (`TestRules_match_upstream_on_the_files_of_a_corpus`,
      run with `CSS_CORPUS_RESULTS`, recorded with
      `generate/record-css-corpus.js`): 1,673 CSS files of local
      repositories, 15,057 file and rule runs: identical except 3 runs
      where upstream throws; 300 files of declarations and at-rule
      preludes paired at random from that corpus (2,700 runs): identical
      except the 516 runs where upstream throws for @import; 200 files of
      at-rule descriptors and var() references with random values (1,800
      runs): identical
- [x] Engine test: a user configuration file that turns on css rules
      (`css_rules_test.go`)
