# ESLint Engine Port Notes

Port of `@salesforce/code-analyzer-eslint-engine` 0.47.0 (code-analyzer-core
commit `e2ac4f9`, `packages/code-analyzer-eslint-engine`) as installed with
code analyzer 5.16.0. Upstream runs ESLint 9.39.5 in Node.js. This port
runs a Go port of ESLint's linter (`linter/`) on syntax trees from
skyfire's ESTree parser, with the scope analysis of `scope/` and the code
path analysis of `codepath/`. Rules are ported one by one (`rules/`).

## State

| Upstream file | Port | State |
|---|---|---|
| `plugin.ts` | `plugin.go` | Ported, without the ESLint v8 delegate engine |
| `config.ts` | `config.go` | Ported: fields, defaults, validation, descriptions |
| `messages.ts` | `messages.go` | Ported, plus the messages of this port at the end |
| `user-config-info.ts` | `user_config_info.go` | Ported, except one warning (see below) |
| `workspace.ts` | `workspace.go` | Ported, with ESLint's default ignore patterns |
| `base-config.ts` | `base_config.go` | Ported for rule selection: which rules each configuration element turns on for which files. Parser settings are left out. |
| `eslint-context.ts` | `engine.go` (`eslintContext`) | Ported, with `calculateRulesForFile` in place of `ESLint.calculateConfigForFile` |
| `engine.ts` | `engine.go`, `run.go` | Ported: `describeRules`, `runRules`, `toViolations`, fixes and suggestions |
| `rule-mappings/*.ts` | `catalog.json` | Extracted with the rule metadata |
| `run-eslint-worker-task.ts` | `run.go` | Ported: rule filter, progress from 30% to 95% per file |
| `eslint-wrapper.ts`, `worker-task.ts`, `utils.ts` | - | Not ported: they configure ESLint and its worker thread |

ESLint itself, in `linter/`:

| ESLint 9.39.5 file | Port | State |
|---|---|---|
| `lib/linter/linter.js` (flat config verify, `runRules`, inline configuration, directive comments) | `linter/linter.go` | Ported, without processors, `--fix` passes, stats and eslintrc |
| `lib/linter/file-report.js`, `interpolate.js`, `rule-fixer.js` | `linter/report.go`, `linter/rule.go` | Ported |
| `lib/linter/apply-disable-directives.js` | `linter/disable_directives.go` | Ported, with unused directive reports |
| `lib/linter/esquery.js`, `source-code-traverser.js`, `source-code-visitor.js` | `linter/traverser.go` | Ported |
| `lib/linter/file-context.js` | `linter/rule.go` (`RuleContext`) | Ported |
| `lib/languages/js/source-code/source-code.js` | `linter/source_code.go`, `linter/scope.go`, `linter/inline_config.go`, `linter/property.go` | Ported, except `getScope` and the other scope methods take the `scope` package's types |
| `lib/languages/js/source-code/token-store/*` | `linter/token_store.go` | Ported |
| `lib/languages/js/index.js` (`parse`, `matchesSelectorClass`) | `linter/linter.go`, `linter/language.go` | Ported for skyfire |
| `lib/shared/deep-merge-arrays.js`, `option-utils.js`, `directives.js` | `linter/options.go`, `linter/inline_config.go` | Ported |
| `@eslint/plugin-kit` 0.4.1 `ConfigCommentParser`, levn 0.4.1 | `linter/comment_parser.go` | Ported; levn only for the Object type |
| esquery 1.7.0 | `linter/esquery/` | Ported: grammar and matcher, `match` |
| `lib/rules/utils/ast-utils.js` | `rules/astutils/` | The helpers the ported rules use |

`DescribeRules` gives the same rules, severities, tags, descriptions and
URLs as upstream, in the same order (`localeCompare`, with
`golang.org/x/text/collate`). It also reproduces upstream's progress
events and its error for a `file_extensions.javascript` value of only
`.jsx`, for which ESLint rejects the LWC configuration elements because
their `files` list is empty.

## User ESLint Configuration Files

