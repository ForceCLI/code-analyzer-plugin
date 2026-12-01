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

Not in the rule mappings (deprecated; a user configuration can turn it on):

- [x] no-dupe-class-members: 46 of 46 cases (32 of the plugin's tests,
      14 of `testdata/cases/extra-cases.js`), 3 of them documented upstream
      bugs (private names); 32 cases of the plugin's TypeScript tester
      are left out by the recorder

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

Not in the rule mappings (turned off by every configuration; a user
configuration can turn them on):

- [x] no-dynamic-import: 13 of 13 cases
- [x] no-dynamic-import-relative-path-string: 23 of 23 cases, 5 of them
      documented upstream errors (a Literal source that is not a string)
- [x] valid-offline-wire: 54 of 54 cases, 5 of them documented upstream
      errors (no options, an adapter that is not imported, a hole in an
      array) and 3 documented upstream bugs (the message of an earlier
      decorator)

## eslint-plugin-import 2.32.0 (`rules/importplugin`, tests: the plugin's `tests/src/rules` on its fixtures, and `testdata/cases/extra-cases.js`)

- [x] default
- [x] export
- [x] named
- [x] namespace
- [x] no-unresolved (not in the rule mappings; runs when a user
      configuration turns it on): 76 of 76 cases of the plugin's tests
      (65 left out: other parsers, and the webpack resolver, whose
      package code analyzer does not install), 23 of 23 extra cases.
      Ported: the module visitor (`esmodule`, `commonjs`, `amd`,
      `ignore`, compiled as `new RegExp` with V8's messages), type-only
      imports and exports, the node resolver with `import/resolver` and
      `import/resolve`, `import/core-modules`, the "Resolve error" report,
      and `caseSensitive`/`caseSensitiveStrict` with `CASE_SENSITIVE_FS`
      (on a case sensitive file system, such as Linux's, upstream and the
      port do not check case; the case-insensitive branch has unit tests).
      Not ported: resolvers other than the node resolver, which upstream
      loads as JavaScript modules (`eslint-import-resolver-<name>` or
      `<name>` from the linted file's folder or the plugin's, or a path
      from the package folder): the port reports `unable to load
      resolver` for them, as upstream does when none is installed;
      the order of an `import/resolver` object's keys, which the port
      reads sorted (upstream tries them in insertion order); the
      `import/cache` lifetime of upstream's resolution cache, which only
      matters when files change during a run. `CASE_SENSITIVE_FS` tests
      the port's executable path in place of eslint-module-utils' file

## eslint-plugin-jest 29.16.0 (`rules/jest`, tests: the plugin's `src/rules/__tests__`, and `testdata/cases/extra-cases.js`)

- [x] expect-expect
- [x] no-alias-methods
- [x] no-commented-out-tests
- [x] no-conditional-expect
- [x] no-deprecated-functions (code analyzer's configuration turns it
      off; runs when a user configuration turns it on): 574 of 574 cases
      of the plugin's tests (0 left out; the cases of the tests that mock
      `detectJestVersion` record the mocked version, which the Go test
      gives the rule), 18 of 18 extra cases, 1 of them a documented
      upstream bug (a template literal property: upstream's fix writes
      `jest[resetModules]`). Without `settings.jest.version` the rule
      reads the major version of `jest/package.json` as Node's
      `require.resolve` finds it from the plugin's folder, and throws
      `Unable to detect Jest version ...` when it finds none, which is
      the case in code analyzer's installation unless a global Node
      folder has jest; the port reproduces the error. The port searches
      the node_modules folders of its executable's folder and its
      ancestors, then NODE_PATH, `$HOME/.node_modules` and
      `$HOME/.node_libraries`; it does not search Node's
      `<prefix>/lib/node` and does not read the package's `exports`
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
