# UI Bundle Engine Port Notes

Port of `@salesforce/code-analyzer-uibundle-engine` 0.2.0 (code-analyzer-core
`e2ac4f9`, `packages/code-analyzer-uibundle-engine`) to Go.  The engine does
not run Node.js.

## Files

| Upstream | Go | Status |
| --- | --- | --- |
| `src/plugin.ts`, `src/index.ts` | `plugin.go` | [x] |
| `src/engine.ts` | `engine.go` | [x] |
| `src/rules.ts` | `rules.go` | [x] |
| `src/messages.ts` | `messages.go` | [x] |
| `validators/types.ts`, `validators/sourcemap-io.ts` | `sourcemapio.go` | [x] |
| `validators/classification.ts` | `classification.go` | [x] |
| `validators/missing-sourcemap.ts` | `missing_sourcemap.go` | [x] |
| `validators/path-leakage.ts` | `path_leakage.go` | [x] |
| `validators/invalid-source-references.ts` | `invalid_source_references.go` | [x] |
| `validators/vlq-integrity.ts` | `vlq_integrity.go` | [x] |
| `validators/coverage-analysis.ts` | `coverage_analysis.go` | [x] |
| `validators/structural-coherence.ts` | `structural_coherence.go` | [x] |
| `validators/token-consistency.ts` | `token_consistency.go` | [x] |
| `validators/source-content-verification.ts` | `source_content_verification.go` | [x] |
| `@jridgewell/sourcemap-codec` 1.5.5 `decode`/`encode` | `internal/sourcemap/codec.go` | [x] |
| `@jridgewell/trace-mapping` 0.3.31, `@jridgewell/resolve-uri` 3.1.2 | `internal/sourcemap/tracemap.go`, `resolve.go` | [x] |
| `JSON.parse` (V8 messages) | `internal/jsjson` | [x] |
| `@babel/parser` + `@babel/traverse` | `internal/jsnodes` on skyfire v0.7.0 | [x] with differences below |

JavaScript string semantics (UTF-16 lengths, columns and slices, `trim`, the
`\s` class, `toFixed`, `Buffer.toString("utf8")`) are in `internal/jsstr` and
`sourcemapio.go`.

## Babel node types from skyfire (esbuild)

`internal/jsnodes` walks the esbuild AST in the order of Babel's visitor keys
and names each node with the Babel type the validator counts:

