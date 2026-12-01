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
| `user-config-info.ts` | `user_config_info.go` | Ported, except one warning (see User ESLint Configuration Files) |
| `eslint-wrapper.ts` (`loadUserConfigFile`, `resolvePluginsFor`, `wrapESLintError`) | `flatconfig/`, `user_config.go`, `config_array.go` | Evaluated without running the file (see User ESLint Configuration Files) |
| `workspace.ts` | `workspace.go` | Ported, with ESLint's default ignore patterns |
| `base-config.ts` | `base_config.go` | Ported for rule selection: which rules each configuration element turns on for which files. Parser settings are left out. |
| `eslint-context.ts` | `engine.go` (`eslintContext`) | Ported, with `calculateRulesForFile` in place of `ESLint.calculateConfigForFile` |
| `engine.ts` | `engine.go`, `run.go` | Ported: `describeRules`, `runRules`, `toViolations`, fixes and suggestions |
| `rule-mappings/*.ts` | `catalog.json` | Extracted with the rule metadata |
| `run-eslint-worker-task.ts` | `run.go` | Ported: rule filter, progress from 30% to 95% per file |
| `worker-task.ts`, `utils.ts`, the rest of `eslint-wrapper.ts` | - | Not ported: they configure ESLint and its worker thread |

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
| `lib/config/config.js` (`getRuleOptionsSchema`, `getOrCreateValidator`, the merging of `meta.defaultOptions`, `validateRulesConfig` and its messages), `lib/shared/ajv.js` | `linter/rule_options.go` | Ported (see Rule Option Validation) |
| ajv 6.15.0 (the keywords the rules' option schemas use, with ESLint's options), fast-deep-equal 3.1.3 | `linter/ajv/` | Ported (see Rule Option Validation) |
| `@eslint/plugin-kit` 0.4.1 `ConfigCommentParser`, levn 0.4.1 | `linter/comment_parser.go` | Ported; levn only for the Object type |
| esquery 1.7.0 | `linter/esquery/` | Ported: grammar and matcher, `match` |
| `lib/rules/utils/ast-utils.js` | `rules/astutils/astutils.go`, `rules/astutils/ast_utils.go` | Ported, except `canTokensBeAdjacent` tokenizes code fragments with skyfire's parser (inside parentheses) and a scanner of words, private names and punctuators for fragments that do not parse, in place of `espree.tokenize` |
| `lib/rules/utils/fix-tracker.js`, `regular-expressions.js`, `char-source.js`, `unicode/` | `rules/astutils/fix_tracker.go`, `rules/astutils/regex_utils.go` | Ported; `isCombiningCharacter` uses Go's Unicode tables in place of Node's `\p{M}` |
| `lib/rules/<rule>.js` of the 199 `eslint` plugin rules that upstream describes, and of the 93 deprecated rules | `rules/js/` | Ported (all 292 core rules); see `rules/js/CHECKLIST.md` |
| `@eslint-community/regexpp` 4.12.2 | `rules/astutils/regexpp/` | Ported: parser, validator with regexpp's messages, visitor |
| `@eslint-community/eslint-utils` 4.10.1 | `rules/astutils/eslint_utils*.go` | Ported: `findVariable`, `getInnermostScope`, `getPropertyName`, `getStaticValue`, `getStringIfConstant`, `hasSideEffect`, `isParenthesized`, `ReferenceTracker`. `getStaticValue` evaluates `RegExp()` and `new RegExp()` (the pattern validated with `engines/regex/jsregex`), and does not evaluate the other `new` expressions, `Date`, `Map`, `Set`, `Symbol.for`, array methods that take a callback, `Math.random` and getters other than upstream's allowed `RegExp` getters (listed in `eslint_utils_static.go`); for these it gives no value. `PatternMatcher` is not ported |
| esutils 2.0.3 `keyword.js` (`isIdentifierES5`, `isIdentifierES6`), `ast.js` (`trailingStatement`) | `rules/js/func_name_matching.go`, `rules/astutils/ast_utils.go` | Ported; identifier characters come from Go's Unicode tables |

`DescribeRules` gives the same rules, severities, tags, descriptions and
URLs as upstream, in the same order (`localeCompare`, with
`golang.org/x/text/collate`). It also reproduces upstream's progress
events and its error for a `file_extensions.javascript` value of only
`.jsx`, for which ESLint rejects the LWC configuration elements because
their `files` list is empty.

## User ESLint Configuration Files

### What Upstream Does

`user-config-info.ts` decides which file applies: `eslint_config_file`,
or with `auto_discover_eslint_config` the first of `eslint.config.js`,
`eslint.config.cjs`, `eslint.config.mjs` and the legacy eslintrc names in
the workspace root, the config root or the current folder. A flat
configuration file must end in `.js`, `.cjs` or `.mjs` (`config.ts`
rejects the TypeScript names), and every flat configuration file is
executable: one that auto-discovery finds is not applied, with the
`SkippedAutoDiscoveredExecutableConfigFile` warning, and analysis uses the
base configuration. An explicit file gives the
`ExplicitExecutableConfigFileWillExecute` warning and is applied. Legacy
eslintrc files and `.eslintignore` files without a flat file make
upstream delegate to its ESLint v8 engine; with a flat file, an
`.eslintignore` that applies gives `IgnoringLegacyIgnoreFile` and is not
used. `describeRules` logs `ApplyingFlatConfigFile` at debug level.

`eslint-wrapper.ts` loads the file with `import()`: the value is the
default export, or the module namespace object when there is none
(`pluginModule.default ?? pluginModule`), and an array is the list of
configuration objects while any other value is one object. Node.js
resolves the file's imports from the file's folder, so packages come from
the project's `node_modules`, not from the packages that upstream
bundles. `resolvePluginsFor` then gives each plugin namespace the plugin
with the highest version among the base configuration and the user's
objects. ESLint gets the base configuration as `baseConfig`, the user's
objects as `overrideConfig`, `overrideConfigFile: true` and the base
directory as `cwd`.

ESLint 9.39.5 builds one configuration array: its default configuration
(the core rules plugin, `**/node_modules/` and `.git/` as global ignores,
and `**/*.js`, `**/*.mjs` and `**/*.cjs` as linted files), the base
configuration, then the user's objects. For each file,
`@eslint/config-array` 0.21.2's `getConfigWithStatus`:

- gives no configuration to a file outside the base directory, in a
  folder that a global ignore pattern matches (a pattern ending in `/`
  matches folders; a file in an ignored folder cannot be unignored), or
  that the global ignores match (objects whose only key besides `name`
  and `basePath` is `ignores`; `!` patterns unignore earlier matches);
- applies an object without `files` to every file (one with `ignores`
  except the files they match), and one with `files` to the files a
  pattern matches (an array entry needs every pattern of it) and its
  `ignores` do not; patterns are minimatch patterns with `dot: true`,
  relative to the base directory, with a leading `./` removed;
- gives no configuration when no object with a `files` pattern that is
  not universal (`*`, `!...`, or ending in `/*` or `/**`) matches the
  file;
- merges the objects that apply in order: a later `rules` entry replaces
  an earlier one, except that an entry with only a severity keeps the
  earlier options; `settings` and `languageOptions` merge deeply; a later
  `linterOptions` value replaces an earlier one; a plugin namespace
  defined twice with different objects is an error;
- validates each object as it merges it (unknown keys, eslintrc keys,
  severities other than `"off"`, `"warn"`, `"error"`, 0, 1 and 2) and
  then the merged result (`lib/config/config.js`): the language options
  of the file's language (for JavaScript and HTML files, `globals`
  names and values and no unknown keys; CSS files use @eslint/css, which
  accepts them), and for every rule that is not off, that its plugin is
  in the merged configuration, that the plugin has the rule (with
  ESLint's "Could not find ...", "Did you mean ...?" and "was removed and
  replaced by" messages) and that its options pass the rule's schema.
  Rules that are off are not checked, so `'no-conditional-expect': 'off'`
  in NebulaLogger's file (a jest rule named without its `jest/` prefix,
  which ESLint 9 does not have) has no effect.

`isPathIgnored` is true for a file without a configuration, so such
files are not scanned. `describeRules` describes the rules whose highest
severity over the files is not off and that have metadata and are not
deprecated; a user's `warn` makes a rule that is not in the rule
mappings Info. An exception of the configuration lookup becomes
`ESLintThrewExceptionWithUnknownMessage` after `wrapESLintError` first
looks up `dummy.js` with the user's objects alone: when that throws, its
error is reported for `ESLint.calculateConfigForFile`, otherwise the
original error for `ESLint.calculateConfigForFile("<file>")`. An
exception of loading the file (a missing package, a ReferenceError) is
the engine error as Node.js gives it.

### What the Port Does

`flatconfig` evaluates the file without running it. It parses it with
skyfire as an ES module (`.mjs`; `.js` in a package whose nearest
`package.json` sets `"type": "module"`, or without a type when the file
only parses as a module) or as CommonJS, and interprets:

- `export default <expression>`, `module.exports = <expression>` and
  `module["exports"] = ...`, directives, and top-level `const`, `let` and
  `var` bindings, with object destructuring of names;
- strings, numbers (also negated), booleans, `null`, `undefined`,
  `void <literal>`, template literals without substitutions, arrays,
  objects (computed keys, shorthand properties), spreads of arrays into
  arrays and arguments and of objects into objects, member access
  (also optional chaining) on objects and arrays (indices, `length`);
- imports (`import x from`, `import {a} from`, `require`) of the packages
  below, found in `node_modules` folders as Node.js finds them, from the
  file's real folder upward (for `require` also `NODE_PATH`,
  `~/.node_modules` and `~/.node_libraries`):
  - `globals`, any version whose main module only exports `globals.json`:
    its data is read from the installed package;
  - `@eslint/js` 9.39.5: `configs.recommended` and `configs.all` (from
    the catalog), and the module as a plugin;
  - `eslint/config` of ESLint 9.39.5 with `@eslint/config-helpers` 0.4.2:
    `defineConfig` (with `extends` of objects, arrays and `"js/<config>"`
    strings of a registered @eslint/js) and `globalIgnores`, ported from
    config-helpers;
  - the plugins of the base configuration at the versions upstream
    bundles (`@lwc/eslint-plugin-lwc` 3.5.0, `@lwc/eslint-plugin-lwc-platform`
    6.3.0, `@salesforce/eslint-plugin-lightning` 2.0.0,
    `@salesforce-ux/eslint-plugin-slds` 1.2.1,
    `@typescript-eslint/eslint-plugin` 8.68.0, `eslint-plugin-import`
    2.32.0, `eslint-plugin-jest` 29.16.0, `eslint-plugin-jsx-a11y` 6.10.2,
    `eslint-plugin-react` 7.37.5, `eslint-plugin-react-hooks` 7.1.1), as
    values of `plugins` under the namespace the base configuration uses.
    Upstream then uses its own copy for that namespace, which has the
    rules the port has.

Any other construct is an `UnsupportedError` that names it with its line
and column: calls of other functions, operators, conditionals,
functions, classes, statements other than the ones above, identifiers the
file does not declare (`process`, `__dirname`), regular expressions,
template literals with substitutions, mutations, named exports, dynamic
imports, local files, Node.js modules, other packages, other versions of
the packages above, other subpaths, namespace imports, named imports of
CommonJS packages, properties of plugins other than @eslint/js's
`configs` and `meta`, and `extends` strings of other plugins. Errors that
Node.js gives as well have Node.js's message: a missing package (`Cannot
find package '<name>' imported from <file>` for an ES module, `Cannot find
module '<specifier>'\nRequire stack:\n- <file>` for CommonJS),
`module`, `require` or `exports` in an ES module (`... is not defined in
ES module scope`), a binding read before its declaration, a property of
`undefined` or `null`, and the TypeErrors of `defineConfig` and
`globalIgnores`. Nothing in the file or in a package runs.

`user_config.go` converts the value as FlatConfigArray normalizes it
(the errors of nested arrays, `null`, non-objects and invalid `files` and
`ignores`, with ESLint's "at user-defined index N"), and keeps the
validation errors of each object for the lookup of a file it applies to.
These keys are applied: `name`, `files`, `ignores`, `rules`, `settings`,
`linterOptions` (`noInlineConfig`, `reportUnusedDisableDirectives`,
`reportUnusedInlineConfigs`), `languageOptions.globals` and `plugins`
(the packages above). `basePath`, `language`, `processor` and the
language options `ecmaVersion`, `sourceType`, `parser`, `parserOptions`,
`tolerant` and `customSyntax` are rejected, since they change parsing or
the language; rule options and settings that hold a function, a plugin
or `undefined` are rejected too.

`config_array.go` ports the lookup above (`configArray.configFor`, which
`calculateRulesForFile` and the files to scan use) over ESLint's default
elements, the base elements and the user's objects. Patterns are matched
with `rules/minimatch` with `dot: true`. The rule check looks rules up in
the catalog, which has every rule of ESLint and of the plugins of the base
configuration, so a rule it lacks does not exist and gives ESLint's "Could
not find" error, and the removed core rules of `conf/replacements.json`
(`core_rules.go`) give ESLint's "was removed and replaced by" error. The
rules the user's file turns on are described as upstream describes them
(not the deprecated ones), and run when selected; every rule of the
catalog is ported (`notYetPorted` is empty). The user's options
are validated for every rule that is on, as the base configuration's are
for the rules that run; settings are merged into the base settings, the
user's globals are added to the base globals, and the linter options
replace the base configuration's. A file of the `other` extensions that a
user's object configures is linted with ESLint's JavaScript defaults
(espree, the latest ecmaVersion, sourceType `module`, `commonjs` for
`.cjs`).

The engine error for a construct the port does not apply is
`UserConfigFileNotSupported`, which names the construct and its place and
says which field to remove (or to turn off auto-discovery) to analyze
with the base configuration only. Legacy configuration files and legacy
ignore files without a flat file keep their errors
(`LegacyConfigFileNotSupported`, `LegacyIgnoreFileNotSupported`).

The port does not include upstream's ESLint v8 engine
(`@salesforce/code-analyzer-eslint8-engine` 0.19.0). That engine pins
other versions of ESLint and of every base plugin (ESLint 8.57.1,
`@lwc/eslint-plugin-lwc` 2.2.0, `@lwc/eslint-plugin-lwc-platform` 5.2.0,
eslint-plugin-jest 28.10.0, eslint-plugin-import 2.30.0, typescript-eslint
8.30.1, TypeScript 5.8.3) and loads the plugins that a legacy
configuration names from the workspace's `node_modules`. With an
`.eslintrc.json` of `{"root": true}` it describes 266 rules: 262 with the
names of the ESLint v9 engine's rules (43 of them with another severity or
other tags) and 4 others (`jest/no-deprecated-functions`,
`line-comment-position`, `multiline-comment-style`, `no-new-symbol`).
Upstream's `DetectedLegacyConfig` warning says that Code Analyzer will
remove support for legacy configuration files; the two errors repeat that
part of the warning and its link to ESLint's migration guide.

### Parity

Compared with `sf code-analyzer` 5.16.0 (`rules`, `rules --view
detail`, `config`, `run` in table, detail and threshold views, and the
JSON, CSV and SARIF results files), apart from the
`ExplicitExecutableConfigFileWillExecute` warning and its blank line, the
stack trace and ESLint options of configuration errors, and the
violations of the typescript-eslint rules that need type information:

- NebulaLogger with its `code-analyzer.yml` (`eslint_config_file:
  eslint.config.mjs`, `disable_javascript_base_config: true`,
  `disable_typescript_base_config: true`): `-r eslint -w .` gives the
  same 206 rules (217 without a workspace) and the same 68 violations, with the same JSON, CSV and SARIF
  files; `-r cpd` and the default selection give the same eslint output
  and the same 68 eslint violations (the differences of those runs are
  in the cpd and pmd engines).
- The 15 cases of `testdata/userFlatConfigs/sf_results.json` on the
  workspaces of `testdata/userFlatConfigs` (sf ran on copies whose
  `node_modules` link `@eslint/js`, `eslint` and `@lwc/eslint-plugin-lwc`
  to the packages upstream installs): files and ignores, global ignores
  with negated patterns, universal patterns, severity overrides (strings,
  numbers, arrays with options), rules from `@eslint/js` configurations
  through `defineConfig` and `extends`, `globals`, a plugin of the base
  configuration, rules that are off by default, the
  `disable_javascript_base_config` and `disable_lwc_base_config`
  combinations, settings, `linterOptions` and `languageOptions.globals`,
  rules turned off that ESLint does not have, and auto-discovery. Rules
  and violations are equal; the five cases in which upstream fails (an
  unknown rule that is on, a plugin missing for some files, invalid
  options, an invalid severity) give the same error up to the stack
  trace. The case with `process.env` is rejected by the port, where
  upstream applies the file. A 16th case, `react_compiler`, turns on the
  26 React Compiler rules (see React Compiler Rules); its violations are
  equal except one, which `port_differences.json` gives in the port's form
  with its cause (the marker lines of decision 8). In the recorded
  messages, `{ws}` stands for the workspace folder, which the compiler's
  messages for TypeScript files contain.
- The other flat configuration files of the corpus fail upstream as in
  the port, with the same message: lwc-recipes, dreamhouse-lwc and
  ebikes-lwc (`Cannot find module 'eslint/config'`, no `node_modules`),
  lwc (`Cannot find package '@lwc/eslint-plugin-lwc-internal'`) and
  salesforcedx-vscode's project templates (`Cannot find module
  '@salesforce/eslint-config-lwc'`). salesforcedx-vscode's own file,
  whose packages are installed, is rejected by the port
  (`@typescript-eslint/eslint-plugin` 8.72.0); upstream runs it.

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

Differences:

- Upstream's `ExplicitExecutableConfigFileWillExecute` warning, which
  says that the top-level code of an explicitly configured executable
  file will run, is left out, since this port never runs it. sf prints
  the warning on stderr and one more blank line on stdout.
- Configuration errors are reproduced without the stack trace and the
  dump of the ESLint options, as other ESLint exceptions are.
- The "Did you mean" suggestion of an unknown rule looks for the rule in
  the rules of the catalog, and the plugins of the merged configuration
  are checked in sorted order after the core rules; ESLint checks every
  rule of each plugin in the order the configuration adds them. When
  several rules fail the check, the port reports the first in the order
  the user's objects name them.
- `@eslint/config-array` matches with minimatch 3.1.5; `rules/minimatch`
  ports minimatch 9, which differs from it for POSIX classes and `.` and
  `..` segments.
- Syntax errors of the file have skyfire's message. Node.js's warning
  about a `.js` file with ES module syntax in a package without a
  `"type"` (`MODULE_TYPELESS_PACKAGE_JSON`), which Node.js prints itself,
  is not printed, and `require` does not search `$PREFIX/lib/node`.
- The debug message `ConfigResolutionReplacedPlugin` of
  `resolvePluginsFor` is not logged.

## Running Rules

`RunRules` runs the selected rules that have a Go implementation
(`rules.Lookup`) on the files to scan, with the severities and options of
the base configuration (`calculateRulesForFile`) merged with each rule's
default options and validated against the rule's schema, which assigns
the schema's defaults (see Rule Option Validation). Selected rules
without a Go implementation are not run: one warning (`RulesNotPorted`)
gives their number, and a debug message names them.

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
  followed). When a selected rule requires type information, the file
  also gets the parser services of its project's program (see Type
  Information), and a file that the program does not have (the program
  follows `extends`) fails with the same message.
- CSS files (the `css` extensions, `.css` and `.scss` by default):
  skyfire's `csstree` package, which gives the tree of `@eslint/css` 0.9.0
  (CSSTree 3.6.9) with the SLDS element's `tolerant: true`, so a parse
  never fails (see SLDS Configuration Rules).
- HTML files (the `html` extensions, `.html`, `.htm` and `.cmp` by
  default): skyfire's `eshtml` package, a port of `@html-eslint/parser`
  0.34.0 and es-html-parser 1.0.0-alpha.8, in ESLint's JavaScript language,
  as the SLDS HTML element configures it. Without the SLDS elements
  (`disable_slds_base_config`) no configuration element applies to these
  files, and they are not scanned, as ESLint's `isPathIgnored` leaves them
  out.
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
(`rules/REACT_CHECKLIST.md`, React Configuration Rules below), and the 14
rules of the `slds-html` and `slds-css` rule mappings (`rules/slds`,
`rules/SLDS_CHECKLIST.md`, SLDS Configuration Rules below). The 17 rules
of the catalog that upstream does not describe are ported as well: 7
deprecated core rules (`rules/js`, group `deprecated`), 4 rules of the
LWC plugins, `import/no-unresolved` and `jest/no-deprecated-functions`
(`rules/LWC_CHECKLIST.md`), and 2 jsx-a11y and 2 react rules
(`rules/REACT_CHECKLIST.md`). So every rule of the catalog has a Go
implementation, and `RulesNotPorted` can only name a rule outside the
catalog that a caller of `RunRules` passes. Their metadata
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
- The 61 typed typescript-eslint rules: see Parity With sf under Type
  Information. The first 4: 458 of sf's 464 violations equal on eleven
  workspaces, and 10 more in the port; the 16 differences come from
  TypeScript 7's lib files. The 15 of batch A: 42,049 of sf's 44,725
  violations equal on the same workspaces, and 217 more in the port; 90
  differ only in the order of the types that their messages print, 2 in
  TypeScript 7's inference of a type argument, and the others (2,584 of
  sf's, 127 of the port's) come from the lib files on the two checkouts
  whose configurations set neither `target` nor `lib`. The 10 of batch B:
  20,483 of sf's 20,791 violations equal on the same workspaces, and 103
  more in the port; 6 differ only in the order of the missing cases that
  switch-exhaustiveness-check lists, and the others (302 of sf's, 97 of
  the port's) come from the lib files. The 18 of batch C: 14,981 of sf's
  14,989 violations equal on the same workspaces, and 122 more in the
  port; 1 differs only in the order of the literals that
  no-redundant-type-constituents lists, and the others (7 of sf's, 121 of
  the port's) come from the lib files. The 14 of batch D: 2,159 of sf's
  2,170 violations equal on the same workspaces, and 1 more in the port;
  all differences (11 of sf's, 12 of the port's) come from the lib files.
  These counts are of builds that read TypeScript 7's lib files; the
  port now reads TypeScript 5.9.3's ES5 lib files for a configuration
  without `target` and `lib`, which removes the differences of the lib
  files. All 61 together, with that change: 83,040 of sf's 83,139
  violations equal, and 97 more in the port, none on the two checkouts.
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
  whitelist. `valid-offline-wire` matches its `adapters` and
  `ignoredadapters` patterns the same way.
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
  upstream parses with doctrine are not read; none of the five rules uses
  them. `no-unresolved` reads the legacy `import/resolve` setting too, and
  its `caseSensitive` and `caseSensitiveStrict` options port
  `fileExistsWithCaseSync`; `CASE_SENSITIVE_FS` is probed with the port's
  executable path where upstream probes eslint-module-utils' own file. Not
  ported: resolvers other than `node` (webpack, typescript, a resolver
  package or a path to a resolver module), which upstream loads as
  JavaScript modules; the port reports `Resolve error: unable to load
  resolver "<name>".` for them, which equals upstream only when the
  resolver is not installed. The keys of an `import/resolver` object are
  tried in sorted order, where upstream tries them in the object's order.
  The lifetime of upstream's resolution cache (`import/cache`) is not
  ported.
- eslint-plugin-jest 29.16.0 (`rules/jest`): `parseJestFnCall` and the
  helpers the 19 rules use, with the `jest.globalAliases` and
  `jest.globalPackage` settings. `no-deprecated-functions` takes the Jest
  version from `settings.jest.version` (a number, or a string whose major
  version `parseInt` reads; another value throws upstream's TypeError).
  Without it, upstream's `detectJestVersion` resolves `jest/package.json`
  from the plugin's folder, where code analyzer does not install jest, so
  the rule throws `Unable to detect Jest version` (the reason the base
  configuration turns it off); the port gives the same error. The port has
  no plugin folder: it searches the `node_modules` folders of its
  executable's folder and its ancestors, then `NODE_PATH`,
  `~/.node_modules` and `~/.node_libraries`; it does not search Node's
  `<prefix>/lib/node` and does not read the package's `exports`. Regular expressions from options
  (`assertFunctionNames`, `mustMatch`, `mustNotMatch`, `disallowedWords`)
  and `import/ignore` are compiled with regexp2's ECMAScript mode.

The rules of these plugins that the LWC configuration does not name run
when a user's configuration file turns them on:

- `@lwc/lwc` 3.5.0: consistent-component-name, no-async-await, no-for-of,
  no-leaky-event-listeners, no-rest-parameter and the eight `ssr-*` rules
  (`rules/lwc`). The SSR rules port `analyze-component.js` and
  `rule-helpers.js` (`lwc/ssr.go`). ssr-no-restricted-browser-globals
  forbids by default the keys of `globals.browser` without `globalThis` and
  the keys of `globals.nodeBuiltin`, from the globals 15.14.0 package the
  plugin loads (`lwc/ssr_globals_gen.go`, written by
  `generate/extract-lwc-ssr-globals.js`). consistent-component-name
  computes the expected name with Node's posix
  `path.basename(p, path.extname(p))` and JavaScript's upper-case mapping
  of the first UTF-16 code unit. The cases of the plugin's TypeScript
  tester are left out.
- `@salesforce/lightning` 2.0.0 (`rules/lightning`): no-aura-localization-service,
  no-moment and prefer-i18n-service, besides valid-apex-method-invocation.
- eslint-plugin-import 2.32.0: all 46 rules are ported
  (`rules/importplugin`); counts per rule are in the import section of
  `rules/LWC_CHECKLIST.md`. Upstream cases with other parsers (TypeScript,
  Flow, babel-eslint), the webpack and typescript resolvers,
  `import/parsers` settings, options that JSON does not keep (`Infinity`)
  and the file name `<text>` are left out. Code analyzer's Babel
  configuration sets `parserOptions.sourceType` to undefined, and
  `sourceType()` of the plugin's `src/core` returns it, so
  no-named-export, no-default-export and unambiguous do nothing for Babel
  files, as upstream does in code analyzer; the port's parser options,
  decoded from JSON, lose the key, and the port returns undefined for
  `@babel/eslint-parser`. Extra cases with espree and sourceType `module`
  cover their reports. What is not ported:
  - Resolvers other than `node` (webpack, typescript): as for
    no-unresolved, "unable to load resolver" is reported.
  - dynamic-import-chunkname: upstream checks a webpack comment by running
    `(function() {return {<comment>}})()` with `vm.runInNewContext`. The
    port parses it and reports a read of a name that neither a new V8
    context (Node.js 25.2.1's globals) nor the code declares; it does not
    run the code, so other evaluation errors (calls of non-functions,
    properties of undefined) are not found, and both branches of
    conditional and logical expressions count as evaluated.
  - no-unused-modules: ESLint 9.39.5's legacy FileEnumerator and the
    @eslint/eslintrc cascade are ported for JSON, YAML and package.json
    configurations (root, ignorePatterns, `.eslintignore`, eslintIgnore,
    the default and dotfile ignores, the "requires an .eslintrc file" error
    under flat config). `.eslintrc.js` and `.eslintrc.cjs` files are not
    run (they count as configurations without root or ignorePatterns),
    `extends`, parsers and plugins of eslintrc files are not loaded,
    configurations are not validated, and parse errors of configuration
    files carry Go's JSON and YAML messages. Its module state persists
    across files, as upstream's does, so its results depend on the order
    in which the files are linted, which differs between the port's
    concurrent linting and upstream's.
  - no-deprecated: doc comments use a port of doctrine 2.1.0's `parse`
    (unwrap) and type parser, without ranges, line numbers, the sloppy,
    strict, recoverable and tags options, or the values of types
    (`generate/extract-import-doctrine-cases.js` records its cases).
  - order: the minimatch options nocase, nobrace, noglobstar, noext and
    partial of `pathGroups[].patternOptions` are ignored. Matching follows
    minimatch 3.1.5 on top of `rules/minimatch` (minimatch 9), handling
    trimming, comments, nocomment, nonegate, flipNegate, dot and matchBase.
    alphabetize follows V8's `Array#sort` of Node.js 25, because
    upstream's path comparison is not consistent.
  - no-internal-modules compiles patterns with a port of minimatch 3.1.5's
    `makeRe` and brace-expansion 1.1.16 (checked against 1305 recorded
    results), whose regular expressions differ from `minimatch()`: `*`
    matches an empty name before a slash, and `a/**/**` does not match
    `a/b`.
  - no-extraneous-dependencies reads the package.json files for each file;
    upstream keeps them for the whole run, because the `Program:exit` that
    clears its cache is on the module object, where ESLint never calls it.
    This differs only when package.json files change during a run.
    `JSON.parse` messages are V8's (`v8json.go`).
  - enforce-node-protocol-usage: `import/node-version` uses
    is-core-module 2.16.2's version ranges (`core_module_ranges_gen.go`).
  - The TypeScript and Flow branches of order,
    consistent-type-specifier-style, no-duplicates, extensions and
    no-extraneous-dependencies are ported but have no recorded cases,
    because Babel with code analyzer's options does not parse
    `import type`.
