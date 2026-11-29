# Third-Party Notices

This plugin is a Go port of the following projects. The ported code keeps
the license of the project it was ported from.

| Project | Version | License | Copyright | Ported into |
|---|---|---|---|---|
| [code-analyzer](https://github.com/forcedotcom/code-analyzer) (`@salesforce/plugin-code-analyzer`) | 5.16.0 | BSD-3-Clause ([text](licenses/LICENSE-code-analyzer)) | Salesforce.com, Inc. | `cmd/` |
| [code-analyzer-core](https://github.com/forcedotcom/code-analyzer-core): core, engine-api, regex, retire-js, ApexGuru, Flow (including Flow Scanner), uibundle, ESLint, PMD and SFGE engine adapters, with the PMD engine's Java wrapper (`PmdRuleDescriber`, `PmdRunner`, `ProgressReporter`); the AppExchange rulesets of `sfca-pmd-rules` (`engines/pmd/rulesets/sfca`), its rule `DetectSecretsInCustomObjects` with `SecretsInPackageUtils` (`engines/pmd/secrets.go`), its HTML rules `DetectHardCodedCredentialsInAura` and `DetectUnescapedHtmlInAura` (`engines/pmd/htmlrules.go`) and their rule tests (`engines/pmd/html/testdata/rules`), and its XML rule tests (`engines/pmd/xml/testdata/rules`); its 13 Apex rules with `PMDApexUtils` and `DetectHardcodedCredentialsBase` (`engines/pmd/apex/rules`) and their rule tests (`engines/pmd/apex/rules/testdata`); the rule test of its JavaScript rule AvoidLwcBubblesComposedTrue (`engines/pmd/js/testdata/rules`); the test workspaces and goldfiles of the ESLint engine's `test/test-data` (`engines/eslint/testdata`) and of the PMD engine's (`engines/pmd/testdata`: `samplePmdWorkspace`, `samplePmdWorkspaceFor_W-18808343`, `pmdGoldfiles`, `custom rules`); from Salesforce Graph Engine (`packages/code-analyzer-sfge-engine/sfge`), the rules' messages and semantics, the standard object lists (`engines/sfge/system_read_only_objects.txt`) and Apex test cases of its rule tests | commit `e2ac4f9` | BSD-3-Clause ([text](licenses/LICENSE-code-analyzer-core)) | Salesforce.com, Inc. | `core/`, `engineapi/`, `engines/` |
| [retire.js](https://github.com/RetireJS/retire.js) (`retire`), matching logic and the vulnerability repository bundled with the retire-js engine | 5.4.3 | Apache-2.0 ([text](licenses/LICENSE-retire.md)) | Erlend Oftedal and contributors | `engines/retirejs/` |
| [isbinaryfile](https://github.com/gjtorikian/isBinaryFile) | 5.0.7 | MIT | Garen J. Torikian | `engines/regex/isbinaryfile/`, `core/` |
| [js-yaml](https://github.com/nodeca/js-yaml) (dump) | 4.1 | MIT | Vitaly Puzrin | `cmd/internal/jsyaml/` |
| [@oclif/table](https://github.com/oclif/table) | 0.5.8 | MIT | Salesforce.com | `cmd/` |
| [@oclif/core](https://github.com/oclif/core) (flag parsing, help, spinner) | 4 | MIT | Salesforce.com | `cmd/` |
| [wrap-ansi](https://github.com/chalk/wrap-ansi), [string-width](https://github.com/sindresorhus/string-width), [strip-ansi](https://github.com/chalk/strip-ansi), [indent-string](https://github.com/sindresorhus/indent-string) | versions used by @oclif/core 4 and @oclif/table 0.5.8 | MIT | Sindre Sorhus | `cmd/internal/termtext/` |
| [ansis](https://github.com/webdiscus/ansis) (color detection and escape codes) | 4 | ISC | webdiscus | `cmd/` |
| [csv-stringify](https://github.com/adaltas/node-csv) (quoting rules) | 6 | MIT | Adaltas | `core/` |
| [xmlbuilder](https://github.com/oozcitak/xmlbuilder-js) (output format) | 15 | MIT | Ozgur Ozcitak | `core/` |
| [minimatch](https://github.com/isaacs/minimatch) (glob semantics) | 10 | ISC | Isaac Z. Schlueter and Contributors | `engineapi/` |
| Rule metadata (descriptions, URLs, messages, option schemas, configurations) of [ESLint](https://github.com/eslint/eslint) and `@eslint/js` | 9.39.5 | MIT | OpenJS Foundation and other contributors | `engines/eslint/catalog.json` |
| [ESLint](https://github.com/eslint/eslint) code path analysis (`lib/linter/code-path-analysis/`, `SourceCode.traverse()`, `lib/shared/traverser.js`), its tests and the fixtures of `tests/fixtures/code-path-analysis` | 9.39.5 | MIT | OpenJS Foundation and other contributors | `engines/eslint/codepath/` |
| [ESLint](https://github.com/eslint/eslint) linter (`lib/linter/`: parts of `linter.js`, `file-report.js`, `apply-disable-directives.js`, `esquery.js`, `interpolate.js`, `rule-fixer.js`, `source-code-traverser.js`, `source-code-visitor.js`, `file-context.js`), `SourceCode` and the token store, `lib/languages/js/index.js`, `lib/shared/` (`deep-merge-arrays.js`, `option-utils.js`, `directives.js`, `ast-utils.js`), `lib/rules/utils/` (`ast-utils.js`, `fix-tracker.js`, `regular-expressions.js`, `char-source.js`, `keywords.js`, `unicode/`), `conf/replacements.json`, the 199 rules of `lib/rules/` listed in `engines/eslint/rules/js/CHECKLIST.md`, and test cases from `tests/` | 9.39.5 | MIT | OpenJS Foundation and other contributors | `engines/eslint/linter/`, `engines/eslint/rules/` |
| [@eslint-community/regexpp](https://github.com/eslint-community/regexpp) (parser, validator, visitor, Unicode data) | 4.12.2 | MIT | Toru Nagashima | `engines/eslint/rules/astutils/regexpp/` |
| [@eslint-community/eslint-utils](https://github.com/eslint-community/eslint-utils) (`findVariable`, `getStaticValue`, `getPropertyName`, `hasSideEffect`, `isParenthesized`, `ReferenceTracker`) | 4.10.1 | MIT | Toru Nagashima | `engines/eslint/rules/astutils/` |
| [esutils](https://github.com/estools/esutils) (`keyword.js` identifier checks, `ast.trailingStatement`) | 2.0.3 | BSD-2-Clause ([text](licenses/LICENSE-esutils)) | Yusuke Suzuki and other contributors | `engines/eslint/rules/` |
| [ignore](https://github.com/kaelzhang/node-ignore) (gitignore pattern matching, for no-restricted-imports) | 5.3.2 | MIT | Kael Zhang | `engines/eslint/rules/js/` |
| [natural-compare](https://github.com/litejs/natural-compare-lite) (for sort-keys and `@typescript-eslint/member-ordering`) | 1.4.0 | MIT | Lauri Rooden | `engines/eslint/rules/js/`, `engines/eslint/rules/tseslint/` |
| [@eslint/plugin-kit](https://github.com/eslint/rewrite/tree/main/packages/plugin-kit) (`ConfigCommentParser`) | 0.4.1 | Apache-2.0 ([text](licenses/LICENSE-eslint-plugin-kit)) | OpenJS Foundation and other contributors | `engines/eslint/linter/` |
| [levn](https://github.com/gkz/levn) (parse-string and cast, the Object subset) | 0.4.1 | MIT | George Zahariev | `engines/eslint/linter/` |
| [esquery](https://github.com/estools/esquery) (grammar and matcher), its test cases | 1.7.0 | BSD-3-Clause ([text](licenses/LICENSE-esquery)) | Joel Feenstra | `engines/eslint/linter/esquery/` |
| [ajv](https://github.com/ajv-validator/ajv) (the validation of the keywords that ESLint's rule option schemas use, as `lib/dot/*.jst` generates it, and its error messages), [fast-deep-equal](https://github.com/epoberezkin/fast-deep-equal) | 6.15.0, 3.1.3 | MIT | Evgeny Poberezkin | `engines/eslint/linter/ajv/` |
| [escape-string-regexp](https://github.com/sindresorhus/escape-string-regexp) (escaping) | 4.0.0 | MIT | Sindre Sorhus | `engines/eslint/linter/` |
| [@lwc/eslint-plugin-lwc](https://github.com/salesforce/eslint-plugin-lwc) rules of the LWC configuration (`lib/rules/`, `lib/util/`) and the test cases of `test/lib/rules` | 3.5.0 | MIT | Salesforce.com, Inc. | `engines/eslint/rules/lwc/` |
| [@lwc/eslint-plugin-lwc-platform](https://www.npmjs.com/package/@lwc/eslint-plugin-lwc-platform) rules of the LWC configuration (`lib/rules/`, `lib/util/`) | 6.3.0 | MIT | Salesforce.com, Inc. | `engines/eslint/rules/lwcplatform/` |
| [@salesforce/eslint-plugin-lightning](https://github.com/salesforce/eslint-plugin-lightning) rule valid-apex-method-invocation and its test cases | 2.0.0 | BSD-3-Clause ([text](licenses/LICENSE-eslint-plugin-lightning); its package.json says MIT) | Salesforce.com, Inc. | `engines/eslint/rules/lightning/` |
| [eslint-plugin-import](https://github.com/import-js/eslint-plugin-import) rules default, export, named and namespace, `src/exportMap/`, the test cases of `tests/src/rules` and the fixtures of `tests/files` | 2.32.0 | MIT | Ben Mosher | `engines/eslint/rules/importplugin/` |
| [eslint-module-utils](https://github.com/import-js/eslint-plugin-import/tree/main/utils) (`resolve`, `ignore`, `unambiguous`, `declaredScope`), [eslint-import-resolver-node](https://github.com/import-js/eslint-plugin-import/tree/main/resolvers/node) | 2.14.0, 0.3.10 | MIT | Ben Mosher | `engines/eslint/rules/importplugin/` |
| [resolve](https://github.com/browserify/resolve) (`resolveSync`, `node-modules-paths`), [is-core-module](https://github.com/inspect-js/is-core-module) (core module list), [tsconfig-paths](https://github.com/dividab/tsconfig-paths) (tsconfig lookup) | 2.0.0-next.7, 2.16.2, 3.15.0 | MIT | James Halliday; Jordan Harband; Jonas Kello | `engines/eslint/rules/importplugin/` |
| [eslint-plugin-jest](https://github.com/jest-community/eslint-plugin-jest) rules of the LWC configuration, `src/rules/utils/`, and the test cases of `src/rules/__tests__` | 29.16.0 | MIT | Jonathan Kim | `engines/eslint/rules/jest/` |
| [minimatch](https://github.com/isaacs/minimatch) (matching), [brace-expansion](https://github.com/juliangruber/brace-expansion) | 9.0.9, 2.1.3 | ISC; MIT | Isaac Z. Schlueter and Contributors; Julian Gruber | `engines/eslint/rules/minimatch/` |
| [ESLint](https://github.com/eslint/eslint) scope handling (`languages/js/source-code/source-code.js`, `languages/js/index.js`, `conf/globals.js`) | 9.39.5 | MIT | OpenJS Foundation and other contributors | `engines/eslint/scope/` |
| [eslint-scope](https://github.com/eslint/js/tree/main/packages/eslint-scope), its tests | 8.4.0 and 5.1.1 | BSD-2-Clause ([text](licenses/LICENSE-eslint-scope)) | JS Foundation and other contributors | `engines/eslint/scope/` |
| [esrecurse](https://github.com/estools/esrecurse), [estraverse](https://github.com/estools/estraverse) (visitor keys) | 4.3.0, 5.3.0 | BSD-2-Clause ([esrecurse](licenses/LICENSE-esrecurse), [estraverse](licenses/LICENSE-estraverse)) | Yusuke Suzuki and other contributors | `engines/eslint/scope/` |
| [eslint-visitor-keys](https://github.com/eslint/js/tree/main/packages/eslint-visitor-keys) | 4.2.1 | Apache-2.0 ([text](licenses/LICENSE-eslint-visitor-keys)) | OpenJS Foundation and other contributors | `engines/eslint/scope/` |
| [@babel/eslint-parser](https://github.com/babel/babel/tree/main/eslint/babel-eslint-parser) (`analyze-scope.cjs`, `configuration.cjs`) | 7.29.7 | MIT | The Babel Team | `engines/eslint/scope/` |
| [@typescript-eslint/scope-manager](https://github.com/typescript-eslint/typescript-eslint/tree/main/packages/scope-manager), [@typescript-eslint/visitor-keys](https://github.com/typescript-eslint/typescript-eslint/tree/main/packages/visitor-keys), the scope-manager fixtures | 8.68.0 | MIT | typescript-eslint and other contributors | `engines/eslint/scope/` |
| [globals](https://github.com/sindresorhus/globals) | 17.11.0 and 15.14.0 | MIT | Sindre Sorhus | `engines/eslint/scope/` |
| Globals of [@salesforce/eslint-config-lwc](https://github.com/salesforce/eslint-config-lwc) and eslint-plugin-jest | 4.1.2 | MIT | Salesforce.com, Inc. | `engines/eslint/scope/` |
| Rule metadata of [typescript-eslint](https://github.com/typescript-eslint/typescript-eslint); the rules of @typescript-eslint/eslint-plugin that do not require type information (`dist/rules/`, `dist/util/`), the ast-utils of @typescript-eslint/utils, the PatternVisitor of @typescript-eslint/scope-manager, and the test cases of `packages/eslint-plugin/tests/rules` | 8.68.0 | MIT | typescript-eslint and other contributors | `engines/eslint/catalog.json`, `engines/eslint/rules/tseslint/` |
| Rule metadata of [@lwc/eslint-plugin-lwc](https://github.com/salesforce/eslint-plugin-lwc), [@lwc/eslint-plugin-lwc-platform](https://www.npmjs.com/package/@lwc/eslint-plugin-lwc-platform), [@salesforce/eslint-config-lwc](https://github.com/salesforce/eslint-config-lwc) | 3.5.0, 6.3.0, 4.1.2 | MIT | Salesforce.com, Inc. | `engines/eslint/catalog.json` |
| Rule metadata of [@salesforce/eslint-plugin-lightning](https://github.com/salesforce/eslint-plugin-lightning) | 2.0.0 | BSD-3-Clause ([text](licenses/LICENSE-eslint-plugin-lightning); its package.json says MIT) | Salesforce.com, Inc. | `engines/eslint/catalog.json` |
| Rule metadata of [@salesforce-ux/eslint-plugin-slds](https://www.npmjs.com/package/@salesforce-ux/eslint-plugin-slds) | 1.2.1 | ISC | UXF Tooling Team | `engines/eslint/catalog.json` |
| [@salesforce-ux/eslint-plugin-slds](https://www.npmjs.com/package/@salesforce-ux/eslint-plugin-slds) rules of the SLDS configuration (`build/rules/`, `build/utils/`) | 1.2.1 | ISC ([text](licenses/LICENSE-eslint-plugin-slds)) | UXF Tooling Team | `engines/eslint/rules/slds/` |
| The test cases of [slds-linter](https://github.com/salesforce-ux/slds-linter) (`packages/eslint-plugin-slds/test/rules`) | tag 1.2.1 | Apache-2.0 ([text](licenses/LICENSE-slds-linter)) | Salesforce, Inc. | `engines/eslint/rules/slds/testdata/` |
| [@salesforce-ux/sds-metadata](https://www.npmjs.com/package/@salesforce-ux/sds-metadata) (the JSON files of `current/` that the SLDS rules read) | 1.2.1 | ISC ([text](licenses/LICENSE-sds-metadata)) | UXF Tooling Team | `engines/eslint/rules/slds/metadata/` |
| [chroma-js](https://github.com/gka/chroma.js) (color parsing, `hex`, Lab conversion, `deltaE`, the named colors) | 3.2.0 | BSD-3-Clause; Apache-2.0 for its ColorBrewer colors, which the port does not use ([text](licenses/LICENSE-chroma-js)) | Gregor Aisch | `engines/eslint/rules/slds/chroma.go`, `engines/eslint/rules/slds/chroma_colors.go` |
| Rule metadata of [eslint-plugin-react](https://github.com/jsx-eslint/eslint-plugin-react), [eslint-plugin-jsx-a11y](https://github.com/jsx-eslint/eslint-plugin-jsx-a11y) | 7.37.5, 6.10.2 | MIT | Yannick Croissant; Ethan Cohen | `engines/eslint/catalog.json` |
| Rule metadata of [eslint-plugin-react-hooks](https://github.com/facebook/react) | 7.1.1 | MIT | Meta Platforms, Inc. and affiliates | `engines/eslint/catalog.json` |
| [eslint-plugin-react](https://github.com/jsx-eslint/eslint-plugin-react) rules of the React configuration (`lib/rules/`), `lib/util/`, and the test cases of `tests/lib/rules` | 7.37.5 | MIT | Yannick Croissant | `engines/eslint/rules/react/`, `engines/eslint/rules/reactjsx/`, `engines/eslint/rules/reactlayout/`, `engines/eslint/rules/reactmisc/`, `engines/eslint/rules/reactutil/` |
| [eslint-plugin-react-hooks](https://github.com/facebook/react/tree/main/packages/eslint-plugin-react-hooks) rules rules-of-hooks and exhaustive-deps, and the test cases of `__tests__` | 7.1.1 | MIT | Meta Platforms, Inc. and affiliates | `engines/eslint/rules/reacthooks/` |
| [eslint-plugin-jsx-a11y](https://github.com/jsx-eslint/eslint-plugin-jsx-a11y) rules of the strict configuration (`lib/rules/`), `lib/util/`, and the test cases of `__tests__/src/rules` | 6.10.2 | MIT | Ethan Cohen | `engines/eslint/rules/jsxa11y/` |
| [jsx-ast-utils](https://github.com/jsx-eslint/jsx-ast-utils) and the code snippets of its tests | 3.3.5 | MIT | Ethan Cohen | `engines/eslint/rules/jsxastutils/` |
| [aria-query](https://github.com/A11yance/aria-query) (roles, ARIA properties, DOM elements, element roles) | 5.3.2 | Apache-2.0 ([text](licenses/LICENSE-aria-query)) | A11yance | `engines/eslint/rules/jsxa11y/` |
| [axobject-query](https://github.com/A11yance/axobject-query) (AX objects, element and role mappings) | 4.1.0 | Apache-2.0 ([text](licenses/LICENSE-axobject-query)) | A11yance | `engines/eslint/rules/jsxa11y/` |
| [axe-core](https://github.com/dequelabs/axe-core) (the autocomplete data, `sanitize`, `isValidAutocomplete` and the autocomplete-valid check that jsx-a11y/autocomplete-valid runs); the ported file is under the MPL-2.0 | 4.12.1 | MPL-2.0 ([text](licenses/LICENSE-axe-core)) | Deque Systems, Inc. | `engines/eslint/rules/jsxa11y/axe_autocomplete.go` |
| [damerau-levenshtein](https://github.com/tad-lispy/node-damerau-levenshtein) | 1.0.8 | BSD-2-Clause ([text](licenses/LICENSE-damerau-levenshtein)) | Tadeusz Łazurski | `engines/eslint/rules/jsxa11y/` |
| [doctrine](https://github.com/eslint/doctrine) (`unwrapComment` and the parsing of `@extends` and `@augments` tags) | 2.1.0 | Apache-2.0 ([text](licenses/LICENSE-doctrine)) | JS Foundation and other contributors | `engines/eslint/rules/reactutil/` |
| [estraverse](https://github.com/estools/estraverse) (visitor keys, for eslint-plugin-react's `traverse`) | 5.3.0 | BSD-2-Clause ([text](licenses/LICENSE-estraverse)) | Yusuke Suzuki and other contributors | `engines/eslint/rules/reactutil/` |
| [semver](https://github.com/npm/node-semver) (`coerce` and `satisfies` for the ranges eslint-plugin-react uses) | 6.3.1 | ISC | Isaac Z. Schlueter and Contributors | `engines/eslint/rules/reactutil/` |
| [prop-types](https://github.com/facebook/prop-types) (the names of its exports, for react/no-typos) | 15.8.1 | MIT | Meta Platforms, Inc. and affiliates | `engines/eslint/rules/react/` |
| Rule metadata of [eslint-plugin-import](https://github.com/import-js/eslint-plugin-import), [eslint-plugin-jest](https://github.com/jest-community/eslint-plugin-jest) | 2.32.0, 29.16.0 | MIT | Ben Mosher; Jonathan Kim | `engines/eslint/catalog.json` |
| [@jridgewell/sourcemap-codec](https://github.com/jridgewell/sourcemaps), [@jridgewell/trace-mapping](https://github.com/jridgewell/sourcemaps) | 1.5, 0.3 | MIT | Justin Ridgewell | `engines/uibundle/` |
| [jsoup](https://github.com/jhy/jsoup): the tokenizer states that its XML parser reaches (`TokeniserState`, `Tokeniser.consumeCharacterReference`, parts of `CharacterReader` and `Token`), the base entity names of `EntitiesData`, and the tree construction of `XmlTreeBuilder` | 1.22.2 | MIT ([text](licenses/LICENSE-jsoup)) | Jonathan Hedley | `engines/pmd/html/` |
| [PMD](https://github.com/pmd/pmd): the Apex tree builder (`ApexTreeBuilder.kt`, the `AST*` node classes, `ApexCommentBuilder`), text coordinates, the XML tree renderer, the XPath functions and attribute conversion, ruleset loading, `XPathRule`, message formatting (`RuleContext`), violation suppressors (`NOPMD`, `ApexAnnotationSuppressor`) and violation order; the 54 Java rules of Apex with `Helper`, the abstract rule classes and the Apex metrics (`engines/pmd/apex/rules`); the XML tree (`XmlParserImpl`, `XmlNodeWrapper`, `DOMLineNumbers`; `engines/pmd/xml`); the ECMAScript tree (`EcmascriptTreeBuilder`, the `AST*` node classes and their attributes; `engines/pmd/js`) and `ConsistentReturnRule` (`engines/pmd/js/rules.go`); the HTML tree (`HtmlParser`, `HtmlTreeBuilder`, the `AST*` node classes, `LineNumbers`; `engines/pmd/html`) and the HTML rules `UnnecessaryTypeAttributeRule` and `UseAltAttributeForImagesRule` (`engines/pmd/html/rules.go`); the category rulesets of Apex, ECMAScript, HTML, Visualforce and XML (`engines/pmd/rulesets/category`), the Apex, XML and JavaScript rule tests and the Apex metric tests, the Apex test sources, the XML parser tests (`engines/pmd/xml/testdata/ast`), the JavaScript tree test sources (`engines/pmd/js/testdata/trees/pmd_*.js`), the HTML rule tests (`engines/pmd/html/testdata/rules`) and the HTML tree tests (`engines/pmd/html/testdata/ast`, `engines/pmd/html/testdata/trees/pmd_*.html`) in testdata | 7.26.0 | BSD-style ([text](licenses/LICENSE-pmd)) | InfoEther, LLC and the PMD contributors | `engines/pmd/` |
| [standard-types](https://github.com/apex-dev-tools/standard-types) (the names of the classes of its packages `com.nawforce.runforce.System` and `com.nawforce.runforce.Schema`, for TypeShadowsBuiltInNamespace) | 65.0.0 | BSD-3-Clause | Apex Dev Tools Team | `engines/pmd/apex/rules/` |
| [Summit AST](https://github.com/google/summit-ast) (AST classes and `Translate`) | 2.4.0 | Apache-2.0 ([text](licenses/LICENSE-summit-ast)) | Google LLC | `engines/pmd/apex/summit/` |

The MIT and ISC licenses require that the copyright notice above and the
permission notice of the license accompany copies of the software. The MIT
permission notice:

> Permission is hereby granted, free of charge, to any person obtaining a copy
> of this software and associated documentation files (the "Software"), to deal
> in the Software without restriction, including without limitation the rights
> to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
> copies of the Software, and to permit persons to whom the Software is
> furnished to do so, subject to the following conditions:
>
> The above copyright notice and this permission notice shall be included in
> all copies or substantial portions of the Software.
>
> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
> IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
> FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
> AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
> LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
> OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
> SOFTWARE.

The ISC permission notice:

> Permission to use, copy, modify, and/or distribute this software for any
> purpose with or without fee is hereby granted, provided that the above
> copyright notice and this permission notice appear in all copies.
>
> THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
> WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
> MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
> ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
> WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
> ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
> OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
