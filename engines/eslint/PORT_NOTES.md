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
with `rules/minimatch` with `dot: true`. The rule check knows the rules of
the catalog and the 86 deprecated core rules that the catalog does not
describe (`core_rules.go`, with `conf/replacements.json`); a rule that is
on and belongs to a base plugin but is not in the catalog is rejected,
since the port neither knows whether upstream's plugin has it nor has its
metadata, and so are options for a deprecated core rule outside the
catalog, whose schema the port does not have. Rules the user's file
turns on that have no Go implementation are described and selected as
other rules that are not ported (`RulesNotPorted`). The user's options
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
  upstream applies the file.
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
`rules/SLDS_CHECKLIST.md`, SLDS Configuration Rules below). Their metadata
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
- The 4 typed typescript-eslint rules: see Parity With sf under Type
  Information (458 of sf's 464 violations equal on eleven workspaces,
  and 10 more in the port; the 16 differences come from TypeScript 7's
  lib files).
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
@typescript-eslint/utils 8.68.0 (`rules/tseslint/tsutil`). Of the 61 rules
with `requiresTypeChecking`, four are ported as a trial of TypeScript 7's
type checker (await-thenable, no-floating-promises, no-misused-promises,
no-unnecessary-type-assertion; see Type Information); the other 57 are
not. The rules run on the TypeScript files with the scope analysis of the
`@typescript-eslint/scope-manager` port (`scope/`).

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
  skyfire's `csstree` gives Raw nodes for the preludes of `@media`,
  `@container`, `@layer` and `@nest`, which no SLDS rule reads.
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
- The keywords are those of the catalog's 557 schemas: `type` (and type
  lists), `enum`, `const`, `properties`, `additionalProperties`,
  `patternProperties`, `required`, `propertyNames`, `items` (schema and
  list), `additionalItems`, `minItems`, `maxItems`, `uniqueItems`,
  `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`,
  `exclusiveMinimum`, `exclusiveMaximum`, `minProperties`,
  `maxProperties`, `anyOf`, `oneOf`, `allOf`, `not`, `if`/`then`/`else`,
  `$ref` to JSON pointers in the root (`#/definitions/`, `#/$defs/`,
  `#/items/0/$defs/`) and boolean schemas. `Compile` rejects `format`,
  `dependencies`, `contains`, `multipleOf` and `$data`, which ajv
  implements and no schema uses.

No JSON Schema library is used: ESLint's messages are ajv 6's messages,
error order and `data` values, which a library for another validator does
not give.

### Remaining Work

- [ ] The other rules (see the infrastructure table below); the `eslint`
      plugin rules are done; 4 of the 61 typed typescript-eslint rules are
      ported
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
- [x] Rule option schemas are validated as ESLint validates them with
      ajv, for the base configuration and for /* eslint */ comments, whose
      invalid options are reported at the comment with ESLint's message
      (see Rule Option Validation)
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
  unparsable file case passes except for Babel's message, whose
  assertion is a pending test of its own (skyfire's parsing error
  messages differ). The two includeFixes false cases are one test, since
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

- `linter/ajv`: 4915 option lists for the schemas of the 557 rules of the
  catalog (3264 rejected), generated from each schema (its types, enums,
  properties, items and limits, one-change variants of the accepted
  lists, and lists written by hand for 23 rules with large schemas),
  compared with ajv's errors (keyword, message, params, data) and the
  lists after validation with ajv's defaults; 143 cases of the schema
  constructs (`testdata/construct_cases.json`), one test per construct.
- `testdata/inline_rule_option_cases.json`: 2017 /* eslint */ comments
  linted by the installed ESLint with the catalog's schemas and default
  options, compared with the port's messages, locations and the options
  the rule receives (1261 comments are rejected).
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
- typescript-eslint 8.68.0's tests of the 4 ported rules that require
  type information (the same script, which runs them with
  createRuleTesterWithTypes's parser options on the fixtures folder
  `rules/tseslint/testdata/typed/fixtures`): 779 cases, all of which pass
  (await-thenable 122, no-floating-promises 180, no-misused-promises 221,
  no-unnecessary-type-assertion 256); 1 case marked skip upstream is not
  recorded. See Type Information.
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

