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
- [x] The Layer nodes of a Raw @layer prelude and the url, layer and
      Layer of a Raw @import prelude, found in the Raw text's tokens as
      CSSTree's parsers find them (`raw_prelude.go`)

## Rules

Cases: recorded from upstream's tests / written for the port.

- [x] no-duplicate-imports: 7 / 5; 2 upstream errors
- [x] no-empty-blocks: 8 / 1
- [x] no-important: 34 / 6; 1 upstream error, 1 upstream bug
- [x] no-invalid-at-rules: 15 / 11; 2 written cases skipped (Raw @media)
- [x] no-invalid-properties: 30 / 12
- [x] prefer-logical-properties: 13 / 5; 1 upstream error, 1 upstream
      bug, 2 written cases skipped (Raw @media and @container)
- [x] relative-font-units: 86 / 3
- [x] use-baseline: 49 / 7; 4 recorded cases and 1 written case skipped
      (media conditions), 2 upstream errors
- [x] use-layers: 28 / 13; 1 upstream error

## Tests and parity

- [x] 333 cases (270 recorded from upstream's tests, 63 written): 315 pass
      as recorded, 9 are upstream errors and bugs the port does not
      reproduce (`rules/css/testdata/differences.json`), 9 depend on the
      prelude nodes skyfire's csstree does not build
      (`rules/css/testdata/skipped.json`)
- [x] Corpus comparison (`TestRules_match_upstream_on_the_files_of_a_corpus`,
      run with `CSS_CORPUS_RESULTS`, recorded with
      `generate/record-css-corpus.js`): 1,673 CSS files of local
      repositories, 15,057 file and rule runs: identical except 3
      upstream errors and 1 run with media conditions; 300 files of
      declarations and at-rule preludes paired at random from that corpus
      (2,700 runs, 15,930 invalid value reports): identical except the
      runs where upstream throws for @import and 16 no-invalid-at-rules
      runs with one invalid @media prelude whose location differs; 200
      files of at-rule descriptors and var() references with random values
      (1,800 runs): identical
- [x] Engine test: a user configuration file that turns on css rules
      (`css_rules_test.go`)

## Not matched

skyfire's csstree gives the prelude of @media, @container and @layer, and
the prelude of @import when it has a media query list, as a Raw node, where
CSSTree builds MediaQueryList, MediaQuery, Condition, Feature,
FeatureRange, GeneralEnclosed, LayerList and Layer nodes. The port finds
the Layer nodes and the parts of @import the rules read in the Raw text.
It does not build media and container queries, so:

- use-baseline does not report media conditions (its selector
  `Atrule[name=media] > AtrulePrelude > MediaQueryList > MediaQuery >
  Condition` matches no node)
- prefer-logical-properties does not report the units of media and
  container queries, such as `@media (min-width: 50vw)`
- for an invalid @media or @container prelude for which CSSTree builds
  nodes, no-invalid-at-rules gives the location of the mismatched token
  of the Raw text, where upstream gives the location of the node CSSTree
  builds for it, and the message shows the prelude's text, where
  upstream shows the text CSSTree generates from its nodes (for example
  `(min-width:600px)` for `(min-width: 600px)`); whether a prelude is
  valid is the same, since the lexer matches tokens without white space
  and comments