| Babel | esbuild (skyfire `parser`) |
| --- | --- |
| `CallExpression` | `ECall` without optional chain, `EImportCall`, `EImportString`, `ERequireString`, `ERequireResolveString` |
| `NewExpression` | `ENew` |
| `MemberExpression` / `OptionalMemberExpression` | `EDot`, `EIndex` (optional when `OptionalChain` is set); the unexported `EInlinedEnum` |
| `AssignmentExpression` | `EBinary` with an assignment operator, outside destructuring targets |
| `ArrowFunctionExpression`, `FunctionExpression`, `ClassExpression` | `EArrow`, `EFunction`, `EClass` |
| `FunctionDeclaration`, `ClassDeclaration` | `SFunction`, `SClass`; `SLocal` holding an `EFunction` located at the statement (sloppy-mode block function) |
| `ClassMethod`, `ClassProperty` | class `Property` of kind method/getter/setter or field, without a private key |
| `VariableDeclaration` | `SLocal` |
| `ImportDeclaration` | `SImport`, except esbuild's `<runtime>` helper imports |
| `ExportNamedDeclaration` | `SExportClause`, `SExportFrom`, `SExportStar` with alias, exported `SLocal`/`SFunction`/`SClass`/`SEnum`/`SNamespace` |
| `ExportAllDeclaration`, `ExportDefaultDeclaration` | `SExportStar` without alias, `SExportDefault` |
| `ReturnStatement`, `ThrowStatement` | `SReturn` (not the one esbuild writes for an arrow's expression body), `SThrow` |
| `AwaitExpression`, `YieldExpression` | `EAwait`, `EYield` |
| `JSXElement`, `JSXFragment` | `EJSXElement` with or without a tag |

Positions: esbuild records one location per node.  The walker derives
Babel's start where they differ: a call, member access or assignment starts
at its operand including the parentheses around it, found from the source
text when the operand's end is known; an exported declaration starts after
`export` (or `export default`), and the export at the `export` keyword; a
decorated class or member starts at its first decorator.

The walker undoes these transformations of esbuild's visit pass: the lowering
of TypeScript enums and namespaces to `var E = ((E) => {...})(E || {})`
(only the member initializers and namespace statements are visited), the
assignments it adds for TypeScript parameter properties, the
`__decorateParam` wrappers and runtime import for parameter decorators, the
reordering of class members, and the inlining of enum member accesses.

## Differences from upstream

All differences are in `source-content-verification`, which parses with
skyfire where upstream uses Babel.  Each example lists what Babel reports and
what this port reports; the counts come from comparing both on corpora of
real files.

1. Syntax esbuild rejects and Babel recovers from makes the compiled file a
   parse failure (`SourceContentCompiledParseFailed`) or a source file
   without an AST.  Example: `f(await)` and Flow casts `(x: any)` in `.js`
   files.  The message is esbuild's, as in `Expected identifier but found
   ";" (1:5)` where Babel says `Unexpected token (1:5)`.
2. Code that is a syntax error in JavaScript but that both parse: Babel's
   traversal throws `Duplicate declaration "a"` for `let a; let a;`, which
   upstream reports as a parse failure; this port lists the nodes.
3. TypeScript-only declarations have no nodes: `export type T = ...`,
   `export interface I {}`, `import type {A} from "a"`, `declare const x: T`,
   `declare`/`abstract` fields, overload signatures, `declare module`, and
   computed keys of type members (`interface I { [Symbol.iterator](): void }`
   has a `MemberExpression` in Babel).  This changes the source ASTs the
   type-mismatch check looks up nodes in, never the compiled file.
4. esbuild's visit pass removes dead code and simplifies expressions:
   `0 && (module.exports = {...})` has no `AssignmentExpression`,
   `this && this.x` at the top of a module has no `MemberExpression`.
5. Namespace bodies are visited in their lowered form: `export const x = g()`
   inside `namespace N` gives `AssignmentExpression`/`MemberExpression` at
   `x` where Babel gives `ExportNamedDeclaration`/`VariableDeclaration`.
6. Parentheses whose operand's end is not recorded are not found:
   `(y as any)(1)` starts the call at `y` (column 1) where Babel starts it at
   column 0.  This occurs in TypeScript sources only.
7. A function declaration in a block of sloppy-mode code is hoisted by
   esbuild to the top of the block, so it is listed before the statements
   that precede it.
8. A `.ts` file with a type assertion `<T>x` fails in both when JSX is
   enabled; a file whose JSX parse fails at the `>` of a generic arrow
   function `<T>(x) => x` is parsed again without JSX, as Babel falls back to
   TypeScript.  A file with both forms parses here and not in Babel.
9. The parser's line count follows esbuild's locations converted to Babel's
   line breaks (`\n`, `\r\n`, `\r`, U+2028, U+2029).  Babel does not count a
   U+2028 or U+2029 escaped by a backslash inside a string as a line break;
   this port does.

Other differences, outside the parser:

10. A `\u` escape of a lone surrogate in a source map string becomes U+FFFD,
    and snippets are cut in UTF-16 units, so a snippet cut inside a
    surrogate pair ends with U+FFFD where JavaScript keeps the lone
    surrogate.
11. A source map whose `mappings` is an array (the decoded form, which
    TraceMap accepts) has its malformed lines and segments skipped.
12. JSON.parse messages are those of Node.js 25 (V8), which include "(line N column M)"; older Node.js versions word some messages differently.
13. The `VlqDecodingFailed` message is never produced: the JavaScript
    decoder does not throw, and neither does the port.

Errors that upstream raises as TypeErrors from malformed maps (a `null` map
in vlq-integrity, a non-string source in invalid-source-references or
source-content-verification, a negative source line in structural-coherence
or token-consistency) are returned from `RunRules` as errors with the same
messages.

## skyfire API additions that would remove differences

- Return the AST of the parse pass, before the visit pass (or an option to
  skip lowering and simplification): removes differences 4, 5 and 7 and the
  heuristics for enums, parameter properties and parameter decorators.
- Keep TypeScript-only declarations as statements with their location
  (type aliases, interfaces, type-only imports and exports, `declare`
  statements and fields, overloads), and type members with computed keys:
  removes difference 3.
- Record parentheses: the location of the opening parenthesis of a
  parenthesized expression, or the end location of every expression:
  removes difference 6 and the text scanning in `internal/jsnodes/parens.go`.
- Record the location of `export` and `export default` separately from the
  declaration: removes the text scanning in `exportStart` and
  `afterKeyword`.
- Export `js_ast.EInlinedEnum` (or give a way to keep enum member accesses):
  removes the reflection on its type name.
- An error-recovery mode that records errors instead of stopping: reduces
  difference 1.
