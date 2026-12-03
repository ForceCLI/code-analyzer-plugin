# Flow Engine Port Notes

Port of `@salesforce/code-analyzer-flow-engine` 0.42.0 and the Python Flow
Scanner 0.9.9 it runs (code-analyzer-core `d8ede21`,
`packages/code-analyzer-flow-engine`) to Go.  The Go engine does not run
Python: `engines/flow/scanner` is a port of the scanner.

## TypeScript adapter

| Upstream | Go | Status |
| --- | --- | --- |
| `src/plugin.ts` | `plugin.go` | [x] |
| `src/config.ts` | `config.go` | [x] python_command accepted, not used |
| `src/engine.ts` | `engine.go` | [x] |
| `src/hardcoded-catalog.ts` | `catalog.go` | [x] |
| `src/messages.ts` | `messages.go` | [x] |
| `src/python/FlowScannerCommandWrapper.ts` | `engine.go` (`runFlowScanner`, `scanError`, `validateResults`) | [x] |
| `src/python/PythonCommandExecutor.ts` | not ported: no subprocess | n/a |
| `src/python/PythonVersionIdentifier.ts` | not ported: no Python | n/a |

## Flow Scanner (Python) to `scanner/`

| Upstream module | Go file | Status |
| --- | --- | --- |
| `public/custom_parser.py` | `scanner/xmltree.go` | [x] |
| `public/enums.py` | `scanner/enums.go` | [x] |
| `public/data_obj.py` | `scanner/dataobj.go` | [x] |
| `public/parse_utils.py` | `scanner/parseutils.go` | [x] |
| `public/flow_scanner_exceptions.py` | `scanner/errors.go` | [x] |
| `public/contracts.py` | `scanner/querymanager.go` (Go interfaces) | [x] |
| `flow_parser/expression_parser.py` | `scanner/expression.go` | [x] |
| `flow_parser/parse.py` | `scanner/parser.go` | [x] |
| `flow_scanner/util.py` | `scanner/util.go` | [x] |
| `flow_scanner/control_flow.py` | `scanner/controlflow.go` | [x] |
| `flow_scanner/flows.py` | `scanner/flows.go` | [x] |
| `flow_scanner/branch_state.py` | `scanner/branchstate.go` | [x] |
| `flow_scanner/wire.py` | `scanner/wire.go` | [x] |
| `flow_scanner/query_manager.py` | `scanner/querymanager.go` | [x] |
| `flow_scanner/executor.py` | `scanner/executor.go` | [x] |
| `flow_scanner/flow_result.py` | `scanner/results.go` (JSON report only) | [x] |
| `flow_scanner/__main__.py` | `scanner/scan.go` (`Scan`) | [x] |
| logging to `--log_file` | `scanner/log.go` | [x] |
| `flow_scanner/ESAPI.py` | not ported (XML and HTML reports only) | n/a |
| `flow_scanner/flow_metrics.py` | not ported (HTML report) | n/a |
| `flow_scanner/db_storage.py` | not ported (SQLite output) | n/a |
| `queries/default_query.py` | `scanner/queries_default.go` | [x] |
| `queries/optional_query.py` | `scanner/queries_optional.go` | [x] all 13 queries |
| `queries/debug_query.py` | not ported (`--debug_flow` only) | n/a |

Command line options not ported, because the TypeScript adapter does not
pass them: `--dir`, `--flow`, `--chunk`, `--preset`, `--preset_info`,
`--query_info`, `--queries_path`, `--all_queries`, `--query_path` and
`--query_class` (custom query modules), `--debug_flow`, `--crawl_dir`,
`--xml`, `--html`, `--db`, `--no_log`, `--requestor`, `--url`, `--label`,
`--id`, `--service_version`.  The `org` preset is not ported; the `default`
preset is used when `Options.Queries` is nil.

## Tests

