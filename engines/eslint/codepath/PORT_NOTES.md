# Code path analysis port notes

Package `codepath` is a port of ESLint 9.39.5's code path analysis and of
the part of `SourceCode.traverse()` that interleaves it with the node
visits. ESLint is MIT licensed; `testdata/fixtures/LICENSE` is its license.

## Sources

| ESLint 9.39.5 file | Go file | Notes |
| --- | --- | --- |
| `lib/linter/code-path-analysis/code-path-analyzer.js` | `analyzer.go` | The analyzer emits steps instead of events. |
| `lib/languages/js/source-code/source-code.js` (`traverse()`) | `analyzer.go` (`Steps`) | Visit steps and call steps in ESLint's order. |
| `lib/shared/traverser.js` | `analyzer.go` (`Steps`) | Children come from `ast.Node.EachChild`, or from `WithChildren` / `WithVisitorKeys`. |
| `lib/linter/code-path-analysis/code-path.js` | `codepath.go` | |
| `lib/linter/code-path-analysis/code-path-segment.js` | `segment.go` | |
| `lib/linter/code-path-analysis/id-generator.js` | `segment.go` | |
| `lib/linter/code-path-analysis/fork-context.js` | `fork_context.go` | |
| `lib/linter/code-path-analysis/code-path-state.js` | `state.go` | The five loop context classes are one struct. |
| `lib/linter/code-path-analysis/debug-helpers.js` | `debug.go` | Only `makeDotArrows`; the debug log is left out. |
| `tests/lib/linter/code-path-analysis/code-path-analyzer.js` | `analyzer_test.go`, `fixtures_test.go` | |
| `tests/lib/linter/code-path-analysis/code-path.js` | `analyzer_test.go` | ESLint 9.39.5 has no `code-path-segment.js` test file. |
| `tests/fixtures/code-path-analysis/*.js` | `testdata/fixtures/` | Copied unchanged. |

## API

- `Steps(program, opts...) ([]Step, error)` returns the steps of
  `SourceCode.traverse()`. A `Step` is `EnterNode`, `ExitNode` or
  `CallMethod`; a call step has `Method` (`OnCodePathStart` and the other
  event names), the node argument in `Node`, and `CodePath`, `Segment` or
  `FromSegment`/`ToSegment`. `Step.Args()` returns the listener arguments in
  ESLint's order.
- `CodePath` has `ID`, `Origin`, `Upper`, `ChildCodePaths` and the methods
  `InitialSegment`, `FinalSegments`, `ReturnedSegments`, `ThrownSegments`
  and `TraverseSegments(opts, callback)`; the callback gets a
  `*TraverseController` with `Skip` and `Break`.
- `CodePathSegment` has `ID`, `NextSegments`, `PrevSegments`,
  `AllNextSegments`, `AllPrevSegments`, `Reachable` and
  `IsLoopedPrevSegment`.
- `MakeDotArrows(codePath)` is `debug.makeDotArrows`.

## Behavior kept from ESLint

These follow from JavaScript semantics in the upstream code and change
segment IDs or links, so the port reproduces them:

- `popTryContext` calls `forkContext.makeUnreachable()` with no arguments
  when the ends of both the try and the catch block are unreachable. The
  indexes are `NaN`, so the call creates segments with no previous
  segments and discards them; it only advances the ID counter
  (`makeUnreachableWithoutRange`).
- `removeFromArray` uses `splice(indexOf(value), 1)`, which removes the last
  element when the value is missing (`removeFromSlice`).
- `ForkContext#replaceHead` on an empty context appends, as `splice(-1, 1, x)`
  does on an empty array.
- `isIdentifierReference` compares an `AssignmentPattern`'s `key`, which is
  undefined, so an Identifier in an `AssignmentPattern` is always a
  reference.
- A loop test is a known constant only when it is a `Literal`; its truth
  value is JavaScript's `Boolean(value)`. skyfire leaves `Value` nil for a
  regular expression literal, whose ESTree value is a RegExp object, so a
  literal with `Regex` set counts as true.

Where ESLint throws (an assertion, or a property read on `undefined` for a
tree no parser produces), `Steps` returns an error.

## Visitor keys

`ast.Node.EachChild` uses typescript-eslint's visitor keys. For the
JavaScript node types, eslint-visitor-keys (which ESLint uses with espree)
has the same keys in the same order, without the TypeScript ones, so the
traversal is the same. @babel/eslint-parser's keys order three properties
differently (`PropertyDefinition` `typeAnnotation`, `Identifier` and
`AssignmentPattern` `decorators`), which differ only when those properties
are present, and add `decorators` to `Property`. A linter that needs a
parser's exact order can pass `WithVisitorKeys`.

## Parity with ESLint

`internal/dump-steps.js` runs ESLint's `SourceCode.traverse()` on a list of
files and writes the steps as JSON lines; `parity_test.go` compares them
with `Steps` on skyfire's tree. JavaScript is parsed with espree and
eslint-visitor-keys, TypeScript with @typescript-eslint/parser and its
visitor keys; `DUMP_STEPS_PARSER=typescript` parses JavaScript with
@typescript-eslint/parser too, for Lightning web components with
decorators.

`TestSteps_match_ESLint_for_the_fixtures` checks the committed dump
`testdata/steps.jsonl.gz` (the 237 fixtures and `testdata/constructs`).
`TestSteps_match_ESLint_for_a_corpus` checks dumps listed in
`CODEPATH_PARITY_DUMPS`:

```sh
NM=.../@salesforce/plugin-code-analyzer/node_modules
find "$NM" -name '*.js' -size -400k > js.txt
node engines/eslint/codepath/internal/dump-steps.js "$NM" js.txt js.jsonl
CODEPATH_PARITY_DUMPS=js.jsonl go test -count=1 -run Corpus -v ./engines/eslint/codepath/
```

Results on 2026-11-26 (a file matches when every step, node range and ID
is equal):

| Corpus | Files | Rejected by ESLint's parser | Rejected by skyfire | Exact matches | Different |
| --- | --- | --- | --- | --- | --- |
| ESLint fixtures and `testdata/constructs` | 239 | 0 | 0 | 239 | 0 |
| `.js`, `.mjs`, `.cjs`, `.jsx` under the plugin's node_modules (< 400 KB) | 14,841 | 18 | 0 | 14,823 | 0 |
| `.ts`, `.tsx`, `.mts`, `.cts` (including `.d.ts`) under node_modules (< 400 KB) | 6,562 | 6 | 0 | 6,556 | 0 |
| LWC and Aura `.js` of a Salesforce project, espree | 574 | 280 (decorators) | 0 | 294 | 0 |
| The same files, @typescript-eslint/parser | 574 | 0 | 0 | 574 | 0 |

The files that ESLint's parser rejects are not compared; most are CommonJS
files with a top-level `return` parsed as modules, and files with Flow or
TypeScript syntax in `.js`.
