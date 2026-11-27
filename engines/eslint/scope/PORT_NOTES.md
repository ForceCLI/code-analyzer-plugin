# Scope Analysis Port Notes

Package `scope` ports the scope analysis that ESLint 9.39.5 gives rules in
the upstream code analyzer (eslint engine 0.47.0, code analyzer 5.16.0).
The input is a tree from skyfire's `estree` package.

## Which Analysis Upstream Runs

The scope manager comes from the parser that the engine's base
configuration (`base-config.ts`) selects:

| Files | Parser | Scope manager | Go entry point |
|---|---|---|---|
| `.js`, and `.jsx`, `.mjs`, `.cjs` while the LWC base configuration is on (the default) | `@babel/eslint-parser` 7.29.7 | eslint-scope 5.1.1 (through `@nicolo-ribaudo/eslint-scope-5-internals`) with the `Referencer` subclass in `analyze-scope.cjs` | `Analyze(program, BabelOptions(sourceType, false))` |
| `.jsx`, `.mjs`, `.cjs` when the LWC base configuration is off; other parsers that return no scope manager | espree 10.4.0 | eslint-scope 8.4.0 (ESLint's `analyzeScope`) | `Analyze(program, ESLintOptions(2026, sourceType, globalReturn, impliedStrict))` |
| `.ts`, `.tsx` | `@typescript-eslint/parser` 8.68.0 | `@typescript-eslint/scope-manager` 8.68.0 | `AnalyzeTS(program, TSOptions{...})` |

Differences of the Babel analysis from eslint-scope 8.4.0, all ported:

- A class field initializer gets a scope of type `function` (a base
  `Scope`, so it has no `arguments` variable), not
  `class-field-initializer`; a static block gets no scope, and its
  statements are in the class scope.
- The superclass is visited in the enclosing scope, before the class
  scope is created.
- Decorators of classes, methods and fields are visited (before the class
  or member).
- The name of a catch clause definition is the whole parameter pattern.
- Strict mode comes from leading string literal statements (`raw` is
  `"use strict"` or `'use strict'`), not from the `directive` property.
- JSX identifiers never create references (eslint-scope 8.4.0 creates
  them only with its `jsx` option, which ESLint does not set).
- The child visitor keys are Babel's (`babelChildVisitorKeys`).
- Babel's handling of Flow and TypeScript type annotations
  (`type-parameters` scopes, `InterfaceDeclaration`, `TypeAlias`,
  `Declare*`, `TypeCastExpression`) is not ported: the engine's Babel
  configuration enables neither, so the trees have no such nodes.

The Babel analysis uses `sourceType` "module" for every JavaScript file
(the engine sets `parserOptions.sourceType` to undefined and
`@babel/eslint-parser` defaults it to "module"), but ESLint's
`languageOptions.sourceType` stays "commonjs" for `.cjs`, so
`ConfigGlobals` adds the CommonJS globals for `.cjs`.

## ESLint Side

`eslint.go` ports the parts of `SourceCode` that use the analysis:
`AddDeclaredGlobals` (with the configured globals and the `/* global */`
comments as plain data; the linter parses the comments),
`MarkExportedVariables`, `ScopeManager.GetScope`,
`ScopeManager.MarkVariableAsUsed`, `ScopeManager.IsGlobalReference`,
`NormalizeConfigGlobal`, and `ConfigGlobals`, which merges the globals of
`conf/globals.js` for an ECMAScript version, the CommonJS globals and
`languageOptions.globals` as `applyLanguageOptions` does.

`globals_gen.go` holds the global lists: ESLint's `conf/globals.js`, the
first configuration of `base-config.ts` (`EngineBaseConfigGlobals`), and
the configurations of `@salesforce/eslint-config-lwc` that declare globals
(`LWCConfigGlobals`, `JestConfigGlobals`, `LightningConfigGlobals`). For a
`.js` file with the default configuration, `languageOptions.globals` is
`MergeGlobals(EngineBaseConfigGlobals, LWCConfigGlobals, JestConfigGlobals,
LightningConfigGlobals)`; for `.jsx` the Jest and Lightning lists do not
apply; for TypeScript and espree-parsed files only
`EngineBaseConfigGlobals` applies.

For a TypeScript analysis, ESLint does not filter
`implicit.leftToBeResolved` (it looks for `implicit.left`), and
`AddDeclaredGlobals` leaves `Implicit.Left` unchanged in that case.

## Model

`Scope`, `Variable`, `Reference` and `Definition` mirror eslint-scope's
classes; the TypeScript scope manager uses the same types. Lists keep the
JavaScript order; `Scope.Set` and `Scope.Taints` are maps beside the
ordered `Variables`. Fields that JavaScript leaves undefined: `Definition.Index`
is -1 where eslint-scope sets null; `Variable.Writeable` is a `*bool`
(rules compare it with `=== false` and `=== true`);
`Variable.EslintImplicitGlobalSetting` is "" when undefined.
TypeScript variables have `Stack` false (the property does not exist
there). `Variable.IsTypeVariable` and `IsValueVariable` are false for
eslint-scope variables and for globals that ESLint creates, which lack the
properties.

Where eslint-scope throws (an import declaration in a script), `Analyze`
returns an error. typescript-eslint's `assert` throws only for null and
undefined, so its assertions on booleans never fail; `AnalyzeTS` keeps
that (an import in a script defines its bindings in the global scope).

The `fallback` option is not ported: node types without visitor keys are
visited with skyfire's `EachChild`, as ESLint's `evk.getKeys` fallback
would.

## Tests and Parity

- `TestESLintScopeTests`: every `analyze` call of eslint-scope 8.4.0's
  tests (`packages/eslint-scope/tests` at tag `eslint-scope-v8.4.0` of
  eslint/js, all files but `typescript.js`), recorded with the source,
  parse options, scope options and the whole analysis by
  `internal/upstream/capture-eslint-scope-tests.mjs`. 895 cases compare
  every scope, variable, definition and reference; 8 are skipped (6 trees
  that the tests change after parsing, 1 tree built by hand, and 1
  analysis that a test expects to throw for a changed tree).
- `TestTSScopeManagerFixtures`: the 293 fixtures of
  `@typescript-eslint/scope-manager` 8.68.0 (`packages/scope-manager/tests/fixtures`),
  plus the `global-resolution` fixtures with four `lib` lists, analyzed by
  `@typescript-eslint/parser` (`internal/upstream/capture-ts-fixtures.js`);
  333 cases.
- `TestUpstreamParity_samples`: the files in `testdata/samples` and
  `testdata/samples_ts`, linted by ESLint with the engine's base
  configuration (`internal/upstream/dump-scope.js`), compared after
  `AddDeclaredGlobals` and `MarkExportedVariables`, including `getScope`
  for every node and `getDeclaredVariables`.
- `TestUpstreamParity_corpus`: the same comparison for a dump that
  `SCOPE_PARITY_DUMP` names.

The comparison ignores the end of the Program range (Babel ends it at the
end of the text, espree and skyfire at the last token).

Regenerate the tables and test data with the node_modules folder of
`@salesforce/plugin-code-analyzer` 5.16.0 in `ESLINT_ENGINE_NODE_MODULES`;
the commands are in the comments of the scripts and tests.

## Ported Sources and Licenses

| Source | Version | License | Ported to |
|---|---|---|---|
| eslint-scope `lib/*` | 8.4.0 and 5.1.1 | BSD-2-Clause | `scope.go`, `scope_manager.go`, `referencer.go`, `pattern_visitor.go`, `reference.go`, `variable.go` |
| esrecurse | 4.3.0 | BSD-2-Clause | `keyVisitor` in `referencer.go` |
| estraverse visitor keys | 5.3.0 | BSD-2-Clause | `visitor_keys_gen.go` |
| eslint-visitor-keys | 4.2.1 | Apache-2.0 | `visitor_keys_gen.go` |
| @babel/eslint-parser `analyze-scope.cjs`, `configuration.cjs` | 7.29.7 | MIT | Babel branches of `referencer.go`, `pattern_visitor.go`, `BabelOptions` |
| ESLint `source-code.js`, `languages/js/index.js`, `conf/globals.js` | 9.39.5 | MIT | `eslint.go`, `ESLintOptions`, `globals_gen.go` |
| globals | 17.11.0 and 15.14.0 | MIT | `globals_gen.go` |
| @salesforce/eslint-config-lwc (with eslint-plugin-jest's globals) | 4.1.2 | MIT | `globals_gen.go` |
| code-analyzer-eslint-engine `base-config.ts` | 0.47.0 | BSD-3-Clause | `EngineBaseConfigGlobals` |
| @typescript-eslint/scope-manager | 8.68.0 | MIT | `ts.go`, `ts_referencer.go`, `ts_tables_gen.go` |
| @typescript-eslint/visitor-keys | 8.68.0 | MIT | `ts_tables_gen.go` |

The test data holds source text from eslint-scope's tests (BSD-2-Clause)
and typescript-eslint's scope-manager fixtures (MIT).
