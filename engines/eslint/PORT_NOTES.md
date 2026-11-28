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
| `lib/rules/utils/ast-utils.js` | `rules/astutils/astutils.go`, `rules/astutils/ast_utils.go` | Ported, except `canTokensBeAdjacent` tokenizes code fragments with skyfire's parser (inside parentheses) and a scanner of words, private names and punctuators for fragments that do not parse, in place of `espree.tokenize` |
| `lib/rules/utils/fix-tracker.js`, `regular-expressions.js`, `char-source.js`, `unicode/` | `rules/astutils/fix_tracker.go`, `rules/astutils/regex_utils.go` | Ported; `isCombiningCharacter` uses Go's Unicode tables in place of Node's `\p{M}` |
| `lib/rules/<rule>.js` of the 199 `eslint` plugin rules that upstream describes | `rules/js/` | Ported; see `rules/js/CHECKLIST.md` |
| `@eslint-community/regexpp` 4.12.2 | `rules/astutils/regexpp/` | Ported: parser, validator with regexpp's messages, visitor |
| `@eslint-community/eslint-utils` 4.10.1 | `rules/astutils/eslint_utils*.go` | Ported: `findVariable`, `getInnermostScope`, `getPropertyName`, `getStaticValue`, `getStringIfConstant`, `hasSideEffect`, `isParenthesized`, `ReferenceTracker`. `getStaticValue` does not evaluate `new` expressions, `Date`, `Map`, `Set`, `RegExp()`, `Symbol.for`, array methods that take a callback, `Math.random` and getters other than upstream's allowed `RegExp` getters (listed in `eslint_utils_static.go`); for these it gives no value. `PatternMatcher` is not ported |
| esutils 2.0.3 `keyword.js` (`isIdentifierES5`, `isIdentifierES6`), `ast.js` (`trailingStatement`) | `rules/js/func_name_matching.go`, `rules/astutils/ast_utils.go` | Ported; identifier characters come from Go's Unicode tables |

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

Ported rules (`rules/js`, `rules/lwc`): the 199 rules of the `eslint`
plugin that upstream describes (`rules/js/CHECKLIST.md`), and the 70
rules of the `lwc` rule mappings (`rules/lwc`, `rules/lwcplatform`,
`rules/lightning`, `rules/importplugin`, `rules/jest`; see
`rules/LWC_CHECKLIST.md` and LWC Configuration Rules below). The 132
rules of the `react` and `react-jsx-a11y` rule mappings are ported too
(`rules/REACT_CHECKLIST.md`, React Configuration Rules below). Their metadata
(messages, default options, `fixable`, `hasSuggestions`) comes from the
catalog (`LinterRule`).

Parity with code analyzer 5.16.0 (`sf code-analyzer run
--include-fixes --include-suggestions`, compared field by field):

- `testdata/workspaceWithPortedRuleViolations` with the 11 rules: 54 of 54
  violations equal, fixes and suggestions included
  (`TestRunRules_matches_code_analyzer_on_the_ported_rule_fixtures`).
- An LWC and Aura project (845 JavaScript files): 1223 of 1223 violations
  of the 10 AST and token rules, and 985 of 985 of `no-undef`, equal.
- The 199 `eslint` plugin rules, selected with `-r eslint:<rule>` and a
  configuration with the base configuration only, on the JavaScript files
  of lwc-recipes (286 files), dreamhouse-lwc (45), ebikes-lwc (44) and the
  LWC and Aura folders of Nonprofit-Success-Pack (250): 84408, 14495, 577
  and 13230 violations, all equal, with 13449 fixes and 1503 suggestions.
  119 of the rules report at least one violation, 19 of them Recommended.
