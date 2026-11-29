# code-analyzer-plugin

A Go port of [Salesforce Code Analyzer](https://github.com/forcedotcom/code-analyzer) 5.16.0 and of the [code-analyzer-core](https://github.com/forcedotcom/code-analyzer-core) packages it is built on, as a plugin for the sf-compatible mode of the [force CLI](https://github.com/ForceCLI/force). It provides the `sf code-analyzer` commands:

| Command | What it does |
|---|---|
| `sf code-analyzer run` | Runs a selection of rules on a workspace and reports the violations as a table, as details, or in JSON, CSV, HTML, SARIF or XML files. `--severity-threshold` makes the command fail when a violation of that severity or worse is found. |
| `sf code-analyzer rules` | Lists the rules a selection matches. |
| `sf code-analyzer config` | Prints the configuration in effect, as a `code-analyzer.yml` file with descriptions of each field. |
| `sf code-analyzer ast-dump` | Prints the syntax tree that PMD builds for an Apex file, as PMD's XML or as code-analyzer's JSON list of nodes, or writes it to a file. Visualforce files are not supported (see below). |

The plugin is one executable. It needs neither Node.js nor Python. The configuration file, rule selectors, suppression markers, flags, messages, output formats and exit statuses are those of Code Analyzer 5.16.0, so its documentation applies: <https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/overview>.

## Install

```
sf plugins install code-analyzer
```

`sf` here is the force CLI in sf-compatible mode (the `force` binary under the name `sf`, or `force --sf`). The name resolves to `ghcr.io/forcecli/sf-plugins/code-analyzer:latest`.

To use a local build:

```
go build -o code-analyzer .
sf plugins link ./code-analyzer
```

## Engines

| Engine | Upstream | State in this port |
|---|---|---|
| `regex` | regex engine 0.40.0 | Ported. JavaScript regular expressions, including the custom rules of a configuration file, are evaluated with JavaScript semantics on UTF-16 code units. |
| `retire-js` | retire-js engine 0.39.0 and retire 5.4.3 | Ported, with retire's matching code and the bundled vulnerability repository. |
| `flow` | flow engine 0.41.0 and Flow Scanner 0.9.9 (Python) | Ported to Go; Python is not used. `python_command` is accepted and ignored. |
| `apexguru` | ApexGuru engine 0.43.0 | Ported. Uses the org that force passes to the plugin (see below). |
| `uibundle` | uibundle engine 0.2.0 | Ported. JavaScript and TypeScript are parsed with [skyfire](https://github.com/octoberswimmer/skyfire) in place of Babel. |
| `sfge` | Salesforce Graph Engine (sfge engine 0.25.0) | Replaced by rules evaluated with `aer deduce`. Needs an [aer](https://aertest.com) whose `aer deduce` provides the facts the rules read; a run names any that are missing. One rule is exact; the other six follow SFGE's entry points, call resolution and paths, using a value analysis in `aer deduce` (local variables and parameters, not fields) for the paths SFGE proves impossible and for ApexNullPointerException, and do not reproduce the SFGE bugs listed in the engine's README. The tests compare each sample workspace with SFGE's recorded results. See [engines/sfge/README.md](engines/sfge/README.md). |
| `pmd` | PMD engine 0.46.0 (Java, PMD 7.26.0) | Partly ported; Java is not used. The engine describes the 134 rules upstream describes (PMD's rules for Apex, JavaScript, HTML, Visualforce and XML, and the AppExchange rules), with upstream's names, severities, tags, descriptions and links, from the rulesets vendored in `engines/pmd/rulesets`. All 84 Apex rules run on PMD's Apex tree built in Go (`engines/pmd/apex`), with PMD's `NOPMD` comments and `@SuppressWarnings` annotations: the 17 XPath rules with an XPath 3.1 evaluator (`engines/pmd/xpath`), and PMD's 54 Java rules and the 13 AppExchange Java rules ported to Go (`engines/pmd/apex/rules`), each checked against its PMD or AppExchange rule tests. With all 84 rules, the violations matched sf's on three open-source projects (44,503 violations) except where upstream has a bug, listed in the port notes (for example a cyclomatic complexity that counts the wrong condition of a `for` loop, calls nested in other calls that some AppExchange rules skip, and two rules that keep variables from earlier files). UnusedMethod and AvoidInterfaceAsMapKey need PMD's multi-file analysis, which Code Analyzer does not enable; like sf, they report nothing. The 15 XML rules (PMD's MissingEncoding and MistypedCDATASection and the 13 AppExchange rules for metadata files, including ProtectSensitiveData) run on PMD's XML tree built in Go (`engines/pmd/xml`, parsed with `encoding/xml` and reporting malformed files with the XML parser's messages as PMD does); their results matched sf's on three open-source projects, except where upstream has a bug: texts that PMD does not locate in the source, and ProtectSensitiveData, which upstream never reports for a field file with the metadata namespace. The 19 JavaScript rules (17 PMD rules, ConsistentReturn among them, and the AppExchange rule AvoidLwcBubblesComposedTrue) run on PMD's JavaScript tree built in Go (`engines/pmd/js`): upstream parses with Mozilla Rhino 1.7.15, which rejects 658 of the 881 JavaScript files of seven open-source projects (classes, modules, `async` and other current syntax) and then analyzes the tree it rebuilds after the errors; the port parses with [skyfire](https://github.com/octoberswimmer/skyfire), translates its tree into Rhino's nodes, maps the syntax Rhino does not parse to the nearest Rhino node, and reports a file skyfire cannot parse as a processing error. On the files Rhino parses without errors the violations matched sf's except where upstream has a bug, listed in the port notes; in the other files the port reports what the rules find in the whole file. The 5 HTML rules (PMD's AvoidInlineStyles, UnnecessaryTypeAttribute and UseAltAttributeForImages, and the AppExchange rules AvoidHardCodedCredentialsInAura and AvoidUnescapedHtmlInAura) run on PMD's HTML tree built in Go (`engines/pmd/html`), a port of the part of jsoup 1.22.2 that PMD's XML parser uses and of PMD's `LineNumbers`; the trees equal PMD's on 5,203 files of thirteen corpora when the port's fixes are switched off. The port does not reproduce eight upstream bugs listed in the port notes: PMD reads the content of `script` and `style` as markup, gives void elements such as `<img>` the nodes that follow them, computes wrong regions for elements after character references, `>` in attribute values, bogus comments and end tags such as `</span` followed by `>` on the next line, matches `img` and `style` in lower case only, and fails on an `aura:attribute` without a name. Selected rules that are not ported (the rules of Visualforce) are not run, and a warning gives their number. Custom rulesets (`custom_rulesets`) are loaded with a port of PMD's ruleset loading: files, `http` and `https` URLs, and resources of the engine's jars and of the jar files of `java_classpath_entries`, with rule definitions, references with overrides, whole rulesets with excludes, include and exclude patterns, typed properties, language versions and the suppression properties; an invalid ruleset fails with PMD's message. Their XPath rules for Apex, XML, JavaScript and HTML and their references to ported rules run; a rule whose Java class comes from a jar file is listed as upstream lists it and, when selected, not run, with a warning that names it. `java_command` is accepted and validated as upstream validates it without running Java; `java_classpath_entries` is validated as upstream validates it and its jar files are read for rulesets. See [engines/pmd/PORT_NOTES.md](engines/pmd/PORT_NOTES.md). |
| `cpd` | CPD of the PMD engine 0.46.0 (Java) | Not ported yet. |
| `eslint` | ESLint engine 0.47.0 (Node.js) | ESLint 9.39.5's linter is ported (directives, selectors, fixes and suggestions), with skyfire's ESTree parser, scope analysis and code path analysis. The 199 rules of ESLint's own plugin and the 70 rules of the LWC configuration (`@lwc/lwc`, `@lwc/lwc-platform`, `@salesforce/lightning`, `import` and `jest`) and the 64 typescript-eslint rules that do not need TypeScript type information, the 132 rules of the React configuration (eslint-plugin-react, eslint-plugin-react-hooks and eslint-plugin-jsx-a11y), and the 14 SLDS rules for CSS and HTML files (`@salesforce-ux/eslint-plugin-slds`, with CSS parsed by skyfire's `csstree` and HTML by skyfire's `eshtml`) are ported; the typescript-eslint rules that need type information are not: selected rules without a Go implementation are not run, and a warning gives their number. Rule options, of the base configuration and of `/* eslint */` comments, are validated against the rules' schemas as ESLint validates them with ajv. User ESLint configuration files and legacy ignore files are reported as an error of the engine, since they need Node.js. See [engines/eslint/PORT_NOTES.md](engines/eslint/PORT_NOTES.md). |

A selector that names an engine that is not present selects no rules, as in upstream.

## ast-dump

`sf code-analyzer ast-dump --file <file> [--language apex|visualforce|html|xml|javascript] [--format xml|json] [--output-file <file>] [--json]` has the flags, messages, outputs and exit statuses of Code Analyzer 5.16.0, except where upstream has a bug (below). Upstream runs PMD 7.26.0 in Java; the port builds PMD's Apex tree in Go (`engines/pmd/apex`). Its XML and JSON outputs were byte-identical to upstream's for 1323 of 1486 Apex files of three corpora, and 136 more differ only in the JVM hash codes that PMD writes into `MapEntryNode/@Image` (see [engines/pmd/PORT_NOTES.md](engines/pmd/PORT_NOTES.md)). By language:

| `--language` | Upstream 5.16.0 | Port |
|---|---|---|
| `apex` (the default) | the tree | the same tree |
| `visualforce` | the tree | error: the port has no parser that builds PMD's Visualforce tree |
| `html` | always fails: "#document is not a valid XML name" | error: the port builds PMD's HTML tree for rules but does not dump it yet |
| `xml` | always fails: "XmlEncoding is not a valid XML name", or the XML parser's error | error: the port builds PMD's XML tree for rules but does not dump it yet |
| `javascript` | always fails: "Language not supported: javascript" | error: the port builds PMD's JavaScript tree for rules but does not dump it yet |

The errors exit with status 1 and produce no tree. Upstream's failures for `html`, `xml` and `javascript` are bugs, which the port does not reproduce; so is upstream's "Maximum nested tags exceeded" for the json format of a tree more than 100 elements deep, which the port dumps. engines/pmd/PORT_NOTES.md ("Upstream bugs") describes their causes.

The language is never detected from the file extension, because `--language` defaults to `apex`, as in upstream.

## The Target Org Of ApexGuru

`run` declares that it can use an org. force resolves `--target-org` (or the default org) and passes the instance URL and an access token to the plugin in the `SF_PLUGIN_*` environment variables described in force's `docs/sf-plugins.md`; the plugin does not read sf authorization files. The ApexGuru engine uses that org. When `engines.apexguru.target_org` in the configuration file names an org other than the one force passed, the engine reports an error that asks for `--target-org <name>` on the command line. Because force resolves the org for every `run`, a default org adds one request to the org at the start of each run, even when no ApexGuru rule is selected.

## Differences From Upstream

- Violations are reported in a fixed order. Upstream's order depends on which engine and which asynchronous file operation finishes first.
- Error violations for an engine that failed carry the error message without a JavaScript stack trace.
- Messages for malformed JSON or YAML configuration files come from Go's parsers after the same prefix as upstream.
- Telemetry is not sent.
- The workspace listing does not enter `node_modules` folders and folders whose names start with a dot, whose files the workspace leaves out, unless a workspace path or target is in them. Upstream lists their files first, following symbolic links, and leaves them out afterwards; in a repository whose `node_modules` holds links between packages this takes minutes (salesforcedx-vscode: 3.75 million files, of which 10,049 remain), and a broken symbolic link in such a folder fails upstream's run. The files of the workspace are the same.
- The pmd engine keeps the single quotes of rule messages that PMD's message formatting removes ("Avoid empty 'if' statements", where sf prints "Avoid empty if statements"), and matches configured file extensions without regard to case (upstream matches no file for an extension written with an upper case letter).
- The pmd engine's JavaScript rules do not reproduce thirteen upstream bugs (engines/pmd/PORT_NOTES.md, bugs 17 to 29): GlobalVariable reporting assignments whose right side is a global name such as `undefined`, UnreachableCode reporting a `return` followed only by a comment, rules run on the tree Rhino rebuilds after syntax errors, ScopeForInVariable's message naming the variable 'null', AssignmentInOperand violations reported once for each enclosing conditional, names that Rhino does not define (in arrow functions, `catch` parameters and destructuring declarations) reported as global variables, wrong locations (labeled loops, unary expressions, arrow functions, characters outside the Basic Multilingual Plane), `NOPMD` comments that Rhino loses, and processing errors for tagged templates, a `catch` without a parameter and large hexadecimal literals.
- The pmd engine's Apex Java rules do not reproduce eleven upstream bugs (engines/pmd/PORT_NOTES.md, bugs 6 to 16): variables kept from earlier files, violations reported twice, exceptions that lose a file's violations, results that change from run to run, "highest -2147483648" in complexity messages, a cyclomatic complexity that counts the wrong condition of a `for` loop, and calls and assignments nested in others that some AppExchange rules do not check.
- The pmd engine's HTML rules do not reproduce eight upstream bugs (engines/pmd/PORT_NOTES.md, bugs 30 to 37): elements found in the content of `script` and `style`, void elements such as `<img>` whose violation extends over the nodes that follow them, wrong regions after character references, after `>` in an attribute value, after bogus comments and declarations and for end tags written with white space before `>`, `<IMG>` and `STYLE=` not reported, and the processing error for an `aura:attribute` without a name.
- The pmd engine's custom rulesets do not reproduce seven upstream bugs (engines/pmd/PORT_NOTES.md, bugs 38 to 44): the include and exclude patterns of a custom ruleset are applied (upstream ignores them in runs), XPath rules whose expression is missing or does not compile give a warning (upstream drops them without notice), the lines of PMD's error message are joined with line breaks (upstream joins them with the letter n), a ruleset without rules fails with PMD's message instead of a Java stack trace, an unexpected element of a rule is named in the error, a ruleset with a processing instruction before its root element loads, and a rule listed twice in one ruleset gets the ruleset's tag once. The warning about a rule scheduled for removal does not start with `[JAVA StdOut]: `, and the message of an invalid regular expression comes from Go's regexp2 package.
- `ast-dump` does not reproduce four upstream bugs: the json format fails for trees more than 100 elements deep, and every HTML, XML and JavaScript file fails. The port dumps deep trees, and for HTML, XML and JavaScript it reports that it cannot dump the language yet.
- `ast-dump`: for an Apex file that does not parse, the error has PMD's wording, file, and the line, column and offending token of each syntax error, but the lists of expected tokens come from apexfmt's grammar and differ from those of apex-parser. The `--json` error envelope has no `stack` and `cause` fields, which hold JavaScript stack traces in sf.
- Help is printed without the colors of sf's theme file. The confirmation prompt of `config --output-file` for an existing file is a plain `(y/N)` question.

Each package lists its own differences in detail:
[engines/sfge/README.md](engines/sfge/README.md),
[engines/flow/PORT_NOTES.md](engines/flow/PORT_NOTES.md),
[engines/eslint/PORT_NOTES.md](engines/eslint/PORT_NOTES.md),
[engines/pmd/PORT_NOTES.md](engines/pmd/PORT_NOTES.md),
[cmd/PORT_CHECKLIST.md](cmd/PORT_CHECKLIST.md).

## Development

```
go test ./...
go build -o code-analyzer .
./code-analyzer sf-plugin-manifest
```

When developing alongside force, create a local `go.work` (not committed):

```
go work init . ../force
```

The SFGE tests that run a real aer use `SFGE_AER_COMMAND` or `aer` on the path, and are skipped when that aer lacks the facts the rules read.

Releases are published by the GitHub Actions workflow in `.github/workflows/publish.yml` when a `v*` tag is pushed. It builds the executable for Linux, macOS and Windows on amd64 and arm64 and publishes them with `force --sf plugins publish` to `ghcr.io/forcecli/sf-plugins/code-analyzer`.

## License

BSD-3-Clause, as upstream; see [LICENSE](LICENSE). Ported third-party code is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
