# SLDS Configuration Rules Checklist

The 14 rules of the `slds-html` and `slds-css` rule mappings (catalog.json)
from @salesforce-ux/eslint-plugin-slds 1.2.1 (`rules/slds`). Test cases are
recorded with `generate/extract-slds-rule-cases.js` from the plugin's tests
(salesforce-ux/slds-linter at tag 1.2.1) and the cases of
`rules/slds/testdata/cases`, with code analyzer's SLDS language options.

## Infrastructure

- [x] CSS tree: skyfire's `csstree` (@eslint/css 0.9.0, CSSTree 3.6.9)
- [x] HTML tree: skyfire's `eshtml` (@html-eslint/parser 0.34.0,
      es-html-parser 1.0.0-alpha.8)
- [x] Linter: the CSS language (`columnStart` 1, `getText` and `getRange`
      by location offsets, parents and ancestors, comments, CSS directive
      labels) and HTML in the JavaScript language (tokens, CommentContent
      comments, parents from the visitor keys) (`linter/languages.go`)
- [x] esquery on csstree and eshtml nodes (`linter/esquery`: a Node
      interface with properties and lists from the options)
- [x] `run.go`: file kinds for the `css` and `html` extensions
- [x] @salesforce-ux/sds-metadata 1.2.1 files, with JavaScript key order
      for the entries the rules iterate (`rules/slds/metadata.go`)
- [x] chroma-js 3.2.0: `valid`, `hex`, Lab, `deltaE`, named colors
      (`rules/slds/chroma.go`), compared with the installed chroma-js
- [x] The plugin's `build/utils` (`rules/slds/values.go`, `html.go`)

## HTML rules

- [x] enforce-bem-usage
- [x] modal-close-button-issue
- [x] no-deprecated-classes-slds2 (HTML and CSS visitors)

## CSS rules

- [x] enforce-component-hook-naming-convention
- [x] enforce-sds-to-slds-hooks
- [x] lwc-token-to-slds-hook
- [x] no-hardcoded-values-slds2 (color, density, font and box-shadow
      handlers)
- [x] no-slds-class-overrides
- [x] no-slds-namespace-for-custom-hooks
- [x] no-slds-private-var
- [x] no-slds-var-without-fallback
- [x] no-sldshook-fallback-for-lwctoken
- [x] no-unsupported-hooks-slds2
- [x] reduce-annotations

## Tests and parity

- [x] 305 recorded cases of the plugin's tests and 19 cases written for
      the port: 309 pass as recorded, 15 are upstream bugs the port does
      not reproduce (`rules/slds/testdata/differences.json`)
- [x] Engine tests: the defaults case and the HTML-only case of
      `engine.test.ts`, the typical workflow of `end-to-end.test.ts`
- [x] Parity with code analyzer 5.16.0 on lwc-recipes, dreamhouse-lwc,
      ebikes-lwc, design-system-react, NebulaLogger,
      Nonprofit-Success-Pack, sldsx and aura (PORT_NOTES.md, SLDS
      Configuration Rules)