- The 70 rules of the `lwc` rule mappings, selected with `-r eslint:LWC`:
  lwc-recipes 128 of 128 violations equal, dreamhouse-lwc 59 of 59,
  ebikes-lwc 35 of 35, sfdc-ui-lookup-lwc 3 of 3 (of `@lwc/lwc` and
  `@lwc/lwc-platform` rules; these projects have no violations of the
  jest and import rules). A workspace of the recorded test cases of the
  70 rules without options and settings (1740 case files, with
  eslint-plugin-import's fixtures): upstream's engine stops on 20 of the
  files, each for an upstream rule error that the port does not
  reproduce (see that section); on the other 1720 files, 1645 of 1652
  violations are equal, fixes and suggestions included, and the other 7
  are import rule reports of modules that do not parse, whose parser
  messages differ. With the 20 files added, the port gives the same 1652
  violations on the others and 14 on those 20.
- The 64 typescript-eslint rules without type information, selected with
  `-r eslint:@typescript-eslint/<rule>`, on the `src` folders of
  sfdx-core, source-deploy-retrieve, sfdx-git-delta, graph-explorer
  (`.ts` and `.tsx`) and git-bug's `webui` (`.tsx`), each with a
  `tsconfig.json` that includes its files: 825, 1116, 860, 3349 and 452
  violations in 353 files, all equal, with 1091 fixes and 2321
  suggestions; 38 of the rules report at least one violation. A workspace
  of the 2370 distinct snippets of the recorded test cases without options
  or special parser options, with a `tsconfig.json` that includes them:
  8028 of 8028 violations of 62 rules equal.
- The 132 rules of the `react` and `react-jsx-a11y` rule mappings,
  selected with `-r eslint:React`, on the JavaScript and JSX files of
  design-system-react (1863 files), react-select (22) and
  react-autosuggest (47), the TypeScript files of graph-explorer (92, with
  its `tsconfig.json`) and a file of element and fragment attribute values
  in `.jsx` and `.tsx` form: 29433, 1046, 794, 3862 and 209 violations,
  all equal, with 22828 fixes and 2 suggestions; 83 of the rules report at
  least one violation, 25 of them Recommended. No workspace has a `react`
  package, so both detect React version 999.999.999.

### LWC Configuration Rules

The rules of the `lwc` rule mappings run on the files of the LWC
configuration elements (JavaScript extensions other than `.jsx`), which
upstream parses with @babel/eslint-parser; their tests are recorded with
the same parser and options (`generate/extract-plugin-rule-cases.js`,
`extract-import-rule-cases.js`, `extract-jest-rule-cases.js`), and the
plugins' cases for other parsers (TypeScript) are left out. Where an
upstream rule throws on valid code or on options its schema accepts (a
class `static` block in `getPublicProperties`, a rest element in an
object pattern, a default import before `LightningElement` in an import
of `lwc`, a wire adapter that resolves to a configured global, a cycle of
`export *`), the port does what the rule intends instead (see Upstream
Rule Errors the Port Does Not Reproduce). Invalid regular expressions in
options or settings, an options object without a property the schema
requires, and file system errors still throw, which stops the engine as
upstream's exception does.

- `@lwc/lwc` 3.5.0 (`rules/lwc`): the wire adapter rules match the
  `adapters` patterns with `rules/minimatch`, a port of minimatch 9's
  matching (braces, `*`, `?`, `**`, classes, extglobs, the dot rules),
  checked against minimatch on 4950 pattern and path pairs.
- `@lwc/lwc-platform` 6.3.0 (`rules/lwcplatform`): its tests are not
  published; `rules/lwcplatform/testdata/cases/cases.js` has cases for
  each branch. `no-inline-disable` matches its `whitelist` option with
  minimatch 9's semantics, where the plugin uses minimatch 5 (they differ
  for POSIX classes and for `.` and `..`); the base configuration sets no
  whitelist.
- `@salesforce/lightning` 2.0.0 (`rules/lightning`).
- eslint-plugin-import 2.32.0 (`rules/importplugin`): `ExportMap` and its
  builder, eslint-module-utils 2.14.0's `resolve` and `ignore`, and
  eslint-import-resolver-node 0.3.10 with resolve 2.0.0-next.7's
  `resolveSync` (package `module` and `jsnext:main` entries, `main`,
  `index` files, `node_modules` folders, `~/.node_modules`; no package
  `exports`). Core modules are those of is-core-module 2.16.2 for Node.js
  25.2.1. Imported modules are parsed with the importing file's parser
  options and cached by path and modification time for the run. The
  settings `import/core-modules`, `import/extensions`, `import/ignore`
  and a `node` resolver configuration are read; another resolver gives
  upstream's `Resolve error: unable to load resolver` report.
  `esModuleInterop` comes from the `tsconfig.json` found from the working
  directory, as upstream's tsconfig-paths lookup does, with `extends`
  followed for relative paths and packages. The module doc comments that
  upstream parses with doctrine are not read; none of the four rules uses
  them.