- The pending case above (Babel's parsing error messages).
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
  `ObjectFlags`, `SignatureKind`, `SignatureFlags`, `ContextFlags` and
  `TypeFormatFlags` (`constants_generated.go`, written by
  `go generate` from the internal packages' sources);
- `NewProgram`: the program of a `tsconfig.json`, with `Files` that
  replace or add file contents (the rule tests give the case's code as
  `file.ts`), `Checkers` (the number of checkers, 4 by default),
  `SingleThreaded`, a `SourceFileCache` of parsed files that programs
  share (by file name, parse options and hash of the text), and
  `AdjustOptions`, which may change the compiler options before the
  program is built. Configuration errors (an `extends` that is not found)
  do not stop it, as they do not stop the compiler;
- `Program.SourceFile`, `CompilerOptions`, `CurrentDirectory`,
  `IsSourceFileDefaultLibrary`, `IsSourceFileFromExternalLibrary`, and
  `Program.Checker(file)`, the file's checker with a function that
  releases it: the compiler assigns files to its checkers in turn, and a
  checker is used by one goroutine at a time;
- `TokenStart` (a node's start after its trivia, TypeScript's
  `getStart`), `NodeText` (`getText`), `IsTupleType`,
  `IsTypeUsableAsPropertyName`, `PropertyNameFromType`,
  `DeclarationModifierFlagsFromSymbol`, `CombinedModifierFlags`.

The checker's queries are its own exported methods (`GetTypeAtLocation`,
`GetSymbolAtLocation`, `GetContextualType`,
`GetContextualTypeForArgumentAtIndex`, `GetApparentType`,
`GetCallSignatures`, `GetTypeOfSymbolAtLocation`, `IsTypeAssignableTo`,
`GetBaseConstraintOfType`, `GetTypeArguments`, `TypeToString` and the
others). One internal change was needed: `checker/exports.go` exports
`GetModifiersTypeFromMappedType`, which ts-api-utils reads as a mapped
type's `modifiersType`.

### Programs

`typeinfo.Projects` builds the program of each `tsconfig.json` once per
run, on the first file of its project, and drops it after the last file
of the project. The project of a file is the nearest `tsconfig.json`, as
the project service finds it. The programs share the parsed lib files.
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
TypeScript 7: none), and without a `target` the lib of TypeScript 5.9's
ES5 target (`lib.es5.d.ts`, `lib.dom.d.ts`,
`lib.webworker.importscripts.d.ts`, `lib.scripthost.d.ts`; TypeScript 7
has no ES5 target and defaults to a recent target and its lib). The
target itself stays TypeScript 7's default. `isStrictCompilerOptionEnabled`
follows TypeScript 5.9: an unset strict option is false.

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
| `TSTypeParameterInstantiation` | the node it belongs to (call, `new`, type reference); of a superclass, the expression of the extends clause |
| `TSTypeAnnotation`, `TSTypeParameterDeclaration` | none |
| `ImportDefaultSpecifier` | the import clause (which also holds the named imports) |
| `AssignmentPattern` of a `TSParameterProperty` | the parameter |
| the declaration of an `ExportNamedDeclaration` or `ExportDefaultDeclaration` | the declaration with the export modifier, which the export comes from too |
| `TSModuleBlock` | the module's body |

`tsNodeToESTreeNodeMap` gives the ESTree node that typescript-estree
registers first for a TypeScript node: it registers a node after its
children, the declaration of an export before the export, and not the
nodes of the table that it creates from another node's TypeScript node,
`TSNullKeyword` or the identifier of a namespace. The exported name of an
`ExportSpecifier` comes before its local name. In an optional chain,
typescript-estree wraps each member access, call and non-null assertion
that is optional, or has an optional one below it, in a ChainExpression,
registers that, and then discards it when it converts the next node of the
chain; the port maps those TypeScript nodes back to nothing, where
upstream gives the discarded ChainExpression, which is not in the tree.

`TestNodeMap_pairs_nodes_as_typescript_estree_does` compares both maps
with typescript-estree 8.68.0's (`typeinfo/generate/record-node-maps.js`)
for the 735 distinct snippets of the typed rules' recorded cases: 18,521
of 18,521 nodes equal. With `TYPEINFO_NODE_MAPS` it compares other
recordings: the `src` folders of sfdx-core (90 files) and
source-deploy-retrieve (82 files): 74,864 and 57,543 of as many nodes
equal.

### The Rules and Their Helpers

`rules/tseslint/typeutil` ports what the four rules use of ts-api-utils
2.5.0 (`isThenableType`, `getWellKnownSymbolPropertyOfType`,
`isPropertyReadonlyInType` and the predicates), @typescript-eslint/type-utils
8.68.0 (`isBuiltinSymbolLike`, `getConstrainedTypeAtLocation`,
`getContextualType`, `getDeclaration`, `isTypeFlagSet`, the
`TypeOrValueSpecifier` matchers) and the plugin's `needsToBeAwaited`.
Differences that come from TypeScript 7's API:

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
all 779 cases. The fixtures folder has no `node_modules`, so the
`types: ["node", "react"]` of its `tsconfig.json` are not found, for the
recording and for the port alike.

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

Without `TypeScript5Defaults` the port gives 15 of 32 violations equal on
sfdx-core, 2 of 13 on source-deploy-retrieve and 34 of 39 on
sfdx-git-delta (no `node_modules`), and the same results as with them on
the workspaces with `node_modules`, whose configurations set `strict`,
`target` and `lib`.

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

## Upstream Rule Bugs the Port Does Not Reproduce

Where an upstream SLDS rule reports a wrong location, fix or message
because of a bug in the rule, the port reports what the rule intends. Each
row has a case in `rules/slds/testdata/differences.json` that records
upstream's result and checks the port's. Source locations are in the
installed `@salesforce-ux/eslint-plugin-slds` 1.2.1 (`build/`).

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
| `no-hardcoded-values-slds2` | a value of a declaration whose value ends on a later line (a last declaration without a semicolon before the line break), or a value on a later line of the declaration value | `utils/hardcoded-shared-utils.js:78` (`handleShorthandAutoFix`) puts the start on the value's first line and the end on the value's last line, with columns counted from the value's start | gives the line and column of the start and end of the reported value |

## Differences From Upstream

- User flat configuration files are evaluated without running them; a
  construct outside the supported subset, legacy configuration files and
  legacy ignore files give an error (see User ESLint Configuration
  Files).
- Errors that ESLint throws are reproduced without the stack trace and the
  dump of the ESLint options.
- Only ported rules run (see Running Rules).
- The SLDS rules do not reproduce the upstream bugs above.
- Parsing error messages differ (see Remaining Work).