Upstream applies a user ESLint configuration file given in
`eslint_config_file`, or found by `auto_discover_eslint_config`, by loading
it in Node.js. Flat configuration files are JavaScript modules, and every
configuration file can name plugins, which are npm packages. Legacy eslintrc
configuration files and `.eslintignore` files make upstream delegate to its
ESLint v8 engine, which has its own rule set (390 rules).

This port reports an error from `DescribeRules` and `RunRules` whenever a
user configuration file or legacy ignore file applies
(`UserConfigFileNotSupported`, `LegacyIgnoreFileNotSupported`). The message
names the file and says which field to remove, or to turn off
auto-discovery, to analyze with the base configuration only. Code analyzer
then reports the eslint engine as failed, with its instructions to disable
the engine, and runs the other engines.

The reason for an error instead of a warning: a user who sets
`eslint_config_file` expects the rules it turns off to stay off, its
options to apply and its plugins' rules to be selectable. Analyzing with the
base configuration would report violations the user's configuration
suppresses and would leave out rules it adds, and a warning in the log is
easy to miss in a CI run. The error stops the eslint engine only.

Unchanged from upstream:

- `createEngineConfig` validates `eslint_config_file` and
  `eslint_ignore_file` as upstream does (the file must exist and have a
  supported name).
- An executable configuration file (`.js`, `.cjs`, `.mjs`) that
  auto-discovery finds is not applied, with upstream's
  `SkippedAutoDiscoveredExecutableConfigFile` warning; analysis continues
  with the base configuration.
- A configuration file found while `auto_discover_eslint_config` is false
  gives upstream's `UnusedESLintConfigFile` information message.

Left out: upstream's `ExplicitExecutableConfigFileWillExecute` warning,
which says that the top-level code of an explicitly configured executable
file will run. This port never runs it.

## Running Rules

`RunRules` runs the selected rules that have a Go implementation
(`rules.Lookup`) on the files to scan, with the severities and options of
the base configuration (`calculateRulesForFile`) merged with each rule's
default options. Selected rules without a Go implementation are not run:
one warning (`RulesNotPorted`) gives their number, and a debug message
names them. HTML and CSS files are not parsed; none of their rules is
ported.

Parsing, per file, as upstream's base configuration does:

- JavaScript files: skyfire's `FlavorBabel` with JSX and decorators where
  an element with Babel's options applies (the LWC elements, and the
  JavaScript element when ".js" is a JavaScript extension); always as a
  module, since upstream leaves Babel's `sourceType` undefined. Otherwise
  espree's flavor with JSX. A byte order mark is removed and a leading
  `#!` line is parsed as a comment, as ESLint does.
- TypeScript files: typescript-estree's flavor, JSX by extension. Upstream
  sets `projectService`, so a file that no `tsconfig.json` includes fails
  to parse with typescript-eslint's message; this port reads the nearest
  `tsconfig.json` (`files`, `include`, `exclude`; `extends` is not
  followed).
- Language options (ecmaVersion 2026, sourceType "commonjs" for `.cjs`,
  parser options, settings) come from `language_options.json`, written by
  `generate/extract-language-options.js` with ESLint's
  `calculateConfigForFile`; the globals are the scope package's sets, which
  equal the ones ESLint computes for `.js`, `.jsx` and `.ts`.

Messages become violations as in `toViolations`: messages without a rule
(parsing errors and other fatal problems as errors, other problems as
warnings) are logged, violations of rules that were not selected (such as
directives that name an unknown rule) are logged at debug level, line and
column are normalized, and fixes and suggestions are converted with
upstream's `\n`-only line offsets on the file's text, byte order mark
included. Unused disable directives are not reported, as the base
configuration sets `reportUnusedDisableDirectives: false`. An error that a
rule raises stops the eslint engine with
`ESLintThrewException`, as an exception from ESLint does upstream. Files are
linted in parallel; violations keep file order.

