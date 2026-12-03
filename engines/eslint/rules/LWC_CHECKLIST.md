# LWC Configuration Rules Checklist

The 70 rules of the `lwc` rule mappings (catalog.json), in the order they
are ported. Test cases are recorded with
`generate/extract-plugin-rule-cases.js` from the installed packages of code
analyzer 5.16.0 with the LWC configuration's Babel options; code analyzer
5.17.0 installs the same versions of these plugins.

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

Not in the rule mappings and not deprecated (upstream describes and runs
them when a user configuration turns them on). Case counts are the
plugin's tests plus the cases of `testdata/cases/extra-cases.js`; all
pass. The cases of the plugin's TypeScript tester (`testTypeScript`) are
left out by the recorder, as for no-dupe-class-members.

- [x] consistent-component-name: 27 of 27 cases (8 + 19), 2 documented
      differences: an upstream error (a default import before
      LightningElement in an import of lwc: `isComponent` reads
      `imported.name` of the default specifier) and an upstream bug (an
      anonymous decorated default export class: the fix inserts the name
      after the first token of the class, the `@` of the decorator, in
      place of after the `class` keyword); 8 TypeScript cases left out.
      The expected name follows Node's posix `path.basename(p,
      path.extname(p))` and JavaScript's full upper case mapping of the
      first UTF-16 code unit (unit test for file names that ESLint's
      configuration does not match, such as names without an extension)
- [x] no-async-await: 10 of 10 cases (8 + 2); 8 TypeScript cases left out
- [x] no-for-of: 4 of 4 cases (3 + 1); 6 TypeScript cases left out
- [x] no-leaky-event-listeners: 132 of 132 cases (114 + 18); 114
      TypeScript cases left out
- [x] no-rest-parameter: 5 of 5 cases (3 + 2); 6 TypeScript cases left out
- [x] ssr-no-disallowed-lwc-imports: 11 of 11 cases (6 + 5); 6
      TypeScript cases left out
- [x] ssr-no-form-factor: 4 of 4 cases (2 + 2); 4 TypeScript cases left
      out
- [x] ssr-no-host-mutation-in-connected-callback: 15 of 15 cases (5 +
      10), 1 documented upstream error (see the SSR analysis below); 9
      TypeScript cases left out. Its MethodDefinition listener replaces
      the one of `reachableDuringSSRPartial` in upstream's object spread,
      so the rule never is inside a reachable method and checks the
      connectedCallback methods of classes in module scope or inside
      reachable functions; the port keeps this
- [x] ssr-no-node-env: 19 of 19 cases (11 + 8), 2 documented upstream
      errors; 11 TypeScript cases left out
- [x] ssr-no-restricted-browser-globals: 81 of 81 cases (61 + 20), 4
      documented upstream errors (2 of the SSR analysis; 2 of an option
      object without `restricted-globals`, for which upstream calls
      `Object.entries(undefined)`; the port reads it as no restricted
      globals); 61 TypeScript cases left out. The default names are the
      keys of `globals.browser` without `globalThis` and the keys of
      `globals.nodeBuiltin`, from the globals 15.14.0 package the plugin
      loads (`lwc/ssr_globals_gen.go`, written by
      `generate/extract-lwc-ssr-globals.js`). Upstream's ExpressionStatement
      listener never reports (it looks up the reference of the statement
      node) and is not ported
- [x] ssr-no-static-imports-of-user-specific-scoped-modules: 4 of 4 cases
      (2 + 2); 4 TypeScript cases left out
- [x] ssr-no-unsupported-node-api: 10 of 10 cases (6 + 4); 10 TypeScript
      cases left out
- [x] ssr-no-unsupported-properties: 38 of 38 cases (33 + 5), 1
      documented upstream error; 33 TypeScript cases left out

The SSR analysis (`analyze-component.js`, `lwc/ssr.go`) records, for each
method of the component class, the methods it calls on `this`. For a
method whose `key.name` is not the name of a method with an identifier key
(a string literal key, or a private method that no public method shares a
name with) that calls a method on `this`, upstream finds no list to push
to and throws `Cannot read properties of undefined (reading 'push')`; the
port does not record the calls of such a method.

## @salesforce/lightning 2.0.0 (`rules/lightning`, tests: the plugin's `test/lib/rules`)

- [x] valid-apex-method-invocation

Not in the rule mappings (a user configuration can turn them on). Case
counts are the plugin's tests plus the cases of
`testdata/cases/extra-cases.js`; all pass, with no upstream errors.

- [x] no-aura-localization-service: 13 of 13 cases (10 + 3)
- [x] no-moment: 11 of 11 cases (9 + 2)
- [x] prefer-i18n-service: 17 of 17 cases (14 + 3)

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

## eslint-plugin-import 2.32.0 (`rules/importplugin`, tests: the plugin's `tests/src/rules` on its fixtures, and `testdata/cases/extra-cases*.js`)

- [x] default
- [x] export
- [x] named
- [x] namespace

The other rules are not in the rule mappings; they run when a user
configuration turns them on. Code analyzer's Babel configuration does not
parse TypeScript or Flow syntax, so the plugin's cases for other parsers
are left out.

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
- [x] order: 161 of 161 cases of the plugin's tests (156 left out:
      other parsers), 56 of 56 extra cases, 3 of them documented upstream
      bugs (a named require pattern with a rest element, for which
      upstream throws; canReorderItems sorts statement indexes as strings
      and offers fixes across other statements; a pathGroups rank of -1,
      which upstream takes for no rank). Ported: groups, pathGroups
      (minimatch 3 with nocomment, nonegate, flipNegate, dot and
      matchBase), pathGroupsExcludedImportTypes, distinctGroup,
      newlines-between, consolidateIslands, alphabetize (with V8's
      Array#sort order for its inconsistent path comparison), named,
      warnOnUnassignedImports, and the fixes. Not ported: the minimatch
      options nocase, nobrace, noglobstar, noext and partial of
      patternOptions, which the port ignores. The TypeScript and Flow
      branches (type imports, sortTypesGroup, newlines-between-types,
      import = require) are ported without cases, since Babel does not
      parse them with code analyzer's options.
- [x] newline-after-import: 79 of 79 cases (17 left out: other
      parsers), 23 of 23 extra cases (5 of them the plugin's cases for
      another parser that Babel parses).
- [x] first: 11 of 11 cases (3 left out: other parsers), 11 of 11 extra
      cases.
- [x] imports-first (deprecated name of first): no tests of its own;
      first's 11 extra cases, 11 of 11.
- [x] no-cycle: 84 of 84 cases (56 left out: other parsers, the webpack
      resolver, `maxDepth: Infinity`, which JSON does not keep, and the
      file name `<text>`), 24 of 24 extra cases, 2 of them documented
      upstream bugs (side effect imports, which upstream never checks
      because `[].every` is true; a linted file that is not on disk, for
      which upstream throws). Ported: the module visitor options,
      maxDepth, ignoreExternal, allowUnsafeDynamicCyclicDependency,
      disableScc, src/scc.js (Tarjan's algorithm with its component
      cache, which, as upstream's, is never cleared), and
      ExportMap#imports with dynamic imports and type-only declarations.
- [x] no-deprecated: 51 of 51 cases (3 left out: other parsers), 18 of
      18 extra cases. Doc comments are read with a port of doctrine
      2.1.0's parse with unwrap and of its type parser (a tag that does
      not parse ends the tags), TomDoc and import/docstyle. Not ported:
      doctrine's ranges, line numbers, the sloppy, strict, recoverable
      and tags options, and the values of types.
- [x] no-named-as-default: 35 of 35 cases (12 left out: other parsers),
      10 of 10 extra cases, 2 of them documented upstream bugs (two
      re-exports of one module compared by a property ExportMap does not
      have; a named re-export from a CommonJS module, for which upstream
      throws).
- [x] no-named-as-default-member: 28 of 28 cases (1 left out: another
      parser), 9 of 9 extra cases, 2 of them a documented upstream bug
      (computed properties read as named properties).
- [x] no-self-import: 23 of 23 cases (1 left out: the file name
      `<text>`, which has a unit test), 8 of 8 extra cases.
- [x] no-unused-modules: 106 of 106 cases (43 left out: other parsers,
      import/parsers settings, the file name `<text>`), 1 of them a
      documented upstream bug (a file without a package.json above it,
      for which fileIsInPkg throws); 21 of 21 extra cases, 1 of them a
      documented upstream bug (array patterns with a hole or nested
      patterns). Ported: the module state across files, export * /
      namespace / dynamic import usage, ignoreExports, missingExports,
      ignoreUnusedTypeExports, package entries, and ESLint 9.39.5's
      legacy FileEnumerator with @eslint/eslintrc's cascade (JSON and
      YAML ignorePatterns, root, .eslintignore, default and dotfile
      ignores with a port of the ignore package, the "requires an
      .eslintrc file" error under flat config). Not ported: running
      .eslintrc.js/.cjs files (counted as configurations without root or
      ignorePatterns); extends, parsers and plugins of eslintrc files;
      configuration validation; parse errors of configuration files carry
      Go's JSON/YAML messages. The files that the upstream test's before
      hooks create are fixtures for the whole recording. The engine lints
      files concurrently, so the results depend on the order of linting,
      as upstream's depend on the order it lints files in.
- [x] prefer-default-export: 36 of 36 cases (11 left out: other
      parsers), 9 of 9 extra cases.
- [x] no-import-module-exports: 14 of 14 cases, 8 of 8 extra cases.
- [x] group-exports: 0 cases (39 left out: Flow parser), 13 of 13 extra
      cases.
- [x] exports-last: 13 of 13 cases, 5 of 5 extra cases.
- [x] unambiguous: 11 of 11 cases (1 left out: another parser), 6 of 6
      extra cases. Code analyzer's Babel configuration sets
      parserOptions.sourceType to undefined, so the rule does nothing for
      Babel files, as upstream does in code analyzer; the extra cases with
      `espree: true` (ESLint's default parser, sourceType "module") cover
      its reports.
- [x] consistent-type-specifier-style: 0 cases of the plugin's tests
      (82 left out: TypeScript parsers), 5 of 5 extra cases. Babel with
      code analyzer's options does not parse `import type` or inline
      `type` specifiers and leaves `importKind` undefined, so the rule
      reports nothing for JavaScript; its branches for importKind
      (prefer-inline, prefer-top-level and their fixes) are ported
      without recorded cases.
- [x] dynamic-import-chunkname: 33 of 33 cases (138 left out: other
      parsers), 28 of 28 extra cases, 1 of them a documented upstream bug
      (an import function called without arguments, for which upstream
      throws). Upstream checks a webpack comment by running
      `(function() {return {<comment>}})()` with Node's
      `vm.runInNewContext`; the port parses that code with the port's
      parser and reports the error webpack comments give, a read of a
      name that neither the new context (Node.js 25.2.1's globals) nor
      the code declares. It does not run the code: other errors of
      evaluation (a call of a value that is not a function, a property of
      undefined) are not found, and both branches of conditional and
      logical expressions count as evaluated.
- [x] enforce-node-protocol-usage: 51 of 51 cases (1 left out: another
      parser), 12 of 12 extra cases. `import/node-version` uses
      is-core-module 2.16.2's version ranges
      (`core_module_ranges_gen.go`).
- [x] extensions: 55 of 55 cases (16 left out: other parsers and the
      typescript resolver), 14 of 14 extra cases.
- [x] max-dependencies: 8 of 8 cases (5 left out: other parsers), 6 of 6
      extra cases.
- [x] no-absolute-path: 35 of 35 cases, 6 of 6 extra cases.
- [x] no-amd: 15 of 15 cases, 5 of 5 extra cases.
- [x] no-anonymous-default-export: 48 of 48 cases (1 left out: another
      parser), 18 of 18 extra cases.
- [x] no-commonjs: 45 of 45 cases, 17 of 17 extra cases.
- [x] no-default-export: 24 of 24 cases (5 left out: other parsers), 8
      of 8 extra cases. Code analyzer's Babel configuration sets
      `parserOptions.sourceType` to undefined, so the rule's check for
      sourceType "module" fails and it reports nothing, as upstream does
      in code analyzer; the extra cases with `espree: true` run with
      ESLint's default parser and sourceType "module".
- [x] no-duplicates: 43 of 43 cases (53 left out: other parsers), 16 of
      16 extra cases. The TypeScript version check of `prefer-inline`
      passes, since code analyzer installs TypeScript 5.9.3.
- [x] no-dynamic-require: 18 of 18 cases (28 left out: other parsers),
      9 of 9 extra cases.
- [x] no-empty-named-blocks: 12 of 12 cases (17 left out: other
      parsers), 6 of 6 extra cases, 1 of them a documented upstream bug
      (the second suggestion takes the first `import` and `from` tokens
      of the file).
- [x] no-extraneous-dependencies: 109 of 109 cases (18 left out: other
      parsers), 7 of 7 extra cases, 2 of them a documented upstream bug
      (the bundledDependencies arrays of several packageDir folders are
      merged by index). The JSON.parse error messages are V8's
      (`v8json.go`, a copy of `engines/uibundle/internal/jsjson`).
      Upstream also treats a package named like a property of
      `Object.prototype` (`constructor`) as declared; the port checks the
      package.json's own keys. Upstream keeps the package.json files it
      read for the whole run (its `Program:exit` that clears them is on
      the module object, where ESLint does not call it); the port reads
      them for each file, which differs only when they change during a
      run.
- [x] no-internal-modules: 44 of 44 cases (2 left out: other parsers),
      11 of 11 extra cases, 2 of them documented upstream errors (a
      comment pattern, for which `minimatch.makeRe` gives false and
      upstream throws). The patterns are compiled with a port of
      minimatch 3.1.5's `makeRe` with brace-expansion 1.1.16
      (`minimatch3.go`), whose regular expressions differ from
      `minimatch()`: a `*` segment matches an empty name before a slash,
      and `a/**/**` does not match `a/b`.
- [x] no-mutable-exports: 28 of 28 cases (2 left out: other parsers), 7
      of 7 extra cases.
- [x] no-named-default: 22 of 22 cases (3 left out: other parsers), 2
      of 2 extra cases.
- [x] no-named-export: 21 of 21 cases (5 left out: other parsers), 9 of
      9 extra cases. As for no-default-export, the rule reports nothing
      with code analyzer's Babel configuration; the extra cases with
      `espree: true` cover its reports.
- [x] no-namespace: 11 of 11 cases, 11 of 11 extra cases, 2 of them
      documented upstream bugs (a computed member with an identifier,
      `ns[key]`, which upstream's fix turns into an import of `key`; a
      member named `constructor`, for which upstream throws).
- [x] no-nodejs-modules: 34 of 34 cases, 8 of 8 extra cases.
- [x] no-relative-packages: 11 of 11 cases, 6 of 6 extra cases.
- [x] no-relative-parent-imports: 0 cases (18 left out: babel-eslint),
      21 of 21 extra cases, 18 of them the plugin's cases, which Babel
      parses.
- [x] no-restricted-paths: 40 of 40 cases (19 left out: other parsers),
      9 of 9 extra cases. `is-glob` 4.0.3 (with is-extglob 2.1.1) is
      ported.
- [x] no-unassigned-import: 32 of 32 cases, 9 of 9 extra cases.
- [x] no-useless-path-segments: 94 of 94 cases (12 left out: other
      parsers), 9 of 9 extra cases.
- [x] no-webpack-loader-syntax: 19 of 19 cases, 3 of 3 extra cases.

## eslint-plugin-jest 29.16.0 (`rules/jest`, tests: the plugin's `src/rules/__tests__`, and `testdata/cases/extra-cases*.js`)

Code analyzer 5.17.0 installs eslint-plugin-jest 29.17.2 in the eslint
engine's own `node_modules`, but the engine takes the jest plugin from
@salesforce/eslint-config-lwc's configurations, and that package resolves
the 29.16.0 at the top of `node_modules`; nothing loads 29.17.2. The port
therefore stays at 29.16.0.

All 71 rules of the plugin are ported. The cases of the plugin's tests
with @typescript-eslint/parser are recorded in `testdata/typescript`;
those of the rules that require type information (no-error-equal,
no-unnecessary-assertion, unbound-method, valid-expect-with-promise)
name the project of `testdata/typed/fixtures`, a copy of the tests'
fixtures folder, and run with its program. Each of these four rules
throws typescript-eslint's "requires type information" error on a
JavaScript file that @babel/eslint-parser parses, as upstream does (an
extra case of each). "Cases" below are the recorded cases of the
plugin's tests parsed with code analyzer's Babel options; all pass
unless noted.

- [x] consistent-test-it: 83 of 83 cases, 4 of 4 extra (the rule reads
      `context.options` without its defaults)
- [x] expect-expect
- [x] max-expects: 36 of 36 cases, 3 of 3 extra
- [x] max-nested-describe: 13 of 13 cases
- [x] no-alias-methods
- [x] no-commented-out-tests
- [x] no-conditional-expect
- [x] no-conditional-in-test: 102 of 102 cases, 3 of 3 extra (its file is
      `no_conditional_in_test_rule.go`: Go compiles a file whose name ends
      in `_test.go` only into tests)
- [x] no-confusing-set-timeout: 19 of 19 cases, 2 of 2 extra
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
- [x] no-duplicate-hooks: 25 of 25 cases, 2 of 2 extra
- [x] no-error-equal: 28 of 28 TypeScript cases (type information),
      1 of 1 extra and 2 of 2 extra TypeScript cases
- [x] no-export: 1 of 1 TypeScript case
- [x] no-focused-tests
- [x] no-hooks: 12 of 12 cases, 3 of 3 extra
- [x] no-identical-title
- [x] no-interpolation-in-snapshots
- [x] no-jasmine-globals
- [x] no-large-snapshots: 23 of 23 cases, 9 of 9 extra. The recording
      writes the regular expression of an `allowedSnapshots` option as `{}`,
      so `matchers2_test.go` runs the cases with the expression restored;
      the generic test skips the rule
- [x] no-mocks-import
- [x] no-restricted-jest-methods: 11 of 11 cases, 3 of 3 extra (names of
      Object.prototype properties are reported, as upstream's `in` check
      on a plain object does)
- [x] no-restricted-matchers: 35 of 35 cases, 3 of 3 extra. The port checks
      the restrictions in sorted order of their keys, upstream in the
      order of the configuration; the first match differs only when two
      restrictions match one chain
- [x] no-standalone-expect
- [x] no-test-prefixes
- [x] no-test-return-statement: 16 of 16 cases, 3 of 3 extra
- [x] no-unnecessary-assertion: 134 of 134 TypeScript cases (type
      information), 1 of 1 extra and 4 of 4 extra TypeScript cases
- [x] no-unneeded-async-expect-function: 19 of 19 cases, 5 of 5 extra
- [x] no-untyped-mock-factory: 18 of 18 TypeScript cases
- [x] padding-around-after-all-blocks: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-after-each-blocks: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-all: 7 of 7 cases, 23 of 23 extra
- [x] padding-around-before-all-blocks: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-before-each-blocks: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-describe-blocks: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-expect-groups: 3 of 3 cases, 23 of 23 extra
- [x] padding-around-test-blocks: 3 of 3 cases, 23 of 23 extra
- [x] prefer-called-with: 16 of 16 cases, 4 of 4 extra
- [x] prefer-comparison-matcher: 793 of 793 cases, 8 of 8 extra, 1 of them a
      documented upstream error (`expect()` without an argument: upstream
      reads `.type` of the missing argument and throws)
- [x] prefer-each: 18 of 18 cases, 3 of 3 extra
- [x] prefer-ending-with-an-expect: 60 of 60 cases, 5 of 5 extra
- [x] prefer-equality-matcher: 33 of 33 cases, 5 of 5 extra, 1 of them a
      documented upstream error (`expect()` without an argument)
- [x] prefer-expect-assertions: 139 of 139 cases, 8 of 8 extra, 1 of them a
      documented upstream error (a test nested in a test: the nested test's
      exit ends the outer test for the rule, its expression depth stays at
      1, and upstream throws "Could not find BlockStatement" for
      `expect.hasAssertions()` in the next test's arguments)
- [x] prefer-expect-resolves: 7 of 7 cases, 3 of 3 extra, 2 of them documented
      upstream bugs (`expect()` without an argument throws; the fix for
      `expect(await (a))` leaves the closing parenthesis behind)
- [x] prefer-hooks-in-order: 38 of 38 cases, 2 of 2 extra
- [x] prefer-hooks-on-top: 9 of 9 cases, 2 of 2 extra
- [x] prefer-importing-jest-globals: 37 of 37 cases, 2 of 2 TypeScript cases,
      5 of 5 extra
- [x] prefer-jest-mocked: 33 of 33 TypeScript cases
- [x] prefer-lowercase-title: 103 of 103 cases, 13 of 13 extra, 2 of them
      documented upstream bugs (the fix writes the cooked value of a string
      literal between its quotes, which turns escape sequences into the
      characters they stand for)
- [x] prefer-mock-promise-shorthand: 56 of 56 cases, 3 of 3 extra
- [x] prefer-mock-return-shorthand: 140 of 140 cases, 7 of 7 extra
- [x] prefer-snapshot-hint: 62 of 62 cases
- [x] prefer-spy-on: 19 of 19 cases, 2 of 2 extra
- [x] prefer-strict-equal: 6 of 6 cases, 3 of 3 extra
- [x] prefer-to-be: 101 of 101 cases, 8 of 8 TypeScript cases, 15 of 15
      extra, 3 of them documented upstream bugs (the fix that removes `not`
      starts one character before the property, which leaves part of a
      computed or spaced access behind)
- [x] prefer-to-contain: 57 of 57 cases, 3 of 3 TypeScript cases, 9 of 9
      extra, 2 of them documented upstream bugs (the same fix range for
      `.includes(...)`)
- [x] prefer-to-have-been-called: 18 of 18 cases, 1 of 1 TypeScript case, 3 of 3
      extra, 1 of them a documented upstream error
      (`toHaveBeenCalledTimes()` without an argument)
- [x] prefer-to-have-been-called-times: 20 of 20 cases, 3 of 3 extra, 1 of them a
      documented upstream error (`expect()` without an argument)
- [x] prefer-to-have-length: 20 of 20 cases, 9 of 9 extra, 3 of them
      documented upstream differences (`expect()` without an argument
      throws; the fix range for `.length` as for prefer-to-be)
- [x] prefer-todo: 21 of 21 cases, 6 of 6 extra
- [x] require-hook: 28 of 28 cases, 2 of 2 TypeScript cases, 5 of 5 extra
- [x] require-to-throw-message: 19 of 19 cases, 2 of 2 extra
- [x] require-top-level-describe: 34 of 34 cases, 3 of 3 extra
- [x] unbound-method: runs the port of @typescript-eslint/unbound-method
      with jest's exceptions for `jest.mocked` and expect calls: 274 of 274
      TypeScript cases (type information), 1 of 1 extra and 2 of 2 extra
      TypeScript cases
- [x] valid-describe-callback
- [x] valid-expect
- [x] valid-expect-in-promise
- [x] valid-expect-with-promise: 34 of 34 TypeScript cases (type information),
      1 of 1 extra and 4 of 4 extra TypeScript cases
- [x] valid-mock-module-path: 47 of 47 cases, 25 of 25 extra. A bare module
      name is resolved as Node 25.2.1's `require.resolve` resolves it from
      the plugin's folder (built-in modules, node_modules folders, package
      `exports`); not reproduced: Node's `<prefix>/lib/node` folder, an
      unparsable package.json (treated as missing), percent-encoded
      `exports` targets, and `#` specifiers of package `imports`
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
