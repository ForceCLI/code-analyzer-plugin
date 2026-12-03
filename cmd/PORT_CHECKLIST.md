# cmd Port Checklist

Port of the command layer of `sf code-analyzer` 5.17.0 (`src/commands`, `src/lib`,
`messages`), which has the code of 5.16.0 (5.17.0 changes only dependencies).

## Infrastructure

- [x] Message bundles (`messages/*.md`, @salesforce/core markdown loader, util.format tokens)
- [x] ansis styling with its color detection
- [x] `cmd/internal/jsyaml`: js-yaml dump
- [x] `cmd/internal/termtext`: wrap-ansi, string-width, strip-ansi, indent-string
- [x] oclif table (headers-only-with-underline, plain table for CI)
- [x] oclif action spinner (simple and TTY), output buffering while it runs
- [x] Display: error/warn/info/log/table/confirm
- [x] oclif flag parser (multiple, delimiter, options, file exists, once-only, greedy values, required)
- [x] sf error output and exit codes; unknown command (127); `--json` error envelope and `SF_CONTENT_TYPE` for commands with `enableJsonFlag`
- [x] flags-dir and the comma warning of the sf preparse hook
- [x] Help (oclif CommandHelp/SfCommandHelp layout, `-h` short help)

## lib

- [x] utils: StylingUtil, WorkspaceUtil, DateTimeUtils, FileUtil
- [x] factories: config factory (auto-discovery, CLI overrides), engine plugins
- [x] listeners: log displayer/logger, progress spinners, telemetry (no-op emitter)
- [x] writers: results, rules, config, log
- [x] viewers: results, rules, config, action summaries
- [x] models: ConfigModel (annotated YAML)
- [x] actions: run, rules, config, ast-dump (`AstDumpAction`, with the PMD engine's `generateAst` in `engines/pmd`)

## Commands

- [x] `code-analyzer run`
- [x] `code-analyzer rules`
- [x] `code-analyzer config`
- [x] `code-analyzer ast-dump`: Apex trees; Visualforce, HTML, XML and JavaScript reported as not ported (upstream's failures for HTML, XML, JavaScript and deep json trees are bugs and are not reproduced)
- [x] Manifest, `main.go`, engine wiring, ApexGuru org provider

## Tests

- [x] Stubs (SpyDisplay, stub engine plugins, spies)
- [x] StylingUtil, writers, viewers, listeners, factories, WorkspaceUtil
- [x] RunAction, RulesAction, ConfigAction
- [x] Commands (flag parsing), manifest, unknown commands, flags-dir, comma warning
- [x] Output golden tests against sf captures (testdata/cli)
- [x] Table golden output (testdata/tablegold)
- [x] Help golden output (testdata/cli/helpgen.mjs)
- [x] Action spinner (simple and animated)
- [x] Message loader and util.format (testdata/messages)
- [x] End-to-end build and run with the regex engine, and ast-dump
- [x] ast-dump: `ast-dump.test.ts` and `AstDumpAction.test.ts` transcribed (`astdump_test.go`), golden tests against 37 sf captures (`testdata/astdump`, with `.port.*` expectations where upstream has a bug), help goldens