- eslint-plugin-jest 29.16.0: all 71 rules are ported (`rules/jest`). The
  plugin's tests give the 52 rules outside the LWC configuration 3149
  cases with Babel and 535 with @typescript-eslint/parser, all equal but
  one (a TypeScript 7 difference of jest/unbound-method: for
  `const { floor } = Math.random() > 0.5 ? new Foo() : Math;`, TypeScript
  7 sorts the union's constituents by name, so Foo is the first that has
  the method and the message is `unbound`, where TypeScript 5.9 puts Math
  first and upstream reports `unboundWithoutThisAnnotation`), plus 380
  Babel and 12 TypeScript cases written for the port. no-error-equal,
  no-unnecessary-assertion, unbound-method and valid-expect-with-promise
  require type information; their tests run against the program of a copy
  of the plugin's fixtures project, and on a file that
  @babel/eslint-parser parses they throw typescript-eslint's "You have
  used a rule which requires type information" error, as upstream does.
  jest/unbound-method runs the port of @typescript-eslint/unbound-method
  with jest's exceptions (arguments of `jest.mocked()`, expect calls whose
  matcher is not a toThrow matcher). What is not ported:
  - no-restricted-matchers checks the restrictions in sorted key order,
    because the options are Go maps; upstream uses the configuration's
    order. The result differs only when two restrictions match one chain.
  - no-large-snapshots matches regular-expression entries of
    `allowedSnapshots` with regexp2; the port's configuration loading
    gives no RegExp values, so the entries are strings.
  - valid-mock-module-path resolves a bare module name as Node.js 25.2.1's
    `require.resolve` does from the plugin's folder (built-in modules,
    node_modules folders, NODE_PATH, the home folders, package `exports`),
    except Node's `<prefix>/lib/node` folder, an unparsable package.json
    (which the port treats as missing where Node throws
    ERR_INVALID_PACKAGE_CONFIG), percent-encoded `exports` targets and `#`
    specifiers of package `imports`.

### typescript-eslint Rules

`rules/tseslint` ports the 64 rules of the `typescript-eslint` rule
mappings that do not require type information
(`rules/TSESLINT_CHECKLIST.md`) from @typescript-eslint/eslint-plugin
8.68.0, with the plugin's `dist/util` helpers and the ast-utils of
@typescript-eslint/utils 8.68.0 (`rules/tseslint/tsutil`). Of the 61 rules
with `requiresTypeChecking`, all 61 are ported with TypeScript 7's type
checker (await-thenable, no-floating-promises, no-misused-promises,
no-unnecessary-type-assertion, the 15 rules of batch A of
PORT_CHECKLIST.md about `any` and `unknown` values: no-unsafe-argument,
no-unsafe-assignment, no-unsafe-call, no-unsafe-member-access,
no-unsafe-return, no-unsafe-type-assertion, no-unsafe-unary-minus,
no-unsafe-enum-comparison, no-base-to-string, restrict-plus-operands,
restrict-template-expressions, use-unknown-in-catch-callback-variable,
no-implied-eval, only-throw-error, prefer-promise-reject-errors, and the
10 rules of batch B about conditions and nullish values:
strict-boolean-expressions, no-unnecessary-condition,
prefer-nullish-coalescing, prefer-optional-chain,
no-unnecessary-boolean-literal-compare,
non-nullable-type-assertion-style, no-confusing-void-expression,
no-meaningless-void-operator, switch-exhaustiveness-check,
no-useless-default-assignment, and the 18 rules of batch C about
declarations and types: naming-convention, consistent-type-exports,
no-deprecated, no-duplicate-type-constituents,
no-redundant-type-constituents, no-mixed-enums, no-unnecessary-qualifier,
no-unnecessary-type-arguments, no-unnecessary-type-parameters,
no-unnecessary-template-expression, no-unnecessary-type-conversion,
prefer-readonly, prefer-readonly-parameter-types, prefer-return-this-type,
prefer-reduce-type-parameter, related-getter-setter-pairs, unbound-method,
strict-void-return, and the 14 rules of batch D about functions, arrays
and strings: consistent-return, dot-notation, prefer-destructuring,
require-await, return-await, promise-function-async, no-array-delete,
no-for-in-array, no-misused-spread, prefer-find, prefer-includes,
prefer-regexp-exec, prefer-string-starts-ends-with,
require-array-sort-compare; see Type Information). The rules run on the
TypeScript files with the scope analysis of the
`@typescript-eslint/scope-manager` port (`scope/`).

- The rules that typescript-eslint builds on an ESLint core rule
  (`max-params`, `no-dupe-class-members`, `no-empty-function`,
  `no-invalid-this`, `no-magic-numbers`, `no-unused-expressions`,
  `no-useless-constructor`, and the typed `consistent-return`,
  `dot-notation`, `prefer-destructuring`) call the Go core rule of
  `rules/js` and wrap its listeners as upstream does. `init-declarations`
  replaces the core rule's `context.report`, so the core rule's
  `VariableDeclaration:exit` logic is ported into the rule.
  `prefer-destructuring` creates the core rule a second time with a
  context whose reports have no fix (upstream's `noFixContext`, a proxy of
  the context with another `report`), through `RuleContext.WithReport`,
  and gives the core rule the options of the configuration
  (`RuleContext.ConfiguredOptions`), since upstream's core rule reads
  `context.options`, into which this rule's `defaultOptions` are not
  merged: with `[{VariableDeclarator: {array: false}}]` the core rule
  checks no assignment expressions. `require-await` declares
  `extendsBaseRule` but no longer calls the core rule; the port follows
  it. `consistent-return` passes the core rule a copy of a return
  statement without its argument, where upstream passes `{...node,
  argument: null}`.
- `consistent-type-imports` reads `emitDecoratorMetadata` and
  `experimentalDecorators` from the compiler options of the file's
  program when the parser options set `projectService`, as code analyzer
  does: those of the configuration file of the file's project (The Project
  Lookup), which the engine gives as the parser service
  `typeinfo.ConfigKey`, read with tsapi. The rule tests give no project:
  with `projectService` the options are those of the nearest
  `tsconfig.json`, with `extends` followed for relative paths and
  packages, and otherwise they come from the parser options, as
  @typescript-eslint/parser gives them.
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

The 9 deprecated rules of @typescript-eslint/eslint-plugin 8.68.0
(no-empty-interface, no-loop-func, no-loss-of-precision,
no-restricted-imports, no-type-alias, no-var-requires,
prefer-ts-expect-error, sort-type-constituents, typedef) are ported in
`rules/tseslint`. Their 605 cases recorded from the plugin's tests at tag
v8.68.0 and 58 cases written for the port pass; no upstream bugs or errors
were found. no-loss-of-precision runs ESLint's rule. no-restricted-imports
runs ESLint's rule, except that it does not check type-only imports and
exports whose source a path or pattern with allowTypeImports allows, checks
`import x = require("y")` as `import x from "y"`, and asks ESLint's rule's
matcher for the group patterns with allowTypeImports. no-loop-func is
typescript-eslint's copy of the rule: type references are safe, and the
message repeats a variable's name for each unsafe reference.
sort-type-constituents compares with `golang.org/x/text/collate` (English,
numeric, loose) in place of `Intl.Collator("en", {numeric: true,
sensitivity: "base"})`; the cases written for the port match ICU's order.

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
  and exhaustive-deps (the package's 26 React Compiler rules are not in
  the base configuration; see React Compiler Rules).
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
versions where upstream gives every file the first one. When there is no
`react` package, eslint-plugin-react also writes `Warning: React version was
set to "detect" in eslint-plugin-react settings, but the "react" package is
not installed. Assuming latest React version for linting.` to stderr once
per process with `console.error`, outside Code Analyzer's log. The port
does not print it.

Other approximations: jsx-sort-props compares with
`golang.org/x/text/collate` in place of ICU's `localeCompare`; no-danger
and no-unstable-nested-components match their glob options with
`rules/minimatch` (minimatch 9), where eslint-plugin-react uses minimatch
3.1.5; the Flow branches of the prop type rules are left out, since no
parser of code analyzer gives Flow type annotations. `react/jsx-uses-react`
and `react/react-in-jsx-scope`, which the catalog has but upstream does
not describe (the `jsx-runtime` configuration turns them off), are not
ported.

Eight more rules are ported: the jsx-a11y rules accessible-emoji and
no-onchange (deprecated) and anchor-ambiguous-text, lang,
no-aria-hidden-on-focusable and prefer-tag-over-role, which no base
configuration names (`rules/jsxa11y`), and the deprecated react rules
jsx-sort-default-props (`rules/react`) and jsx-space-before-closing
(`rules/reactlayout`). Their 416 recorded upstream cases and 170 cases
written for the port pass, 42 of them as documented differences.
`generate/extract-jsx-a11y-rule-data.js` writes `jsxa11y/rule_data_gen.go`
from emoji-regex 9.2.2, language-tags 1.0.9 with
language-subtag-registry 0.3.23, and aria-query 5.3.2's roleElements; the
port compiles emoji-regex's ES2015 (`u`) pattern, and the script checks that
it agrees with the pattern without `u` on every code point. The deprecation
notices that upstream's deprecated react rules print once per process are
not reproduced.

### React Compiler Rules

eslint-plugin-react-hooks 7.1.1 has 26 rules that report the diagnostics of
the React Compiler, one rule per error category of the compiler
(`capitalized-calls`, `config`, `error-boundaries`,
`exhaustive-effect-dependencies`, `fbt`, `gating`, `globals`, `hooks`,
`immutability`, `incompatible-library`, `invariant`, `memo-dependencies`,
`memoized-effect-dependencies`, `no-deriving-state-in-effects`,
`preserve-manual-memoization`, `purity`, `refs`, `rule-suppression`,
`set-state-in-effect`, `set-state-in-render`, `static-components`,
`syntax`, `todo`, `unsupported-syntax`, `use-memo`, `void-use-memo`), and
the deprecated `component-hook-factories`, which reports nothing
(`rules/reacthooks`). No base configuration turns them on; a user
configuration file can, with options that are the compiler's plugin
options. The plan of the port, with the findings of each phase and the
counts of its tests, is `rules/reactcompiler/CHECKLIST.md`.
The ported packages are under the MIT license: the React Compiler and
eslint-plugin-react-hooks (facebook/react), @babel/types, @babel/traverse,
@babel/parser and @babel/code-frame, hermes-parser, zod and
zod-validation-error.

Ported:

- `rules/reactcompiler` (about 34,400 lines of Go, 114 files): the
  compiler of facebook/react at commit `1ddff43c` (the commit of the
  installed package; the compiler part of the plugin's bundle matches that
  source), `compiler/packages/babel-plugin-react-compiler/src/`, one Go file
  per upstream file: the entry point (Program.ts, Suppression.ts,
  Imports.ts, Options.ts with its zod schemas), the environment, globals
  and object shapes, lowering to the HIR, every pass that the pipeline runs
  in the `lint`, `client` and `ssr` output modes (including the passes
  that only an option turns on: OutlineJSX, NameAnonymousFunctions,
  ValidateNoDerivedComputationsInEffects_exp, ValidateSourceLocations,
  OptimizeForSSR), the reactive function passes, codegen with the
  validation of Babel's builders, the printers that error descriptions
  use, and the code frames of CompilerError.ts. The rule glue is the
  plugin's `shared/RunReactCompiler.ts` and `shared/ReactCompiler.ts`
  (`run_react_compiler.go`, `react_compiler_rules.go`). zod 4.4.3 and
  zod-validation-error 4's message format are replaced by hand-written
  schemas (`zod.go`).
- `rules/reactcompiler/babel` (about 10,050 lines written by hand and
  8,730 generated): the parts of Babel 7.29 that the compiler uses:
  @babel/types (visitor keys, aliases, predicates, `isReferenced`,
  `getBindingIdentifiers`, `isValidIdentifier`, `isNodesEquivalent` and
  the builders with their validation, from both the plugin's bundled copy
  and the installed 7.29.7, which differ), @babel/traverse (NodePath,
  Scope, Binding, the Renamer, `generateUid`, the scope crawl with its
  duplicate-declaration error) and @babel/code-frame. The compiler parses
  the file again instead of using ESLint's tree: hermes-parser 0.25.1 with
  `babel: true` for `.js`, `.jsx` and other extensions, @babel/parser 7.29
  with `typescript` and `jsx` for `.ts` and `.tsx`. The package converts
  skyfire's tree to the tree each of them gives (types, fields, `extra`,
  locations) and rejects the syntax that they reject and ESLint's parsers
  accept (for hermes-parser: decorators, class static blocks, `using`,
  import attributes with `with`, top-level `await`, string names of import
  and export specifiers, and identifier characters missing from its
  tables; for @babel/parser: TypeScript's angle-bracket casts with `jsx`,
  redeclarations that its scope handler rejects and its other early
  errors), so that such a file gets no compiler diagnostics, as upstream.
- The rules: options are merged over the plugin's lint options
  (`outputMode: 'lint'`, `panicThreshold: 'none'` and the environment
  flags) and parsed with `parsePluginOptions`; invalid options make every
  rule's create function throw the compiler's `ReactCompilerError`, whose
  message setter ignores assignments, so ESLint's "Error while loading
  rule" and "Occurred while linting" additions do not appear and the
  engine error reads `ReactCompilerError: Error: Not a valid target...`
  as in sf (`linter.FixedMessageError`). A file is compiled only when a
  top-level statement may declare a component or hook
  (`mayContainReactCode`), once for each set of rule options; the rules
  with the same options share the run through the plugin's cache, which is
  keyed by file name, text and options. A Flow suppression comment
  (`$FlowFixMe[react-rule-hook]`, `$FlowFixMe[react-rule-unsafe-ref]`) on
  the line before a diagnostic suppresses it. Messages, locations (Babel's
  0-based columns plus one) and suggestions are the plugin's; the messages
  of `.ts` and `.tsx` files contain the file's absolute path, as
  @babel/parser sets `loc.filename`. The metadata (type `problem`,
  fixable `code`, suggestions, schema `[{type: 'object',
  additionalProperties: true}]`, the URLs) comes from `catalog.json`.
- Every plugin option that a rule option can set: `compilationMode`
  (`infer`, `annotation`, `syntax`, `all`), `panicThreshold`, `gating`,
  `dynamicGating` and its directives, `sources`, `customOptOutDirectives`,
  `eslintSuppressionRules`, `flowSuppressions`, `ignoreUseNoForget`,
  `target`, `logger` (a value without a `logEvent` function makes the
  first event a TypeError, so the file gets no diagnostics, as upstream),
  `noEmit`, `outputMode` and the `environment` options. In the `client`
  and `ssr` modes the compiled functions' outlined functions are put into
  the program and those that JSX outlining makes components are compiled
  too, as upstream does. BabelPlugin.ts's development branch is ported:
  when `NODE_ENV` is `development`, `enableResetCacheOnSourceFileChanges`
  is on unless an option turns it off.

How it is tested (`go test ./engines/eslint/rules/reactcompiler/...`):

- Final diagnostics recorded from the installed plugin with ESLint 9.39.5
  and code analyzer's parsers (`generate/extract-react-compiler-cases.js`
  in `rules/generate`): `testdata/fixtures.json` (the compiler's 1,719
  fixtures, 234 of them a second time with their first-line pragma as rule
  options), `testdata/plugin-tests.json` (40 cases of the plugin's tests)
  and `testdata/port-cases.json` (214 cases written for the port in
  `testdata/cases/*.js`, among them 62 of the entry point and its options
  in `program.js`). `TestRules_report_the_recorded_messages_of_every_case_with_and_without_options`
  lints every run that ESLint parses with all 26 rules: 2,141 runs, 854
  messages equal (38 of them after the marker lines of decision 8 are
  removed; see Upstream Rule Bugs the Port Does Not Reproduce) and 5
  errors of invalid options equal.
- The compiler's state after every pass, recorded from a build of the
  compiler at the same commit (`rules/generate/build-react-compiler.sh`,
  `record-compiler-ir.js`; the dumps, about 9 MB compressed, stay out of
  the repository). With `REACT_COMPILER_IR_DUMPS` naming the folder,
  `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`
  compares 2,136 runs: 1,495 functions, 66,272 pass dumps (HIR, reactive
  function and the generated function as JSON), 880 errors and 958
  CompileSuccess events equal. The recordings remove the upstream bugs
  below from the build (`--without-upstream-bugs`), and the test requires
  that.
- `testdata/differences.json` (`generate/record-differences.js`): 12
  cases of the upstream bugs below, with upstream's messages and the
  port's; for three of them a switch in the port puts the bug back and the
  port then gives upstream's messages byte for byte.
- The Babel layer is checked against recordings of hermes-parser,
  @babel/parser, @babel/traverse, @babel/types and @babel/code-frame
  (`babel/generate`, `babel/testdata`): 1,462 corpus files give
  hermes-parser's tree and 306 @babel/parser's, and 1,776 give Babel's
  scopes and bindings; with environment variables, 37,042 external files
  (test262, `node_modules`) match hermes-parser and 4,256 @babel/parser.
- In the engine, `testdata/userFlatConfigs/reactCompiler` turns on all 26
  rules (four of them with options that make them report) for `.js`,
  `.jsx`, `.ts` and `.tsx` files; sf code-analyzer 5.16.0 gives 219
  violations, 34 of them of 23 compiler rules (`fbt` and
  `memoized-effect-dependencies` are never raised, and no input raises
  `syntax`), and the port gives the same except the marker lines of one
  message (`port_differences.json`). The same configuration on
  design-system-react (commit `2241916`, 1,887 files) gives 141 compiler
  violations in sf and in the port, 3 of them with decision 8's marker
  lines; on reactodia-workspace (commit `960941d`, 173 files) 163, 3 of
  them with those marker lines. That measurement replaced its solution-style
  `tsconfig.json` with `tsconfig.lib.json`, because the project lookup did
  not follow project references then; it does now (see The Project
  Lookup).

Performance: the compiler runs in parallel in the engine's goroutines,
outside the cache's lock; the cache has 10 entries plus two per goroutine,
so that a file's run stays cached while the other goroutines compile
theirs between two of its rules. With 10 entries, 28 goroutines and the
compilation inside the lock, the 26 rules took 9.0 s on design-system-react,
and 5.5 s with a cache large enough for every file, so files were compiled
more than once for each set of options. On a 28-core machine,
`run -r eslint:Custom` with the 26 rules takes 1.5 s and 230 MB on
design-system-react (sf: 19.9 s, 1.5 GB) and 1.6 s and 400 MB on
reactodia-workspace (sf: 17.3 s, 2.0 GB); `run -r eslint` with all rules
takes 2.8 s and 370 MB with the 26 rules and 2.6 s and 365 MB without them
on design-system-react, 4.6 s and 420 MB with and 2.1 s and 405 MB without
on reactodia-workspace (five sets of options, so up to five compilations
of each file).

Decisions of the plan that change results (`rules/reactcompiler/CHECKLIST.md`
lists all eight):

- The port does not reproduce upstream crashes (decision 7): where an
  upstream bug makes the compiler throw a JavaScript error, which the
  plugin catches, and so drops a function's diagnostics, the port reports
  them; each such case is a row below.
- @babel/code-frame's marker lines (decision 8): see the first row of
  Upstream Rule Bugs the Port Does Not Reproduce.
- The compiler's process-wide counters (type ids, the numbers of generated
  shape ids that printers show as `<generated_N>`) depend on the files
  compiled before, in upstream on ESLint's order of the files and in the
  port on the goroutines' order; no recorded message contains them.