- eslint-plugin-jest 29.16.0 (`rules/jest`): `parseJestFnCall` and the
  helpers the 18 rules use, with the `jest.globalAliases` and
  `jest.globalPackage` settings. Regular expressions from options
  (`assertFunctionNames`, `mustMatch`, `mustNotMatch`, `disallowedWords`)
  and `import/ignore` are compiled with regexp2's ECMAScript mode.

### typescript-eslint Rules

`rules/tseslint` ports the 64 rules of the `typescript-eslint` rule
mappings that do not require type information
(`rules/TSESLINT_CHECKLIST.md`) from @typescript-eslint/eslint-plugin
8.68.0, with the plugin's `dist/util` helpers and the ast-utils of
@typescript-eslint/utils 8.68.0 (`rules/tseslint/tsutil`). The 61 rules
with `requiresTypeChecking` are not ported: they need the TypeScript type
checker. The rules run on the TypeScript files with the scope analysis of
the `@typescript-eslint/scope-manager` port (`scope/`).

- The rules that typescript-eslint builds on an ESLint core rule
  (`max-params`, `no-dupe-class-members`, `no-empty-function`,
  `no-invalid-this`, `no-magic-numbers`, `no-unused-expressions`,
  `no-useless-constructor`) call the Go core rule of `rules/js` and wrap
  its listeners as upstream does. `init-declarations` replaces the core
  rule's `context.report`, which a Go `RuleContext` does not allow, so the
  core rule's `VariableDeclaration:exit` logic is ported into the rule.
- `consistent-type-imports` reads `emitDecoratorMetadata` and
  `experimentalDecorators` from the compiler options of the file's
  program when the parser options set `projectService`, as code analyzer
  does: the nearest `tsconfig.json`, with `extends` followed for relative
  paths and packages. Otherwise (the rule tests) they come from the parser
  options, as @typescript-eslint/parser gives them.
- `consistent-type-assertions` takes the operator precedence of the
  TypeScript parent node, which its `as` fix needs, from the ESTree
  parent.
- `getStaticMemberAccessValue` gives no value for symbol keys, since
  `astutils.GetStaticValue` does not evaluate symbols, where upstream
  compares the symbol. This applies to class members with a
  `Symbol.for(...)` or well-known symbol key in
  `class-literal-property-style` and in the `allowedNames` check of
  `explicit-module-boundary-types`; no recorded case has one.
- Regular expressions of options and comment patterns use JavaScript's
  semantics (`engines/regex/jsregex`). `ban-ts-comment` counts the length
  of a description in grapheme clusters with uniseg in place of
  `Intl.Segmenter`. `member-ordering`'s natural order ports
  natural-compare 1.4.0.

### React Configuration Rules

