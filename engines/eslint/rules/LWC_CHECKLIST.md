# LWC Configuration Rules Checklist

The 70 rules of the `lwc` rule mappings (catalog.json), in the order they
are ported. Test cases are recorded with
`generate/extract-plugin-rule-cases.js` from the installed packages of code
analyzer 5.16.0 with the LWC configuration's Babel options.

## @lwc/lwc 3.5.0 (`rules/lwc`, tests: the plugin's `test/lib/rules`)

- [x] newer-version-available
- [x] no-api-reassignments
- [x] no-async-operation
- [x] no-attributes-during-construction
- [x] no-deprecated
- [x] no-disallowed-lwc-imports
- [x] no-document-query
- [x] no-inner-html
- [x] no-leading-uppercase-api-name
- [x] no-template-children
- [x] no-unexpected-wire-adapter-usages (minimatch: `rules/minimatch`)
- [x] no-unknown-wire-adapters
- [x] prefer-custom-event
- [x] valid-api
- [x] valid-graphql-wire-adapter-callback-parameters
- [x] valid-track
- [x] valid-wire

## @salesforce/lightning 2.0.0 (`rules/lightning`, tests: the plugin's `test/lib/rules`)

- [x] valid-apex-method-invocation

## @lwc/lwc-platform 6.3.0 (`rules/lwcplatform`, tests: `testdata/cases/cases.js`, since the plugin's tests are not published)

- [x] no-aura
- [x] no-aura-libs
- [x] no-community-import
- [x] no-create-context-provider
- [x] no-deprecated-module-import
- [x] no-dynamic-import-identifier
- [x] no-inline-disable
- [x] no-interop
- [x] no-interop-create
- [x] no-interop-dispatch
- [x] no-interop-execute
- [x] no-interop-execute-controller-with-client-def
- [x] no-interop-execute-privileged
- [x] no-interop-execute-raw-response
- [x] no-interop-execute-with-callback
- [x] no-interop-get-event
- [x] no-interop-get-module
- [x] no-interop-is-external-definition
- [x] no-interop-load-definitions
- [x] no-interop-module-instrumentation
- [x] no-interop-module-storage
- [x] no-interop-register
- [x] no-interop-render
- [x] no-interop-sanitize
- [x] no-lds-aura-controller-method
- [x] no-process-env
- [x] no-restricted-namespaces
- [x] no-site-import
- [x] no-wire-service
- [x] valid-dynamic-import-hint

## eslint-plugin-import 2.32.0 (`rules/importplugin`, tests: the plugin's `tests/src/rules` on its fixtures, and `testdata/cases/extra-cases.js`)

- [x] default
- [x] export
- [x] named
- [x] namespace

## eslint-plugin-jest 29.16.0 (`rules/jest`, tests: the plugin's `src/rules/__tests__`, and `testdata/cases/extra-cases.js`)

- [x] expect-expect
- [x] no-alias-methods
- [x] no-commented-out-tests
- [x] no-conditional-expect
- [x] no-disabled-tests
- [x] no-done-callback
- [x] no-export
- [x] no-focused-tests
- [x] no-identical-title
- [x] no-interpolation-in-snapshots
- [x] no-jasmine-globals
- [x] no-mocks-import
- [x] no-standalone-expect
- [x] no-test-prefixes
- [x] valid-describe-callback
- [x] valid-expect
- [x] valid-expect-in-promise
- [x] valid-title

## Parity with sf

- [x] lwc-recipes: 128 of 128 violations equal
- [x] dreamhouse-lwc: 59 of 59
- [x] ebikes-lwc: 35 of 35
- [x] sfdc-ui-lookup-lwc: 3 of 3
- [x] A workspace of the recorded test cases: upstream stops on 20 files
      for upstream rule errors (documented in PORT_NOTES.md); on the
      other 1720 files, 1645 of 1652 equal, the 7 others are reports of
      imported modules that do not parse, whose parser messages differ

## Upstream rule errors

- [x] Throw sites classified; upstream bugs replaced by the rules'
      intended behavior, with documented differences in
      `<package>/testdata/differences.json`
