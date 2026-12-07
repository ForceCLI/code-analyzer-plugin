# Changelog

Versions are named `<upstream version>-force.<n>`: `<upstream version>` is the version of Salesforce Code Analyzer that the release ports, and `<n>` counts the releases of the port of that version.

## 5.17.0-force.2

Ports Code Analyzer 5.17.0, as 5.17.0-force.1 does. The eslint and pmd engines run faster; the violations they report are unchanged.

### ESLint Engine

- The react rules read a file's `@jsx` comment once, where they ran a regular expression over every comment of the file for each node they checked. The Recommended rules include `react/prop-types`, which checks each member expression. On the 378 JavaScript files of the Nonprofit Success Pack, all ESLint rules take 3.5 seconds instead of 28.7, and `jquery-ui-1.12.1.js` alone 2.1 seconds instead of 27.0.

### PMD Engine

- Building the XPath view of a file allocates one slice of attributes for all its nodes, where it allocated one per node, and each Apex node keeps a slice of exactly its attributes.
- go-xml v2.3.1-typedvalue.2 evaluates `//T[p]` while it walks the descendants, where it built a sequence of every node of the file first, and it annotates attributes without waiting on a counter that all goroutines share. On the `force-app` folder of the Nonprofit Success Pack, all pmd rules (`-r pmd`) allocate 8.9 GB instead of 13.8, use 38 seconds of CPU instead of 56, and take 4.2 seconds instead of 5.2.

## 5.17.0-force.1

Ports Code Analyzer 5.17.0. The commands, flags and messages of the plugin are unchanged in 5.17.0; the changes are in the engines.

### Flow Engine (0.42.0)

- Flows with top-level `ends` elements (API v68) are scanned. They are control-flow elements.
- `runInMode` `UserMode` (API v68) is read as a run mode in the user's context, like `DefaultMode`. An unknown run mode is treated as `DefaultMode`, and a warning that names it is written to the log, where 5.16.0 failed the scan.
- HardcodedId reports 15-character record Ids, and no longer reports words of 16, 17 or more than 18 characters. 18-character Ids are still reported only when their checksum matches.
- When no targeted flow can be scanned, the error says that Flow Scanner did not produce a results file and names the log file, where 5.16.0 gave an `ENOENT` error for the results file.

### Retire-js Engine (0.40.0)

- The vulnerability repository is that of retire-js engine 0.40.0, which adds vulnerabilities, among them new CVEs for lodash. Retire 5.7.0 does not change how libraries are detected.

### PMD Engine (0.48.0, PMD 7.29.0)

- Apex is parsed as PMD 7.29.0 parses it (apex-parser 5.3.0, Summit 3.1.0):
  - Multiline string literals (`'''` followed by a line break) parse. `LiteralExpression` has the new attribute `MultilineString`.
  - Fully qualified enum values (`when System.LoggingLevel.DEBUG`) and parenthesized values parse in `switch` statements.
  - SOQL accepts `FORMULA(...)` in `WHERE`, `SET OPTIONS :bind`, `HAVING` after `GROUP BY ROLLUP` or `CUBE`, and `WITH DATA CATEGORY` with `AND` and parenthesized category lists. SOSL accepts `WITH HIGHLIGHT`, `WITH SPELL_CORRECTION = ...` and a bind in `WITH DIVISION`.
  - A `.cls` or `.trigger` file without a class, enum, interface or trigger declaration is anonymous Apex: an `AnonymousBlock` node holds its statements and members, and rules run on it. Empty and comment-only files are no longer processing errors.
  - Annotations take literal values only, and their names cannot be qualified, as in Salesforce. `@Schema.AuraEnabled` and `@Foo(x=bar)` are processing errors.
  - `ReferenceExpression` has the new attribute `Name`.
- Anonymous Apex that declares a class or uses `Foo.class` after its first `{` is parsed; PMD 7.29.0 fails on it (README, Differences From Upstream).
- New rule ApexUnitTestClassShouldHaveRunRelevantTestsAnnotation (Low; BestPractices, Apex): a test class whose `@IsTest` has neither `critical=true` nor a `testFor` value. It is not reported when the `apiVersion` of the class's `-meta.xml` file is below 66.0.
- ApexUnitTestShouldNotUseSeeAllDataTrue reports the `seeAllData` annotation parameter instead of the whole class or method.
- EagerlyLoadedDescribeSObjectResult recognizes `Schema.SObjectDescribeOptions` and `Schema.FieldDescribeOptions`.
- TypeShadowsBuiltInNamespace knows the System types `FormulaEvaluationException`, `FormulaValidationException` and `IntegrationTest`.
- A custom ruleset can reference another ruleset by a path relative to its own folder, or relative to the folder Code Analyzer runs from (only `.xml` files inside that folder). 5.16.0 failed with "Cannot resolve rule/ruleset reference".
- A reference to a rule that a ruleset does not have fails with "Unable to find rule '<name>' in ruleset '<ruleset>' (PMD 7.29.0). Check the spelling and whether the rule is available in this PMD version."
- The Apex and Visualforce language versions are 52 to 67, and the default is 67 (PMD 7.29.0), where 5.16.0 had 52 to 60 with the default 60. A custom rule with a `minimumLanguageVersion` from 61 to 67 now runs, and one with a `maximumLanguageVersion` below 67 no longer runs, as PMD applies a rule only when the default version is in its range. The error for an unknown version lists the new versions.
- Files that are symbolic links are no longer analyzed by the pmd and cpd engines, as PMD 7.29.0 skips them. Files in folders that are symbolic links are still analyzed.
- Rule descriptions and links are those of PMD 7.29.0.
- HTML regions end one column later, after the last character of the element, as in PMD 7.29.0.
- HTML is parsed as jsoup 1.23.2 parses it: an end tag closes a matching element however many elements were opened after it (1.22.2 looked only at the last 256), and at most 512 elements are open at once.
- Visualforce: the data types of the standard fields of Salesforce's objects are those of sobject-types 68.0.0 (5,258 objects; 65.0.0 had 4,542).
- Visualforce: an object or field metadata file with a `<!DOCTYPE>` makes the page a processing error ("DOCTYPE is disallowed when the feature ... set to true."), as PMD 7.29.0 rejects document type declarations there. 5.16.0 read these files.
- PMD 7.29.0 fails with a processing error for a rule that reports an HTML element after a comment ending in `--!>` (`IndexOutOfBoundsException ... got -1`). The port reports these violations (README, Differences From Upstream).