The base configuration's React elements (eslint-plugin-react `all` and
`jsx-runtime`, the two classic React hooks rules, jsx-a11y `strict`) apply
to every JavaScript and TypeScript extension; `.js` and `.jsx` files are
parsed with @babel/eslint-parser's options and `.ts`/`.tsx` files with
typescript-eslint's. The settings are `react: {version: "detect",
pragma: "React"}`. Packages (`rules/REACT_CHECKLIST.md`):

- `rules/jsxastutils`: jsx-ast-utils 3.3.5 (`elementType`, `propName`,
  `getProp`, `hasProp`, `getPropValue`, `getLiteralPropValue`, the event
  handler lists), with JavaScript values (`values.go`: objects, arrays,
  the function values of function expressions, the global objects that
  identifiers such as `Math` give, and JavaScript's `+`, `==`, `<`, `in`
  and `instanceof` on them). Checked against the installed package on
  the 133 snippets of its tests and 34 more, each parsed as `.jsx` and
  `.tsx` (`testdata/cases.json`, `generate/extract-jsx-ast-utils-cases.js`).
- `rules/reactutil`: eslint-plugin-react 7.37.5's `lib/util` other than
  component and prop type detection: `traverse` with estraverse 5.3.0's
  visitor keys, pragma and version settings, `componentUtil` (the JSDoc
  `@extends React.Component` check ports doctrine 2.1.0's comment
  unwrapping and `@extends`/`@augments` name parsing; other tags are not
  parsed, so a malformed earlier tag, which stops doctrine, does not stop
  the port), `makeNoMethodSetStateRule` and the others. Semver ranges are
  checked with a port of semver's `coerce` and `satisfies` for versions
  without prerelease tags (`version_test.go` compares it with node-semver).
- `rules/react` (component and prop type detection: `Components.js`,
  `propTypes.js`, `usedPropTypes.js`, `defaultProps.js`, `propTypesSort.js`,
  and the 28 rules that use them), `rules/reactjsx` (21 jsx-* rules),
  `rules/reactlayout` (15 jsx-* layout rules), `rules/reactmisc` (35 other
  rules): the 99 eslint-plugin-react rules.
- `rules/reacthooks`: eslint-plugin-react-hooks 7.1.1's rules-of-hooks
  and exhaustive-deps (the React Compiler rules of the package are not in
  the base configuration).
- `rules/jsxa11y`: the 31 eslint-plugin-jsx-a11y 6.10.2 rules, with the
  data of aria-query 5.3.2 and axobject-query 4.1.0
  (`aria_data_gen.go`, written by `generate/extract-aria-data.js` in the
  packages' iteration order), damerau-levenshtein 1.0.8 (the suggestions
  of aria-props) and the part of axe-core 4.12.1 that autocomplete-valid
  runs (`axe_autocomplete.go`, which is under axe-core's license, the
  MPL-2.0).

React version detection: with `version: "detect"`, eslint-plugin-react
resolves the `react` package from the linted file's folder and caches the
first version it finds for the rest of the process, or assumes
999.999.999 when there is none. The port reads the `version` of the
nearest `node_modules/react/package.json` that has a main file and caches
it per folder, so files under different folders can get different
versions where upstream gives every file the first one.

Other approximations: jsx-sort-props compares with
`golang.org/x/text/collate` in place of ICU's `localeCompare`; no-danger
and no-unstable-nested-components match their glob options with
`rules/minimatch` (minimatch 9), where eslint-plugin-react uses minimatch
3.1.5; the Flow branches of the prop type rules are left out, since no
parser of code analyzer gives Flow type annotations. `react/jsx-uses-react`
and `react/react-in-jsx-scope`, which the catalog has but upstream does
not describe (the `jsx-runtime` configuration turns them off), are not
ported.

### Remaining Work

- [ ] The other rules (see the infrastructure table below); the `eslint`
      plugin rules are done
- [ ] skyfire ignores ecmaVersion, so 13 recorded cases of the `eslint`
      plugin rules are skipped (`rules/js/*_rules_test.go`): it rejects
      `function f(a = 0) { 'use strict' }`, which espree accepts with
      ecmaVersion 6; with ecmaVersion 3, skyfire sets
      `ExpressionStatement.directive`, which espree leaves out
- [ ] `ruletest` turns off reports of unused disable directives, which
      ESLint's `Linter` gives by default, and has no rules of other
      plugins, so 10 recorded cases of `capitalized-comments` and
      `no-inline-comments` are skipped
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
- [ ] `astutils.FunctionID` gives no id for a `TSDeclareFunction`, so the
      core `max-params` rule leaves the function's name out of its message
      for `declare function f(...)`; `@typescript-eslint/max-params` passes
      the core rule a FunctionDeclaration with the declaration's fields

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
- ESLint's `tests/lib/rules/<rule>.js` for the 199 ported `eslint` plugin
  rules: 18367 cases with ESLint's messages, fixes and suggestions, of
  which 18344 pass and 23 are skipped (see Remaining Work); 2981 cases
  that use another parser (mostly `@typescript-eslint/parser`) are not
  recorded. For the 62 Recommended rules: 5274 of 5274 pass, 42 use
  another parser.
- regexpp 4.12.2: 1969 patterns, flags and literals parsed and validated
  by the installed regexpp (`rules/astutils/regexpp/testdata/cases.json`).
- eslint-utils 4.10.1 `getStaticValue` and `getStringIfConstant`: 251
  programs (`rules/astutils/testdata/static_values.json`).
- Errors of the `eslint` plugin rules: neither ESLint nor the port throws
  on the code snippets of ESLint's rule tests (47,904 pairs of snippet
  and parser: each snippet with typescript-eslint, and the snippets of
  espree cases also with espree) with all 199 rules at their default
  options, or with each rule's option sets from its tests applied to each
  snippet of its tests (212,396 runs). The rules that throw are those
  given an invalid regular expression in their options, at the same
  point as upstream (`TestRules_with_invalid_option_patterns_stop_the_run`).
- `@eslint/plugin-kit`'s ConfigCommentParser on a table of directive,
  list, global and rule configuration comments.
- The rules of the `lwc` rule mappings, with the messages, fixes and
  suggestions the installed plugins report with code analyzer's Babel
  options: @lwc/eslint-plugin-lwc 3.5.0's `test/lib/rules` (295 cases,
  plus 60 in `rules/lwc/testdata/extra`), @salesforce/eslint-plugin-lightning
  2.0.0's (24), eslint-plugin-import 2.32.0's `tests/src/rules` on its
  fixtures (225, plus 43; 152 cases with other parsers or resolvers are
  left out), eslint-plugin-jest 29.16.0's `src/rules/__tests__` (1077,
  plus 24) and 246 cases written for @lwc/eslint-plugin-lwc-platform
  6.3.0. All pass; for modules that do not parse, the import rule tests
  compare the report without the parser message. 23 of the cases are
  documented differences (`testdata/differences.json`: 13 lwc, 2
  lwcplatform, 6 importplugin, 2 jest): upstream throws for them, and
  the test checks the port's result (see Upstream Rule Errors the Port
  Does Not Reproduce).
- typescript-eslint 8.68.0's `packages/eslint-plugin/tests/rules` for the
  64 rules without type information
  (`generate/extract-tseslint-rule-cases.js`: the TypeScript tests are
  transpiled with the installed typescript, and each case is run in the
  installed ESLint with @typescript-eslint/parser and code analyzer's
  TypeScript parser options without `projectService`, overridden by the
  test's; `ruletest.RunTS` parses with skyfire's typescript-estree
  flavor): 5031 cases, all of which pass; 1 case with another parser is
  not recorded. For the 20 Recommended rules: 1322 of 1322 pass.
  Plus 4 cases written for this port (`rules/tseslint/testdata/cases`), 3
  of them documented differences (`rules/tseslint/testdata/differences`).
- The rules of the `react` and `react-jsx-a11y` rule mappings
  (`generate/extract-react-rule-cases.js`): eslint-plugin-react 7.37.5's
  `tests/lib/rules`, eslint-plugin-jsx-a11y 6.10.2's `__tests__/src/rules`
  (ES modules with Flow annotations, compiled with the installed Babel)
  and eslint-plugin-react-hooks 7.1.1's `__tests__` (facebook/react at
  tag `eslint-plugin-react-hooks@7.1.1`). Each case is run in the
  installed ESLint with @babel/eslint-parser and code analyzer's options
  for `.js`/`.jsx` files, and with @typescript-eslint/parser and the
  options of `.tsx` files without `projectService`; cases of the tests'
  `ts` and `types` features only with the TypeScript parser, and the 198
  cases that the tests run only with a Flow parser not at all. 40,420
  recorded cases, plus 78 cases written for this port
  (`testdata/cases` of the packages): 40,494 pass and 4 are skipped, the
  jsx-filename-extension cases with the filename `<text>`, for which the
  recording gives only ESLint's "No matching configuration" message. For
  the 52 Recommended rules: 31,266 of 31,266 pass.
  50 of the cases are documented differences (`testdata/differences.json`
  of `rules/react` 8, `rules/reactlayout` 8, `rules/reactmisc` 7,
  `rules/reacthooks` 7, `rules/jsxa11y` 20).
- `react-a11y.test.ts`: both cases (`react_a11y_test.go`).

Pending until more rules are ported:

- `engine.test.ts`: the `runRules` cases with rules that are not ported
  (`no-invalid-regexp`, the TypeScript, HTML, SLDS, React and custom
  plugin rules).
- `end-to-end.test.ts`, `parser-selection.test.ts`,
  `generate-react-a11y-goldfile.test.ts`.
- `perf-eslint.test.ts`, `perf-eslint-run.test.ts` (upstream's performance
  checks of ESLint).
- `misc.test.ts`: the size of the stringified ESLint options.
- `utils.test.ts`: `makeUnique` and `makeStringifiable`, which are not
  ported as functions of their own.
- The rule tests of each plugin (ESLint's `tests/lib/rules`, the plugins'
  `tests/`), which upstream does not run but which a port of each rule
  needs.

## Upstream Rule Errors the Port Does Not Reproduce

An exception that a rule throws stops the engine, as upstream's does. Where
an upstream rule throws because of a bug in the rule, on valid code or on
options its schema accepts, the port does what the rule intends instead.
Invalid configuration (an invalid regular expression in options or
settings) and environment errors (an unreadable file, a resolver that
cannot be loaded) still throw. Each row has a test case that records
upstream's error and checks the port's result (`testdata/differences.json`
of the rule's package). Source locations are in the installed packages.

| Rule | Trigger | Upstream cause | Port behavior |
|---|---|---|---|
| `@lwc/lwc/no-api-reassignments`, `@lwc/lwc/no-leading-uppercase-api-name` | a class with a `static` block | `lib/util/decorator.js:52` reads `key.type` of every class member | skips members without a key; the `@api` members are checked |
| `@lwc/lwc/valid-api` | an `@api` decorator of a class (`@api class A {}`) | `lib/rules/valid-api.js:165` reads `parent.key.type` | checks names and values of class members only; no report for the class |
| `@lwc/lwc/valid-graphql-wire-adapter-callback-parameters` | a rest element in the callback's object pattern | `lib/rules/valid-graphql-wire-adapter-callback-parameters.js:46` reads `property.value.name` | skips the rest element |
| `@lwc/lwc/no-template-children` | a rest element in a destructuring of `this` or `this.template` | `lib/rules/no-template-children.js:38` and `:48` read `key.type` | treats the rest element as a property that is not disallowed |
| `@lwc/lwc/no-deprecated`, `@lwc/lwc/no-attributes-during-construction` | a default or namespace import of `lwc` before the import of `LightningElement` | `lib/util/component.js:32` reads `imported.name` of every specifier | skips specifiers without an imported name |
| `@lwc/lwc/newer-version-available` | an import path that names an `Object.prototype` property (`'toString'`) | `lib/rules/newer-version-available.js:76` looks the path up in a plain object; `:95` then reports without a message | treats the path as a module without a newer version |
| `@lwc/lwc/no-unknown-wire-adapters`, `@lwc/lwc/no-unexpected-wire-adapter-usages` | the rule without options, which the schema allows | `lib/rules/no-unknown-wire-adapters.js:49`, `lib/rules/no-unexpected-wire-adapter-usages.js:61` read `options[0].adapters` | uses an empty list of adapters |
| `@lwc/lwc/no-unknown-wire-adapters` | a `@wire` decorator of a class | `lib/rules/no-unknown-wire-adapters.js:83` looks for the adapter's reference in the class scope only | looks in the enclosing scopes too |
| `@lwc/lwc/no-unknown-wire-adapters` | an adapter that is a configured global (`@wire(window)`) | `lib/rules/no-unknown-wire-adapters.js:94` reads the parent of the global's declaration, which it does not have | reports the adapter as not a known adapter |
| `@lwc/lwc-platform/no-deprecated-module-import` | an options object without `deprecated`, which the schema allows (it spells `required` as `require`) | `lib/rules/no-deprecated-module-import.js:27`, `:34` call `deprecated.some` | uses an empty list |
| `@lwc/lwc-platform/valid-dynamic-import-hint` | a hint key that names an `Object.prototype` property (`"toString"`) | `lib/rules/valid-dynamic-import-hint.js:11` calls `includes` on the property | treats the key as unknown (`invalidKeyOrValue`) |
| `import/named` with `commonjs` | `const { a } = require()` | `lib/rules/named.js:98` reads the first argument's value before it checks the arguments | ignores the call |
| `import/namespace` | destructuring a namespace member that its module re-exports from a module that does not export it | `lib/rules/namespace.js:198` reads `.namespace` of the undefined export | stops at that member without a report, as the rule's `MemberExpression` listener does when the export does not resolve; `import/named` reports the missing name in the re-exporting module |
| `import/default`, `import/export`, `import/named`, `import/namespace` | a cycle of `export *` modules | `lib/exportMap/index.js:56`, `:100`, `:137`, `:159`, `:179` recurse without a visited check and exceed the call stack (`RangeError`) | a module that the lookup is already visiting contributes nothing; a module reached twice without a cycle still counts twice. When `import/export` lists the names of an `export *` module, the linted module counts as visited, so its own exports do not come back through the cycle as conflicts |
| `jest/valid-expect` | `maxArgs` with a fraction (`1.5`), which the schema allows | `lib/rules/valid-expect.js:208` reads `expect.arguments[maxArgs]` | reports from the argument at index `floor(maxArgs)`, the first one the comparison rejects |
| `jest/valid-expect-in-promise` | an assignment of a promise chain with `expect` in an arrow function's expression body (`it('x', () => p = promise.then(...))`) | `lib/rules/valid-expect-in-promise.js:181` throws when it finds no enclosing `BlockStatement` | no report: the promise is part of the function's return value |
| `jest/no-done-callback` | a callback whose tokens around the parameter or the body are missing; no code shape is known to give this | `lib/rules/no-done-callback.js:97` throws | gives no suggestion; no test case |
| `@typescript-eslint/consistent-type-imports` | an import from a source named like an `Object.prototype` property (`'toString'`, `'__proto__'`, `'constructor'`) | `dist/rules/consistent-type-imports.js:100` keeps the imports of each source in a plain object (`sourceImportsMap[source] ??=` finds the inherited property), and `:207` calls `push` on its undefined `reportValueImports` | treats the source like any other module |
| `react/prop-types` and the other rules that detect components | a prop type that refers to itself (`const t = PropTypes.arrayOf(PropTypes.shape({c: t}))`) in a `propTypes` declaration other than an assignment to `Component.propTypes` (a class property, a createReactClass property) | `lib/util/propTypes.js:403` `buildReactDeclarationTypes` resolves the identifier again on each level until the call stack is exceeded (RangeError); only the `MemberExpression` listener (`:1245`) catches it | declares the reference to itself without further analysis; for an assignment to `Component.propTypes` the port leaves the declaration unfinished, as upstream does |
| `react/prefer-exact-props` | a read of `Component.propTypes` that is not an assignment (`const types = Component.propTypes`), with an exact prop wrapper in `settings.propWrapperFunctions` | `lib/rules/prefer-exact-props.js:145` reads `type` of the missing `node.parent.right` | checks assignments only; no report for the read |
| `react/no-typos` | a method or property of a component whose key is a number (`1() {}`, `{1: function () {}}`) | `lib/rules/no-typos.js:158` and `:169` call `toLowerCase` on the number | skips the key, which names no lifecycle method |
| `react/no-adjacent-inline-elements` | a call without arguments, or a hole, in the children array of `createElement` (`[foo(), bar()]`, `[, 'a']`) | `lib/rules/no-adjacent-inline-elements.js:66` reads `node.arguments[0].value` and `node.type` | treats them as not inline |
| `react/no-invalid-html-attribute` | an element as an attribute value without braces (`<link rel=<a /> />`), or a hole in a `rel` array of `createElement` (`{rel: [, 'foo']}`) | `lib/rules/no-invalid-html-attribute.js:439` reads `node.value.expression.type`; `:485` reads `value.type` | no report for the element value; skips the hole and checks the other elements |
| `react/no-unused-state` | a `getInitialState` function of a createReactClass component whose body is empty or ends with `return;` | `lib/rules/no-unused-state.js:444` reads `lastBodyNode.type` and `lastBodyNode.argument.type` | adds no state fields |
| `react/jsx-first-prop-new-line` | option `multiprop` on a multiline opening element without attributes (`<Foo\n/>`) | `lib/rules/jsx-first-prop-new-line.js:69` reads `loc` of the missing first attribute | no report |
| `react/jsx-max-props-per-line` | `maximum` with a fraction (`{maximum: 1.5}`), which the schema allows | `lib/rules/jsx-max-props-per-line.js:136` reads `propsInLine[maximum]` at a fractional index | reports the prop at index `floor(maximum)`; the fix puts `floor(maximum)` props on each line |
| `react/jsx-wrap-multilines` | `parens-new-line` with multiline JSX that starts at column 1 on a line after the preceding token | `lib/rules/jsx-wrap-multilines.js:160` calls `' '.repeat(start.column - 2)` (RangeError) | the closing parenthesis gets no indentation |
| `react/jsx-indent` | an element after the `:` of a conditional when every token before the `:` is a punctuator other than `/` (`[] ? [] : <a />`) | `lib/rules/jsx-indent.js:342` reads `type` of the missing token before the first token | starts from the token before the `:` |
| `react-hooks/rules-of-hooks` | a hook call in unreachable code at the top level of a module (`throw x; useFoo();`) | `cjs/eslint-plugin-react-hooks.development.js:55301` takes the current segment from an empty stack and reads its `reachable` | skips the hook, as it skips hooks in unreachable segments |
| `react-hooks/exhaustive-deps` | a non-null assertion in an optional chain in the dependency array (`[a?.b!.c]`) | `cjs/eslint-plugin-react-hooks.development.js:1329` (`analyzePropertyChain`) reads `type` of the missing `object` of the TSNonNullExpression | reports the element as a complex expression, as for other elements it cannot analyze |
| `react-hooks/exhaustive-deps` | a private member in a dependency of the effect (`a.#b` in the callback) | `cjs/eslint-plugin-react-hooks.development.js:1337` (`analyzePropertyChain`) throws `Unsupported node type: PrivateIdentifier` | ends the dependency path at the member's object, as at a computed member |
| `jsx-a11y/alt-text` | an entry of the `elements` option other than `img`, `object`, `area` and `input[type="image"]`, which the schema allows | `lib/rules/alt-text.js:213` calls the missing `ruleByElement[DOMElement]` | checks nothing for that element |
| `jsx-a11y/autocomplete-valid` | an `<input>` whose `type` has a literal value that is not a string (`type={1}`) | axe-core 4.12.1 `axe.js:20575` calls `toLowerCase` on the type | converts the value to a string |
| `jsx-a11y/click-events-have-key-events`, `heading-has-content`, `img-redundant-alt`, `interactive-supports-focus`, `no-static-element-interactions` | an `<input>` whose `type` has a literal value that is not a string | `lib/util/isHiddenFromScreenReader.js:18` calls `toUpperCase` on it | treats the input as not hidden |
| `jsx-a11y/media-has-caption` | a `<track>` whose `kind` has a literal value that is not a string | `lib/rules/media-has-caption.js:84` calls `toLowerCase` on it | treats it as not `captions` |
| `jsx-a11y/no-redundant-roles`, `role-supports-aria-props` | a `<menu>` whose `type` has a literal value that is not a string | `lib/util/implicitRoles/menu.js:15` calls `toUpperCase` on it | gives no implicit role |
| `jsx-a11y/no-redundant-roles`, `role-supports-aria-props` | an `<img>` whose `src` has a literal value that is neither a string nor an array (`src={1}`) | `lib/util/implicitRoles/img.js:26` calls `includes` on it | treats the value as not containing `.svg` |

## Differences From Upstream

- User configuration files and legacy ignore files give an error (see
  above).
- Errors that ESLint throws are reproduced without the stack trace and the
  dump of the ESLint options.
- Only ported rules run (see Running Rules).
- Parsing error messages differ (see Remaining Work).