- `PipelineError` events (a JavaScript error in a pass) carry Go's text,
  not a JavaScript stack; no rule reports them.

Not ported:

- `applyCompiledFunctions` (Program.ts), `insertGatedFunctionDeclaration`
  (Gating.ts) and `addImportsToProgram` (Imports.ts), which replace the
  compiled functions in the program in the `client` and `ssr` modes: they
  run after the last function is compiled and log no event, so their
  changes to the program reach no rule, and an exception they throw
  leaves the events already logged.
- Putting an outlined function after a function declaration that is the
  body of an `if` statement or a loop (only possible in a sloppy-mode
  script, with outputMode `client` or `ssr`): Babel puts both into a new
  block; the port stops the compilation of the rest of the file there.
- Reanimated: with `enableReanimatedCheck` (the default), BabelPlugin.ts
  turns on `enableCustomTypeDefinitionForReanimated` when
  `require.resolve('react-native-reanimated')` succeeds from the plugin's
  folder (code analyzer's `node_modules` folder and its parent folders, and
  Node's global folders). Code analyzer's folder has no such package, so
  the port never turns it on; a rule option can.
- Options that only JavaScript can give (a `sources` function, a
  `moduleTypeProvider` or `flowTypeProvider` function, a `logger` with a
  `logEvent` function): a rule option in a configuration file is JSON-like.
  The zod validation of a module type configuration is left out, since
  only such a function gives one.
- Debug output: the `debugLogIRs` printing of pretty-format, timings
  (`ENABLE_REACT_COMPILER_TIMINGS`), and the passes that no output mode
  runs (Flood, ValidateNoImpureFunctionsInRender, ScopeDependencyUtils.ts).
- hermes-parser reads Flow syntax that @babel/eslint-parser rejects, so
  such a file has no ESLint tree and no rule runs; and two Flow-shaped
  expressions are different trees in the two parsers: `f<T>(x)` is a call
  with type arguments for hermes-parser and two comparisons for Babel, and
  `a < b > (c)` likewise. The port converts ESLint's tree, so it compiles
  the comparisons where upstream compiles the call. No recorded case has
  such an expression.
- @babel/parser's re-parse of a `.ts` file whose top-level `await` is
  ambiguous in a file without imports or exports (it parses the file again
  as a script, where `await (x)` is a call) is not reproduced.

### SLDS Configuration Rules

`rules/slds` ports the 14 rules of @salesforce-ux/eslint-plugin-slds 1.2.1
that the SLDS elements turn on, with the helpers of the plugin's
`build/utils`, the metadata files of @salesforce-ux/sds-metadata 1.2.1
(`rules/slds/metadata`, embedded; objects whose entries a rule iterates
keep JavaScript's `Object.entries` order) and the part of chroma-js 3.2.0
that the rules use (`valid`, `hex`, Lab conversion, `deltaE`, the named
colors; `rules/slds/chroma.go`).

- CSS (12 rules): the linter's CSS language is that of @eslint/css:
  `columnStart` 1 (rules report CSSTree locations; `linter.CSSReportLoc`
  makes them 0-based for the reports, which add 1), `getText` and
  `getRange` from the offsets of a node's location, `getParent` and
  `getAncestors` from the traversal, the comments for `context.sourceCode.
  comments` and for directives, and the directive labels of
  `CSSSourceCode` (the `eslint` labels; `/* global */`, `/* exported */`
  and `/* eslint-env */` are not directives in CSS). Selectors are matched
  with the linter's esquery on csstree nodes (`Prop`) with @eslint/css's
  visitor keys. The rules that parse a declaration value themselves call
  `csstree.ParseValue` and `csstree.Generate`, which are CSSTree's
  `parse(text, {context: "value", positions: true})` and `generate`.
  skyfire's `csstree` builds the nodes of at-rule preludes as CSSTree
  does, so the rules visit the `var()` functions in the features of
  `@media` and `@container` queries, the selectors of `@nest` and the
  declarations of `@container style()`, as upstream does.
- HTML (3 rules, `no-deprecated-classes-slds2` also in CSS): ESLint's
  JavaScript language with the tree of `eshtml`: its tokens and
  `CommentContent` comments (directives such as `<!-- eslint-disable-line
  -->` work as in upstream), `columnStart` 0 and parents along the visitor
  keys. The rules that have an HTML and a CSS visitor choose by the file
  name, as upstream does (`.css` and `.scss` give the CSS visitor).
- Settings: the CSS element's `sldsRules`; the 14 rules do not read them.
- `no-hardcoded-values-slds2`'s `customMapping` option is read in sorted
  key order, since the linter gives option objects as Go maps; the base
  configuration sets no options, and the order only matters when two
  entries map the same property and value.
- chroma's `deltaE` differs from the installed chroma-js by up to 1e-7 for
  grays, whose Lab a and b are near 0 (the last bits of `Math.pow` differ
  between V8 and Go); the rules compare distances with the threshold 10
  and with each other, and no corpus result differs.

Tests (`rules/slds/rules_test.go`): the RuleTester cases of the plugin's
tests (salesforce-ux/slds-linter at tag 1.2.1,
`packages/eslint-plugin-slds/test/rules`) for the 14 rules, recorded with
the installed packages and code analyzer's SLDS language options
(`rules/generate/extract-slds-rule-cases.js`): 305 cases, with the cases of
the deprecated `no-deprecated-slds-classes` recorded with
`no-deprecated-classes-slds2`, whose CSS visitor they test; the tests of
`enforce-bem-usage`'s CSS visitor, which code analyzer does not configure,
and of the two rules code analyzer does not configure are not recorded.
Plus 19 cases written for this port (`rules/slds/testdata/cases`). 309
pass as recorded; 15 are upstream bugs the port does not reproduce
(`rules/slds/testdata/differences.json`; see Upstream Rule Bugs the Port
Does Not Reproduce). chroma: 387 strings and 1936 pairs recorded with the
installed chroma-js (`rules/generate/extract-chroma-cases.js`,
`rules/slds/chroma_test.go`).

Parity with code analyzer 5.16.0 (the 14 rules, with the messages,
locations and fixes of ESLint with the SLDS elements, which equal those of
`sf code-analyzer run -r eslint:SLDS --include-fixes` on dreamhouse-lwc,
193 of 193): lwc-recipes 331 of 332, dreamhouse-lwc 193 of 193, ebikes-lwc
72 of 72, design-system-react 6 of 6, NebulaLogger 115 of 115,
Nonprofit-Success-Pack 18200 of 18201, sldsx 24461 of 24462 and the aura
framework (forcedotcom/aura, without vendored ckeditor files, generated
docs and files over 200 KB: 1181 files) 2296 of 2299 equal. The 6 other
violations end on the line where the declaration value ends, the next line
for a last declaration without a semicolon, and the port ends them on the
line of the value (an upstream bug, below); Nonprofit-Success-Pack has 10
more violations of `modal-close-button-issue` in Aura
`lightning:buttonIcon` components, which upstream never checks (an
upstream bug, below). With the Recommended eslint rules (`-r
eslint:Recommended`, which includes the 14): dreamhouse-lwc 824 of 824,
ebikes-lwc 118 of 118 and lwc-recipes 3640 of 3641 violations equal, fixes
included; the other is the end line above.

The plugin's 3 other rules are ported in `rules/slds`: the deprecated
no-deprecated-slds-classes, no-deprecated-tokens-slds1 and
no-hardcoded-values-slds1. Code analyzer's SLDS configuration elements do
not turn them on; a user's configuration, a directive comment or
`RunRules` can. no-deprecated-slds-classes runs the CSS visitor of
no-deprecated-classes-slds2; no-hardcoded-values-slds1 runs the handlers of
no-hardcoded-values-slds2 with `valueToStylingHooks.slds.json`; each runs
nothing when `settings.sldsRules` turns on its SLDS 2 replacement (the
plugin's `isRuleEnabled`). no-deprecated-tokens-slds1 reports the
identifiers in `token()` and `t()` calls that `auraToLwcTokensMapping`
maps to an `--lwc-` token; when lwc-to-slds maps that token to an `--slds-`
hook, the replacement is `var(<slds hook>, var(<lwc token>[, <hook's SLDS
value>]))`, otherwise `var(<lwc token>)`, and the fix applies only when the
text of the call is exactly `name(token)`. The SLDS rules now have 429
recorded cases (376 from the plugin's tests, 53 written for the port): 409
pass as recorded, 17 are upstream bugs and 3 upstream errors the port does
not reproduce.

### @eslint/css Rules

The 9 rules of @eslint/css 0.9.0 (css/no-duplicate-imports,
no-empty-blocks, no-important, no-invalid-at-rules, no-invalid-properties,
prefer-logical-properties, relative-font-units, use-baseline, use-layers)
are ported in `rules/css` (see `rules/CSS_CHECKLIST.md`). A user's
configuration can turn them on for CSS files, which code analyzer lints
with @eslint/css's language and tolerant parsing. no-invalid-properties and
no-invalid-at-rules use a port of CSSTree 3.6.9's lexer: tokenizer,
definition-syntax parser and generator, match graph, matcher, generic types,
and token generation that records each token's node. The lexer's data is
the syntax strings of @eslint/css-tree's `data.js` (mdn-data 2.23.0 with
CSSTree's patch), written by `generate/extract-css-data.js`; all 1209
syntaxes parse, and their generated text equals CSSTree's. use-baseline uses
the plugin's generated Baseline data. The package has its own copy of
CSSTree's tokenizer, because skyfire's is not exported; the lexer uses it
on generated text. The rules read the prelude nodes that skyfire's csstree
builds as CSSTree does: MediaQueryList, MediaQuery, Condition, Feature,
FeatureRange, Ratio and GeneralEnclosed for `@media`, `@container` and the
media queries of `@import`, and LayerList and Layer for `@layer`. A prelude
that CSSTree does not parse is a Raw node in both. So use-baseline reports
media conditions, prefer-logical-properties reports the units of media and
container queries, and no-invalid-at-rules reports an invalid `@media` or
`@container` prelude at the node CSSTree builds for the mismatched token,
with the text CSSTree generates from the prelude's nodes (`(min-width:600px)`
for `(min-width: 600px)`).

Of 355 cases (270 from the plugin's tests, 85 written; 13 upstream cases
use `customSyntax`, which code analyzer rejects, and are not recorded), 344
match and 11 are the upstream errors and bugs listed below. On 1673 CSS
files (15057 file and rule runs) the results are identical except 3 runs in
which upstream throws.

### Deprecated Core Rules

The 93 deprecated core rules of ESLint 9.39.5 are ported in `rules/js`
(group `deprecated`). Upstream does not describe them, but a flat config or
a directive comment can turn them on, and `RunRules` can select them. The
86 ported last pass 12175 of 12176 recorded cases (83 cases with other
parsers are left out by the extractor). One case is skipped as a parser
difference: no-extra-parens case 721 (`yield`, a line break and `(b)`),
which skyfire parses as a call of the yield expression, where espree ends
the yield at the line break and reports the parentheses of `(b);`. No
upstream bugs were found. key-spacing, indent-legacy, indent,
comma-spacing and yield-star-spacing keep upstream's NaN and undefined
results for options that leave values out. A run of the 93 rules against
ESLint 9.39.5 on about 1190 code snippets from `rules/js/testdata`, with
default options and with up to 6 recorded option sets per rule, matched
upstream.

### Rule Option Validation

ESLint validates the options of each rule that is on, in the
configuration and in /* eslint */ comments, with ajv 6.15.0 and the
options of `lib/shared/ajv.js` (`useDefaults`, `verbose`, `missingRefs:
"ignore"`, the draft-04 meta schema, schema validation off). The port
(`linter/rule_options.go`, `linter/ajv/`):

- `ruleOptionsSchema` is `getRuleOptionsSchema`: no schema (`null` in the
  catalog) and `[]` allow no options, an array becomes
  `{type: "array", items, minItems: 0, maxItems}`, `false` turns
  validation off, an object is used as it is, and another value is
  ESLint's `InvalidRuleOptionsSchemaError` (`RuleSchemaError`), which
  ESLint throws and the engine returns as its error.
- `NormalizeRuleOptions` merges `meta.defaultOptions` (`deepMergeArrays`,
  with the key order of the catalog's JSON) and validates. ajv assigns the
  `default` of properties and of items in an items list; as ESLint
  validates `ruleOptions.slice(1)`, defaults assigned to the elements of
  the list itself are lost and those assigned inside its objects are
  kept. Invalid options give `RuleOptionsError`, whose message is
  validateRulesConfig's (`Key "rules": Key "<rule>":` and a
  `\tValue <JSON> <ajv message>.` line per ajv error, with the
  `Unexpected property ... Expected properties: ...` line for
  `additionalProperties`).
- Inline configuration: as in `linter.js`, the severity is checked, the
  options are merged with `meta.defaultOptions` (a comment with only a
  severity keeps the configured options and validates them only when
  the configured rule was off), the unused inline configuration check
  runs, and then the options are validated. Invalid options are a problem
  of the rule at the comment's location:
  `Inline configuration for rule "<rule>" is invalid:\n\t<the validation
  message after its "Key ...:" prefix>\n`.
- The rules made with typescript-eslint's `RuleCreator` (the
  typescript-eslint and jest rules; `defaultOptionsInMeta` false in the
  catalog) have `defaultOptions` that ESLint does not merge: it validates
  the options without them, and the rule's create function merges them.
  `Rule.DefaultOptions` holds them, and the linter merges them into the
  rule context's options.
- The engine validates the options of the rules that run, once per
  configuration entry (`Engine.normalizedOptions`). ESLint validates every
  rule that is on; the base configuration's options are valid for every
  combination of the `disable_*_base_config` fields
  (`TestBaseConfig_rule_options_match_the_rule_schemas`).
- `linter/ajv` interprets a schema with the control flow of the code that
  ajv's templates generate (`lib/dot/*.jst`), so that it gives ajv's
  errors in ajv's order and assigns ajv's defaults: without `allErrors`,
  the first error outside anyOf, oneOf, not, if and propertyNames ends
  the validation with that error alone, and inside them errors
  accumulate; the keywords run in ajv's type groups (number, string,
  array, object, then the others), each group only while there is no
  error, except the first group after a failed `type` check; a `$ref`
  whose target has no `$ref` is inlined, and another target is validated
  as a function of its own, which is not composite and returns its first
  error; defaults are assigned only outside composite rules; `then` and
  `else` are validated in the composite state of their schema; a `$ref`
  with other keywords ignores them, except a `type` check that comes
  first; `required` gives `'.name'` or `['name-with-dash']` for
  properties without a schema of their own and `'name'` for the others;
  uniqueItems reports `items ## j and i` with the indices of the hash or
  of the nested loop, as ajv's two code paths do. Enum, const and
  uniqueItems compare with fast-deep-equal 3.1.3, patterns use
  `engines/regex/jsregex`, string lengths count code points (ajv's
  `ucs2length`) and data is printed with `JSON.stringify`'s key order and
  escapes (`ajv.Stringify`).
- The keywords are those of the catalog's 808 schemas: `type` (and type
  lists), `enum`, `const`, `properties`, `additionalProperties`,
  `patternProperties`, `required`, `propertyNames`, `items` (schema and
  list), `additionalItems`, `minItems`, `maxItems`, `uniqueItems`,
  `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`,
  `exclusiveMinimum`, `exclusiveMaximum`, `minProperties`,
  `maxProperties`, `dependencies` (lists of properties and schemas; the
  schema of `import/order`), `contains` (the schema of `jest/no-hooks`),
  `anyOf`, `oneOf`, `allOf`, `not`, `if`/`then`/`else`, `$ref` to JSON
  pointers in the root (`#/definitions/`, `#/$defs/`, `#/items/0/$defs/`)
  and boolean schemas. `Compile` rejects `format`, `multipleOf` and
  `$data`, which ajv implements and no schema uses.

No JSON Schema library is used: ESLint's messages are ajv 6's messages,
error order and `data` values, which a library for another validator does
not give.

### Remaining Work

- [x] The 17 rules of the catalog that upstream does not describe
      (deprecated, or turned off by every configuration; a user
      configuration file can turn them on) are ported, so all 557 rules the
      catalog had then are: the 7 deprecated core rules in `rules/js`, the 4
      LWC plugin rules in `rules/lwc` and `rules/lwcplatform`,
      `import/no-unresolved` and `jest/no-deprecated-functions` in
      `rules/importplugin` and `rules/jest`, and the 2 jsx-a11y and 2
      react rules in `rules/jsxa11y` and `rules/reactjsx`, each tested
      with the recorded cases of upstream's tests or with cases recorded
      from the installed plugins (see the checklists). The 8 that are not
      deprecated, turned on by a user configuration file, give the same 53
      violations as sf, fixes included (case `undescribed_default` of
      `testdata/userFlatConfigs/sf_results.json`); upstream does not
      describe the 9 deprecated ones, so only a caller of `RunRules` can
      select them. What `import/no-unresolved` and
      `jest/no-deprecated-functions` do not port is under LWC
      Configuration Rules
- [ ] skyfire ignores ecmaVersion, so 13 recorded cases of the `eslint`
      plugin rules are skipped (`rules/js/*_rules_test.go`): it rejects
      `function f(a = 0) { 'use strict' }`, which espree accepts with
      ecmaVersion 6; with ecmaVersion 3, skyfire sets
      `ExpressionStatement.directive`, which espree leaves out
- [x] `ruletest` turned off reports of unused disable directives, which
      ESLint's `Linter` gives by default, so 10 recorded cases of
      `capitalized-comments` and `no-inline-comments` were skipped. It now
      reports them for the core rules, whose cases
      `generate/extract-rule-cases.js` records with ESLint's default
      (`warn`), and not for the rules of plugins, whose extractors turn
      them off; a directive comment in a case can name every core rule of
      the catalog, ported or not. All 10 cases pass
- [x] Rule option schemas are validated as ESLint validates them with
      ajv, for the base configuration and for /* eslint */ comments, whose
      invalid options are reported at the comment with ESLint's message
      (see Rule Option Validation)