| Upstream | Go | Status |
| --- | --- | --- |
| `test/engine.test.ts` | `engine_test.go` | [x] |
| `test/plugin.test.ts` | `plugin_test.go` | [x] Python discovery cases replaced |
| `test/python/FlowScannerCommandWrapper.test.ts` | `scanner/scan_test.go`, `engine_test.go` (`TestScanOutcomesBecomeUpstreamErrors`) | [x] module shadowing case n/a |
| `test/python/PythonCommandExecutor.test.ts` | not applicable (no subprocess) | n/a |
| `test/python/PythonVersionIdentifier.test.ts` | not applicable | n/a |
| `FlowScanner/tests/test_parse_utils.py` | `scanner/parseutils_test.go` | [x] cp1252 locale case n/a |
| parity with the Python scanner | `parity_test.go`, `testdata/parity` | [x] 32 cases |

`testdata/parity/*.json` were produced by running the upstream Python
scanner with PYTHONHASHSEED 0 to 9 and converting its JSON as
`toEngineRunResults` does; `<case>.altN.json` holds another output that some
seeds produce.  `scanner/testdata/python_unit_expectations.json` holds the
results of upstream Python functions (expression parser, `find_cycles`, Id
and copy-name checks, ElementTree line numbers and serialization).
`testdata/synthetic` holds flows written for this port to reach the queries
and executor paths that the upstream test flows do not reach.
`testdata/synthetic/api68` holds flows with the elements of 0.42.0's
changes: a top-level `ends` element (API v68), `runInMode` `UserMode` and an
unknown run mode (treated as `DefaultMode` with a warning in the log), and
hardcoded Ids of 15, 16 and 18 characters; its expected results come from
sf code-analyzer 5.17.0.

`TestParityExternal` runs cases kept outside the repository when
`FLOW_PARITY_CASES` names their cases file.  It was run on 169 flow files
from 26 local Salesforce projects: one case per project with every file
targeted (upstream gave the same output for all ten seeds; 25 of 26 match
exactly), and one case per file with only that file targeted (167 of 169
match).  The remaining differences are difference 4 below.

## Differences from upstream

1. Python is not used.  `python_command` is accepted (it must be a string
   or null) and ignored; the resolved configuration holds the given value
   or null instead of a discovered command, and the field description says
   so.  The Python discovery and version errors do not occur.
2. Order.  Upstream stores results with `list(set(...))`, iterates sets of
   paths, and iterates a frozenset of XML elements whose order depends on
   memory addresses, so its violation order changes between runs.  The Go
   engine reports in discovery order: queries in the order their first
   result was found, results in the order found, the paths of one result in
   the order found.
3. Results that depend on set order upstream: the order formulas are
   expanded in (`seen_resolvers`) and which three flows per influencer
   `MAX_FORMULA_DUPLICATES` keeps, the transform influencer wired last when
   two map to one output, the flow kept by `_assign_or_add_property_flows`
   when several assign one property, and the variable order of parsed
   expressions.  Go uses first-occurrence order.  In the `loops` parity
   case upstream produces two outputs depending on PYTHONHASHSEED; Go
   matches one of them.
4. Name collisions between a root child (variable, element) and a nested
   named element (for example an input parameter with the same name):
   upstream's `get_by_name` and the type kept in `var_types` depend on
   memory addresses.  Go prefers the root child.  In one local project
   (b2b-commerce-on-lightning-quickstart) upstream reported 3 chains twice,
   with the copies differing only in hidden type information; Go reports
   them once.
5. Errors.  The outcomes in which upstream leaves no usable results file
   give the same errors: `ResultsFileNotProduced`, which names the log
   file, when no targeted flow passes validation or none can be scanned,
   `ResultsFileNotValidJson` when report generation fails (for example a
   result for an element without a name), and
   `CouldNotParseExecutionResults` when a result lacks a field.  The JSON
   inside the last message differs (timestamps, result id).  Failures that
   make the Python process exit non-zero (`PythonCommandError` upstream),
   such as an unknown query name or an existing log file, return a Go error
   with a different message.
6. TriggerCallout results have no `elem_code` upstream, so any of them makes
   the run fail with `CouldNotParseExecutionResults`.  The port reproduces
   this.
7. XML is read with `encoding/xml` instead of expat.  UTF-8, UTF-16 with a
   byte order mark and ISO-8859-1 documents are read; well-formedness
   checks can differ in edge cases.
8. The log file has the same line format and level, with a subset of
   upstream's messages and no Python tracebacks.
9. Scans in one process are serialized, because the log output is global.
   Cancellation of the context is checked between flows.