### CPD Engine (0.48.0, PMD 7.29.0)

- HTML: each element gives a token at its start tag, and a token `/<name>` at the end tag that closed it, as in PMD 7.29.0. Matches of HTML files that end in an end tag now include the last line, and HTML duplicates have more tokens (the sample of upstream's tests: 164 tokens across 44 lines, 5.16.0 had 123 across 43).
- Apex: a multiline string literal (`'''` followed by a line break) is one token, as apex-parser 5.3.0 reads it. 5.16.0 read it as an empty string followed by other string literals.
- Files that are symbolic links are no longer analyzed (see the PMD engine).
- An empty HTML file no longer ends the CPD run of every language in upstream (PMD 7.29.0); the port never reproduced that failure.

### ESLint Engine (0.48.0, typescript-eslint 8.74.0)

- New typescript-eslint rules, not Recommended: `no-generated-empty-object-type` (Moderate; BestPractices, TypeScript), `no-unsafe-class-instance-assignment` (High; ErrorProne, TypeScript) and `no-unsafe-enum-assignment` (Moderate; BestPractices, TypeScript). The eslint engine describes 543 rules.
- `no-useless-default-assignment` offers a suggestion instead of a fix, so it is no longer tagged Fixable.
- New options: `ignoreAccessors` of `adjacent-overload-signatures`, `allowMixedPromiseArrays` of `await-thenable`, `checksConditionals.flagUnions` of `no-misused-promises`.
- Rule changes of typescript-eslint 8.69.0 to 8.74.0, among them:
  - `no-meaningless-void-operator` reports `void` on expressions that are not calls, except assignments.
  - `no-deprecated` reports deprecated properties in object literals, in union types and in shorthand properties of imported values.
  - `no-unnecessary-type-assertion` no longer reports a number asserted to an enum, and gives a separate message for a generic call whose type arguments are inferred, without a fix.
  - `prefer-nullish-coalescing` treats unconstrained type parameters as possibly nullish; `prefer-optional-chain` checks the constraint of a type parameter.
  - `unbound-method` does not report `Intl.Collator.prototype.compare` and respects `this: void` on class properties.
  - `switch-exhaustiveness-check` lists missing cases sorted by name.
  - The results of `consistent-type-imports` (a narrower report location), `member-ordering`, `no-implied-eval`, `no-misused-promises`, `no-misused-spread`, `no-mixed-enums`, `no-unnecessary-condition`, `no-unnecessary-parameter-property-assignment`, `no-unnecessary-type-parameters`, `no-unused-vars`, `prefer-readonly-parameter-types`, `prefer-string-starts-ends-with`, `require-array-sort-compare` and `unified-signatures` change as upstream's fixes describe, and the fixes or suggestions of `array-type`, `await-thenable`, `consistent-generic-constructors`, `no-confusing-void-expression`, `no-explicit-any` and `no-unnecessary-type-parameters` are corrected.
- In a TypeScript project whose `jsx` is `react-jsx` or `react-jsxdev` and that sets no `jsxFactory`, JSX no longer counts as a reference to `React`, as in @typescript-eslint/parser 8.74.0.
- Globals that TypeScript's lib files declare as both a type and a value in different files (`Array`, `Date`, `Map`, `Set`, ...) are both in the scope analysis of TypeScript files.
- The globals of the base configuration are those of globals 17.14.0.
- The jest rules stay at eslint-plugin-jest 29.16.0: Code Analyzer 5.17.0 installs 29.17.2 in the eslint engine's folder, but loads the jest plugin through @salesforce/eslint-config-lwc, which resolves 29.16.0.

### SFGE Engine

- The sfge engine needs aer v1.7.12 or later.

### Versions

- The engines report the versions of Code Analyzer 5.17.0: core 0.54.0, eslint 0.48.0, pmd and cpd 0.48.0 (PMD 7.29.0), flow 0.42.0, regex 0.41.0, retire-js 0.40.0, apexguru 0.44.0, sfge 0.26.0, uibundle 0.3.0.

## 5.16.0-force.3

No change to the plugin. The publish workflow clears the Go build cache between platform builds.

## 5.16.0-force.2

No change to the plugin. The publish workflow installs aer before running the tests.

## 5.16.0-force.1

First release: a Go port of Code Analyzer 5.16.0 and of the code-analyzer-core packages it uses, as a plugin for the sf-compatible mode of the force CLI. It provides `sf code-analyzer run`, `rules`, `config` and `ast-dump`, and the engines `regex`, `retire-js`, `flow`, `apexguru`, `uibundle`, `sfge` (rules evaluated with `aer deduce`), `pmd`, `cpd` and `eslint`, without Node.js, Java or Python. README.md lists the differences from upstream.