- [x] `/* eslint-env */` comments only produce a process warning in ESLint
      9: the linter passes ESLint's `ESLintEnvWarning` message for each
      such block comment (inline configuration on and not warned, any
      language but CSS) to `VerifyOptions.EmitWarning`, and the engine
      writes the warnings of the run to standard error after linting, in
      file order, in the form Node.js prints them: `(node:<pid>)
      ESLintEnvWarning: ...`, with Node's "(Use `node --trace-warnings
      ...`" line after the first warning of the process. The lines equal
      sf's except for the process ID; sf prints them while it lints, so
      they appear at another place among the progress lines
- [x] A directive comment that names a rule of a loaded plugin that is not
      in the catalog gave a "Definition for rule ... was not found"
      debug message that upstream does not give. The catalog now has every
      rule of ESLint 9.39.5 and of the plugins of the base configuration
      (808 rules; `generate/extract-catalog.js`), and a rule without a Go
      implementation is defined and does not run, so such a directive
      gives no message, as in ESLint. A directive comment that
      names a rule of the catalog whose plugin no configuration element of
      the file has (`import/no-unresolved` in a `.jsx` file, which the LWC
      elements do not apply to) gives that message as upstream does: the
      linter looks the rule up in the plugins of the file's merged
      configuration (`fileConfig` in `run.go`), where it used to look it
      up in the whole catalog and ran the rule. A directive comment that
      turns on a catalog rule of a plugin the file has runs the rule when
      it is selected and is ignored when it is not, as upstream's rule
      filter does
- [x] TypeScript scope analysis takes `lib`, `jsxPragma` and
      `jsxFragmentName` from the compiler options of the configuration
      of the file's project (The Project Lookup) when the parser options
      leave them unset, as @typescript-eslint/parser
      does for a file the project service gives a program (every TypeScript
      file while the TypeScript base configuration is on, whether or not a
      rule requires type information). `typeinfo.ScopeOptionsOf` ports the
      parser's `getLib` as it runs with TypeScript 5.9.3: without `lib`, an
      unset or `es5` target gives `lib`, which includes the DOM types; an
      `es2025` target, which 5.9.3 does not have, also gives `lib`; lib names
      that only TypeScript 7 accepts are left out. The global scope also
      holds the ECMAScript globals of `ecmaVersion`, so the libs add only
      types and names those leave out; with the base configuration, the
      rules report the same violations on sfdx-core, source-deploy-retrieve
      and sfdx-git-delta as with `esnext`, and `jsxFragmentFactory` makes a
      fragment a reference to its first name
- [x] The 251 rules of the catalog that the base configurations do not
      name and that were not ported (`notYetPorted` in
      `not_yet_ported_test.go`, now empty) are ported: the 86 deprecated
      core rules, 52 jest, 41 import, 46 of the other plugins (see the
      sections above), and the 26 React Compiler rules of
      eslint-plugin-react-hooks with react-hooks/component-hook-factories,
      which does nothing (see React Compiler Rules). The 251 were: 102
      deprecated rules (86 core, 9 typescript-eslint, 2 react, 2 jsx-a11y,
      1 import, 1 react-hooks, 1 SLDS), which upstream never describes, so
      their violations reach only the debug log; and 149 others (52 jest,
      40 import, 26 react-hooks, 13 lwc, 9 @eslint/css, 4 jsx-a11y, 3
      lightning, 2 SLDS), which upstream describes and runs when a user's
      configuration file turns them on. Every rule of the catalog now runs
      when selected, so no rule is reported with `RulesNotPorted`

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
- `rules`: the 557 rules those configurations name, and the 251 other
  rules of ESLint and of the plugins they load (the plugins of the LWC,
  typescript-eslint, SLDS, React, React hooks and jsx-a11y elements,
  `@eslint/css` among them), which a user's configuration file or a
  directive comment can turn on. 540 are in upstream's rule mappings and
  are the rules upstream describes by default; the others are deprecated,
  turned off by every configuration, or not named by any. Every rule has
  a Go implementation; a rule without one would have to be listed in
  `notYetPorted`, which is empty
  (`TestCatalog_rules_all_have_a_go_implementation_except_those_not_yet_ported`). Each rule has
  its rule mapping (severity, tags, mapping file), `meta.type`,
  `meta.docs.description` and `url`, `deprecated`, `fixable`,
  `hasSuggestions`, `docs.requiresTypeChecking`, `messages`, `schema`,
  default options (`meta.defaultOptions`, or the `defaultOptions` of a
  rule made with typescript-eslint's `RuleCreator`, which
  `defaultOptionsInMeta` tells apart), and its infrastructure needs.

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
  (`engine_test.go`). The cases with workspaceWithFlatConfigCjs,
  workspaceWithFlatConfigMjs and the configuration that ignores files
  apply the file; workspaceWithFlatConfigJs/eslint.config.js requires
  `eslint/config`, which the test data does not have, and expects Node.js's
  "Cannot find module" error; the invalid file expects upstream's error;
  legacy files expect this port's error.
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
- `TestUserFlatConfigs_match_code_analyzer`: the rules and violations of
  `sf code-analyzer rules` and `run -r eslint` on the workspaces of
  `testdata/userFlatConfigs` with the configurations of
  `testdata/userFlatConfigs/sf_results.json` (see Parity below).
- `config_array_test.go` and `flatconfig/eval_test.go`: the lookup, the
  merge and ESLint's errors, and each supported and rejected construct of
  the evaluator.
- `TestDescribeRules_matches_the_sf_rule_listing_of_a_workspace`: the 327
  rules of the same command with `-w ws -c code-analyzer.yml` in
  `testdata/sfProject`.

The `runRules` tests are in `engine_run_test.go`, `end_to_end_test.go`
and `parser_selection_test.go`, with upstream's `test/test-data`
workspaces in `testdata`. Cases whose assertions need behavior the port does not have
are skipped as pending (`pending`), with upstream's assertions in place,
so that they run once the behavior is ported; cases that apply a user
ESLint configuration file expect this port's error:

- `engine.test.ts`, the 28 cases of "Typical tests for the runRules
  method", the run events and "Tests for fixes and suggestions in
  runRules": 27 pass (3 of them expect this port's error: custom plugin
  rules and custom rules for other extensions, whose file requires a
  plugin of the workspace, and a legacy ignore file), including the
  defaults case, with its dummy1.html violation, and the HTML-only case;
  the case of a workspace
  whose configuration installs other versions of the base plugins is not
  transcribed: it unzips a 20 MB workspace with node_modules and applies
  its eslint.config.mjs, whose plugins are other versions of the base
  plugins, which gives this port's error. The
  unparsable file case passes except for Babel's message; a test of its
  own checks skyfire's message, a documented difference (see Differences
  From Upstream). The two includeFixes false cases are one test, since
  Go has no unset option.
- `end-to-end.test.ts`, 4 cases: the typical workflow passes, with its
  .html and .css violations of the SLDS rules and no warning; its
  JavaScript and TypeScript assertions are also a test of their own. The legacy
  configuration case expects the user configuration error. The
  auto-discovered malicious configuration is not executed, with
  upstream's warning; the explicit one is not executed either: its
  `require('node:fs')` gives this port's error, where upstream executes
  it.
- `parser-selection.test.ts`, 33 cases: all pass. Upstream looks for
  "Parsing error" in violation messages, which never holds one; the tests
  also check that no error event is emitted.

Not transcribed: `generate-react-a11y-goldfile.test.ts` writes the
jsx-a11y goldfile, which the describeRules tests compare;
`perf-eslint.test.ts` and `perf-eslint-run.test.ts` measure time and
memory of ESLint and are skipped unless enabled; `misc.test.ts`'s check
of the size of the stringified ESLint options and `utils.test.ts`'s
`makeUnique` and `makeStringifiable` have no counterpart in the port,
which passes no options to a worker thread.

Rule option validation (see Rule Option Validation), with the results of
the installed ajv and ESLint recorded by
`linter/generate/record-rule-option-validation.js`:

- `linter/ajv`: 7256 option lists for the schemas of the 808 rules of the
  catalog (4741 rejected), generated from each schema (its types, enums,
  properties, items and limits, one-change variants of the accepted
  lists, and lists written by hand for 23 rules with large schemas),
  compared with ajv's errors (keyword, message, params, data) and the
  lists after validation with ajv's defaults; 153 cases of the schema
  constructs (`testdata/construct_cases.json`), one test per construct.
- `testdata/inline_rule_option_cases.json`: 2935 /* eslint */ comments
  linted by the installed ESLint with the catalog's schemas and default
  options, compared with the port's messages, locations and the options
  the rule receives (1784 comments are rejected).
- ESLint's linter tests of invalid inline configurations and invalid
  schemas (`linter/rule_options_test.go`), the validity of the base
  configuration's options, and a run of the engine with an invalid inline
  configuration.
- The rule test harnesses (`rules/ruletest`) validate each case's options
  as ESLint's RuleTester does, so the rule tests run with the schemas'
  defaults assigned.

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
  another parser. For the 7 deprecated core rules of the catalog: 289 of
  289 pass; none use another parser.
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
- typescript-eslint 8.68.0's tests of the 61 ported rules that require
  type information (the same script, which runs them with
  createRuleTesterWithTypes's parser options on the fixtures folder
  `rules/tseslint/testdata/typed/fixtures`; the tests of
  no-unsafe-member-access and no-unsafe-return use RuleTester with the
  fixture `tsconfig.noImplicitThis.json` as `project`, and some cases
  of no-unnecessary-condition, non-nullable-type-assertion-style,
  switch-exhaustiveness-check and no-useless-default-assignment name
  `tsconfig.noUncheckedIndexedAccess.json` or
  `tsconfig.exactOptionalPropertyTypes.json`, which the recording keeps):
  4806 cases (await-thenable 122, no-floating-promises 180,
  no-misused-promises 221, no-unnecessary-type-assertion 256,
  no-unsafe-argument 45, no-unsafe-assignment 92, no-unsafe-call 39,
  no-unsafe-member-access 36, no-unsafe-return 62,
  no-unsafe-type-assertion 102, no-unsafe-unary-minus 23,
  no-unsafe-enum-comparison 85, no-base-to-string 317,
  restrict-plus-operands 119, restrict-template-expressions 86,
  use-unknown-in-catch-callback-variable 57, no-implied-eval 70,
  only-throw-error 89, prefer-promise-reject-errors 162,
  strict-boolean-expressions 217, no-unnecessary-condition 299,
  prefer-nullish-coalescing 620, prefer-optional-chain 1104,
  no-unnecessary-boolean-literal-compare 72,
  non-nullable-type-assertion-style 26, no-confusing-void-expression 110,
  no-meaningless-void-operator 5, switch-exhaustiveness-check 105,
  no-useless-default-assignment 85, naming-convention 16112,
  consistent-type-exports 49, no-deprecated 264,
  no-duplicate-type-constituents 82, no-redundant-type-constituents 104,
  no-mixed-enums 51, no-unnecessary-qualifier 17,
  no-unnecessary-type-arguments 71, no-unnecessary-type-parameters 163,
  no-unnecessary-template-expression 184, no-unnecessary-type-conversion
  70, prefer-readonly 162, prefer-readonly-parameter-types 132,
  prefer-return-this-type 21, prefer-reduce-type-parameter 31,
  related-getter-setter-pairs 23, unbound-method 211, strict-void-return
  221, consistent-return 30, dot-notation 63, prefer-destructuring 92,
  require-await 87, return-await 103, promise-function-async 54,
  no-array-delete 31, no-for-in-array 24, no-misused-spread 131,
  prefer-find 47, prefer-includes 42, prefer-regexp-exec 37,
  prefer-string-starts-ends-with 133, require-array-sort-compare 37;
  23,685 in all), of which 23,680 pass and 5 are documented
  differences of TypeScript 7's order of union constituents (4 of
  switch-exhaustiveness-check, 1 of unbound-method; `testdata/differences`,
  see Measured Differences From TypeScript 5.9.3); 2 cases marked skip
  upstream are not recorded. naming-convention's tests use RuleTester and
  name a `project` only in 37 cases; the recording script reads the files
  of the test folder's `cases` subfolder too (15 files, 16,075 cases), and
  `ruletest.RunTS` runs a case without `projectService` and `project`
  without a program, as RuleTester parses it. Two of the
  tests give their RuleTester run another name than the rule's
  (`prefer-optional-chain-and-boolean`, `non-nullable-type-assertion-style
  - noUncheckedIndexedAccess`); the script enables the rule by the
  plugin's name. Plus 155 cases written for this port (`testdata/cases`,
  linted as createRuleTesterWithTypes's cases are): 3 of them upstream
  rule errors the port does not reproduce, 3 an upstream bug in a fix, 3
  upstream bugs of prefer-string-starts-ends-with and prefer-includes
  (batch D) and 3 differences of TypeScript 7's order of union
  constituents (no-redundant-type-constituents; `testdata/differences`),
  and 108 the upstream cases of
  no-confusing-void-expression that call `console`, with `console`
  declared: the fixture `tsconfig.json` names the types of `node`, which
  the fixtures folder does not have, so `console` is undeclared there and
  55 of the 57 invalid upstream cases report nothing, for the recording
  and the port alike. See Type Information.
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
- The 26 React Compiler rules (`rules/reactcompiler`): recorded final
  diagnostics of the compiler's fixtures, the plugin's tests and cases
  written for the port, the compiler's state after each pass, and the
  documented differences; see React Compiler Rules.
- `react-a11y.test.ts`: both cases (`react_a11y_test.go`).

Pending until more rules are ported:

- The rule tests of each plugin (ESLint's `tests/lib/rules`, the plugins'
  `tests/`), which upstream does not run but which a port of each rule
  needs.

## Type Information

typescript-eslint's typed rules read the TypeScript program and type
checker that the parser gives them (`context.sourceCode.parserServices`:
`program`, `getTypeAtLocation`, `esTreeNodeToTSNodeMap`,
`tsNodeToESTreeNodeMap`). Upstream gets them from typescript-eslint's
project service, which runs TypeScript 5.9.3's language service. This port
gets them from TypeScript 7's compiler written in Go (TypeScript 7.0.2,
whose type checking follows TypeScript 6.0), through the package
`pkg/tsapi` of the fork `github.com/cwarden/TypeScript` (module
`tsc`), since the compiler's packages are internal to its module.

### The tsapi Package

`tsapi` (in the fork, `tsc/pkg/tsapi`) gives:

- type aliases of the compiler's types (`Node`, `SourceFile`, `Symbol`,
  `Type`, `Signature`, `IndexInfo`, `Checker`, `CompilerOptions`, the
  flag and kind types), whose exported fields and methods are the
  compiler's, and constants for every value of `Kind`, `NodeFlags`,
  `ModifierFlags`, `SymbolFlags`, `CheckFlags`, `TypeFlags`,
  `ObjectFlags`, `SignatureKind`, `SignatureFlags`, `ContextFlags`,
  `TypeFormatFlags`, `ElementFlags` and `TypePredicateKind`
  (`constants_generated.go`, written by `go generate` from the internal
  packages' sources);
- `NewProgram`: the program of a `tsconfig.json`, with `Files` that
  replace or add file contents (the rule tests give the case's code as
  `file.ts`), `Checkers` (the number of checkers, 4 by default),
  `SingleThreaded`, a `SourceFileCache` of parsed files that programs
  share (by file name, parse options and hash of the text), and
  `AdjustOptions`, which may change the compiler options before the
  program is built, and `LibFiles`, which is called with the final
  options and returns texts, by file name, that replace bundled lib files
  of those names in that program only. The replaced files keep their
  bundled paths, so the program counts them as default lib files and
  `/// <reference lib="..."/>` directives load them. Configuration errors
  (an `extends` that is not found) do not stop it, as they do not stop the
  compiler;
- `Program.SourceFile`, `CompilerOptions`, `CurrentDirectory`,
  `IsSourceFileDefaultLibrary` (TypeScript 5.9's: a declaration file with
  `/// <reference no-default-lib="true"/>`, or without `noLib` a lib file
  of the program; TypeScript 7's program counts only the lib files it
  loaded), `IsSourceFileFromExternalLibrary`,
  `IsSourceOfProjectReferenceRedirect`, and
  `Program.Checker(file)`, the file's checker with a function that
  releases it: the compiler assigns files to its checkers in turn, and a
  checker is used by one goroutine at a time;
- `ReadConfig` (a configuration's compiler options) and `ParseConfig`, a
  configuration parsed as `NewProgram` parses it, without parsing source
  files: `CompilerOptions`, `FileNames`, `HasReferences` and
  `ProjectReferences` (The Project Lookup);
- `TokenStart` (a node's start after its trivia, TypeScript's
  `getStart`), `NodeText` (`getText`), `IsTupleType`,
  `IsTypeUsableAsPropertyName`, `PropertyNameFromType`,
  `DeclarationModifierFlagsFromSymbol`, `CombinedModifierFlags`.

The checker's queries are its own exported methods (`GetTypeAtLocation`,
`GetSymbolAtLocation`, `GetContextualType`,
`GetContextualTypeForArgumentAtIndex`, `GetApparentType`,
`GetCallSignatures`, `GetTypeOfSymbolAtLocation`, `IsTypeAssignableTo`,
`GetBaseConstraintOfType`, `GetTypeArguments`, `TypeToString` and the
others). Two internal changes were needed: `checker/exports.go` exports
`GetModifiersTypeFromMappedType`, which ts-api-utils reads as a mapped
type's `modifiersType`, and `GetAwaitedType`, TypeScript's
`checker.getAwaitedType` (discriminateAnyType, no-unsafe-return). For
batch C it also exports three fields of types that the checker keeps
unexported: `InterfaceType.ThisType` (`thisType` of a class or interface,
prefer-return-this-type), `ConditionalType.Node` (the conditional type
node, `type.root.node`, which `isTypeReadonly` reads) and the
`MappedType` fields `TypeParameterField`, `ConstraintTypeField`,
`NameTypeField` and `TemplateTypeField`, which return what the checker
has computed so far without computing it, as upstream's property reads
of `typeParameter`, `constraintType`, `nameType` and `templateType` do
(no-unnecessary-type-parameters). Resolving a mapped type's members sets
its type parameter and constraint type, and the name and template types
only of its target.

### Programs

`typeinfo.Projects` builds the program of each configuration file once
per run, on the first file of its project, and drops it after the last
file of the project. The project of a file is the one the project service
gives it (The Project Lookup, below). The programs share the parsed lib
files.
Each file's `Services` acquire the file's checker on the first query and
release it after the file is linted; files of one project are linted in
parallel on the program's 4 checkers. A program, with the types its
checkers have computed, stays in memory while its files are linted,
outside the engine's source budget; `lintInParallel` lints the files of
at most `maxPrograms` projects at a time (see Memory, cause 6). The
measurements below include the programs.

TypeScript 6.0 changed defaults of options that a configuration leaves
unset. `TypeScript5Defaults` gives those options TypeScript 5.9's
defaults where TypeScript 7 still supports the old value: `strict` false
(TypeScript 7: true), `types` all packages of the type roots (`["*"]`;
TypeScript 7: none), and without a `target`, a `lib` and `noLib` the lib
of TypeScript 5.9's ES5 target (`lib.es5.d.ts`, `lib.dom.d.ts`,
`lib.webworker.importscripts.d.ts`, `lib.scripthost.d.ts`; TypeScript 7
has no ES5 target and defaults to a recent target and its lib). The
target itself stays TypeScript 7's default. `isStrictCompilerOptionEnabled`
follows TypeScript 5.9: an unset strict option is false.

TypeScript 7's lib files of those names differ from TypeScript 5.9's:
its `lib.dom.d.ts` references `es2015`, which declares `Map`, `Set`, the
`Promise` constructor and `Symbol.iterator`, and TypeScript 5.9's ES5 lib does not
declare them (see Measured Differences). So when `TypeScript5Defaults`
sets the ES5 lib, `Projects.Program` passes the fork's `LibFiles` the
lib files of TypeScript 5.9.3: the four above and `lib.decorators.d.ts`
and `lib.decorators.legacy.d.ts`, which its `lib.es5.d.ts` references.
They are copied unchanged from the typescript 5.9.3 package into
`typeinfo/lib5/` and embedded in the binary (2.1 MB);
`typeinfo/lib5_test.go` checks their sha256 hashes, and `.gitattributes`
stores them without line ending conversion. A configuration that sets
`target` or `lib` keeps TypeScript 7's lib files, and a file of a program
with the ES5 lib that references another lib (`/// <reference
lib="es2015"/>`) gets TypeScript 7's file of that lib, which references
the replaced `lib.es5.d.ts`.

#### The Project Lookup

With `projectService: true`, @typescript-eslint/parser 8.68.0
(`useProgramFromProjectService`) opens each TypeScript file in TypeScript
5.9.3's `ProjectService` (`openClientFile`, with
`parserOptions.tsconfigRootDir` as the project root path) and lints it with
the program of the file's default project (`getDefaultProjectForFile`).
Upstream's base configuration does not set `tsconfigRootDir`, and no
`eslint.config.*` file is on the call stack when it reads
typescript-eslint's configurations, so typescript-eslint takes the current
directory. When the service finds no configured project, the parser
throws `<file> was not found by the project service. Consider either
including it in the tsconfig.json or including it in
allowDefaultProject.` (code analyzer does not set `allowDefaultProject`),
which ESLint reports as the file's parsing error. The parser does this for
every TypeScript file, whether or not a rule requires type information.

`ProjectService.tryFindDefaultConfiguredProjectForOpenScriptInfo` (with
`tryFindDefaultConfiguredProjectForOpenScriptInfoOrClosedFileInfo`, kind
`Create`) finds the default project:

1. `getConfigFileNameForFile` (`forEachConfigFileLocation`) looks for
   `tsconfig.json` and then `jsconfig.json` in the file's folder and in
   each parent folder. It stops after a folder named `node_modules` and,
   when the file's folder is inside the project root path, after the
   project root path; a file outside it searches up to the file system
   root.
2. A composite configuration or a solution (`isSolutionConfig`: an empty
   file list and a `references` property) contains the file when its file
   list has it (`isMatchedByConfig`; the service does not load the
   program). For another configuration the service loads the project,
   which contains the files of its program
   (`containsScriptInfo`): those of the file list and the files they import
   or reference.
3. Otherwise the service walks the configuration's `references` breadth
   first (`forEachResolvedProjectReferenceProjectLoad`): each referenced
   configuration in order, then the references of each of those. A
   referenced project is the default when its file list has the file. A
   configuration with `disableReferencedProjectLoad` makes the walk below
   it consider only projects that are already loaded (`FindOptimized`).
4. Otherwise, unless the configuration sets `disableSolutionSearching`,
   the service takes the next configuration file above it
   (`forEachAncestorProjectLoad`), searched as in 1 from the
   configuration's own folder, where beside a `tsconfig.json` only
   `jsconfig.json` is looked for, and repeats 2 to 4.

A project that contains the file only as the source of one of its project
references (`isSourceOfProjectReferenceRedirect`: the file list of a
configuration that it references, directly or through other references,
has the file) is the default only when the search finds no other project.

`typeinfo.ProjectLookup.DefaultProject` ports this search. `runFiles` calls
it for each TypeScript file before linting, with the current directory as
the project root path. Its result, a configuration file or none, decides
the parsing error, the program (`Projects.Program`), the libs of the
scope analysis (`ScopeOptionsOfConfig`), and the compiler options that
consistent-type-imports reads (the parser service `typeinfo.ConfigKey`).
The lookup reads a configuration with `tsapi.ParseConfig`, which parses it
as `NewProgram` does (TypeScript's `ParsedCommandLine`) without parsing a
source file: its compiler options, its file list (`FileNames`, which
follows `extends` and the compiler's `files`, `include` and `exclude`
rules), whether it has a `references` property (`HasReferences`, which
`isSolutionConfig` needs; `references` is not inherited through
`extends`), and its project references in order (`ProjectReferences`, each
with the configuration file it names). A configuration is read once per
run. The lookup builds a configuration's program, with the settings of
`Projects.Program`, only where the search needs it, and keeps the paths of
its files, not the program: in step 2, for a configuration that is neither
composite nor a solution and whose file list does not have the file; and
when a project that contains the file has project references, to ask the
program whether the file is the source of one of them
(`Program.IsSourceOfProjectReferenceRedirect`, TypeScript 7's
`IsSourceFromProjectReference`). The three were added to the fork's
`tsapi` for this lookup. Over all TypeScript files of a workspace, the
lookup takes 3 to 4 ms on reactodia-workspace's 172 files and 2 ms on
sfdx-core's 90 `src` files; when it read file lists with a program that
parsed each listed file, it took 69 to 110 ms and 13 to 22 ms.

Parity: on a workspace of 11 cases (a solution whose two references both
list the file, a composite reference that the referencing project also
lists, an ancestor configuration, a file that a project's file list
imports, a `jsconfig.json` beside a `tsconfig.json`, a composite project
with an imported file, `disableReferencedProjectLoad` with and without the
file in the referencing project's list, references of references,
`disableSolutionSearching`, and the project root path, run from outside
the workspace and from inside it), each configuration with a lib that
decides whether no-floating-promises reports `Promise.resolve(1);`, sf
and the port give the same 11 violations and the same 4 parsing errors,
and from inside the workspace the same violation and parsing error. On
reactodia-workspace (commit `960941d`, run from its root with its
solution-style `tsconfig.json`), sf and the port parse its 172 TypeScript
files with the program of `tsconfig.lib.json`; before the lookup, the port
reported all 172 as not found. With no-floating-promises, await-thenable,
no-unnecessary-type-assertion, no-misused-promises,
restrict-template-expressions, no-undef and no-unused-vars, sf gives 22
violations and the port 27; with `-r eslint`, sf gives 26,854 and the port
26,858. No parsing error in either. The differences are the type
checker's:

- 5 no-unnecessary-type-assertion `contextuallyUnnecessary` in the port
  only, on `this.source as EventSource<any>` returned from a getter typed
  `EventSource<DataDiagramModelEvents>`, where `this.source` is an
  `EventSource<DiagramModelEvents>`. With reactodia's `EventSource` class
  and `interface B extends A` adding a property, TypeScript 7 (the fork's
  `tsgo`) accepts `const b: EventSource<B> = a` for `a: EventSource<A>`,
  and TypeScript 5.9.3's `tsc` rejects it (TS2322), so `isTypeAssignableTo`
  differs.
- 12 messages (no-unsafe-argument, switch-exhaustiveness-check) that print
  a union with its constituents in TypeScript 7's order (Measured
  Differences).
- 1 no-deprecated of `navigator.platform` in sf only: TypeScript 5.9.3's
  `lib.dom.d.ts` marks it `@deprecated` and TypeScript 7's does not; the
  configuration sets `target`, so the program has TypeScript 7's lib
  files.

The port's results on sfdx-core, source-deploy-retrieve and
sfdx-git-delta (`src`, `-r eslint`, run from outside the checkouts) are the
same before and after the lookup: 11,906, 10,191 and 7,055 violations.

What remains different:

- Below a configuration with `disableReferencedProjectLoad`, the project
  service also finds a referenced project that it loaded for an earlier
  file of the run; which projects are loaded depends on the order in which
  ESLint lints the files. The port considers no referenced project there.
- A user's ESLint configuration that sets `parserOptions.tsconfigRootDir`
  does not change the project root path of the port's lookup.
- The port builds a program for the lookup (step 2 for a file outside a
  configuration's file list, or a project with references that contains
  the file) and builds it again for linting when that project's files are
  linted with a rule that requires type information. The project service
  loads such a project once.

### The Node Maps

typescript-estree records the pairs of ESTree and TypeScript nodes while
it converts TypeScript's tree; skyfire builds the ESTree tree itself, so
`typeinfo/nodemap.go` pairs the two trees of the same text afterwards.
An ESTree node is paired with the outermost TypeScript node that starts
and ends where it does and whose kind typescript-estree converts to its
type (`tsKinds`; a parenthesized expression's expression and the
expression of an expression statement without a semicolon have the same
range as other nodes). Ranges are converted from UTF-16 offsets to the
compiler's byte offsets. Where typescript-estree creates the ESTree node
from another TypeScript node, the pairing follows it:

| ESTree node | TypeScript node |
|---|---|
| `Identifier`, `ArrayPattern`, `ObjectPattern`, `RestElement` with a type annotation (their range includes it) | the node of the name, which ends before the annotation |
| `FunctionExpression`, `TSEmptyBodyFunctionExpression` of a method, accessor or constructor | the method, accessor or constructor declaration |
| the `Identifier` key `constructor` of a constructor | the constructor declaration |
| `ClassBody`, `TSInterfaceBody`, `TSEnumBody` | the class, interface or enum declaration |
| `JSXEmptyExpression` (between the braces of `{}`) | the JSX expression |
| `TSTypeQuery` of `typeof import('x')`, and its `TSImportType` | the import type |
| the options object of an import type (`import('x', { with: { ... } })`), its property and the property's key; the property's value | the import type; its import attributes |
| `TSTypeParameterInstantiation` | the node it belongs to (call, `new`, type reference); of a superclass, the expression of the extends clause |
| `TSTypeAnnotation`, `TSTypeParameterDeclaration` | none |
| `ImportDefaultSpecifier` | the import clause (which also holds the named imports) |
| `AssignmentPattern` of a `TSParameterProperty` | the parameter |
| `AssignmentPattern` that is the value of a property of an object pattern (`{ a: b = 1 }` in a declaration or parameter) | the binding element of the property |
| the declaration of an `ExportNamedDeclaration` or `ExportDefaultDeclaration` | the declaration with the export modifier, which the export comes from too |
| `TSModuleBlock` | the module's body; of a nested namespace (`namespace A.B {}`), the body of the innermost module declaration |
| `TSModuleDeclaration` of a nested namespace | the outermost module declaration |
| `TSQualifiedName` that names a nested namespace, and its identifiers | the identifier of its right side; the identifiers |
| the export of a nested namespace (`export namespace A.B {}`) | the innermost module declaration |
| `ExportNamedDeclaration`, `ExportDefaultDeclaration` of a declaration with decorators before `export` (`@d export class A {}`), whose TypeScript range starts at the first decorator | the declaration |
| the two `JSXIdentifier`s of a `JSXNamespacedName` | their identifiers |