Ported rules (`rules/js`, `rules/lwc`): `no-compare-neg-zero`,
`no-debugger`, `no-dupe-else-if`, `no-dupe-keys`, `no-empty`,
`no-lonely-if`, `no-undef`, `use-isnan`, `@lwc/lwc/no-api-reassignments`,
`@lwc/lwc/no-document-query`, `@lwc/lwc/no-inner-html`. Their metadata
(messages, default options, `fixable`, `hasSuggestions`) comes from the
catalog (`LinterRule`).

Parity with code analyzer 5.16.0 (`sf code-analyzer run
--include-fixes --include-suggestions`, compared field by field):

- `testdata/workspaceWithPortedRuleViolations` with the 11 rules: 54 of 54
  violations equal, fixes and suggestions included
  (`TestRunRules_matches_code_analyzer_on_the_ported_rule_fixtures`).
- An LWC and Aura project (845 JavaScript files): 1223 of 1223 violations
  of the 10 AST and token rules, and 985 of 985 of `no-undef`, equal.

### Remaining Work

- [ ] The other rules (see the infrastructure table below)
- [ ] Parsing error messages: skyfire's follow esbuild, not Babel or
      TypeScript (`Unterminated string literal` for Babel's `Unterminated
      string constant. (2:4)`)
- [ ] Rule option schemas are not validated, so an /* eslint */ comment
      with invalid options is not reported
- [ ] `/* eslint-env */` comments only produce a process warning in ESLint
      9; this port gives none
- [ ] A directive comment that names a rule of a loaded plugin that is not
      in the catalog gives a "Definition for rule ... was not found"
      debug message that upstream does not give
- [ ] TypeScript scope analysis uses the `esnext` lib; upstream takes it
      from the project's compiler options

## The Rule Catalog

`catalog.json` is generated from the installed packages of code analyzer
5.16.0 by `generate/extract-catalog.js`:

```
ESLINT_ENGINE_NODE_MODULES=<sf data>/node_modules/@salesforce/plugin-code-analyzer/node_modules go generate ./engines/eslint
```

It holds:

- `packages`: the versions the data comes from (eslint 9.39.5,
  typescript-eslint 8.68.0, eslint-plugin-react 7.37.5, and so on);
- `configs`: the rule entries (severity and options) of each configuration
  object that `base-config.ts` composes: `@eslint/js` `all`, the six
  objects of `@salesforce/eslint-config-lwc/recommended` and
  `@lwc/eslint-plugin-lwc-platform` `recommended`, typescript-eslint `all`,
  the SLDS CSS and HTML configurations, eslint-plugin-react `all` and
  `jsx-runtime`, the two react-hooks rules and jsx-a11y `strict`;
- `rules`: the 557 rules those configurations name. 540 of them are in
  upstream's rule mappings and are the rules upstream describes; the other
  17 are deprecated or turned off by every configuration. Each rule has
  its rule mapping (severity, tags, mapping file), `meta.type`,
  `meta.docs.description` and `url`, `deprecated`, `fixable`,
  `hasSuggestions`, `docs.requiresTypeChecking`, `messages`, `schema`,
  default options, and its infrastructure needs.

`generate/capture-upstream.js` writes `testdata/upstream_describe_cases.json`
by running upstream's `describeRules`. Both scripts take the node_modules
folder as their first argument or from `ESLINT_ENGINE_NODE_MODULES`, and
both give the same output on every run.

### Infrastructure Needs

Each rule's `needs` maps `tokens`, `comments`, `scope`, `codePath` and
`parserServices` to how the need was found:

- `static`: the rule's module file (found through `require.cache`) contains
  calls or properties of the ESLint API that need it: token and comment
  methods of `SourceCode`, `getScope`, `getDeclaredVariables`,
  `scopeManager`, `findVariable`, `ReferenceTracker`, `onCodePath*`
  listeners, `parserServices`. For eslint-plugin-react-hooks, a single
  bundled file, the text of the rule's `create` function is searched
  instead.
- `dynamic`: the rules run in ESLint with upstream's base configuration on
  a corpus (ESLint and other sources from node_modules, TypeScript sources
  with a `tsconfig.json`, and JSX, TSX, LWC and CommonJS files written in
  the script), with the `SourceCode` methods wrapped to record the rule
  that calls them and the visitor keys of each rule checked for code path
  listeners. This finds uses inside helpers, such as
  `astUtils.equalTokens` (tokens) in `no-duplicate-case` and
  `Components.detect` (scope and comments) in eslint-plugin-react.

A need found only statically may be on a path the corpus did not reach; a
need found only dynamically is in a helper. `RuleInfo.Infrastructure()`
reduces the needs to one level, in this order: the HTML or CSS parser for
the SLDS rules; type information (`requiresTypeChecking`); code path
analysis; scope analysis; tokens or comments; the syntax tree alone.
`TestCatalog_infrastructure_of_rules_read_by_hand` holds rules whose
level was checked by reading their source. Some needs are small: the
eslint-plugin-react rules that need comments read only the `@jsx` pragma
comment.

Two typescript-eslint rules that do not require type checking read the
TypeScript program when it is there
(`@typescript-eslint/consistent-type-assertions`,
`@typescript-eslint/consistent-type-imports`;
`RuleInfo.UsesTypeInformationWhenAvailable`). 124 of the 540 rules are
fixable and 72 have suggestions.

Cells are Recommended rules / all rules that upstream describes:

<!-- infrastructure table: generated by TestPortNotes_infrastructure_table_matches_the_catalog -->
| Plugin | Rule mappings | AST only | tokens or comments | scope analysis | code path analysis | type information | HTML parser | CSS parser | HTML and CSS parsers | Total |
|---|---|---|---|---|---|---|---|---|---|---|
| `eslint` | eslint-base | 22 / 65 | 11 / 49 | 24 / 70 | 5 / 15 | - | - | - | - | 62 / 199 |
| `@lwc/lwc` | lwc | 13 / 13 | - | 4 / 4 | - | - | - | - | - | 17 / 17 |
| `@lwc/lwc-platform` | lwc | 27 / 27 | 2 / 2 | 1 / 1 | - | - | - | - | - | 30 / 30 |
| `@salesforce/lightning` | lwc | - | - | 1 / 1 | - | - | - | - | - | 1 / 1 |
| `import` | lwc | 4 / 4 | - | - | - | - | - | - | - | 4 / 4 |
| `jest` | lwc | 1 / 1 | 1 / 1 | 16 / 16 | - | - | - | - | - | 18 / 18 |
| `react` | react | 11 / 44 | 2 / 22 | 6 / 33 | - | - | - | - | - | 19 / 99 |
| `react-hooks` | react | - | - | 1 / 1 | 1 / 1 | - | - | - | - | 2 / 2 |
| `jsx-a11y` | react-jsx-a11y | 31 / 31 | - | - | - | - | - | - | - | 31 / 31 |
| `@typescript-eslint` | typescript-eslint | 11 / 29 | 5 / 19 | 4 / 15 | 0 / 1 | 0 / 61 | - | - | - | 20 / 125 |
| `@salesforce-ux/slds` | slds-html, slds-css | - | - | - | - | - | 2 / 2 | 11 / 11 | 1 / 1 | 14 / 14 |
| All |  | 120 / 214 | 21 / 93 | 57 / 141 | 6 / 17 | 0 / 61 | 2 / 2 | 11 / 11 | 1 / 1 | 218 / 540 |
<!-- end of infrastructure table -->

What each level needs from the parser and the analysis infrastructure:

- AST only: an ESTree syntax tree with JSX, TypeScript (typescript-estree
  node types) and decorators (LWC's `@api`, `@track`, `@wire`), with `loc`,
  `range` and `parent`.
- Tokens or comments: the token and comment lists of ESLint's
  `SourceCode`, with the `TokenStore` queries.
- Scope analysis: an eslint-scope (and for TypeScript files
  `@typescript-eslint/scope-manager`) port, with ESLint's globals (the
  base configuration adds the browser, node and es2017 globals and the
  Aura globals `$A`, `$Browser`, `$ContentAsset`, `$Label`, `$Locale`,
  `$Resource`).
- Code path analysis: ESLint's code path analyzer.
- Type information: the TypeScript type checker. None of these 61 rules is
  Recommended.
- HTML parser and CSS parser: the SLDS rules parse HTML with
  `@html-eslint/parser` and CSS with `@eslint/css` (CSSTree); a JavaScript
  parser does not cover them.

## Tests

Transcribed from upstream `test/`:

- `plugin.test.ts`: all cases (`plugin_test.go`).
- `engine.test.ts`: getName, every `describeRules` case, getEngineVersion,
  the describe progress events, the React hooks and Fixable tag cases
  (`engine_test.go`). Cases that apply a user configuration file expect
  this port's error.
- `user-config-info.test.ts`: all cases, as a table
  (`user_config_info_test.go`); the `ExplicitExecutableConfigFileWillExecute`
  cases expect no warning.
- `misc.test.ts`: the base directory cases (`misc_test.go`).
- `utils.test.ts`: `isExecutableConfigFile` and the warning messages.
- `rule-mappings.test.ts` (`catalog_test.go`).

Parity tests:

- `TestDescribeRules_matches_the_upstream_engine`: 514 runs of upstream's
  `describeRules` (`testdata/upstream_describe_cases.json`): the 32
  combinations of the `disable_*_base_config` fields with 13
  `file_extensions` values and no workspace, and 14 workspaces with 7 of the
  combinations (lower and upper case extensions, `node_modules`, nested
  folders).
- `TestDescribeRules_matches_the_sf_rule_listing`: the 540 rules of
  `sf code-analyzer rules -r eslint -f sf_rules_eslint.json` of code
  analyzer 5.16.0, field by field and in order.
- `TestDescribeRules_matches_the_sf_rule_listing_of_a_workspace`: the 327
  rules of the same command with `-w ws -c code-analyzer.yml` in
  `testdata/sfProject`.

`runRules` cases of `engine.test.ts` transcribed with ported rules
(`engine_test.go`, `run_test.go`): the run progress events, unparsable
files and their error event, directives for unknown rules, fixes and
suggestions with their line and column conversion (as a comparison with
code analyzer's output), and leaving fixes and suggestions out.

Tests of the linter, extracted from the upstream tests by running them
with the installed packages and recording each call and its result
(scripts in `linter/generate`, `linter/esquery/generate` and
`rules/generate`):

- ESLint's `tests/lib/languages/js/source-code/token-store.js`: 242 calls.
- ESLint's `tests/lib/languages/js/source-code/source-code.js`: 844 calls
  of the ported SourceCode methods.
- ESLint's `tests/lib/linter/apply-disable-directives.js`: 88 cases.
- esquery 1.7.0 `tests/`: 142 queries and 25 parses.
- ESLint's `tests/lib/rules/<rule>.js` for the ported core rules: 540
  cases with ESLint's messages, fixes and suggestions.
- `@eslint/plugin-kit`'s ConfigCommentParser on a table of directive,
  list, global and rule configuration comments.

Pending until more rules are ported:

- `engine.test.ts`: the `runRules` cases with rules that are not ported
  (`no-invalid-regexp`, the TypeScript, HTML, SLDS, React and custom
  plugin rules).
- `end-to-end.test.ts`, `parser-selection.test.ts`, `react-a11y.test.ts`,
  `generate-react-a11y-goldfile.test.ts`.
- `perf-eslint.test.ts`, `perf-eslint-run.test.ts` (upstream's performance
  checks of ESLint).
- `misc.test.ts`: the size of the stringified ESLint options.
- `utils.test.ts`: `makeUnique` and `makeStringifiable`, which are not
  ported as functions of their own.
- The rule tests of each plugin (ESLint's `tests/lib/rules`, the plugins'
  `tests/`), which upstream does not run but which a port of each rule
  needs.

## Differences From Upstream

- User configuration files and legacy ignore files give an error (see
  above).
- Errors that ESLint throws are reproduced without the stack trace and the
  dump of the ESLint options.
- Only ported rules run (see Running Rules).
- Parsing error messages differ (see Remaining Work).