`tsNodeToESTreeNodeMap` gives the ESTree node that typescript-estree
registers first for a TypeScript node: it registers a node after its
children, the declaration of an export before the export, and not the
nodes of the table that it creates from another node's TypeScript node,
`TSNullKeyword`, the identifier of a namespace, the qualified name of a
nested namespace and its identifiers, and the names of a
`JSXNamespacedName`. For an exported nested namespace it registers the
innermost module declaration for the `TSModuleDeclaration` and the
outermost for the export. The exported name of an
`ExportSpecifier` comes before its local name. In an optional chain,
typescript-estree wraps each member access, call and non-null assertion
that is optional, or has an optional one below it, in a ChainExpression,
registers that, and then discards it when it converts the next node of the
chain; the port maps those TypeScript nodes back to nothing, where
upstream gives the discarded ChainExpression, which is not in the tree.

typescript-estree converts the name of a binding element of an object
binding pattern that has a property name and a default value (`{ a: { b }
= {} }`) twice: first as the value of the property, then as the left side
of the assignment pattern that replaces the value. The TypeScript nodes of
the name are registered for the first conversion, which is not in the
tree; the port maps them back to nothing.

typescript-estree converts a computed property name (`[a]`) to the
ESTree node of its expression and registers that node for the computed
property name too; the port maps the `ComputedPropertyName` back to the
expression's ESTree node. prefer-readonly reports a declaration's name
through it (`private [Symbol.iterator] = 7`).
`TestNodeMap_pairs_nodes_as_typescript_estree_does` does not cover this
mapping, since a computed property name is not the pair of an ESTree node;
`TestNodeMap_maps_a_computed_property_name_back_to_its_expression` does.

The `import` of `import.meta` and the `new` of `new.target` have no
TypeScript node (below), so `Services.GetSymbolAtLocation` gives no symbol
for them. TypeScript 5.9 gives the keyword the transient symbol of a
synthetic type (`ImportMetaExpression`, `NewTargetExpression`) without
declarations, which no-deprecated, the first rule to ask, finds not
deprecated; TypeScript 7's `checkMetaPropertyKeyword` returns the error
type. Before this, no-deprecated stopped the engine with a nil pointer
error on `import.meta.url` (sfdx-git-delta, sfdx-hardis,
apex-mutation-testing).

`TestNodeMap_pairs_nodes_as_typescript_estree_does` compares both maps
with typescript-estree 8.68.0's (`typeinfo/generate/record-node-maps.js`)
for the 7,342 distinct snippets of the 61 typed rules' recorded cases
(of naming-convention, the 37 cases with a `project`; of the 14 rules of
batch D, the cases written for the port too) and the import types of
`typeinfo/testdata/import-types.ts`: 155,517 of 155,541 nodes equal. 18 are the `import` of `import.meta` and the `new`
of `new.target`, which typescript-estree pairs with the keyword token
that `getFirstToken` creates; TypeScript 7's `MetaProperty` holds the
keyword as a kind, and its Go API creates no token nodes, so the port
leaves them unpaired (no rule asks for their types). The other 6 are
differences of skyfire's tree, not of the pairing: the pattern of a rest element with a type
annotation (`...[args]: [unknown]`, 4 nodes) has a range that ends at the
end of the annotation, where typescript-estree's ends at the end of the
pattern (the pattern is paired with its binding pattern all the same),
and an object literal on the left of a compound assignment (`{} *= {}`,
which TypeScript rejects; 2 nodes) is an ObjectExpression, where
typescript-estree gives an ObjectPattern. With `TYPEINFO_NODE_MAPS` it
compares other recordings: the `src` folders of sfdx-core (90 files) and
source-deploy-retrieve (82 files): 74,864 and 57,543 of as many nodes
equal.

### The Rules and Their Helpers

`rules/tseslint/typeutil` ports what the 61 rules use of ts-api-utils
2.5.0 (`isThenableType`, `getWellKnownSymbolPropertyOfType`,
`isPropertyReadonlyInType`, `getCallSignaturesOfType`,
`typeConstituents`, `isTypeFlagSet` as `HasTypeFlags`, `isObjectFlagSet`,
`isFalsyType`, `isTrueLiteralType`, `isFalseLiteralType` and the
predicates), @typescript-eslint/type-utils 8.68.0
(`isBuiltinSymbolLike` and `isErrorLike`, `isReadonlyErrorLike`,
`getConstrainedTypeAtLocation`, `getContextualType`, `getDeclaration`,
`getTypeName`, `getTypeOfPropertyOfName`, `isUnsafeAssignment`,
`discriminateAnyType`, `isTypeFlagSet`, `isTypeAnyArrayType`,
`isTypeArrayTypeOrUnionOfArrayTypes` and the other predicates, the
`TypeOrValueSpecifier` matchers) and the plugin's `needsToBeAwaited`,
`FunctionSignature`, `isNumberLike`, `isStringLike`,
`matchesTypeOrBaseType`, `getConstraintInfo`, `getValueOfLiteralType`,
`isPossiblyFalsy`, `isPossiblyTruthy`, `isArrayMethodCallWithPredicate`,
`findTruthinessAssertedArgument` and `findTypeGuardAssertedArgument`
(`typeutil/assignment.go`, `typeutil/predicates.go`,
`typeutil/literals.go`, `typeutil/conditions.go`). `tsutil` has the
plugin's `getThisExpression`, `getParentFunctionNode`,
`isConditionalTest`, `getWrappingFixer`,
`isStrongPrecedenceNode` and `isWeakPrecedenceParent`
(`tsutil/wrapping_fixer.go`), and `getOperatorPrecedence` of TypeScript
node kinds (`tsutil/precedence.go`); no-unsafe-enum-comparison ports the
plugin's `enum-utils/shared`, and prefer-optional-chain its
`prefer-optional-chain-utils` (`compareNodes`, `gatherLogicalOperands`,
`analyzeChain`, `checkNullishAndReport`). The parser services
(`typeinfo.Services`) give `getTypeFromTypeNode`, `getContextualType`
and `getResolvedSignature` of an ESTree node, as typescript-eslint's do.
TypeScript's `Type.getConstraint`, which `isBuiltinSymbolLikeRecurser`,
no-base-to-string and non-nullable-type-assertion-style call, is the
checker's `getBaseConstraintOfType`; the ports call that. Differences
that come from TypeScript 7's API:

- Symbol names are not escaped (`__a` is `__a`, where TypeScript 5 has
  `___a`), and the names of properties named by unique symbols start with
  `"\xFE@"`, where TypeScript 5 starts them with `"__@"`; the ports compare
  names the TypeScript 7 way.
- TypeScript 7 does not record the package name of the files that module
  resolution finds (`program.sourceFileToPackageName`); a `package`
  specifier matches the package folder after the last `node_modules` of
  the declaration file's path. The base configuration sets no specifiers.
- `isInConstContext`'s call branch reads the check flags of the
  parameter's type's property through `GetTypeOfSymbol`, where
  ts-api-utils reads the symbol links that the checker has resolved.
- A property declared by a call (`Object.defineProperty`) exists only in
  JavaScript files, which the typed rules do not lint; the port does not
  check for one.
- A tuple type's `combinedFlags`, which no-unsafe-argument reads, is not
  exported; the port combines the `ElementFlags` of the tuple's elements,
  as TypeScript computes it.
- TypeScript 5's `true` and `false` types are intrinsic types whose
  `intrinsicName` is `"true"` and `"false"`, which ts-api-utils's
  `isTrueLiteralType` and the specifier matchers read; TypeScript 7's are
  literal types with a boolean value. `typeutil.IntrinsicName` gives
  them the names `"true"` and `"false"`.
- A literal type's value is a `jsnum.Number` or a `jsnum.PseudoBigInt`
  of a package internal to the compiler's module; `LiteralValue` reads
  them through reflection. TypeScript 7's `PseudoBigInt` gives zero as
  an empty `Base10Value`, where TypeScript 5 gives `"0"`, which
  `isFalsyType` compares; the port tests the value for zero.
- `symbol.name`, which no-unnecessary-condition compares with the text of
  a property (`this.#a`), is TypeScript's `symbolName`: the text of a
  private name. TypeScript 7's `Symbol.Name` of a private class member is
  `"\xFE#<id>@#a"`; `typeutil.SymbolName` gives the text, as
  `ast.SymbolName` does.
- The type predicate of a signature (`checker.getTypePredicateOfSignature`)
  has a kind and a parameter index; the fork exports the type of the kind
  (`tsapi.TypePredicateKind` and its constants), whose values the checker
  already gives through `TypePredicate.Kind`.

no-unsafe-return's `unsafeReturnThis` message puts backquotes around a
type name that already has them (``` ``any`` ```); the port reports the
same text as upstream, since the message comes from the catalog.

The 18 rules of batch C add these helpers and differences:

- naming-convention reads the type checker only for its `types` option;
  upstream calls `getParserServices(context, true)` and reads
  `program?.getCompilerOptions()`, so the rule runs without a program.
  `typeutil.GetParserServicesIfAvailable` gives the services or nil. The
  rule reads the options of the configuration (`context.options`) and
  applies its own default configuration only when there are none; the
  linter's `RuleContext.ConfiguredOptions` holds those options, since
  `Options` of a rule made with `RuleCreator` are merged with the
  catalog's `defaultOptions`. `naming_convention_utils.go` ports
  `naming-convention-utils`. `tsutil.RequiresQuotingForTarget` ports
  type-utils's `requiresQuoting(name, target)`: for a program whose
  `target` is ES5, TypeScript 5.9 checks names against its ES5 identifier
  tables, which TypeScript 7 does not have; the port carries TypeScript
  5.9.3's two tables. The format checks compare names with the results of
  `toUpperCase` and `toLowerCase`, which use Unicode's full case mappings;
  the port applies the full mappings of `SpecialCasing.txt` where Go's
  simple mapping differs (`ß`, `ﬁ`). Go's Unicode 15 tables lack the case
  pairs that Unicode 16 added (54 code points, such as U+019B and
  U+A7CB), which the Node.js 25 that runs sf has; for names with those
  characters the format checks may differ.
- TypeScript 7's symbols and signatures have no `getJsDocTags`, which
  no-deprecated reads. `typeutil.JSDocTags` (`typeutil/jsdoc.go`) gathers
  the tags as TypeScript 5.9's language service does
  (`getJsDocTagsOfDeclarations`, `getContextualJsDocTags`,
  `findBaseOfDeclaration` of `services.ts`; `getJsDocTagsFromDeclarations`,
  `getCommentDisplayParts`, `buildLinkParts` of `jsDoc.ts`; `getJSDocTags`,
  `getJSDocCommentsAndTags`, `getNextJSDocCommentLocation` of
  `utilities.ts`) on the JSDoc that TypeScript 7's parser attaches
  (`Node.JSDoc`): the tags of the last JSDoc comment at the declaration
  and at each location that `getNextJSDocCommentLocation` leads to,
  inherited from the extends and implements clauses when a declaration
  has none or has `@inheritDoc`, cached per symbol (empty while they are
  computed). It writes `{@link}` parts as `displayPartsToString` does,
  including the space TypeScript 5.9 adds after a link name it cannot
  resolve (`{@link missing }`). TypeScript 7's `GetNextJSDocCommentLocation`
  and the checker's `getAllJSDocTags` stop at the first location that has
  a comment, so the port does not use them. A `TypeError` that TypeScript
  5.9 throws in `findBaseOfDeclaration` for a member declaration without a
  symbol, which the rule catches (typescript-eslint issue 60024), gives no
  tags, as upstream.
- consistent-type-exports takes the module of `export * from` from the
  checker (`ResolveExternalModuleName`) where upstream calls
  `ts.resolveModuleName` with the program's compiler options; it counts
  only a module that is a source file of the program, since an ambient
  module (`declare module 'x'`) is not found by upstream's resolution.
  `typeutil.IsTypeOnlyImportOrExportDeclaration` ports TypeScript's
  function of that name.
- unbound-method's `nativelyBoundMembers` comes from the own properties of
  the JavaScript globals of the running Node.js; the port has the list of
  Node.js 25.2.1, which runs sf code-analyzer 5.16.0 here (147 functions).
- no-duplicate-type-constituents compares constituents with the rule's
  `isSameAstNode`, which compares the properties of two ESTree nodes
  except `range`, `loc` and `parent`; the port compares the fields of
  skyfire's node structs through reflection, without the embedded `Base`.
  no-redundant-type-constituents keeps its groups in the order in which
  keys are first added, as upstream's `Map`s do, and prints literal types
  as upstream does (JSON.stringify of a string, ECMAScript's number to
  string, a bigint as its decimal digits and `n`; TypeScript 7's empty
  `Base10Value` of zero as `0n`). no-mixed-enums compares the result of
  `getDesiredTypeForDefinition` with `ts.TypeFlags.Unknown`, which is 2 in
  TypeScript 5.9, the value of the rule's `AllowedType.Unknown`; the port
  compares it with `AllowedType.Unknown`, since TypeScript 7's flag values
  differ. no-unnecessary-type-arguments reads a declaration's
  `typeParameters` through `Node.TypeParameterList`.
- `tsutil` has the plugin's `forEachReturnStatement`
  (`tsutil/return_statements.go`, prefer-return-this-type) and
  `getMovedNodeCode` (`tsutil/moved_node_code.go`,
  no-unnecessary-template-expression). no-unnecessary-template-expression's
  `evenNumOfBackslashesRegExp` uses a lookbehind, which Go's regexp
  package does not have; the port counts the backslashes before each
  `` ` ``, `${` and final `$` instead. no-unnecessary-type-parameters
  compares the property lists it has visited by identity; the checker
  returns the list it keeps for a resolved type, so the port keys the
  visited lists by their first element's address and length. Upstream's
  `isMappedType` (`'typeParameter' in type`) holds for a mapped type once
  its members are resolved, which the rule does just before, so the port
  tests `ObjectFlagsMapped`; its `isOperatorType` (`'type' in type`) holds
  for index types (`keyof T`) and string mapping types (`Uppercase<T>`).
- prefer-readonly-parameter-types uses type-utils's `isTypeReadonly`
  (`typeutil.IsTypeReadonly` with `ReadonlynessOptions`,
  `typeutil/readonly.go`) and `isTypeBrandedLiteralLike`. type-utils's
  `getTypeOfPropertyOfType` recognizes properties named by a unique symbol
  or a private name by the prefixes `__@` and `__#`; the port tests
  TypeScript 7's `"\xFE@"` and `"\xFE#"`. `isTypeReadonly`'s
  `throw new Error('Unhandled type')` cannot be reached, since
  `isTypeReadonlyObject` always gives a result. Where its `nullThrows`
  would throw because `getTypeOfPropertyOfType` gives no type for a
  property, the port leaves the property out; no recorded or project case
  reaches it. prefer-readonly uses ts-api-utils's
  `isFunctionScopeBoundary` and `isAssignmentKind`, and type-utils's
  `typeIsOrHasBaseType` (`typeutil/scopes.go`); TypeScript's
  `Type.getBaseTypes` gives base types only for a class or interface type,
  so the port calls the checker's `GetBaseTypes` for those only.
  strict-void-return uses the plugin's `getBaseTypesOfClassMember`
  (`typeutil/class_members.go`) and `walkStatements`.

The 14 rules of batch D add these helpers and differences:

- `typeutil.ContainsAllTypesByName` ports type-utils's
  `containsAllTypesByName` (promise-function-async); TypeScript's
  `Type.getBaseTypes` gives base types only for a class or interface
  type, so the port calls the checker's `GetBaseTypes` for those only.
  `typeutil.IsFunctionLike` is TypeScript 5.9's `isFunctionLike`
  (return-await, prefer-includes); TypeScript 7 has no
  `JSDocFunctionType`, which TypeScript 5.9 also counts and which a
  TypeScript file's expressions are not inside. `tsutil` has the plugin's
  `isHigherPrecedenceThanAwait` (`tsutil/precedence.go`),
  `isStartOfArrowFunctionBody` (moved from no-unnecessary-type-assertion),
  `needsPrecedingSemicolon` (`tsutil/preceding_semicolon.go`, the
  plugin's copy of an earlier version of ESLint's function, without the
  checks of TypeScript declarations and of a declarator without an
  initializer that `astutils.NeedsPrecedingSemicolon` has) and
  `JSONStringify` (moved from no-redundant-type-constituents).
  require-await names functions with eslint-utils's
  `getFunctionNameWithKind` without the source code, as upstream calls it,
  so a computed method key is not named.
- prefer-includes and prefer-string-starts-ends-with parse regular
  expressions with the regexpp port (`rules/astutils/regexpp`), and
  prefer-regexp-exec validates and prints `RegExp(pattern)` with
  `engines/regex/jsregex` (V8's escaping of `source`). The three rules
  evaluate their operands with eslint-utils's `getStaticValue`
  (`astutils.GetStaticValue`), which now evaluates `RegExp(...)` and `new
  RegExp(...)`, as upstream's `callAllowed` list does (`new
  RegExp('bar').test(a)` is a recorded prefer-includes case); an invalid
  pattern or invalid flags give no value, as the constructor's error does
  upstream. `rules/astutils/testdata/static_values.json` has the 11 cases
  added for it, recorded with eslint-utils 4.10.1. Other rules that call
  `getStaticValue` now get a value for such expressions too, as upstream's
  do.
- dot-notation reads `noPropertyAccessFromIndexSignature` from the
  program's compiler options and the first modifier of the property's
  declaration that is not a decorator (typescript-estree's
  `getModifiers`). It compares a string literal key with the names of the
  object type's properties, which TypeScript 7 does not escape (see
  above).

Two upstream bugs the port does not reproduce (the cases are in
`rules/tseslint/testdata/differences/`, with `bug`):

- prefer-string-starts-ends-with's `parseRegExpText`
  (`dist/rules/prefer-string-starts-ends-with.js:176`) passes regexpp's
  `parsePattern` only the `u` flag, so the pattern of a regular expression
  with the `v` flag is parsed without unicode mode, where `\p{L}` is the
  characters `p{L}`: upstream reports `/^\p{L}a/v.test(s)` with the fix
  `s.startsWith("p{L}a")` and `s.match(/a\p{L}$/v) === null` with
  `!s.endsWith("ap{L}")`. The port parses the pattern with the `v` flag
  (`unicodeSets`), where `\p{L}` is a character set, so the pattern is not
  a string and there is no report.
- prefer-includes listens to `BinaryExpression > CallExpression.left >
  MemberExpression` and its optional chain variant
  (`dist/rules/prefer-includes.js:197`, `:201`), which also match a member
  access that is an argument of the compared call: for `f(a.indexOf) !==
  -1` upstream reports the comparison and fixes it to `f(a.includes)`.
  The port checks a member access that is the callee of the call.

Upstream rule errors the port does not reproduce (see Upstream Rule
Errors the Port Does Not Reproduce): only-throw-error throws for a thrown
identifier that no scope declares, and use-unknown-in-catch-callback-variable
for a rejection callback whose rest parameter is an empty tuple.

The rules that need `strictNullChecks` (strict-boolean-expressions,
no-unnecessary-condition, prefer-nullish-coalescing,
no-unnecessary-boolean-literal-compare, no-useless-default-assignment)
report `noStrictNullCheck` at line 0, column 0 without it, as upstream
does. ESLint gives that message an end at line 0, which the linter's
`Message` did not tell apart from a message without an end; `Message.HasEnd`
does now, and the rule tests give the recorded `endLine` 0. The engine
reports the location as line 1, column 1, without an end, as upstream's
does.

An upstream bug in a fix the port does not reproduce: prefer-optional-chain's
fix of a chain inside parentheses that the reported range leaves open
(`foo && (foo.bar && baz)`) removes the unmatched closing parentheses
after the range from the text of the logical expression at their offsets
in the file, and then slices that text at the end of the range, also an
offset in the file (`dist/rules/prefer-optional-chain-utils/analyzeChain.js:415-423`).
The offsets are right only when the expression starts the file, as in the
recorded cases; otherwise the fix keeps parentheses and drops text
(`let a;\nfoo && (foo.bar && baz);` gives `foo?.bar)`). The port
subtracts the start of the expression and gives `foo?.bar && baz`; the
cases are in `rules/tseslint/testdata/differences/prefer-optional-chain.json`.

An upstream bug the port does not reproduce: no-unnecessary-type-assertion
walks type arguments and signatures depth first (`typeContains`), which on
a recursive generic type gives new instantiations at each level until
JavaScript's call stack is exceeded. Upstream catches the RangeError in
`containsAny` (typescript-eslint issue 12705) but not in
`containsTypeVariable`, which then gives what the checker left behind
after the first overflow (on the recorded case it returns true at depth
2276). The port stops the walk at depth 1000: `containsAny` gives false,
as upstream, and `containsTypeVariable` goes on with the other branches,
which finds the type variable of the signature's parameter (the recorded
case passes).

### Measured Differences From TypeScript 5.9.3

On the recorded cases (whose fixture `tsconfig.json` sets `target`,
`lib` and `strict`) TypeScript 7 gives the results of TypeScript 5.9.3 for
all 2163 cases of the first 19 rules, for 2639 of the 2643 cases of
the 10 rules of batch B, for 17,967 of the 17,968 cases of the 18
rules of batch C, and for all 911 cases of the 14 rules of batch D; the
other 5 are 4 of switch-exhaustiveness-check, whose
missing cases follow the order of a union's constituents (below), and 1
of unbound-method, which reports the first constituent of a union whose
property is a method (below).
The fixtures folder has no
`node_modules`, so the `types: ["node", "react"]` of its `tsconfig.json`
are not found, for the recording and for the port alike.

On projects (below) the differences come from the lib files: TypeScript
7's `lib.dom.d.ts` references `es2015`, so a configuration without
`target` and `lib` (here because its `extends` names a package that is not
installed) has `Map`, `Set` and the iteration protocol, which TypeScript
5.9's ES5 lib does not. Examples, all no-unnecessary-type-assertion:

- `messageMap.get(key)!` with `messageMap: Map<string, DeployMessage[]>`
  (source-deploy-retrieve `src/client/metadataApiDeploy.ts:547`):
  TypeScript 5.9 gives `messageMap` the error type (`Map` is not
  declared), so the assertion is of `any` and is not reported; TypeScript
  7 gives `DeployMessage[]` (strict is off), and the port reports the
  unnecessary assertion.
- `REDIRECT_STATUS_CODES.has(obj.statusCode as number)` with a `Set`
  (`src/resolve/adapters/uiBundleValidation.ts:536`): TypeScript 5.9's
  callee is `any`, whose contextual type accepts the uncast `unknown`, so
  upstream reports a contextually unnecessary assertion; TypeScript 7's
  `Set<number>.has` does not accept `unknown`.
- `[...members].filter(member => !deletedHolders.has(member.split(DOT)[0]!))`
  (sfdx-git-delta `src/utils/changeSet.ts:218`): TypeScript 5.9 types
  the spread of a `Set` without the iteration protocol as `any`
  (contextually unnecessary); TypeScript 7 gives `string`
  (unnecessary).

These differences come from the TypeScript version, not from an upstream
bug, and they occur only when a configuration sets neither `target` nor
`lib`, here because its `extends` names a package that is not installed.
The port now reads TypeScript 5.9.3's ES5 lib files for such a
configuration (see Programs), and the two checkouts give sf's results
for all 61 typed rules together (Parity With sf). The counts of the lib
file differences below, and the rows of the two checkouts in the tables
of the first 4 rules and of batches A to D, are of the builds before
that change, which read TypeScript 7's lib files.

Without `TypeScript5Defaults` the port gives 15 of 32 violations equal on
sfdx-core, 2 of 13 on source-deploy-retrieve and 34 of 39 on
sfdx-git-delta (no `node_modules`), and the same results as with them on
the workspaces with `node_modules`, whose configurations set `strict`,
`target` and `lib`.

The 15 rules of batch A report many more violations on the two checkouts
of the lib files case (4,416 and 2,560 in sf), most of them uses of
values that TypeScript 5.9's ES5 lib leaves `any` or unresolved (`Map`,
`Set`, `Promise`, iterables), and the port reports 2,584 of them less
and 127 others. To check that the lib files are the only cause, copies
of the two checkouts were given TypeScript 5.9's four lib files as
program files (`noLib`, and the files `lib.es5.d.ts`, `lib.dom.d.ts`,
`lib.webworker.importscripts.d.ts`, `lib.scripthost.d.ts` of the
installed typescript 5.9.3 in `include`): sf gives the same 4,416 and
2,560 violations as on the checkouts, and the port gives the same, all
equal field by field.

That check found a difference of `IsSourceFileDefaultLibrary`, which
`isSymbolFromDefaultLibrary` (and so `isBuiltinSymbolLike`, `isErrorLike`
and the other built-in type checks) calls: TypeScript 5.9 counts a
declaration file with `/// <reference no-default-lib="true"/>` as a
default library, TypeScript 7 only the lib files the program loaded. The
fork's `tsapi` follows TypeScript 5.9 (see The tsapi Package); before
that change only-throw-error reported 41 throws of errors in those
copies (`throw new Error('Invalid LFS oid')`) and no-unsafe-call missed
one construction of a `Function` value, since `Error` and `Function` are
declared in such a file there.

Two other differences of TypeScript 7 change the batch A results on
projects (the first changes those of batch B too):

- The order in which the checker prints the constituents of a union
  type and the properties of some object types (object literal types of
  an array literal, intersections with mapped types). TypeScript 5.9
  orders union constituents by the order in which the checker created
  their types; TypeScript 7 sorts them by their flags, names and values
  (`CompareTypes`; string literal types by their text), which does not
  depend on the order of checking. Messages that print a type then
  differ, while the violation, its location and the rest of the message
  are the same; where the type is longer than the checker prints, the
  elided part (`... 5 more ...`) differs too. Examples: sfdx-core
  `src/global.ts:105` (no-unsafe-type-assertion),
  `'"PRODUCTION" | "DEVELOPMENT" | "DEMO" | "TEST"'` in sf and
  `'"DEMO" | "DEVELOPMENT" | "PRODUCTION" | "TEST"'` in the port;
  `src/util/findUppercaseKeys.ts:36` (no-unsafe-argument),
  ``` `{ [s: string]: unknown; } | ArrayLike<unknown>` ``` and
  ``` `ArrayLike<unknown> | { [s: string]: unknown; }` ```. Reproducing
  TypeScript 5.9's order would take the order in which TypeScript 5.9
  creates types, which TypeScript 7's checker does not follow.
- The inference of a type argument from the type of an `as` expression
  when that type is a union. With `declare function parse<T extends
  JsonMap = JsonMap>(data: string): T` and `type R = AnyJson & { id:
  string }` (`AnyJson` a union that includes `JsonMap`), the type of
  `parse(s)` in `parse(s) as R` is `JsonMap` (the default) in TypeScript
  5.9 and `JsonMap & { id: string; }` (the constituent of `R` that
  satisfies the constraint) in TypeScript 7. no-unsafe-type-assertion
  then reports the assertion in TypeScript 5.9 (`JsonMap` is not
  assignable to `R`) and not in TypeScript 7: sfdx-core with its
  dependencies, `src/org/authInfo.ts:1539` and `:1547` (`parseJsonMap`
  of @salesforce/kit).

switch-exhaustiveness-check lists the cases that a switch statement
misses in the order of the constituents of the discriminant's union type
(`unionConstituents`), in its message and in its suggestion's fix. That
order is the one above: TypeScript 5.9 orders the constituents of a union
by type id, the order in which the checker created the types, and
TypeScript 7 sorts them by their flags and then by their names and values
(`CompareTypes` in `internal/checker/utilities.go`), whatever the order of
checking. `declare const value: boolean | 1` without a `case 1` and a
`case true` gives `true | 1` in TypeScript 5.9 and `1 | true` in
TypeScript 7; `type Day = 'Monday' | 'Tuesday' | ...` gives the days in
the order of the declaration in TypeScript 5.9 and in alphabetical order
in TypeScript 7; the union that `typeof x` compares with (sfdx-core
`src/logger/logger.ts:516`) gives `"bigint" | "boolean" | "symbol" |
"undefined" | "object" | "function"` in TypeScript 5.9, the order of the
checker's list, and `"bigint" | "boolean" | "function" | "object" |
"symbol" | "undefined"` in TypeScript 7. Four recorded cases differ this
way (`rules/tseslint/testdata/differences/switch-exhaustiveness-check.json`).
TypeScript 7 exports a type's id (`Type.Id`), and sorting the
constituents by it would give the recorded cases' order; but a checker
creates a literal type when a file first needs it, the port lints the
files of a program on its checkers in parallel, and which of the files
that share a checker is checked first varies between runs, so the order
of ids, and with it the port's output, could vary too. The port keeps
TypeScript 7's order.

The 10 rules of batch B on the two checkouts of the lib files case
differ by 302 violations of sf and 97 of the port, all of the lib files:
`Map`, `Set` and `Promise` are undeclared in TypeScript 5.9's ES5 lib, so
their values are `any`, which strict-boolean-expressions reports as
`conditionErrorAny` and no-unnecessary-condition leaves alone, while in
TypeScript 7 they are objects. Example: `hit` of `const hit =
ForceIgnore.findCache.get(absPath)` with a `Map` (source-deploy-retrieve
`src/resolve/forceIgnore.ts:108`, `if (hit && ...)`): TypeScript 5.9 gives
`Unexpected any value in conditional` and nothing of
no-unnecessary-condition; TypeScript 7 gives `Unexpected object value in
conditional` and `Unnecessary conditional, value is always truthy` (strict
is off, so the type of `get` has no `undefined`). With TypeScript 5.9's lib
files as program files (the copies of Measured Differences above), sf
and the port give the same 1,347 and 269 violations, all equal field by
field.

The order of a union's constituents changes the results of two rules of
batch C as well:

- no-redundant-type-constituents names the literals of a union that a
  type reference names (`type A = 'b' | 'a'; type B = A | string`) in the
  order of the union's constituents, in its `literalOverridden` and
  `primitiveOverridden` messages, and reports the overridden literals of
  a union grouped by primitive type in that order. TypeScript 5.9 gives
  `"b" | "a" is overridden by string`, TypeScript 7 `"a" | "b"`; for `type
  A = 1 | 'x' | true | 2n` in a union with the four primitives, TypeScript
  5.9 reports `true`, `1`, `"x"`, `2n` and TypeScript 7 `"x"`, `1`, `2n`,
  `true`. All recorded upstream cases give the same results; three cases
  written for the port differ this way
  (`rules/tseslint/testdata/differences/no-redundant-type-constituents.json`),
  and one violation on sfdx-hardis
  (`src/common/utils/usageEntitlementsUtils.ts:50`: `"Daily" | "Weekly" |
  "Fortnightly" | ...` in sf, in alphabetical order in the port).
- unbound-method reports the first constituent of a union whose property
  is a method. For `const { floor } = cond ? new Foo() : Math` (Foo's
  `floor` a property set to a function expression), TypeScript 5.9 gives
  `Math` first and upstream reports `unboundWithoutThisAnnotation`;
  TypeScript 7 gives `Foo` first and the port reports `unbound`
  (`rules/tseslint/testdata/differences/unbound-method.json`).

prefer-readonly's `getTypeToClassRelation` also takes the first
constituent of a union (`type.types[0]`), but only for a union of classes
and instances, since another union does not allow access to a private
member; no difference was found on the recorded cases or on cases written
to test it.

The 18 rules of batch C on the two checkouts of the lib files case differ
by 7 violations of sf and 121 of the port, all of the lib files. Examples:
`'Iterable' is an 'error' type that acts as 'any' and overrides all other
types in this union type` (no-redundant-type-constituents,
source-deploy-retrieve `src/collections/lazyCollection.ts:18`): `Iterable`
is not declared in TypeScript 5.9's ES5 lib; prefer-readonly-parameter-types
reports 117 parameters in the port whose types (`Map`, `Set`, iterables)
are error types, which it counts as read only, in TypeScript 5.9. With
TypeScript 5.9's lib files as program files (the copies above), sf and
the port give the same 644 and 408 violations, all equal field by field.

The 14 rules of batch D on the two checkouts of the lib files case differ
by 11 violations of sf and 12 of the port, all of the lib files (see
Parity With sf for examples). With TypeScript 5.9's lib files as program
files, sf and the port give the same 54 and 71 violations, all equal
field by field. No difference of TypeScript 7's order of union
constituents or of its inference was found for batch D.

### Parity With sf

`sf code-analyzer run -r eslint:@typescript-eslint/<rule>` (the four
rules) `--include-fixes --include-suggestions`, compared field by field
(`-f out.json`); the port under `systemd-run --user --scope -p
MemoryMax=16G`; time and maximum resident set from `/usr/bin/time -v`, on
the 28-processor machine. "deps" are copies of the projects with their
dependencies installed (`yarn install --ignore-scripts`, `npm ci
--ignore-scripts`), so that the `extends` and `types` of their
configurations resolve; the other workspaces are the checkouts.

| Workspace | Files | sf violations | Equal | Only sf | Only port | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 32 | 32 | 0 | 0 | 8.6 s, 1.24 GB | 0.19 s, 201 MB |
| source-deploy-retrieve `src` | 82 | 13 | 11 | 2 | 8 | 8.2 s, 1.30 GB | 0.20 s, 208 MB |
| sfdx-git-delta `src` | 105 | 39 | 35 | 4 | 2 | 8.2 s, 1.21 GB | 0.21 s, 190 MB |
| sfdx-core `src` (deps) | 90 | 1 | 1 | 0 | 0 | 9.2 s, 1.49 GB | 0.31 s, 367 MB |
| source-deploy-retrieve `src` (deps) | 82 | 8 | 8 | 0 | 0 | 9.2 s, 1.42 GB | 0.31 s, 341 MB |
| sfdx-git-delta `src` (deps) | 105 | 31 | 31 | 0 | 0 | 9.2 s, 1.39 GB | 0.24 s, 363 MB |
| sfdx-core `test` (deps) | 67 | 0 | 0 | 0 | 0 | 10.2 s, 1.55 GB | 0.38 s, 426 MB |
| source-deploy-retrieve `test` (deps) | 127 | 11 | 11 | 0 | 0 | 12.3 s, 1.90 GB | 1.35 s, 596 MB |
| sfdx-hardis `src` (installed) | 530 | 134 | 134 | 0 | 0 | 19.3 s, 2.50 GB | 1.26 s, 1.34 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 181 | 181 | 0 | 0 | 21.3 s, 2.30 GB | 0.88 s, 882 MB |
| apex-mutation-testing `src` (installed) | 64 | 14 | 14 | 0 | 0 | 8.3 s, 1.31 GB | 0.27 s, 281 MB |

The 16 differences are those of the lib files (above). sf's times include
its start-up of about 6 s. A build with the race detector gives the same
134 violations on sfdx-hardis without a race report.

The 15 rules of batch A, the same way, on the same workspaces, and on the
two copies with TypeScript 5.9's lib files as program files (see Measured
Differences):

| Workspace | Files | sf violations | Equal | Only sf | Only port | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 6,182 | 6,172 | 10 | 10 | 19.3 s, 1.23 GB | 0.25 s, 206 MB |
| source-deploy-retrieve `src` | 82 | 4,416 | 3,167 | 1,249 | 77 | 13.8 s, 1.26 GB | 0.23 s, 213 MB |
| sfdx-git-delta `src` | 105 | 2,560 | 1,225 | 1,335 | 50 | 12.6 s, 1.24 GB | 0.21 s, 179 MB |
| sfdx-core `src` (deps) | 90 | 175 | 169 | 6 | 4 | 10.4 s, 1.50 GB | 0.37 s, 376 MB |
| source-deploy-retrieve `src` (deps) | 82 | 83 | 81 | 2 | 2 | 10.6 s, 1.40 GB | 0.30 s, 336 MB |
| sfdx-git-delta `src` (deps) | 105 | 41 | 40 | 1 | 1 | 9.7 s, 1.40 GB | 0.23 s, 348 MB |
| sfdx-core `test` (deps) | 67 | 284 | 284 | 0 | 0 | 19.1 s, 1.47 GB | 0.42 s, 435 MB |
| source-deploy-retrieve `test` (deps) | 127 | 285 | 285 | 0 | 0 | 25.7 s, 1.73 GB | 1.29 s, 561 MB |
| sfdx-hardis `src` (installed) | 530 | 19,952 | 19,904 | 48 | 48 | 43.1 s, 2.45 GB | 1.82 s, 1.33 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 10,700 | 10,676 | 24 | 24 | 43.6 s, 2.21 GB | 0.99 s, 924 MB |
| apex-mutation-testing `src` (installed) | 64 | 47 | 46 | 1 | 1 | 20.7 s, 1.28 GB | 0.23 s, 271 MB |
| source-deploy-retrieve `src`, TypeScript 5.9 lib files | 82 | 4,416 | 4,416 | 0 | 0 | 17.8 s, 1.29 GB | 0.25 s, 206 MB |
| sfdx-git-delta `src`, TypeScript 5.9 lib files | 105 | 2,560 | 2,560 | 0 | 0 | 14.1 s, 1.24 GB | 0.21 s, 176 MB |

All 15 rules report violations here (no-unsafe-member-access 20,449 in
sf, no-unsafe-assignment 9,411, no-unsafe-call 7,849, no-unsafe-argument
3,362, no-unsafe-type-assertion 1,836, no-unsafe-return 1,589,
no-base-to-string 82, restrict-template-expressions 57, no-implied-eval
26, use-unknown-in-catch-callback-variable 25,
prefer-promise-reject-errors 22, only-throw-error 7,
restrict-plus-operands 7, no-unsafe-enum-comparison 3), with 26
suggestions and no fixes. Of the differences, 90 pairs have the same rule
and location and differ only in the order of the printed types (sfdx-core
`src` 10, its deps copy 4, source-deploy-retrieve deps 2, sfdx-git-delta
deps 1, sfdx-hardis 48, vscode-sfdx-hardis 24, apex-mutation-testing 1);
the 2 others of sfdx-core with its dependencies are the inference of a
type argument; those of the two checkouts without dependencies are those
of the lib files, which the copies with TypeScript 5.9's lib files
remove.

The 10 rules of batch B, the same way, on the same thirteen workspaces:

| Workspace | Files | sf violations | Equal | Only sf | Only port | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 1,156 | 1,155 | 1 | 1 | 16.1 s, 1.26 GB | 0.35 s, 226 MB |
| source-deploy-retrieve `src` | 82 | 1,347 | 1,178 | 169 | 87 | 11.8 s, 1.26 GB | 0.51 s, 241 MB |
| sfdx-git-delta `src` | 105 | 269 | 136 | 133 | 10 | 9.6 s, 1.22 GB | 0.62 s, 238 MB |
| sfdx-core `src` (deps) | 90 | 490 | 488 | 2 | 2 | 26.1 s, 1.28 GB | 0.81 s, 361 MB |
| source-deploy-retrieve `src` (deps) | 82 | 417 | 417 | 0 | 0 | 18.1 s, 1.42 GB | 0.73 s, 393 MB |
| sfdx-git-delta `src` (deps) | 105 | 111 | 110 | 1 | 1 | 48.5 s, 1.20 GB | 0.44 s, 369 MB |
| sfdx-core `test` (deps) | 67 | 86 | 86 | 0 | 0 | 28.2 s, 1.44 GB | 0.75 s, 430 MB |
| source-deploy-retrieve `test` (deps) | 127 | 364 | 364 | 0 | 0 | 31.6 s, 1.71 GB | 2.73 s, 581 MB |
| sfdx-hardis `src` (installed) | 530 | 11,846 | 11,845 | 1 | 1 | 53.8 s, 3.11 GB | 3.28 s, 1.32 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 4,608 | 4,608 | 0 | 0 | 35.4 s, 2.19 GB | 2.24 s, 955 MB |
| apex-mutation-testing `src` (installed) | 64 | 97 | 96 | 1 | 1 | 13.7 s, 1.34 GB | 0.46 s, 304 MB |
| source-deploy-retrieve `src`, TypeScript 5.9 lib files | 82 | 1,347 | 1,347 | 0 | 0 | 14.4 s, 1.29 GB | 0.39 s, 242 MB |
| sfdx-git-delta `src`, TypeScript 5.9 lib files | 105 | 269 | 269 | 0 | 0 | 13.9 s, 1.19 GB | 0.42 s, 191 MB |

On the eleven workspaces sf reports 20,791 violations
(strict-boolean-expressions 11,746, prefer-nullish-coalescing 5,343,
no-unnecessary-condition 2,413, no-unnecessary-boolean-literal-compare
355, no-confusing-void-expression 327, prefer-optional-chain 263,
no-useless-default-assignment 192, non-nullable-type-assertion-style 129,
switch-exhaustiveness-check 23; no-meaningless-void-operator none), with
782 fixes and 25,267 suggestions. Of the differences, 6 pairs have the
same rule and location and differ only in the order of the cases that
switch-exhaustiveness-check lists, in the message and the suggestion
(sfdx-core `src` 1, its deps copy 2, sfdx-git-delta deps 1, sfdx-hardis 1,
apex-mutation-testing 1); the others, of the two checkouts without
dependencies, are those of the lib files, which the copies with
TypeScript 5.9's lib files remove (see Measured Differences). The 880
`noStrictNullCheck` reports of the files whose configuration leaves
`strict` off (sfdx-core and source-deploy-retrieve without dependencies,
whose `extends` is not found, 860, and 20 in source-deploy-retrieve's
`test`) are equal, at line 1, column 1. sf's times include its start-up of about
6 s.

The 18 rules of batch C, the same way, on the same thirteen workspaces:

| Workspace | Files | sf violations | Equal | Only sf | Only port | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 1,028 | 1,028 | 0 | 0 | 9.2 s, 1.27 GB | 0.23 s, 200 MB |
| source-deploy-retrieve `src` | 82 | 644 | 642 | 2 | 36 | 8.3 s, 1.24 GB | 0.21 s, 210 MB |
| sfdx-git-delta `src` | 105 | 408 | 403 | 5 | 85 | 8.2 s, 1.24 GB | 0.23 s, 198 MB |
| sfdx-core `src` (deps) | 90 | 1,162 | 1,162 | 0 | 0 | 10.3 s, 1.53 GB | 0.38 s, 361 MB |
| source-deploy-retrieve `src` (deps) | 82 | 794 | 794 | 0 | 0 | 23.8 s, 1.26 GB | 0.32 s, 341 MB |
| sfdx-git-delta `src` (deps) | 105 | 560 | 560 | 0 | 0 | 13.1 s, 1.35 GB | 0.24 s, 352 MB |
| sfdx-core `test` (deps) | 67 | 725 | 725 | 0 | 0 | 14.4 s, 1.53 GB | 0.41 s, 458 MB |
| source-deploy-retrieve `test` (deps) | 127 | 380 | 380 | 0 | 0 | 14.8 s, 1.75 GB | 1.34 s, 569 MB |
| sfdx-hardis `src` (installed) | 530 | 6,508 | 6,507 | 1 | 1 | 25.6 s, 2.70 GB | 1.72 s, 1.28 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 2,249 | 2,249 | 0 | 0 | 23.3 s, 2.18 GB | 0.92 s, 895 MB |
| apex-mutation-testing `src` (installed) | 64 | 531 | 531 | 0 | 0 | 9.3 s, 1.33 GB | 0.23 s, 286 MB |
| source-deploy-retrieve `src`, TypeScript 5.9 lib files | 82 | 644 | 644 | 0 | 0 | 9.3 s, 1.24 GB | 0.23 s, 207 MB |
| sfdx-git-delta `src`, TypeScript 5.9 lib files | 105 | 408 | 408 | 0 | 0 | 8.3 s, 1.20 GB | 0.22 s, 177 MB |

On the eleven workspaces sf reports 14,989 violations
(prefer-readonly-parameter-types 8,722, naming-convention 4,799,
prefer-readonly 321, no-deprecated 307, strict-void-return 216,
no-unnecessary-type-conversion 202, no-redundant-type-constituents 155,
consistent-type-exports 73, no-unnecessary-type-arguments 49,
no-unnecessary-template-expression 48, no-unnecessary-type-parameters 44,
prefer-return-this-type 24, unbound-method 19, no-unnecessary-qualifier 8,
prefer-reduce-type-parameter 2; no-duplicate-type-constituents,
no-mixed-enums and related-getter-setter-pairs none), with 525 fixes and
646 suggestions. Of the differences, 1 pair has the same rule and location
and differs only in the order of the literals that
no-redundant-type-constituents lists (sfdx-hardis, see Measured
Differences); the others, of the two checkouts without dependencies, are
those of the lib files (sf: no-redundant-type-constituents 6,
strict-void-return 1; port: prefer-readonly-parameter-types 117,
strict-void-return 3, no-unnecessary-type-conversion 1), which the copies
with TypeScript 5.9's lib files remove. The first run of the port stopped
the engine with a nil pointer error of no-deprecated on `import.meta.url`
in sfdx-git-delta, sfdx-hardis and apex-mutation-testing (see The Node
Maps); the table is of the run after the fix. sf's times include its
start-up of about 6 s.

The 14 rules of batch D, the same way, on the same thirteen workspaces:

| Workspace | Files | sf violations | Equal | Only sf | Only port | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 87 | 87 | 0 | 0 | 14.3 s, 1.25 GB | 0.21 s, 207 MB |
| source-deploy-retrieve `src` | 82 | 54 | 49 | 5 | 8 | 12.9 s, 1.28 GB | 0.24 s, 231 MB |
| sfdx-git-delta `src` | 105 | 71 | 65 | 6 | 4 | 8.3 s, 1.24 GB | 0.18 s, 203 MB |
| sfdx-core `src` (deps) | 90 | 80 | 80 | 0 | 0 | 9.4 s, 1.45 GB | 0.37 s, 376 MB |
| source-deploy-retrieve `src` (deps) | 82 | 54 | 54 | 0 | 0 | 9.2 s, 1.42 GB | 0.39 s, 413 MB |
| sfdx-git-delta `src` (deps) | 105 | 69 | 69 | 0 | 0 | 9.5 s, 1.39 GB | 0.32 s, 347 MB |
| sfdx-core `test` (deps) | 67 | 223 | 223 | 0 | 0 | 9.5 s, 1.46 GB | 0.38 s, 429 MB |
| source-deploy-retrieve `test` (deps) | 127 | 74 | 74 | 0 | 0 | 13.1 s, 1.80 GB | 1.32 s, 551 MB |
| sfdx-hardis `src` (installed) | 530 | 912 | 912 | 0 | 0 | 21.5 s, 2.49 GB | 1.44 s, 1.29 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 515 | 515 | 0 | 0 | 21.4 s, 2.47 GB | 0.78 s, 877 MB |
| apex-mutation-testing `src` (installed) | 64 | 31 | 31 | 0 | 0 | 8.3 s, 1.29 GB | 0.20 s, 272 MB |
| source-deploy-retrieve `src`, TypeScript 5.9 lib files | 82 | 54 | 54 | 0 | 0 | 10.1 s, 1.23 GB | 0.17 s, 215 MB |
| sfdx-git-delta `src`, TypeScript 5.9 lib files | 105 | 71 | 71 | 0 | 0 | 11.0 s, 1.26 GB | 0.17 s, 184 MB |

On the eleven workspaces sf reports 2,170 violations
(prefer-destructuring 580, require-await 496, promise-function-async 314,
dot-notation 247, prefer-regexp-exec 168, return-await 165,
consistent-return 117, prefer-includes 27, prefer-string-starts-ends-with
21, require-array-sort-compare 14, prefer-find 13, no-misused-spread 7,
no-array-delete 1; no-for-in-array none), with 1,150 fixes and 513
suggestions, and the port 2,171; 2,159 are equal. The differences are
those of the lib files on the two checkouts without `target` and `lib`
(sf: require-array-sort-compare 7, require-await 4; port:
prefer-destructuring 9, promise-function-async 2, prefer-regexp-exec 1),
which the copies with TypeScript 5.9's lib files remove. Examples:
`[...members].sort()` with `members` from a `Map` of sets
(source-deploy-retrieve `src/collections/componentSet.ts:494`): in
TypeScript 5.9's ES5 lib `Map` is not declared, so the spread is `any[]`,
not an array of strings, and require-array-sort-compare reports it;
TypeScript 7 gives `string[]`, which `ignoreStringArrays` leaves alone.
`listMdQuery.folder = q[1]` with `q` the result of `RegExp.exec`
(`src/resolve/connectionResolver.ts:217`): the ES5 lib's arrays have no
`Symbol.iterator`, so prefer-destructuring does not report the index
access, and TypeScript 7's arrays do. `async (replacement) => new
Promise(...)` (`src/client/metadataApiDeploy.ts:230`): `Promise` is not
declared in the ES5 lib, so the returned value is not a thenable and
require-await reports the function. sf's times include its start-up of
about 6 s.

All 61 typed rules together, one run of sf and one of the port per
workspace, on the eleven workspaces:

| Workspace | Files | sf violations | port violations | Equal | sf time, RSS | port time, RSS |
|---|---|---|---|---|---|---|
| sfdx-core `src` | 90 | 8,485 | 8,485 | 8,474 | 14.6 s, 1.31 GB | 0.60 s, 217 MB |
| source-deploy-retrieve `src` | 82 | 6,474 | 6,474 | 6,474 | 12.3 s, 1.31 GB | 0.36 s, 207 MB |
| sfdx-git-delta `src` | 105 | 3,347 | 3,347 | 3,347 | 10.9 s, 1.30 GB | 0.29 s, 176 MB |
| sfdx-core `src` (deps) | 90 | 1,908 | 1,906 | 1,900 | 11.4 s, 1.56 GB | 0.63 s, 393 MB |
| source-deploy-retrieve `src` (deps) | 82 | 1,356 | 1,356 | 1,354 | 11.4 s, 1.47 GB | 0.52 s, 348 MB |
| sfdx-git-delta `src` (deps) | 105 | 812 | 812 | 810 | 15.0 s, 1.31 GB | 0.36 s, 350 MB |
| sfdx-core `test` (deps) | 67 | 1,318 | 1,318 | 1,318 | 11.9 s, 1.56 GB | 1.01 s, 473 MB |
| source-deploy-retrieve `test` (deps) | 127 | 1,114 | 1,114 | 1,114 | 14.4 s, 1.88 GB | 1.99 s, 629 MB |
| sfdx-hardis `src` (installed) | 530 | 39,352 | 39,352 | 39,302 | 39.7 s, 2.56 GB | 4.47 s, 1.46 GB |
| vscode-sfdx-hardis `src` (installed) | 241 | 18,253 | 18,253 | 18,229 | 36.9 s, 2.37 GB | 2.31 s, 949 MB |
| apex-mutation-testing `src` (installed) | 64 | 720 | 720 | 718 | 22.5 s, 1.23 GB | 0.39 s, 296 MB |

sf reports 83,139 violations and the port 83,137; 83,040 are equal. The
rows of source-deploy-retrieve and sfdx-git-delta are of the build that
reads TypeScript 5.9.3's ES5 lib files (see Programs); the build before
it, which read TypeScript 7's lib files, gave 5,263 violations there
(5,047 equal) and 2,015 (1,864 equal), and the same results as the new
build, violation for violation, on the other nine workspaces, whose
configurations set `target` or `lib`. The results of that earlier build
were, violation for violation, the union of its runs of the five groups
of rules (the first 4 and batches A, B, C and D). sf's are the union of
its separate runs except for 6 violations whose messages print a union
type in another order (5 of no-unsafe-type-assertion and 1 of
switch-exhaustiveness-check, sfdx-core
`src/org/scratchOrgLifecycleEvents.ts:52` and sfdx-hardis): TypeScript
5.9 orders a union's constituents by the order in which its checker
created their types, which depends on the rules that ran before (see
Measured Differences). The differences between sf and the port are on
the nine workspaces other than the two checkouts without `target` and
`lib`: 97 pairs with the same rule and location whose messages differ in
the order of the printed types or switch cases, and the 2 violations of
no-unsafe-type-assertion that TypeScript 7's inference removes (sfdx-core
with its dependencies). The two checkouts have none.

`-r eslint` on salesforcedx-vscode gives the same output, byte for byte,
with the build that reads TypeScript 5.9.3's ES5 lib files as with the
build before it (5,710,780 violations; 6 min 3 s, 7.33 GB before and
6 min 2 s, 8.98 GB after, one run each, with a machine load average of
28 to 34 from other processes). 4 of its 98 `tsconfig.json` files set
neither `target` nor `lib`: two include no files, and the other two are
the fixtures of `packages/eslint-local-rules/test/fixtures/no-pass-through-exports`
(6 files of exports), whose violations do not depend on the lib files.

## Memory

`run -w . -r eslint` on salesforcedx-vscode (5,967 files to scan, 126 MB,
with 14 minified bundles of 2.1 to 8.2 MB in `dist` folders) exceeded a
memory limit of 16 GB after 22 s with the build of `b1bf8ff`. The run
reports 5,684,740 violations. Four causes, each fixed:

1. The files ran on one worker per processor (28) without a bound on
   their size, and the files are in path order, so the bundles of a
   package ran at the same time. Linting
   `packages/salesforcedx-vscode-apex-testing/dist/web/index.js` (4.5 MB,
   341,895 messages) alone takes 20 to 40 s and a Go heap of up to 2.5 GB
   (tokens, tree, code path steps, scopes and the token index). The 14
   bundles take 248 s of the 410 s that linting all files one at a time
   takes. `lintInParallel` (`run.go`) now holds at most `sourceBudget`
   (8 MB) of source at a time and runs a larger file alone
   (`engineapi.ByteBudget`, as the PMD and CPD engines do). It starts the
   files in order of decreasing size, so that the bundles waiting for the
   budget do not hold back the small files after them; the results are
   kept in file order. With a budget of 16 MB the linting still reached
   a heap of 9.4 GB. With 8 MB and the files started in path order, the
   run took 5 min 27 s, with 2.3 processors busy on average; started
   largest first, 3 min 56 s.
2. `NewSourceCode` copied each token of the tree into a new `Token`: 162
   MB for the bundle above, beside the tree's 149 MB. The token store now
   holds pointers to the tree's tokens, as ESLint's holds the objects of
   `ast.tokens` (`linter.Token` and `ast.Token` have the same fields).
3. The JSON output file (3.49 GB) was built as a `ConfigObject` for each
   violation (5.4 GB at the time of a heap profile) and then as one
   string, which `os.WriteFile` copied into a byte slice. With the budget
   of cause 1 alone, the run took 24.5 GB. `toJSONResultsOutput` now
   gives the violations as a `jsonArray` whose objects are built as they
   are written, and `resultsFileWriter` writes the JSON format to the file
   through a buffer as it is produced (`RunResults.WriteFormattedOutput`).
   The other formats are written as before.
4. Without `-f`, the table view built a `ConfigObject` and a map of cells
   for each violation and the whole text of the table as one string. The
   widest message (`prefer-named-capture-group`'s, which quotes a regular
   expression of `packages/salesforcedx-vscode-lwc/dist/lwcServer.js`) has
   16,201 characters, and each line of the plain table (@oclif/table
   renders a plain table from 10,000 rows) is padded to the width of every
   column: 93,564,552,372 bytes for the 5,684,740 rows, which sf would
   also write, one line at a time. `resultsTableDisplayer` now gives the rows
   one at a time (`TableOptions.Row`), and `writeTable` computes the cells
   of the rows once for the column widths and again to write them, in
   parts of 64 KB.
5. With `--view detail`, the detail view built the styled text of every
   violation, joined the texts into one string of 1.66 GB and copied it to
   add the line break of `DisplayLog`. Upstream's `ResultsDetailDisplayer`
   also joins the styled violations with blank lines and passes the result
   to one `displayLog`, which writes it followed by a line break; nothing
   is written between the violations. `resultsDetailDisplayer` now passes
   each styled violation and the blank lines between them to
   `Display.DisplayLogParts`, and `uxDisplay` writes them in parts of
   64 KB followed by the line break, so the bytes written are the same.
6. The build of `6cd69df` runs the four typed typescript-eslint rules
   with TypeScript's Go checker and exceeds 16 GB after 57 to 69 s, at
   about 35% of the files. `runFiles` built the program of a project on its first
   file and dropped it after its last, but `lintInParallel` started the
   files of the whole workspace largest first, so the files of the 77
   projects (`tsconfig.json` files, with their `node_modules`) were
   interleaved and the smallest file of each project came near the end:
   65 programs were kept at the same time, and the first program was
   dropped 16 s after the first was built, when the last programs had
   been built. Building a program takes at most 130 ms here; its memory
   is mostly the types that its 4 checkers compute for the files linted
   with it. With a limit of 40 GB, `-r eslint` took 33.7 GB; the four
   typed rules alone took 27.7 GB, and `-r eslint` without them 8.8 GB.
   `lintInParallel` now takes the TypeScript files that need a program
   as a group per project: a group opens when its first file starts and
   closes, dropping the program, after its last file has been linted, and
   at most `maxPrograms` (2) groups are open at a time. A worker takes
   the largest of the files that can start: the next file that needs no
   program (JavaScript files, and TypeScript files when no typed rule
   runs), the next file of each open group, and the first file of the
   next group when fewer than 2 are open. A worker that finds no file it
   can start, because 2 groups are open and all their files have
   started, waits for a group to close; the files of those groups are
   being linted by other workers, which do not wait for it, so the run
   cannot stop there. The program was also kept to the end of the run
   when a file of its project could not be read or its configuration
   lookup failed, since such a file returned before it counted itself as
   linted; a group now closes when every file's call returns.

   With the four typed rules alone (`-f out.json`, limit 40 GB, 28
   processors), by the number of programs kept at a time:

   | Programs at a time | Time | Maximum resident set |
   |---|---|---|
   | all (before: 65 at once) | 38 s | 27.7 GB |
   | 1 | 34 s | 3.9 GB |
   | 2 | 38 s | 4.0 GB |
   | 4 | 44 s | 6.3 GB |
   | 8 | 39 s | 6.5 GB |
   | no limit, files grouped (52 at once) | 36 s | 23.1 GB |

   With `-r eslint`: 2 programs, 4 min 10 s and 8.3 GB; 4, 4 min 29 s and
   8.0 GB; 8, 4 min 53 s and 8.5 GB; 2 programs of 8 checkers each, 4 min
   10 s and 8.7 GB. The results of all these runs are those of the build
   before the change.

Now, with a limit of 16 GB on the 28-processor machine:

| Run | Time | Maximum resident set |
|---|---|---|
| `-r eslint -f out.json`, before | killed after 22 s | 16.0 GB |
| `-r eslint -f out.json`, after | 3 min 56 s | 7.7 GB |
| `-r eslint` (table view), after | 5 min 33 s | 7.1 GB |

The detail view was changed later, with the build of `6cd69df`, whose
linting of salesforcedx-vscode with `-r eslint` exceeds 16 GB (killed
after 57 s, at 34.8% of the files) and reaches 35 GB with a limit of
40 GB; the run reports 5,682,161 violations. The detail view writes
1,659,354,176 bytes. With a limit of 40 GB, sampling the resident set of
the plugin every 0.1 s:

| `-r eslint --view detail` | Time | Maximum resident set | Resident set while the view runs |
|---|---|---|---|
| before | 4 min 55 s | 35.1 GB | rises from 5.5 GB to 10.3 GB in 44 s |
| after | 4 min 42 s | 34.7 GB | falls from 7.4 GB to 4.7 GB in 33 s |

The output of the two builds is the same except for the name of the log
file and the times in it, and so is the detail view of `-r eslint`,
`-r Recommended` and `-r all` on aura (332,995, 64,745 and 345,439
violations) and lwc-recipes (423, 425 and 4,358 violations).

With cause 6 fixed, `-r eslint` on salesforcedx-vscode, the build before
the change with a limit of 16 GB and then 40 GB, the build after with 16
GB:

| Run | Time | Maximum resident set |
|---|---|---|
| `-f out.json`, before, 16 GB | killed after 69 s, at 35.1% | 16.0 GB |
| `-f out.json`, before, 40 GB | 5 min 33 s | 33.7 GB |
| `-f out.json`, after | 4 min 29 s | 8.1 GB |
| table view, before, 40 GB | 8 min 20 s | 31.2 GB |
| table view, after | 7 min 25 s | 9.1 GB |

The table view (93,522,114,934 bytes) was read by `grep` and `sha256sum`,
which limit how fast it is written; with a second pipeline that hashes
all but its first and last MB, both builds took 11 min 30 s (35.6 GB
before, 7.5 GB after). The JSON files of the two builds are the same
(5,682,161 violations), and so are the table views except for the name of
the log file and the time of the engine's log message.

The results of `-r eslint` on sf-plugin-use-example,
declarative-lookup-rollup-summaries, Nonprofit-Success-Pack, lwc-recipes,
dreamhouse-lwc, ebikes-lwc, NebulaLogger, aura and lwc are those of the
build before the change, and on aura and lwc-recipes so are the JSON, XML,
HTML, CSV and SARIF files and the table view. The times and the maximum
resident sets there are within 10% of the earlier ones (aura: 8.4 s and
1.5 GB, before 10.4 s and 1.8 GB).

sf fails on salesforcedx-vscode after 30 s (1 min 42 s with start-up and
output, 5.1 GB) with one UnexpectedEngineError: `@lwc/lwc/no-api-reassignments`
throws `TypeError: Cannot read properties of undefined (reading 'type')`
on `packages/effect-ext-utils/dist/esm/index.mjs`, whose classes have
`static {}` blocks. This is the first row of the table below; the port
checks the file and reports the 5,684,740 violations. sf with the other
538 rules selected had reached 31.6% (about 140 of the 5,967 files) after
354 s, with 4.6 GB, and was stopped, so the violations were not compared.

Tests: `TestLintInParallel_lints_at_most_the_source_budget_at_a_time`,
`TestLintInParallel_starts_the_largest_files_first`,
`TestNewSourceCode_holds_the_tokens_of_the_tree` (`linter`),
`TestWriteFormattedOutput_writes_the_text_of_ToFormattedOutput`,
`TestWriteFormattedOutput_writes_JSON_as_it_is_produced`,
`TestToJSONResultsOutput_builds_violation_objects_as_they_are_written`
(`core`), `TestResultsFileWriter_writes_the_file_as_the_results_are_formatted`,
`TestResultsFileWriter_reports_a_file_that_cannot_be_created_as_WriteFile_does`,
`TestWriteTable_writes_a_plain_table_in_parts`,
`TestResultsTableDisplayer_gives_the_rows_one_at_a_time`,
`TestResultsDetailDisplayer_writes_the_text_of_the_joined_view`,
`TestResultsDetailDisplayer_writes_the_violations_in_parts`,
`TestResultsDetailDisplayer_passes_one_violation_per_part` (`cmd`),
`TestLintInParallel_keeps_at_most_maxOpen_groups_open`,
`TestLintInParallel_finishes_with_groups_of_one_file_and_many_workers`,
`TestRunRules_keeps_at_most_maxPrograms_programs_at_a_time`,
`TestProjects_build_a_program_once_and_keep_it_until_it_is_dropped`
(`typeinfo`).

With the 15 rules of batch A (19 typed rules in all), `-r eslint -f
out.json` on salesforcedx-vscode, limit 16 GB, the build of `ca851f1` and
the build with batch A, one run after the other on an otherwise idle
machine:

| Build | Time | Maximum resident set | Violations |
|---|---|---|---|
| `ca851f1` | 4 min 59 s | 8.08 GB | 5,682,161 |
| with batch A | 5 min 22 s | 8.79 GB | 5,690,998 |

The 8,837 more violations are those of the new rules (no-unsafe-type-assertion
2,092, no-unsafe-member-access 2,085, no-unsafe-assignment 2,037,
no-unsafe-call 1,357, no-unsafe-return 752, no-unsafe-argument 438,
no-base-to-string 35, use-unknown-in-catch-callback-variable 17,
only-throw-error 13, no-unsafe-enum-comparison 6,
prefer-promise-reject-errors 3, restrict-template-expressions 2); the
other rules give the same counts. The first run of the build with batch A
stopped the engine with a nil pointer error in no-unsafe-type-assertion on
`packages/eslint-local-rules/test/jsonLintHelper.ts`: the node map did not
pair `typeof import('@eslint/json')` (see The Node Maps), so
`getTypeAtLocation` had no TypeScript node. The pairing was fixed before
these measurements.

With the 10 rules of batch B (29 typed rules in all), the same way: the
build with batch A (as measured above) and the build with batch B, one
run after the other:

| Build | Time | Maximum resident set | Violations |
|---|---|---|---|
| with batch A | 6 min 0 s | 7.40 GB | 5,690,998 |
| with batch B | 5 min 46 s | 7.62 GB | 5,694,154 |

The same batch A build took 5 min 22 s and 8.79 GB in the earlier run
above. The 3,156 more violations are those of the new rules
(strict-boolean-expressions 1,620, no-unnecessary-condition 835,
no-confusing-void-expression 372, non-nullable-type-assertion-style 144,
prefer-nullish-coalescing 78, no-useless-default-assignment 34,
no-unnecessary-boolean-literal-compare 33, switch-exhaustiveness-check
24, prefer-optional-chain 15, no-meaningless-void-operator 1); the
other 273 rules give the same counts.

With the 18 rules of batch C (47 typed rules in all), the same way: the
build with batch B and the build with batch C, one run after the other,
and then again in the other order:

| Build | Time | Maximum resident set | Violations |
|---|---|---|---|
| with batch B (first pair) | 3 min 57 s | 9.15 GB | 5,694,154 |
| with batch C (first pair) | 3 min 44 s | 10.03 GB | 5,709,346 |
| with batch C (second pair) | 3 min 49 s | 7.84 GB | 5,709,346 |
| with batch B (second pair) | 3 min 43 s | 8.89 GB | 5,694,154 |

The maximum resident set varies by more than a gigabyte between runs of
the same build, and the batch C build is not consistently higher. The
same batch B build took 5 min 46 s and 7.62 GB in the earlier run above.
The 15,192 more violations are those of the new rules
(prefer-readonly-parameter-types 7,916, naming-convention 6,464,
strict-void-return 168, unbound-method 156, prefer-readonly 128,
no-unnecessary-type-arguments 87, no-redundant-type-constituents 80,
no-deprecated 76, no-unnecessary-type-conversion 43,
no-unnecessary-template-expression 25, no-unnecessary-type-parameters
23, prefer-return-this-type 15, no-duplicate-type-constituents 6,
prefer-reduce-type-parameter 4, consistent-type-exports 1); the other 283
rules give the same counts.

With the 14 rules of batch D (61 typed rules in all), the same way: the
build with batch C and the build with batch D, a pair of runs in each
order (batch C, batch D, batch D, batch C). Other processes (Go builds
and tests of another project) kept the machine's load average between 27
and 42 during these runs, so the times are longer than above and vary
more:

| Build | Time | Maximum resident set | Violations |
|---|---|---|---|
| with batch C (first pair) | 7 min 38 s | 7.79 GB | 5,709,346 |
| with batch D (first pair) | 6 min 3 s | 7.17 GB | 5,710,780 |
| with batch D (second pair) | 9 min 3 s | 9.00 GB | 5,710,780 |
| with batch C (second pair) | 6 min 28 s | 8.29 GB | 5,709,346 |

The maximum resident set of each build varies by more than a gigabyte
between its two runs, and neither build is consistently higher. The
1,434 more violations are those of the new rules (promise-function-async
797, prefer-destructuring 342, consistent-return 90, require-await 64,
prefer-regexp-exec 54, dot-notation 43, return-await 29,
require-array-sort-compare 6, prefer-includes 5,
prefer-string-starts-ends-with 3, no-misused-spread 1); the other rules
give the same counts, so the evaluation of `RegExp(...)` by
`getStaticValue` changes no other rule's results here.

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
| `@lwc/lwc-platform/no-dynamic-import-relative-path-string` | an import source that is a literal other than a string (`import(1)`, `import(null)`, `import(true)`, `import(/a/)`, `import(1n)`) | `lib/rules/no-dynamic-import-relative-path-string.js:21` passes `source.value` to `isRelativeImport`, which calls `startsWith` on it (`lib/util/utils.js:9`) | reports only strings that start with `./` or `../` |
| `@lwc/lwc-platform/valid-offline-wire` | the rule without options, which the schema allows; the plugin's `recommended` configuration turns it on this way, which is why upstream's base configuration turns it off | `lib/rules/valid-offline-wire.js:91` and `:99` set the adapter lists to `null`; `:145` and `:159` call `some` on them for every `@wire` | uses empty lists and reports the adapter (`notSupportedAdapters`) |
| `@lwc/lwc-platform/valid-offline-wire` | options, and an adapter that no import declares (`@wire(getFoo)`, `@wire(api.getRecord)`) | `lib/rules/valid-offline-wire.js:147` and `:161` pass the undefined module name to minimatch 5.1.9's `match`, which calls `split` on it (`minimatch.js:954`) | an undefined module name matches no pattern; reports `notSupportedAdapters` |
| `@lwc/lwc-platform/valid-offline-wire` | a hole in an array of the wire configuration (`{ fields: [, 'a'] }`) | `lib/rules/valid-offline-wire.js:237` passes each element to the value check, and `:208` reads `type` of the `null` element | treats the hole as a value it can analyze |
| `import/named` with `commonjs` | `const { a } = require()` | `lib/rules/named.js:98` reads the first argument's value before it checks the arguments | ignores the call |
| `import/namespace` | destructuring a namespace member that its module re-exports from a module that does not export it | `lib/rules/namespace.js:198` reads `.namespace` of the undefined export | stops at that member without a report, as the rule's `MemberExpression` listener does when the export does not resolve; `import/named` reports the missing name in the re-exporting module |
| `import/default`, `import/export`, `import/named`, `import/namespace` | a cycle of `export *` modules | `lib/exportMap/index.js:56`, `:100`, `:137`, `:159`, `:179` recurse without a visited check and exceed the call stack (`RangeError`) | a module that the lookup is already visiting contributes nothing; a module reached twice without a cycle still counts twice. When `import/export` lists the names of an `export *` module, the linted module counts as visited, so its own exports do not come back through the cycle as conflicts |
| `jest/valid-expect` | `maxArgs` with a fraction (`1.5`), which the schema allows | `lib/rules/valid-expect.js:208` reads `expect.arguments[maxArgs]` | reports from the argument at index `floor(maxArgs)`, the first one the comparison rejects |
| `jest/valid-expect-in-promise` | an assignment of a promise chain with `expect` in an arrow function's expression body (`it('x', () => p = promise.then(...))`) | `lib/rules/valid-expect-in-promise.js:181` throws when it finds no enclosing `BlockStatement` | no report: the promise is part of the function's return value |
| `jest/no-done-callback` | a callback whose tokens around the parameter or the body are missing; no code shape is known to give this | `lib/rules/no-done-callback.js:97` throws | gives no suggestion; no test case |
| `@typescript-eslint/consistent-type-imports` | an import from a source named like an `Object.prototype` property (`'toString'`, `'__proto__'`, `'constructor'`) | `dist/rules/consistent-type-imports.js:100` keeps the imports of each source in a plain object (`sourceImportsMap[source] ??=` finds the inherited property), and `:207` calls `push` on its undefined `reportValueImports` | treats the source like any other module |
| `@typescript-eslint/only-throw-error` | throwing an identifier that no scope declares (`throw foo;`) | `dist/rules/only-throw-error.js:97` (`isRethrownError`) requires the identifier's variable (`nullThrows`) and throws `Variable foo should exist in scope manager` | treats the identifier as not rethrown and checks its type, the error type (`any`), which the default `allowThrowingAny` allows |
| `@typescript-eslint/use-unknown-in-catch-callback-variable` | a rejection callback whose rest parameter is an empty tuple (`p.catch((...args: []) => {})`) | `dist/rules/use-unknown-in-catch-callback-variable.js:85` takes the tuple's first type argument, and `:92` reads `flags` of the missing type | treats the callback as one without a catch variable, which the rule does not report |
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
| `jsx-a11y/click-events-have-key-events`, `control-has-associated-label`, `heading-has-content`, `img-redundant-alt`, `interactive-supports-focus`, `no-static-element-interactions` | an `<input>` whose `type` has a literal value that is not a string | `lib/util/isHiddenFromScreenReader.js:18` calls `toUpperCase` on it | treats the input as not hidden |
| `jsx-a11y/label-has-for` | option `allowChildren`, with a child `<input>` of the label whose `type` has a literal value that is not a string | `lib/util/hasAccessibleChild.js:19` calls `isHiddenFromScreenReader`, whose line 18 calls `toUpperCase` on the type | treats the input as not hidden |
| `jsx-a11y/media-has-caption` | a `<track>` whose `kind` has a literal value that is not a string | `lib/rules/media-has-caption.js:84` calls `toLowerCase` on it | treats it as not `captions` |
| `jsx-a11y/no-redundant-roles`, `role-supports-aria-props` | a `<menu>` whose `type` has a literal value that is not a string | `lib/util/implicitRoles/menu.js:15` calls `toUpperCase` on it | gives no implicit role |
| `jsx-a11y/no-redundant-roles`, `role-supports-aria-props` | an `<img>` whose `src` has a literal value that is neither a string nor an array (`src={1}`) | `lib/util/implicitRoles/img.js:26` calls `includes` on it | treats the value as not containing `.svg` |
| `@lwc/lwc/ssr-no-host-mutation-in-connected-callback`, `ssr-no-node-env`, `ssr-no-restricted-browser-globals`, `ssr-no-unsupported-node-api`, `ssr-no-unsupported-properties` | an LWC class method that calls a method on `this` whose key is a string literal, or a private name that no public method shares | `lib/analyze-component.js:110` reads `key.name`, and `:122` calls `push` on a dependency list that does not exist | does not record the calls of that method |
| `@lwc/lwc/ssr-no-restricted-browser-globals` | an options object without `restricted-globals` (`[{}]`) | `lib/rules/ssr/ssr-no-restricted-browser-globals.js:51` calls `Object.entries(undefined)` | reads it as no restricted globals |
| `@lwc/lwc/consistent-component-name` | a default import before `LightningElement` in an import of `lwc` | `lib/util/component.js:32` reads `imported.name` of the default specifier | skips specifiers without an imported name |
| `@salesforce-ux/slds/no-deprecated-tokens-slds1` | `token(constructor)`, `t(toString)`, `token(__proto__)` or another `Object.prototype` name | `token in auraToLwc` is true for inherited properties, and the rule then calls `startsWith` on a function | no report |
| `css/no-duplicate-imports`, `css/use-layers` | `@import;` (a null prelude), or an `@import` whose prelude is neither a string nor a url or whose media query list does not parse (a Raw prelude without children) | both read `node.prelude.children[...]` | no-duplicate-imports skips the at-rule; use-layers reports the import as missing a layer |
| `css/no-important` | a flag other than `important` (`!ie`, which tolerant parsing keeps) | the rule's regular expression does not match, and it reads `.index` of null | skips the declaration |
| `css/prefer-logical-properties` | an empty value of a property with logical values (`text-align: ;`) | it reads `children[0].type` of an empty list | skips the declaration |
| `css/use-baseline` | an `@supports` declaration with a Raw value (`@supports (--x: 1)`), or `selector()` with a selector list, which CSSTree gives as Raw | `forEach` on undefined; "conditionChild.value.children is not iterable" | records the property without values, or no selectors |
| `jsx-a11y/anchor-ambiguous-text` | an `aria-label`, or the `alt` of an `<img>`, whose value is truthy and not a string (`<a aria-label>`, `aria-label={1}`, `alt={2}`) | `getAccessibleChildText` calls `trim` on it | converts the value to a string |
| `jsx-a11y/lang` | a value that is not a string (`<html lang />`, `{1}`, `{true}`, `{["en"]}`) | language-tags calls `trim` on it | reports the value as an invalid language tag |
| `jsx-a11y/prefer-tag-over-role` | a truthy `role` that is not a string | `lastIndexOf` on a number, `true` or an object; `substring` on an array with a `" "` item | leaves such values unchecked, as upstream does for other arrays |
| `jest/prefer-comparison-matcher`, `prefer-equality-matcher`, `prefer-to-have-length`, `prefer-to-have-been-called-times`, `prefer-expect-resolves` | `expect()` without an argument | the rules read `.type` of the missing first argument | no report |
| `jest/prefer-to-have-been-called` | `toHaveBeenCalledTimes()` without an argument | `getFirstMatcherArg` reads the missing argument | no report |
| `jest/prefer-expect-assertions` | a test nested in another test, then `expect.hasAssertions()` in the next test's arguments | the nested test's exit sets `inTestCaseCall` to false, so the outer function's exit does not decrement `expressionDepth`; `isFirstStatement` finds no block and throws "Could not find BlockStatement" | treats the call as not the first statement and reports |
| `import/order` | a named require pattern with a rest element | the rule reads `.key.type` of the RestElement | leaves the element out |
| `import/no-cycle` | a linted file that is not on disk | the rule reads the component map of a null path | compares no components |
| `import/no-named-as-default` | a named re-export from a module without an ExportMap (CommonJS) | the rule reads `.path` of null | reports |
| `import/no-unused-modules` | a file without a package.json above it; a hole in an array pattern of an export; a file added to `src` after the preparation | `fileIsInPkg` calls `path.dirname` with an undefined path; `forEachDeclarationIdentifier` reads `.name` of array pattern elements; the rule reads the missing export list of the added file | takes the file as not a package entry; reads nested and rest patterns; takes the added file as having no exports |
| `import/no-namespace` | a member named `constructor` | a plain object lookup finds `Object.prototype.constructor` | treats it as any other name |
| `import/no-internal-modules` | a comment pattern (`#...`) | `makeRe` gives false and the rule calls `false.test` | the pattern matches nothing |
| `import/dynamic-import-chunkname` | an import function called without arguments | the rule reads the comments of an undefined node | checks it as an import without comments |

The React Compiler rules catch every exception of the compiler without
stopping the engine: a JavaScript error in a pass drops the diagnostics of
the function being compiled, and an error of the compiler's parser those of
the file. Where upstream throws because of a bug, the port reports the
diagnostics (decision 7 of `rules/reactcompiler/CHECKLIST.md`). Each row
has a case in `rules/reactcompiler/testdata/differences.json` that records
upstream's messages and the port's, or, for the parser rows, a file in
`rules/reactcompiler/babel/testdata/cases/hermes/` that the port must
accept. Source locations are in the installed
`eslint-plugin-react-hooks/cjs/eslint-plugin-react-hooks.development.js`
and hermes-parser 0.25.1.

| Rule | Trigger | Upstream cause | Port behavior |
|---|---|---|---|
| the 26 React Compiler rules | a component or hook with an object method whose computed key is neither an identifier nor a literal (`{[props.key]() {}}`) | `:36929` builds the method with `objectMethod('method', key, params, body, false)`; with `computed` false the builder's check of the key throws a TypeError, which drops the function's diagnostics (an identifier key `[x]() {}` becomes `x() {}`) | passes whether the key is computed; reports the function's diagnostics |
| the React Compiler rules with the option `environment.validateSourceLocations` | an identifier to which codegen gives the location `GeneratedSource`, such as a reassigned destructured prop (the compiler's fixture `repro-reassign-props.js`) | `:45909` tests `node.loc`, here the truthy `GeneratedSource` symbol, and `locationKey` (`:45869`) reads its `start.line`, a TypeError that drops the function's diagnostics | skips such a location as a missing one; reports the validation's `todo` messages |
| the React Compiler rules, on files other than `.ts` and `.tsx` | a BigInt literal with two numeric separators (`1_000_000n`) | hermes-parser `dist/HermesASTAdapter.js:183` removes only the first `_` (`replace(/_/, '')`), so `BigInt()` throws and the file gets no diagnostics | converts the literal and compiles the file |
| the React Compiler rules, on files other than `.ts` and `.tsx` | a static method whose computed key is the string `"prototype"` (`static ["prototype"]() {}`), or a field whose computed key is the string `"constructor"` | hermes-parser's WebAssembly parser rejects them ("prototype method must not be static", "invalid class property name"), where the language forbids only the identifier names; the file gets no diagnostics | accepts them and compiles the file |

## Upstream Rule Bugs the Port Does Not Reproduce

Where an upstream rule reports a wrong location, fix, message or result
because of a bug in the rule, the port reports what the rule intends. Each
row has a case in the `testdata/differences.json` of the rule's package that
records upstream's result and checks the port's. Source locations are in
the installed packages; those of the first table are in
`@salesforce-ux/eslint-plugin-slds` 1.2.1 (`build/`).

| Rule | Trigger | Upstream cause | Port behavior |
|---|---|---|---|
| `enforce-bem-usage` | a class name that is an `Object.prototype` property (`class="toString"`) | `rules/enforce-bem-usage.js:46` tests `className in bemMapping`, which is true for inherited properties, and reports the function's text as the new name; the fix writes `[object Undefined]` | looks up the mapping's own entries; no report |
| `enforce-bem-usage`, `no-deprecated-classes-slds2` (HTML) | white space around the `=` of the class attribute (`class = "..."`) | `rules/enforce-bem-usage.js:47`, `rules/no-deprecated-classes-slds2.js:43` compute the column as the attribute's column plus the index of the class plus 7, the length of `class="` | reports the class at its offset in the attribute value |
| `enforce-bem-usage`, `no-deprecated-classes-slds2` (HTML) | a class on a later line of the attribute value | the same lines report every class on the line where the attribute starts | reports the class at its line and column |
| `enforce-bem-usage`, `no-deprecated-classes-slds2` (HTML) | a class name that is part of an earlier class (`class="slds-box--small-x slds-box--small"`) | the index comes from `indexOf`, and `enforce-bem-usage.js:68` fixes with `String.replace`, which replaces the first occurrence | reports and fixes the class at its own position |
| `enforce-bem-usage` | a class that occurs twice in the attribute | both reports get the location of the first occurrence | reports each occurrence at its position |
| `modal-close-button-issue` | an Aura `lightning:buttonIcon` component | `rules/modal-close-button-issue.js:72` compares the tag name with `lightning:buttonIcon`, but es-html-parser lowercases tag names, so the branch never runs | compares with `lightning:buttonicon` and checks the component |
| `modal-close-button-issue` | a `lightning-button-icon` whose class contains `slds-modal__close` as part of another class (`slds-modal__close-x`) | `rules/modal-close-button-issue.js:76` tests the attribute text with `includes` | tests the class names |
| `modal-close-button-issue` | a `lightning-button-icon` with both a `class` and an `icon-class` attribute and `variant="bare-inverse"` | the variant is checked inside the check of each of the two attributes (`rules/modal-close-button-issue.js:117`), so it is reported twice | reports it once |
| `lwc-token-to-slds-hook`, `no-slds-namespace-for-custom-hooks` | a token on a later line of a declaration value | `rules/v9/lwc-token-to-slds-hook.js:155`, `rules/v9/no-slds-namespace-for-custom-hooks.js:88` add the column of the value's start to the token's column on every line | gives the token's column on its line |
| `no-hardcoded-values-slds2`, `no-hardcoded-values-slds1` | a value of a declaration whose value ends on a later line (a last declaration without a semicolon before the line break), or a value on a later line of the declaration value | `utils/hardcoded-shared-utils.js:78` (`handleShorthandAutoFix`) puts the start on the value's first line and the end on the value's last line, with columns counted from the value's start | gives the line and column of the start and end of the reported value |

Where an upstream rule of the LWC configuration reports a wrong result or
fix because of a bug in the rule, the port reports what the rule intends
as well. Each row has a case marked `"bug": true` in
`rules/lwc/testdata/differences.json`,
`rules/lwcplatform/testdata/differences.json` or
`rules/jest/testdata/differences.json` that records upstream's result and
checks the port's. Source locations are in the installed
`@lwc/eslint-plugin-lwc` 3.5.0, `@lwc/eslint-plugin-lwc-platform` 6.3.0
and eslint-plugin-jest 29.16.0.

| Rule | Trigger | Upstream cause | Port behavior |
|---|---|---|---|
| `@lwc/lwc/no-dupe-class-members` | class members with different private names (`#a; #b;`), or a private member and a member named `""` | `lib/rules/no-dupe-class-members.js:58` (`getName`) returns `''` for every key that is neither an identifier nor a literal, so all private members get the same name and are reported as duplicates | keeps private names apart from each other and from other names; no report |
| `@lwc/lwc-platform/valid-offline-wire` | a `@wire` decorator whose configuration fails a check after an earlier decorator of the file failed one | `lib/rules/valid-offline-wire.js:82` and `:83` keep `propertyErrorMessageId` and `propertyValue` for the whole file and set them only on some failures, so a `'$missing'` parameter is reported with the earlier message (`notALiteralProperty`, `notAValidGetterFunction`), and a value it cannot analyze with the earlier value | starts each decorator with `notAPublicProperty` and an empty value, which is upstream's result when the decorator is the first of the file |
| `jest/no-deprecated-functions` | a template literal as the computed property of the call (``jest[`resetModuleRegistry`]()``) | `lib/rules/no-deprecated-functions.js:72` quotes the replacement only when the property is a `Literal`, so the fix writes `jest[resetModules]`, a reference to a variable | writes the replacement as a template literal: ``jest[`resetModules`]`` |
| `@lwc/lwc/consistent-component-name` | an anonymous decorated default-export class | `lib/rules/consistent-component-name.js:59` inserts the name after `getFirstToken(node)`, which is the decorator's `@` | inserts the name after `class`, as upstream's code comment says it intends |
| `jest/prefer-to-be` (removing `not`), `jest/prefer-to-contain` (removing `.includes(...)`), `jest/prefer-to-have-length` (removing `.length`) | an access with brackets or spaces (`['not']`, `[('length')]`, `a . length`) | the fix removes from one character before the property, which is the `.` or `[` token only when the property follows it directly, and leaves code that does not parse (`expect(a)].toBeDefined()`) | removes from the access's `.`, `?.` or `[` token |
| `jest/prefer-expect-resolves` | `expect(await (a))` | the fix removes from `await` to the start of the awaited expression and gives `await expect(a)).resolves` | removes `await` and the space after it |
| `jest/prefer-lowercase-title` | a string literal title with escape sequences | the fix writes the literal's cooked value between its quotes, so `\n` becomes a line break (a syntax error) and `\t` a tab | lowercases the first character and keeps the rest of the literal's source text |
| `css/no-important` | a `\r` or `\f` line break before the flag | `findOffsets` counts only `\n` as a line break, while CSSTree counts `\r\n`, `\r` and `\f` too, so the report is on an earlier line at a wrong column | counts CSSTree's line breaks |
| `css/prefer-logical-properties` | the values `constructor` and `toString` | the replacements are looked up in an object literal, which finds `Object.prototype` properties, and the function's text is reported as the replacement | looks up only the listed values |
| `jsx-a11y/accessible-emoji` | several elements with emoji (`<p>🐼</p>; <p>🐼</p>; <p>🐼</p>`) | the emoji pattern is a global regular expression run through safe-regex-test, so it keeps its position after a match, and the next text is searched from there (2 reports instead of 3) | searches each text from its start |
| `jsx-a11y/lang` | `en-constructor`, `en-__proto__` | language-tags looks subtags up in a plain object, so inherited names count as known | reports them as invalid |
| `import/order` | statement indexes that differ in digit count (2 and 10) | `canReorderItems` sorts the indexes with `Array#sort` without a comparator (`[2, 10]` becomes `[10, 2]`) and offers fixes across non-import statements | sorts them as numbers |
| `import/order` | ten pathGroups before rank 0 | `computeRank` returns -1 for no rank, which is also the rank of the first of them | keeps whether there is a rank apart from the rank |
| `import/no-cycle` | a side effect import (`import './a'`) | `[].every` is true for a declaration without specifiers, so it is never checked | checks it |
| `import/no-named-as-default` | two re-exports of one module | compared by a `.local` property that ExportMap does not have | compares their local names |
| `import/no-named-as-default-member` | computed properties (`obj[name]`, `{ [name]: x }`) | read as the property `name` | leaves them out |
| `import/no-namespace` | a computed member with an identifier (`ns[key]`) | taken as the export `key`, and the fix imports it | treats it as a use of the namespace as an object (no fix) |
| `import/no-empty-named-blocks` | an empty import block that is not the file's first import | the "Remove empty import block" suggestion uses the first `import` and `from` tokens of the file, so the range's end is before its start | uses the declaration's own tokens |
| `import/no-extraneous-dependencies` | several `packageDir` folders with bundledDependencies; a package named like an `Object.prototype` property (`constructor`) | the arrays are merged with `Object.assign`, by index; the inherited property counts as declared | keeps every folder's names; checks own keys |

Where the React Compiler gives a wrong message, location or result because
of a bug, the port gives the message, location or result that the code is
written to give. Each row other than the
first has a case in `rules/reactcompiler/testdata/differences.json`,
written by `rules/reactcompiler/generate/record-differences.js` from the
installed bundle and from the bundle with the bug removed (`UPSTREAM_BUGS`
in `rules/generate/react-compiler-recording.js`); the first is checked by
every test of recorded messages, which compares those messages without
their marker lines, and by `testdata/code-frame-differences.json`. Source
locations are in the installed
`eslint-plugin-react-hooks/cjs/eslint-plugin-react-hooks.development.js`.

| Rule | Trigger | Upstream cause | Port behavior |
|---|---|---|---|
| the 26 React Compiler rules | a message whose location spans three or more lines (38 of the recorded messages; 3 on design-system-react, 3 on reactodia-workspace, 1 in `testdata/userFlatConfigs/reactCompiler`) | the bundled @babel/code-frame's `getMarkerLines` (`:17296`) gives each middle line of the location the length of `source[lineNumber - i]`, which is the location's second line for every middle line, so the `^` marker lines of the code frame have that line's length | marks each line with its own length; the rest of the message is upstream's (decision 8 of `rules/reactcompiler/CHECKLIST.md`) |
| the React Compiler rules (compilationMode `infer`) | a function named by an assignment (`useFoo = function () {...}`), a member assignment, an object property or a default value | `getFunctionName` (`:51197`, `:51202`, `:51207`) compares `parent.get('operator')`, a NodePath, with `'='` and negates `parent.get('computed')`, a NodePath, so such a function never gets a name and is not compiled as a component or hook | reads the node's `operator` and `computed`; compiles the function and reports its diagnostics (4 cases, each with a `hooks` message) |
| the React Compiler rules | a variable named `yield` or `await` in a `.ts` script | `validateIdentifierName` (`:18538`) builds an "Expected a valid identifier name" error for a name that `isValidIdentifier` rejects and does not return it, so the function is compiled with that name (a `todo` and a `hooks` message) | returns the error, as the reserved-word branch before it does; the function is not compiled, and the error's generated location is not reported |
| `globals` and the other rules whose errors depend on mutable ranges | a mutation in a loop that reaches the phi of a loop variable which is read after the mutation | `AliasingState.mutate` (`:42224`) stops at the first forward edge whose index is not before the mutation, as if the edges were sorted; the edge from a phi operand of a back edge is added later with the phi's earlier index | skips only the edges at or after the mutation, as the loops over the node's other edges do; reports the `globals` error with or without the later read |
| `refs` | a loop in which a ref reaches a variable read at the top of the loop on the fourth iteration, with a function expression in the loop | ValidateNoRefAccessInRender validates a function expression with the enclosing function's environment, and each of the nested iterations calls `env.resetChanged()` (`:44907`), which clears the changes of the enclosing iteration, so the enclosing loop stops before its types are complete | keeps the enclosing iteration's flag and sets it when the nested validation changed the environment; reports the `refs` error |
| the React Compiler rules with the option `environment.enableJsxOutlining` | JSX outlined from a block after the first of a callback | OutlineJsx.ts looks up the replacement of instruction `i` under `i + 1` (`:47847`), which is the instruction's id only in the function's first block; in a later block the replacement is lost or another instruction is replaced, and codegen's invariant "[Codegen] No value found for temporary" replaces the function's diagnostics | looks up by the instruction's id; reports the function's diagnostics |
| none (the cache of compiler runs) | a cache hit on an entry other than the newest | `LRUCache.get` (`:51900`) copies `values[head + i]` to `values[head + i + 1]` for increasing `i`, which fills those slots with copies of the old head, and counts from the entry's index rather than its distance from the head | moves the entry to the head and the entries before it one slot back; no message changes |
| the React Compiler rules, on files other than `.ts` and `.tsx` | a comment between `async` and the unparenthesized parameter of an arrow function (`async /* c */ x => x`) | hermes-parser 0.25.1 leaves the comment out of `File.comments`, where the compiler looks for suppression comments | keeps the comment (case `rules/reactcompiler/babel/testdata/cases/hermes/difference-async-arrow-comment.js`) |

Three more bugs are corrected without a case, because an instrumented run
over all recordings found no case that reaches them: Types.ts
`phiTypeEquals` (`:18403`) has no `return true` after it compares the
operands, so two PhiTypes are never equal (the port compares them);
BuildReactiveFunction.ts `Context.unschedule` (`:35660`) tests
`last.ownsBlock !== null`, which is true for every loop, so a loop would
unschedule a fallthrough that an enclosing construct scheduled (the port
does only when the loop scheduled it); PruneHoistedContexts.ts drops the
result of `state.activeScopes.pop()` (`:38415`) on an immutable stack, so a
closed scope's declarations stay active (the port keeps the popped stack).

## Differences From Upstream

- User flat configuration files are evaluated without running them; a
  construct outside the supported subset, legacy configuration files and
  legacy ignore files give an error (see User ESLint Configuration
  Files).
- Errors that ESLint throws are reproduced without the stack trace and the
  dump of the ESLint options.
- Only ported rules run (see Running Rules).
- The rules do not reproduce the upstream errors and bugs above.
- The 26 React Compiler rules of eslint-plugin-react-hooks give upstream's
  messages except for the upstream bugs above, among them the marker lines
  of @babel/code-frame for a location of three or more lines. React
  Compiler Rules lists the parts of the compiler that the port leaves out.
- Parsing error messages are skyfire's, which follow esbuild's wording,
  not those of espree, Babel or typescript-estree: `Unterminated string
  literal` where Babel gives `Unterminated string constant. (2:4)`. Code
  Analyzer reports a parsing error as an error log message that names the
  file (`ESLintErroredWhenScanningFile`), not as a violation, so only the
  text of that message differs; the file gives no violations in either.
