# Port of the React Compiler rules of eslint-plugin-react-hooks 7.1.1

This file is the plan for porting the 27 rules of eslint-plugin-react-hooks
7.1.1 that are not yet ported (`notYetPorted` in
`engines/eslint/not_yet_ported_test.go`). Twenty-six of them report the
diagnostics of the React Compiler; `component-hook-factories` is a deprecated
rule that reports nothing. The port must give the same messages, locations
and suggestions as the installed plugin.

Abbreviations used below:

- **B**: the installed bundle,
  `$HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules/eslint-plugin-react-hooks/cjs/eslint-plugin-react-hooks.development.js`
  (55,466 lines).
- **N**: code analyzer's `node_modules` folder,
  `$HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules`.
- **src/**: `compiler/packages/babel-plugin-react-compiler/src/` of
  facebook/react at commit `1ddff43c41147b880c22eb363e07aade5a71c5d9`.
- **eprh/**: `packages/eslint-plugin-react-hooks/src/` of facebook/react at the
  same commit.

Line counts of TypeScript are lines that are neither blank nor comments.

## Summary

Done (phases 0 to 12, 2026-12-01). The 26 React Compiler rules and
`component-hook-factories` are ported and registered with the engine;
`notYetPorted` is empty, so every rule of the catalog is ported.

- Code: package `reactcompiler` (about 34,400 lines of Go in 114 files,
  7,600 lines of tests) ports the compiler at commit `1ddff43c` in the
  `lint`, `client` and `ssr` output modes with every option a rule can
  pass; package `reactcompiler/babel` (about 10,050 lines written by hand,
  8,730 generated, 1,700 of tests) ports what the compiler uses of
  @babel/types, @babel/traverse and @babel/code-frame and converts
  skyfire's tree to the trees of hermes-parser and @babel/parser.
- Tests: every recorded message of the compiler's fixtures (with and
  without their pragma options), the plugin's tests and the 214 port
  cases matches (854 messages and 5 option errors; 38 messages after the
  marker lines of decision 8 are removed); the compiler's state after
  each pass matches for 1,495 functions (66,272 dumps); 12 cases document
  the upstream bugs the port does not reproduce.
- Engine: sf code-analyzer 5.16.0 and the port give the same violations
  on `testdata/userFlatConfigs/reactCompiler` (and the same 552 rules),
  design-system-react and reactodia-workspace, except the marker lines of
  decision 8 (1, 3 and 3 messages). With the 26 rules on, the port takes
  2.8 s instead of 2.6 s on design-system-react and 4.6 s instead of
  2.1 s on reactodia-workspace; peak memory grows by less than 5%.
- Documentation: `engines/eslint/PORT_NOTES.md` (React Compiler Rules,
  and the rows of the upstream bugs) and the README.
- Not ported: listed in phase 11's notes and in `PORT_NOTES.md`.

## Decisions

The user made these decisions on 2026-12-01:

1. **Per-pass test oracle.** Build babel-plugin-react-compiler from the
   user's checkout `~/git/react` at commit `1ddff43c`, exported with
   `git archive` into a scratch folder (never a checkout, worktree or install
   inside `~/git/react`). Use the build only as a recording tool. The npm
   package `babel-plugin-react-compiler@0.0.0-experimental-a1856f3-20260417`
   is not used.
2. **hermes-parser.** Convert skyfire's tree to Babel's AST, add a check that
   rejects the syntax that hermes-parser rejects, and document the remaining
   differences, which come from Flow syntax.
3. **Babel layer.** Port @babel/types, @babel/traverse (NodePath, Scope,
   Binding, Renamer, generateUid) and @babel/code-frame into a new Go package
   that only the compiler port uses: `engines/eslint/rules/reactcompiler/babel`.
4. **First step.** Port `component-hook-factories` first.
5. **Per-pass dumps.** Keep them out of the repository. Commit the recording
   scripts and the final ESLint diagnostics of each fixture; regenerate the
   per-pass dumps into a scratch folder on demand, and run the per-pass Go
   tests only when an environment variable names that folder (skipped
   otherwise).
6. **Rule options.** Port the plugin's default configuration first; add the
   options a user can pass (which also enable rule-suppression and
   exhaustive-effect-dependencies) in phase 11, recorded from the fixtures'
   pragmas.
7. **Upstream crashes.** Where upstream throws a JavaScript error and so
   reports nothing for a function, the port reports its diagnostics, and the
   case is documented as a difference with its cause, as the standing rule
   for upstream bugs requires.
8. **Babel's code-frame marker bug.** @babel/code-frame's
   `codeFrameColumns` (7.29.x) marks each middle line of a location that
   spans three or more lines with the length of the location's second
   line, because it reads `source[lineNumber - i]` for every middle line.
   The port does not reproduce it: `babel.CodeFrameColumns` marks each line
   with its own length, and the compiler's messages whose primary location
   spans three or more lines differ from upstream in their marker lines (36
   of the 507 code frames recorded in phase 3). Each such rule message is
   documented as a difference: a `testdata/differences.json` case that
   records upstream's message and checks the port's, and a row in the
   "Upstream Rule Bugs the Port Does Not Reproduce" table of
   `engines/eslint/PORT_NOTES.md` when the rules are wired (phase 11). The
   oracle tests of the code frame may still call the unexported
   reproducing form to compare with the recorded frames.

## Findings

### 1. Upstream source and version

- The installed plugin is byte-identical to the npm tarball of
  `eslint-plugin-react-hooks@7.1.1` (`npm pack` and `diff -r`). Its npm
  `gitHead` is facebook/react `1ddff43c41147b880c22eb363e07aade5a71c5d9`
  (2026-04-17, "Add null check before calling
  fabricSuspendOnActiveViewTransition (#36310)"). The canary
  `7.1.1-canary-d1727fbf-20260417` has the same `gitHead` and the same
  `cjs/` files; only `package.json` differs.
- `git diff da9325b51 1ddff43c4 -- compiler` is empty: the compiler did not
  change between `da9325b5` and `1ddff43c`. The last commit that touches
  `compiler/` is `808e7ed8e` (2026-04-08, "[compiler] Fix set-state-in-effect
  false negative with NewExpression default param (#36107)").
- The bundle matches the source:
  - Every one of the 185 distinct `reason: '...'` strings in the compiler part
    of B (lines 17485–51711) occurs in the TypeScript of `src/`.
  - The top-level function names in that part of B are those of `src/`,
    except functions that the bundler removed as unused (Flood, printers of
    tests) and the functions of the bundled pretty-format.
  - eprh/shared/RunReactCompiler.ts and ReactCompiler.ts appear in B at lines
    51712–52090 with the same constants and logic.
- B contains, besides the compiler: @babel/types (about lines 1500–17000),
  picocolors (17043), @babel/code-frame (17167–17381; `codeFrameColumns` at
  17317), pretty-format (debug output only) and the two classic rules. It
  `require`s `@babel/core`, `@babel/parser`, `zod/v4`,
  `zod-validation-error/v4`, `crypto`, `hermes-parser` and `util` (B 17–23).
  The installed versions in N are @babel/core, parser, traverse, generator and
  types 7.29.7, hermes-parser 0.25.1, zod 4.4.3.
- `component-hook-factories` is `makeDeprecatedRule('7.1.0')` (eprh/index.ts
  18–40, B 55399–55414): `meta.deprecated: true`, `schema: []`, and
  `create()` returns `{}`.

### 2. How the rules run the compiler

Source: eprh/shared/RunReactCompiler.ts and eprh/shared/ReactCompiler.ts
(B 51712–52090).

- **Rule factory.** `makeRule(rule)` (ReactCompiler.ts 110, B 52019) builds
  one ESLint rule per `ErrorCategory`. All 26 have `type: 'problem'`,
  `fixable: 'code'`, `hasSuggestions: true`, schema
  `[{type: 'object', additionalProperties: true}]`, and URL
  `https://react.dev/reference/eslint-plugin-react-hooks/lints/<name>`.
  `create` does all its work at once and returns `{}` (no listeners).
- **Options.** `context.options[0]` (default `{}`) is merged over
  `COMPILER_OPTIONS` (RunReactCompiler.ts 126, B 51779), with
  `environment` merged one level deeper, and passed to `parsePluginOptions`.
  `COMPILER_OPTIONS`:
  - `outputMode: 'lint'`, `panicThreshold: 'none'`, `flowSuppressions: false`;
  - environment set to true: `validateRefAccessDuringRender`,
    `validateNoSetStateInRender`, `validateNoSetStateInEffects`,
    `validateNoJSXInTryStatements`, `validateNoImpureFunctionsInRender`,
    `validateStaticComponents`, `validateNoFreezingKnownMutableFunctions`,
    `validateNoVoidUseMemo`, `validateHooksUsage`,
    `validateNoDerivedComputationsInEffects`;
  - `validateNoCapitalizedCalls: []` (an empty array, which turns the pass on);
  - from the feature flags `eprh_*` (B 51712–51714):
    `enableUseKeyedState: false`, `enableVerboseNoSetStateInEffect: false`,
    `validateExhaustiveEffectDependencies: 'off'`.
  - `parsePluginOptions` runs outside any `try`, so an invalid option makes
    `create` throw. `validateEnvironmentConfig` errors are passed to the logger
    as a bare `CompilerError`, which has no `kind`, so no rule reports them.
- **Parsing.** The compiler does not use ESLint's AST. It parses
  `sourceCode.text` again (RunReactCompiler.ts 190–270, B 51818–51881):
  - if the filename ends in `.ts` or `.tsx`: `@babel/parser` with
    `{sourceFilename: filename, sourceType: 'unambiguous', plugins:
    ['typescript', 'jsx']}`;
  - otherwise (`.js`, `.jsx`, `.mjs`, `.cjs`, any other extension):
    `hermes-parser` with `{babel: true, enableExperimentalComponentSyntax:
    true, sourceFilename: filename, sourceType: 'module'}`;
  - a parse error is caught and ignored; the file then has no diagnostics.
  - Then `@babel/core.transformFromAstSync(ast, text, {filename,
    highlightCode: false, retainLines: true, plugins:
    [[BabelPluginReactCompiler, options]], sourceType: 'module', configFile:
    false, babelrc: false})` runs inside a `try` whose `catch` ignores
    everything. Diagnostics reach the rules only through the logger events
    recorded before any exception.
- **ESLint's AST is used twice:**
  - `mayContainReactCode` (RunReactCompiler.ts 41–125, B 51719–51778): the
    compiler runs only if a top-level statement is a `ComponentDeclaration` or
    `HookDeclaration`, an export of an anonymous function or of such a
    statement, a `FunctionDeclaration` with `__componentDeclaration` or
    `__hookDeclaration` or a name matching `/^[A-Z]/` or `/^use[A-Z0-9]/`, or a
    `VariableDeclaration` whose identifier declarator with such a name is
    initialized with an arrow function or function expression.
  - `getFlowSuppressions` (169, B 51801): every match of
    `/\$FlowFixMe\[([^\]]*)\]/g` in `sourceCode.getAllComments()` gives
    `{line: comment.loc.end.line, code}`.
- **Cache.** `runReactCompiler` (310, B 51914) keeps an LRU of 10 entries
  keyed by filename. An entry is reused if the source text is the same and the
  options are `util.isDeepStrictEqual`. All rules with the same options share
  one compiler run per file.
- **Reporting** (`makeRule`, B 52019–52061). For each event with
  `kind === 'CompileError'` whose `detail.category` equals the rule's
  category:
  - `loc = detail.primaryLocation()`. For a `CompilerDiagnostic` this is the
    location of its first detail of kind `'error'`; for a
    `CompilerErrorDetail` it is `loc`. A null or symbol location (the
    compiler's `GeneratedSource`) is not reported.
  - The report is skipped if a recorded Flow suppression with code
    `react-rule-hook` or `react-rule-unsafe-ref` is on line
    `loc.start.line - 1`.
  - `context.report({message: detail.printErrorMessage(sourceText, {eslint:
    true}), loc, suggest: makeSuggestions(detail.options)})`. The `loc` has
    0-based Babel columns; ESLint adds 1.
  - `makeSuggestions` (B 51954): each compiler suggestion becomes an ESLint
    suggestion with `desc: suggestion.description`, and a fix of
    `insertTextBeforeRange`, `insertTextAfterRange`, `replaceTextRange` or
    `removeRange` with `suggestion.range` and `suggestion.text`.
- **Message text** (src/CompilerError.ts 122–610, B 17656–18046):
  - A heading from `printErrorSummary` (CompilerError.ts 565): `Error:` for
    most categories; `Compilation Skipped:` for EffectDependencies,
    IncompatibleLibrary, PreserveManualMemo and UnsupportedSyntax;
    `Invariant:` and `Todo:` for those categories. Then the reason.
  - Then `\n\n<description>.` if there is a description.
  - For a `CompilerDiagnostic`, each detail: a `'hint'` detail adds
    `\n\n<message>`; an `'error'` detail with a location adds `\n\n`, then
    `<loc.filename>:<line>:<column + 1>\n` if `loc.filename` is set, then the
    code frame with the detail's message. For a `CompilerErrorDetail`: the
    same with the reason as the code-frame message, followed by `\n\n`.
  - `printCodeFrame` (CompilerError.ts 525, B 17976) calls
    `codeFrameColumns(source, {start: {line, column: column + 1}, end: {line,
    column: column + 1}}, {message, linesAbove: 2, linesBelow: 3})` without
    `highlightCode`, so there is no colour. If the location spans 10 lines or
    more, the frame is shortened to the first 7 and last 8 lines with a line
    of spaces and `…` between them.
  - `loc.filename` is set by `@babel/parser` (from `sourceFilename`) but not
    by hermes-parser. Messages for `.ts` and `.tsx` files therefore contain
    the filename that ESLint passes (an absolute path in code analyzer), and
    messages for other files do not. Checked with the installed plugin
    (scratchpad probe `rc-probe/probe.out`).
- **Category to rule** (CompilerError.ts 616–1056, B 18049–18336). The
  severity is the compiler's own; the plugin's `recommended` preset uses it,
  code analyzer does not (in `catalog.json` these rules have no rule set and
  no severity, so they run only if a user turns them on).

  | Rule | Category | Preset | Raised by (src/) |
  |---|---|---|---|
  | capitalized-calls | CapitalizedCalls | off | Validation/ValidateNoCapitalizedCalls.ts |
  | config | Config | recommended | Entrypoint/Program.ts, Entrypoint/Options.ts, HIR/Environment.ts |
  | error-boundaries | ErrorBoundaries | recommended | Validation/ValidateNoJSXInTryStatement.ts |
  | exhaustive-effect-dependencies | EffectExhaustiveDependencies | off | Validation/ValidateExhaustiveDependencies.ts; only when `validateExhaustiveEffectDependencies` is not `'off'` (needs a rule option) |
  | fbt | FBT | off | never raised |
  | gating | Gating | recommended | Entrypoint/Program.ts (gating options) |
  | globals | Globals | recommended | Inference/InferMutationAliasingEffects.ts |
  | hooks | Hooks | off | Validation/ValidateHooksUsage.ts |
  | immutability | Immutability | recommended | Inference/InferMutationAliasingEffects.ts, Validation/ValidateLocalsNotReassignedAfterRender.ts, Validation/ValidateNoFreezingKnownMutableFunctions.ts |
  | incompatible-library | IncompatibleLibrary | recommended (warning) | Inference/InferMutationAliasingEffects.ts (with HIR/DefaultModuleTypeProvider.ts) |
  | invariant | Invariant | off | `CompilerError.invariant` in about 40 files |
  | memo-dependencies | MemoDependencies | off | Validation/ValidateExhaustiveDependencies.ts |
  | memoized-effect-dependencies | EffectDependencies | off | never raised |
  | no-deriving-state-in-effects | EffectDerivationsOfState | off | Validation/ValidateNoDerivedComputationsInEffects.ts (and the `_exp` variant, only with a rule option) |
  | preserve-manual-memoization | PreserveManualMemo | recommended | Validation/ValidatePreservedManualMemoization.ts |
  | purity | Purity | recommended | Inference/InferMutationAliasingEffects.ts |
  | refs | Refs | recommended | Validation/ValidateNoRefAccessInRender.ts |
  | rule-suppression | Suppression | off | Entrypoint/Suppression.ts; not raised with the default options (see below) |
  | set-state-in-effect | EffectSetState | recommended | Validation/ValidateNoSetStateInEffects.ts |
  | set-state-in-render | RenderSetState | recommended | Validation/ValidateNoSetStateInRender.ts |
  | static-components | StaticComponents | recommended | Validation/ValidateStaticComponents.ts |
  | syntax | Syntax | off | HIR/BuildHIR.ts, HIR/HIR.ts |
  | todo | Todo | off | `CompilerError.throwTodo` and Todo details in BuildHIR, HIRBuilder, Codegen, Imports, ValidateContextVariableLValues |
  | unsupported-syntax | UnsupportedSyntax | recommended (warning) | HIR/BuildHIR.ts, HIR/HIRBuilder.ts |
  | use-memo | UseMemo | recommended | Inference/DropManualMemoization.ts, Validation/ValidateUseMemo.ts |
  | void-use-memo | VoidUseMemo | recommended-latest | Validation/ValidateUseMemo.ts |

  `rule-suppression`: `compileProgram` passes `null` as the ESLint rule names
  to `findProgramSuppressions` when both `validateExhaustiveMemoizationDependencies`
  (default true) and `validateHooksUsage` are true, and `flowSuppressions` is
  false (Program.ts 391–402). With the default options no suppression is
  found.

### 3. The compiler in lint mode

- **Entry** (src/Babel/BabelPlugin.ts): on `Program` enter, the plugin calls
  `parsePluginOptions(pass.opts)` again and `compileProgram`. It sets
  `environment.enableResetCacheOnSourceFileChanges` when `NODE_ENV` is
  `development`; that flag only changes generated code.
- **compileProgram** (src/Entrypoint/Program.ts 360–493):
  `shouldSkipCompilation` (`sources` option, an existing import of the
  compiler runtime), `validateRestrictedImports`, `findProgramSuppressions`,
  `ProgramContext`, then `findFunctionsToCompile` (495): a traversal of the
  program that skips classes and visits FunctionDeclaration,
  FunctionExpression and ArrowFunctionExpression; `getReactFunctionType`
  (818) decides from directives (`use memo`, `use forget`, `use no memo`,
  `use no forget`), component and hook syntax and the `compilationMode`
  (default `infer`: `getComponentOrHookLike`, 1049–1220). A function chosen
  for compilation is skipped (`fn.skip()`), so functions nested in it are
  compiled only as part of it.
- **processFn / tryCompileFunction** (571–736): suppressions inside the
  function become a Suppression error. A `CompilerError` returned or thrown
  is logged by `logError` (173) as one `CompileError` event per detail. Any
  other exception (a JavaScript error) is logged as a `PipelineError` event,
  which no rule reports; the diagnostics recorded for that function before
  the exception are lost. In lint mode `processFn` always returns null, so
  `applyCompiledFunctions` never changes the program.
- **Pipeline** (src/Entrypoint/Pipeline.ts 148–531, B 50053–50349). In lint
  mode `enableDropManualMemoization`, `enableMemoization` and
  `enableValidations` are all true (HIR/Environment.ts 633–685), so the full
  pipeline runs, including codegen:
  1. `lower` (BuildHIR) → PruneMaybeThrows → ValidateContextVariableLValues →
     ValidateUseMemo → DropManualMemoization →
     InlineImmediatelyInvokedFunctionExpressions → MergeConsecutiveBlocks →
     assertions
  2. EnterSSA → EliminateRedundantPhi → ConstantPropagation → InferTypes →
     ValidateHooksUsage → ValidateNoCapitalizedCalls →
     OptimizePropsMethodCalls
  3. AnalyseFunctions → InferMutationAliasingEffects → DeadCodeElimination →
     PruneMaybeThrows → InferMutationAliasingRanges
  4. ValidateLocalsNotReassignedAfterRender → ValidateNoRefAccessInRender →
     ValidateNoSetStateInRender → ValidateNoDerivedComputationsInEffects →
     ValidateNoSetStateInEffects → ValidateNoJSXInTryStatement →
     ValidateNoFreezingKnownMutableFunctions
  5. InferReactivePlaces → ValidateExhaustiveDependencies →
     RewriteInstructionKindsBasedOnReassignment → ValidateStaticComponents
  6. InferReactiveScopeVariables → MemoizeFbtAndMacroOperandsInSameScope →
     OutlineFunctions (`enableFunctionOutlining` defaults to true) →
     AlignMethodCallScopes → AlignObjectMethodScopes → PruneUnusedLabelsHIR →
     AlignReactiveScopesToBlockScopesHIR → MergeOverlappingReactiveScopesHIR →
     BuildReactiveScopeTerminalsHIR → FlattenReactiveLoopsHIR →
     FlattenScopesWithHooksOrUseHIR → PropagateScopeDependenciesHIR
  7. BuildReactiveFunction → PruneUnusedLabels → PruneNonEscapingScopes →
     PruneNonReactiveDependencies → PruneUnusedScopes →
     MergeReactiveScopesThatInvalidateTogether → PruneAlwaysInvalidatingScopes
     → PropagateEarlyReturns → PruneUnusedLValues → PromoteUsedTemporaries →
     ExtractScopeDeclarationsFromDestructuring → StabilizeBlockIds →
     RenameVariables → PruneHoistedContexts →
     ValidatePreservedManualMemoization
  8. `codegenFunction` (ReactiveScopes/CodegenReactiveFunction.ts), then
     `env.hasErrors()` → `Err(env.aggregateErrors())`.

  Not run with the lint options: OptimizeForSSR (ssr mode), OutlineJSX
  (`enableJsxOutlining` false), NameAnonymousFunctions
  (`enableNameAnonymousFunctions` false), ValidateSourceLocations, the
  `_exp` derived-computation validator, AssertValidMutableRanges, and Flood
  (`enableForest` false). Codegen and BuildReactiveFunction must be ported:
  they raise Todo and Invariant errors (40 and 27 call sites).
- **Printers are needed.** HIR/PrintHIR.ts and
  ReactiveScopes/PrintReactiveFunction.ts are used in error descriptions
  (`printPlace`, `printIdentifier`, `printManualMemoDependency`,
  `printInstruction`, `printReactiveScopeSummary`, in about 15 passes) and are
  also what the per-pass recordings print. `pretty-format` is used only in
  debug output.
- **Changes to the Babel AST in lint mode.** `HIRBuilder.resolveIdentifier`
  calls `babelBinding.scope.rename(originalName, newName)` when it gives a
  shadowed variable a new name such as `x_0` (HIR/HIRBuilder.ts 292).
  `Environment.generateGloballyUniqueIdentifierName` calls
  `scope.generateUidIdentifier` (HIR/Environment.ts 773). Both change Babel's
  state for the functions compiled later in the same file.
- **Line counts** (TypeScript, `src/` without `__tests__`):

  | Directory | Lines |
  |---|---|
  | HIR | 15,184 |
  | ReactiveScopes | 8,447 |
  | Validation | 5,057 |
  | Inference | 4,439 |
  | Entrypoint | 2,404 |
  | Flood | 1,798 |
  | Optimization | 1,656 |
  | (root: CompilerError.ts, index.ts) | 862 |
  | Utils | 688 |
  | TypeInference | 671 |
  | SSA | 523 |
  | Transform | 152 |
  | Babel | 124 |
  | **Total** | **42,005** |

  The files that lint mode does not run (Flood, OptimizeForSSR, OutlineJsx,
  NameAnonymousFunctions, ValidateSourceLocations, the `_exp` validator,
  Gating.ts, Reanimated.ts, TestUtils.ts, RunReactCompilerBabelPlugin.ts,
  AssertValidMutableRanges, PruneAllReactiveScopes, PruneTemporaryLValues,
  ValidateNoImpureFunctionsInRender) have 4,083 lines, which leaves about
  **37,900 lines**. The largest files: HIR/BuildHIR.ts 4,172;
  Inference/InferMutationAliasingEffects.ts 2,501;
  ReactiveScopes/CodegenReactiveFunction.ts 2,253; HIR/HIR.ts 1,429;
  HIR/visitors.ts 1,254; ReactiveScopes/BuildReactiveFunction.ts 1,253;
  HIR/ObjectShape.ts 1,215; Entrypoint/Program.ts 1,045; HIR/Globals.ts
  1,045; HIR/PrintHIR.ts 994; Validation/ValidateExhaustiveDependencies.ts
  972; Validation/ValidateNoRefAccessInRender.ts 857; CompilerError.ts 809.
  Gating.ts is needed only for the `gating` option's errors in Program.ts, and
  the `_exp` validator (699 lines) only when a user sets
  `validateNoDerivedComputationsInEffects_exp`.

### 4. Babel, zod and hermes-parser

- **Babel imports** in `src/` (without tests and Flood): @babel/types in 20
  files, @babel/traverse (`NodePath`, `Scope`, `Binding` types) in 9,
  @babel/core in 6 (Program, Imports, Gating, Suppression, Reanimated,
  BabelPlugin), @babel/code-frame in CompilerError.ts. @babel/generator is
  not used.
- **NodePath members used**: `.node` (404 uses), `.get(...)` (216),
  `.parentPath`, `.key`, `.scope`, `.skip()`, `.traverse(visitor)` (BuildHIR
  407, 440, 2364, 4489; Program 528, 876, 1104, 1152, 1248; Imports 37, 215;
  FindContextIdentifiers), `.find()`, `.getFunctionParent()`,
  `.getProgramParent()`, `.isReferencedIdentifier()`, and these predicates:
  isArrayPattern, isArrowFunctionExpression, isAssignmentExpression,
  isAssignmentPattern, isBlockStatement, isCallExpression, isExpression,
  isFunctionDeclaration, isFunctionExpression, isIdentifier,
  isImportDeclaration, isImportDefaultSpecifier, isImportNamespaceSpecifier,
  isImportSpecifier, isJSXAttribute, isJSXElement, isJSXEmptyExpression,
  isJSXExpressionContainer, isJSXFragment, isJSXIdentifier,
  isJSXMemberExpression, isJSXNamespacedName, isJSXOpeningElement,
  isJSXSpreadAttribute, isJSXText, isLVal, isMemberExpression,
  isNumericLiteral, isObjectMethod, isObjectPattern, isObjectProperty,
  isOptionalCallExpression, isOptionalMemberExpression, isProperty,
  isRestElement, isSpreadElement, isStringLiteral, isTSTypeAnnotation,
  isTypeAnnotation, isVariableDeclaration, isVariableDeclarator.
  `replaceWith`, `insertBefore`, `insertAfter`, `pushContainer` and
  `unshiftContainer` are used only when compiled code is inserted (not in
  lint mode).
- **Scope and Binding members used**: `scope.getBinding(name)` (HIRBuilder
  203, 251, 305; BuildHIR 421, 450; FindContextIdentifiers 121–162),
  `scope.parent`, `scope.bindings` iterated with `Object.entries` (BuildHIR
  385), `scope.rename`, `scope.generateUid` / `generateUidIdentifier`,
  `hasBinding`; `binding.kind` (`var`, `let`, `const`, `param`, `hoisted`,
  `module`, `local`), `binding.identifier` (used as a key of maps and sets),
  `binding.path` (with `isFunctionDeclaration`, `isVariableDeclarator`,
  `isImport*Specifier`), `binding.scope`.
- **Inside @babel/core before the plugin runs**: `transformFromAstSync`
  clones the AST and builds a `File`, whose `NodePath` for the program crawls
  the scope of the whole file. Babel's scope crawl throws on some
  redeclarations ("Duplicate declaration"); the exception is caught and the
  file has no diagnostics.
- **@babel/types builders** (codegen builds a Babel AST through them; 218
  calls in ReactiveScopes/CodegenReactiveFunction.ts, more in
  Imports.ts and Gating.ts which lint mode does not run): identifier,
  memberExpression, numericLiteral, stringLiteral, callExpression,
  assignmentExpression, blockStatement, variableDeclarator,
  variableDeclaration, expressionStatement, emptyStatement, ifStatement,
  binaryExpression, unaryExpression, spreadElement, returnStatement,
  restElement, objectProperty, updateExpression, templateElement,
  optionalMemberExpression, objectExpression, logicalExpression,
  jsxMemberExpression, jsxIdentifier, functionExpression,
  typeParameterInstantiation, typeCastExpression, typeAnnotation,
  tsSatisfiesExpression, tsAsExpression, tryStatement, templateLiteral,
  switchCase, regExpLiteral, optionalCallExpression, objectPattern,
  objectMethod, nullLiteral, newExpression, metaProperty, labeledStatement,
  jsxSpreadAttribute, jsxOpeningFragment, jsxFragment, jsxClosingFragment,
  debuggerStatement, conditionalExpression, catchClause, booleanLiteral,
  awaitExpression, arrowFunctionExpression, arrayExpression, and through
  `withLoc` wrappers (Codegen 1292–1321): arrayPattern, whileStatement,
  doWhileStatement, switchStatement, forStatement, forOfStatement,
  forInStatement, taggedTemplateExpression, sequenceExpression,
  jsxNamespacedName, jsxElement, jsxAttribute, jsxExpressionContainer,
  jsxText, jsxClosingElement, jsxOpeningElement, throwStatement. Predicates:
  isExpression, isIdentifier, isValidIdentifier, isNode, isMemberExpression,
  isVariableDeclaration, isTSType, isStatement, isReturnStatement,
  isOptionalMemberExpression, isNodesEquivalent, isCallExpression. Babel's
  builders validate their arguments and throw a plain `Error` on an invalid
  one; in the compiler that becomes a `PipelineError` and drops the
  function's diagnostics, so the builders' validation has to be ported for
  the builders codegen uses.
- **What skyfire gives.** skyfire (`estree.Options.Flavor`) produces ESTree in
  espree, typescript-estree or @babel/eslint-parser form. None is Babel's own
  AST: Babel has StringLiteral/NumericLiteral/BooleanLiteral/NullLiteral/
  RegExpLiteral/BigIntLiteral instead of Literal, ObjectProperty and
  ObjectMethod instead of Property, ClassMethod/ClassPrivateMethod/
  ClassProperty/ClassPrivateProperty and PrivateName, OptionalMemberExpression
  and OptionalCallExpression instead of ChainExpression, Directive nodes on
  Program and BlockStatement, `extra.raw`/`extra.parenthesized`, its own TS
  node shapes (TSParameterProperty, TSTypeAnnotation placement, no
  TSAbstract* nodes) and different locations for some nodes (ObjectMethod
  starts at the key; TemplateElement). The existing `engines/eslint/scope`
  ports eslint-scope, whose model (scopes, variables, references) is not
  Babel's (bindings with kinds, binding identity per scope, block scopes as
  Babel defines them, `Renamer`, `uids`). Hence decision 3.
- **@babel/traverse size** (installed lib, JavaScript lines): scope/index.js
  1,018, scope/binding.js 84, scope/lib/renamer.js 132, path/*.js about 3,000
  (of which family, introspection, context, ancestry, index, virtual types and
  visitors are needed: about 1,700), traverse-node/context about 260.
  @babel/code-frame lib/index.js 217 (the highlighting part is not needed).
  @babel/types: the needed parts are VISITOR_KEYS, ALIAS_KEYS, NODE_FIELDS
  validators for the builders above, `isReferenced`, `isBinding`, `isScope`,
  `getBindingIdentifiers`, `isValidIdentifier`, `isNodesEquivalent`; the
  tables can be generated from the installed package.
- **BuildHIR reads type annotations** (`lowerType`, BuildHIR.ts 4529):
  TSTypeReference `Array`, TSArrayType and TS keyword types, and the Flow
  equivalents. It also lowers TSAsExpression, TSSatisfiesExpression,
  TSNonNullExpression, TSInstantiationExpression and TypeCastExpression, and
  reports Todo errors that contain Babel node type names (for example
  `Handle ${stmt.type} statements`). The converter must produce Babel's type
  names and TS shapes exactly.
- **zod** is used only to validate options: `EnvironmentConfigSchema`
  (HIR/Environment.ts 142–505, `parseEnvironmentConfig` 1041,
  `validateEnvironmentConfig` 1052, external function 1072), plugin options
  (Entrypoint/Options.ts: `DynamicGatingOptionsSchema`,
  `CustomOptOutDirectiveSchema`, `CompilerReactTargetSchema`,
  `parsePluginOptions` 324–403) and `TypeSchema` (HIR/TypeSchema.ts, module
  type configs, including the built-in ones of
  HIR/DefaultModuleTypeProvider.ts). The schemas are fixed, so they can be
  written by hand in Go; the error descriptions come from
  `fromZodError(error)` of zod-validation-error v4 and must be reproduced
  exactly for the `config` rule.
- **hermes-parser** (0.25.1, a WebAssembly build of the Hermes parser,
  `N/hermes-parser/dist/HermesParserWASM.js`) parses every file that is not
  `.ts`/`.tsx`. With `babel: true` it converts its ESTree to Babel's shape
  (`dist/babel/TransformESTreeToBabel.js`) and removes Flow types
  (`dist/estree/StripFlowTypesForBabel.js`) and component syntax
  (`dist/estree/StripComponentSyntax.js`). Probe results
  (`rc-scripts/hermes-probe.js`; Babel with code analyzer's options for
  `.js`):
  - Babel accepts, hermes rejects (so these files get no diagnostics):
    decorators (`@dec class`, `@dec m() {}`), class static blocks, `using` and
    `await using`, import attributes with `with`, top-level `await`, string
    names in import and export specifiers.
  - Both accept: private `#x in o`, optional chaining, `??=`, numeric
    separators, BigInt, hashbang, `export * as`, `import.meta`, dynamic
    `import()`, JSX namespaced names and entities, regex flags `v` and `d`,
    duplicate named groups, regex modifiers, identifiers named `component`,
    `hook`, `match`, `type`, `declare`, `opaque`.
  - Hermes accepts, Babel (module) rejects: `with`, legacy octal literals,
    `import ... assert {...}`, `async <T>(x) => x`, `<T,>(x) => x`. These do
    not matter: ESLint's parse fails first and no rule runs.
  - Both accept with different trees: `f<T>(x)` and `a < b > (c)`. Hermes
    reads a call with Flow type arguments (removed for Babel, leaving
    `f(x)`); Babel reads two comparisons.
  - hermes positions are in UTF-16 code units, as in Babel; hermes sets no
    `loc.filename`, no `loc.start.index`, and no `errors` on File; it turns
    `component Foo(bar: T) {}` into a FunctionDeclaration with
    `__componentDeclaration: true` and an ObjectPattern parameter.

### 5. Test material

- **Compiler fixtures**: `src/__tests__/fixtures/compiler/` has 1,719
  inputs (1,447 `.js`, 9 `.jsx`, 1 `.mjs`, 165 `.ts`, 97 `.tsx`) with
  `.expect.md` files. 298 `.expect.md` files have an `## Error` section and 41
  have `## Logs`. The snap runner (`compiler/packages/snap/src/compiler.ts`)
  compiles them in client mode with `panicThreshold: 'all_errors'`,
  `compilationMode: 'all'` and the configuration of the first-line pragma
  (`parseConfigPragmaForTests`), parsing with hermes-parser if the source
  contains `@flow` and with @babel/parser otherwise. The `.expect.md` error
  text is therefore not what the lint rules report; the inputs are the
  useful part.
- **Parse coverage with code analyzer's parsers** (`rc-scripts/fixture-parse.js`):
  1,405 `.js` and 262 `.ts`/`.tsx` inputs parse with both ESLint's parser
  and the compiler's parser; 51 `.js` inputs (Flow) fail in
  @babel/eslint-parser; 1 fails in both.
- **The installed plugin on the fixtures** (`rc-scripts/fixture-lint.js`: all
  27 rules on, default options, @babel/eslint-parser with code analyzer's
  options and @babel/preset-react as in
  `generate/extract-react-rule-cases.js`, @typescript-eslint/parser for
  `.ts`/`.tsx`): 52 fatal parse errors, 296 files with messages, 26
  suggestions. Messages per rule: immutability 73, memo-dependencies 69,
  refs 41, hooks 38, set-state-in-effect 38, todo 24, set-state-in-render 14,
  preserve-manual-memoization 14, void-use-memo 13, invariant 9, purity 9,
  error-boundaries 8, no-deriving-state-in-effects 6, static-components 6,
  globals 5, use-memo 4, unsupported-syntax 1 (plus messages of rules that
  ESLint does not know, from disable comments). The fixtures with default
  options do not exercise capitalized-calls, config, gating,
  incompatible-library, rule-suppression, syntax, fbt,
  memoized-effect-dependencies and exhaustive-effect-dependencies; cases for
  them need the fixtures' pragmas passed as rule options, or new cases.
- **Plugin tests** (eprh `__tests__`): ReactCompilerRuleTypescript-test.ts
  (201 lines, 22 named cases, `immutability` only, @typescript-eslint/parser
  v5) and ReactCompilerRuleFlow-test.ts (147 lines, 14 named cases,
  hermes-eslint, Flow; code analyzer cannot parse these).
  `compiler/packages/eslint-plugin-react-compiler/__tests__` (the older
  standalone plugin) has 25 more small cases (ImpureFunctionCalls,
  InvalidHooks, NoAmbiguousJsx, NoCapitalizedCalls, NoRefAccessInRender,
  PluginTest, ReactCompilerRuleTypescript).
- **Recorder pattern**: `engines/eslint/rules/generate/extract-react-rule-cases.js`
  already records eslint-plugin-react-hooks@7.1.1 cases with code analyzer's
  parsers; `ruletest.RunPluginRuleFiles` and `ruletest.RunPluginCases` run
  the recorded JSON (see `rules/reacthooks/rules_test.go`).

## Recording approach

### Per-pass oracle: the built compiler

Build it once in a new scratch folder (`$W` below), never in `~/git/react`:

```sh
git -C ~/git/react archive 1ddff43c41147b880c22eb363e07aade5a71c5d9 \
	compiler packages/eslint-plugin-react-hooks package.json yarn.lock |
	tar -x -C "$W"
cd "$W/compiler"
ASDF_YARN_VERSION=1.22.17 yarn install --frozen-lockfile --ignore-scripts
cd packages/babel-plugin-react-compiler
ASDF_YARN_VERSION=1.22.17 yarn build    # tsup → dist/index.js (3.7 MB)
```

This was done on 2026-12-01 (install 19 s, 487 MB of `node_modules`; build
succeeded). `dist/index.js` exports `default` (the Babel plugin),
`printFunctionWithOutlined`, `printReactiveFunctionWithOutlined`,
`printHIR`, `printReactiveFunction`, `parseConfigPragmaForTests`,
`validateEnvironmentConfig`, `parsePluginOptions`, `compileProgram`,
`LintRules` and the error classes.

A recording script loads `@babel/core`, `@babel/parser` and `hermes-parser`
from N (the versions the plugin uses), parses as the plugin does, and runs
`transformFromAstSync` with the built plugin and the plugin's lint options
plus a logger with `logEvent` and `debugLogIRs`. `debugLogIRs` receives
`{kind: 'hir' | 'reactive' | 'ast' | 'debug', name, value}` after every
pass; `printFunctionWithOutlined(value)` and
`printReactiveFunctionWithOutlined(value)` give the text. A first version is
in the session scratchpad as `rc-scripts/debug-ir.js`; on the sample
component it printed 45 pass dumps and the same four `CompileError` events
that the installed plugin reports. The final script belongs in
`engines/eslint/rules/generate/` (for example `record-compiler-ir.js`).

Notes:

- `dist/index.js` keeps `@babel/types` external; from `$W` it resolves
  @babel/types 7.26.3, while the installed plugin bundles its own copy. The
  recorder should make the build load N's @babel/types 7.29.7 (for example by
  setting `NODE_PATH` or resolving through `Module.createRequire`) so that
  builder validation is that of 7.29.7.
- The dumps are large: 180 KB for a 10-line component with all passes, so
  hundreds of MB for all fixtures, so they stay out of the repository (decision 5).
- The dumps contain identifier, block and scope numbers, so they also check
  that the port creates identifiers and blocks in the same order.

### Final diagnostics: the installed plugin

Extend the existing recorder (or add `extract-react-compiler-cases.js` next
to it) to:

- run every fixture input with ESLint 9.39.5's `Linter`, the installed
  plugin, all 27 rules on and code analyzer's parser options (the `.jsx`
  options with @babel/preset-react for JavaScript, the `.tsx` options without
  `projectService` for TypeScript), with the fixture's own filename so that
  the compiler chooses the same parser;
- record each case a second time with the fixture's first-line pragma
  converted to rule options (`parseConfigPragmaForTests` of the build gives
  the options; recording the converted options in the JSON keeps the Go test
  independent of the build), which covers the option-dependent rules;
- record the plugin tests (eprh and eslint-plugin-react-compiler) and cases
  written for this port in `testdata/cases/<rule>.js`;
- record the messages, locations, suggestions and fixes, and errors thrown by
  `create` (invalid options).

The `.ts`/`.tsx` messages contain the filename; record it relative to a fixed
directory and let the Go test pass the same path.

### Babel AST and scope oracle

A third script (for example `record-babel-ast.js`) writes, for a corpus of
files:

- the AST that hermes-parser (`babel: true`) or @babel/parser (TS options)
  produces, as JSON with `type`, `start`, `end`, `loc` and the fields of each
  node;
- for each scope that @babel/traverse creates, its block node, its bindings in
  insertion order with `kind`, the identifier's location, the number of
  references and constant violations; and the result of
  `isReferencedIdentifier` for every identifier path;
- whether hermes-parser, @babel/parser with the TS options, and the ESLint
  parser accept the file, with the error.

Corpus: the compiler fixtures, the existing rule test cases of this
repository, and the corpora that skyfire's parser tests already use (test262
and `node_modules` JavaScript lists).

## Phase plan

Each phase ends in a test that runs. `[P]` marks work that can be done in
parallel with the other `[P]` items of the same phase. Estimates are Go lines
without tests, as ranges.

### Phase 0: component-hook-factories

- [x] Port `component-hook-factories` as an empty deprecated rule (in
      `rules/reacthooks`, next to the other plugin rules), with the
      metadata of catalog.json; remove it from `notYetPorted`.
      (`reacthooks/component_hook_factories.go`; the metadata comes from
      catalog.json as for the other rules.)
- [x] Test: catalog and metadata tests pass; a case with the rule on reports
      nothing. (`reacthooks/testdata/cases/component-hook-factories.js`,
      recorded with `extract-react-rule-cases.js` in
      `testdata/extra/component-hook-factories.json`: 4 valid cases with
      both parsers, and an option, which ESLint rejects because the schema
      is empty; run by `TestRules_match_extra_cases`.)

### Phase 1: recording tools (all `[P]`)

- [x] [P] Build script and README section for the per-pass oracle (the
      commands above), and `generate/record-compiler-ir.js` writing the pass
      dumps and the event list of each case.
      (`rules/generate/build-react-compiler.sh`; its header comment holds
      the documentation, and the README entry is left to phase 12. A fresh
      build gave a `dist/index.js` byte-identical to the first one.
      `record-compiler-ir.js` reads the cases files below and writes
      `<dumps>/<base>/<case>.<run>.json.gz` and `index.json`: 1,993 runs,
      1,251 functions, 56,914 pass dumps, 1,534 events; 6.9 MB on disk,
      154 MB uncompressed, 16 s. The events give exactly the recorded
      ESLint messages for all 1,927 runs that ESLint parses. Shared code is
      in `generate/react-compiler-recording.js`.)
- [x] [P] `generate/extract-react-compiler-cases.js` (or an extension of
      `extract-react-rule-cases.js`) for the final diagnostics, with and
      without pragma options.
      (`testdata/fixtures.json`, 1.7 MB: 1,719 fixtures, 234 of them with a
      second run with pragma options; `testdata/plugin-tests.json`, 44 KB:
      40 cases, 18 of eprh (11 TypeScript, 7 Flow) and 22 of
      eslint-plugin-react-compiler, fewer than the counts of `name:` lines
      in Finding 5. File names are `/project/<name>`.)
- [x] [P] `generate/record-babel-ast.js` for ASTs, scopes and parser
      acceptance.
      (The ASTs are recorded by `babel/generate/record-babel-ast.js`,
      written in phase 2. Scopes, bindings, `isReferencedIdentifier` and the
      acceptance of hermes-parser, @babel/parser with the TS options and the
      ESLint parser are recorded by `rules/generate/record-babel-scopes.js`
      into a folder outside the repository; the sources that a parser
      rejects among the fixtures and plugin tests are in
      `testdata/parser-rejections.json` (18 KB). Corpus results: fixtures
      1,719 (compiler parser rejects 1, ESLint 52); test262 36,036 (hermes
      rejects 3,170, ESLint 3,693, Babel scope errors 77 "Duplicate
      declaration"; 1,007 files that ESLint accepts and hermes rejects:
      escapes of Other_ID_Start characters such as `℘` in identifiers
      (524), private names such as `#$` and `#_` ("empty private
      identifier", 448), `static prototype()` methods (16), `return`
      outside a function (12)); node_modules JavaScript 5,549 (hermes
      rejects 43); this repository's React rule cases 41,488 (compiler
      parser rejects 103, scope errors 1).)
- [x] [P] `generate/extract-babel-types-tables.js` writing the @babel/types
      7.29.7 tables (VISITOR_KEYS, ALIAS_KEYS, builder field validators) as
      `*_gen.go`.
      (Written in phase 2 as `babel/generate/extract-babel-types-tables.js`;
      run again, its output equals `babel/types_tables_gen.go` after
      gofmt.)
- [x] Test: each script runs over the fixtures; the recorded final
      diagnostics agree with the counts in Finding 5.
      (Messages per rule, 52 fatal parse errors and 26 suggestions are equal.
      Files with messages: 292, not 296; the 4 others have only
      unused-disable-directive warnings, which code analyzer turns off
      and `rc-scripts/fixture-lint.js` did not.)

### Phase 2: Babel layer, package `reactcompiler/babel` (about 7,000–10,000 lines)

Done on 2026-12-01: 10,000 lines of Go written by hand, 8,700 generated,
1,700 of tests; recorders in `babel/generate`. The plugin bundles its own
copy of @babel/types, which differs from N's 7.29.7 in aliases, visitor
keys, validators and identifier tables: the compiler's `t.*` calls use the
bundled copy (`babel.Bundled`, extracted by compiling the bundle with an
added export), @babel/traverse uses N's (`babel.Installed`).

- [x] Node representation that keeps Babel's field order and `extra`, and
      the generated tables (VISITOR_KEYS, aliases, `is<Type>` predicates).
      Note: `node.go` (`Node` with ordered `Props`), `json.go`
      (JSON.stringify output, an order-keeping reader, JavaScript number
      formatting, WTF-8 for lone surrogates), `types_tables_gen.go` from
      `generate/extract-babel-types-tables.js` (both copies).
- [x] [P] Converter from skyfire's Babel-flavored ESTree to the AST that
      hermes-parser produces with `babel: true` (types, fields, locations).
      Test: equal to the recorded hermes ASTs for the corpus.
      Note: `hermes*.go`. Recorded with `generate/record-babel-ast.js`
      (SHA-256 of the key-sorted JSON per file in `testdata/corpus`): 1,462
      files match, 0 differ; external corpora (env-gated) 37,042 match and 25
      differ (17 hermes-parser bugs, 7 skyfire problems, 1 comment). Four
      hermes-parser bugs are not reproduced (a BigInt with two `_`, `static
      ["prototype"]()`, a `["constructor"]` field, a comment lost between
      `async` and an arrow parameter), each with a `difference-*` case.
- [x] [P] Converter from skyfire's typescript-estree tree to the AST that
      @babel/parser produces with `typescript` and `jsx`, with
      `sourceType: 'unambiguous'`. Test: equal to the recorded @babel/parser
      ASTs.
      Note: `typescript*.go`: 306 files match in the repository, 4,256
      external. Not matched: an ambiguous top-level `await` in a file
      without import or export (Babel re-parses it as a script, where
      `await (x)` is a call).
- [x] [P] Rejection checks: syntax that hermes-parser rejects (decorators,
      static blocks, `using`, import attributes, top-level `await`, string
      module names, and whatever the corpus recording adds), and syntax that
      @babel/parser with these options rejects but typescript-eslint accepts
      (for example `<T>expr` casts in `.ts`, redeclarations). Test: the
      recorded acceptance of the corpus.
      Note: `hermes_reject.go` also rejects `return` and `await` outside
      functions and identifier characters missing from hermes's tables;
      `typescript_reject.go` ports Babel's TS scope handler and its other
      early errors.
- [x] [P] @babel/types helpers: `isReferenced`, `isBinding`, `isScope`,
      `getBindingIdentifiers`, `isValidIdentifier`, `isNodesEquivalent`,
      and the builders codegen uses, with Babel's validation errors. Test:
      table tests recorded from N's @babel/types.
      Note: recorded from both copies (`generate/record-babel-types-cases.js`,
      about 15,000 builder calls); all 76 builders the compiler calls have
      wrappers (`babel.Identifier(...)`, ...).
- [x] [P] @babel/traverse: NodePath (`get` with dotted paths, `parentPath`,
      `key`, `listKey`, `container`, `find`, `getFunctionParent`,
      `getProgramParent`, predicates, `isReferencedIdentifier`, `traverse`
      with visitors by type and alias, `enter`/`exit`, `skip`, `stop`), Scope
      (the collector visitor, bindings in insertion order, `getBinding`,
      `hasBinding`, `parent`, the duplicate-declaration error, `rename` with
      Babel's Renamer, `generateUid`/`generateUidIdentifier` with `uids`,
      `hasLabel`, `hasGlobal`, `hasReference`), Binding (`kind`,
      `identifier`, `path`, `scope`, references, constant violations). Test:
      the recorded scope dumps for the corpus.
      Note: `traverse_*.go`, `scope*.go`; `babel.NewFile` does what
      @babel/core's File does. Recorded with `generate/record-babel-scope.js`
      through `transformFromAstSync`: 1,776 files match on ASTs from
      `babel.Parse`. Not ported (lint mode does not use them):
      `splitExportDeclaration` in the Renamer and the tree-changing path
      methods.
- [x] [P] @babel/code-frame `codeFrameColumns` without highlighting. Test:
      cases recorded from N's @babel/code-frame (multi-line ranges, tabs,
      CRLF, a range past the end, line-number widths).
      Note: recorded from the bundle's copy. Upstream bug not reproduced:
      the marker line of each middle line of a range of three or more lines
      has the length of the second line (`source[lineNumber - i]`); the port
      uses each line's own length. This changes messages whose location
      spans three or more lines.

### Phase 3: errors, options and environment (about 3,000–4,000 lines; `[P]` with phase 2)

- [x] CompilerError.ts: categories, rule table, `CompilerDiagnostic`,
      `CompilerErrorDetail`, `CompilerError`, `printErrorMessage`,
      suggestions. Test: messages built from recorded details equal the
      recorded rule messages.
- [x] Options.ts, the `EnvironmentConfigSchema` and other schemas written by
      hand, and the `fromZodError` message format of zod-validation-error v4.
      Test: recorded `config` rule cases with invalid options, and table
      tests recorded from zod.
- [x] Environment.ts, Globals.ts, ObjectShape.ts, TypeSchema.ts,
      DefaultModuleTypeProvider.ts, Types.ts. Test: shapes and globals
      compared with a dump from the build.

Phase 3 notes:

- **Package.** The compiler is package `reactcompiler` (this folder); one
  Go file per upstream file (`compiler_error.go`, `options.go`,
  `environment_config.go`, `environment.go`, `globals.go`,
  `object_shape.go`, `type_schema.go`, `default_module_type_provider.go`,
  `types.go`), plus `zod.go` (the zod and zod-validation-error
  replacement), `code_frame.go`, `logger.go`, `source_location.go` and
  `ordered_map.go` (`OrderedMap`, a JavaScript `Map` with string keys).
- **Oracle.** The recorders in `generate/` load the installed bundle B with
  its internal functions exported (`generate/bundle-internals.js`), because
  B uses zod 4.4.3 from N while the build bundles zod 4.1.12.
  `record-errors.js` writes `testdata/errors.json` (471 CompileError
  details of 318 fixtures and built details, 71 aggregates, 507 code-frame
  calls), `record-options.js` writes `testdata/options.json` (45 rule-option
  cases, 74 zod cases), `record-shapes.js` writes `testdata/shapes.json`
  (151 shapes, 64 globals, module types, 7 environments of lookups). All
  Go tests pass, also with `-race`.
- **Interfaces for later phases.**
  - Throwing: `Invariant`, `ThrowTodo`, `ThrowInvalidJS`,
    `ThrowInvalidReact`, `ThrowInvalidConfig`, `ThrowDiagnostic` and
    `Throw` panic with a `*CompilerError`; `RecoverCompilerError` is the
    `catch`. Other panics stand for JavaScript errors (PipelineError).
  - Locations: `*SourceLocation` is nil for null and `GeneratedSource` for
    the symbol; its fields are those of `babel.SourceLocation`, which
    phase 4 converts.
  - Nullable strings are `*string` (`Str`), except where "" cannot occur
    upstream (shape ids, `RestParam`, `HookKind`, `KnownIncompatible`),
    where "" stands for null.
  - `hir.go` holds the HIR.ts subset the shapes need (`Effect`,
    `ValueKind`, `ValueReason`, the id types and `Make*Id`, `Place`,
    `Identifier` without `Scope`, `SpreadPattern`, `Hole`, `Argument`,
    `NonLocalBinding`, `PropertyLiteral`, `GetHookKindForType`); phase 4
    adds the rest of HIR.ts there. `aliasing_effects.go` holds the
    `AliasingEffect` types (one struct per kind) except `CreateFunction`,
    which phase 6 adds. `Environment` has the parts that need neither Babel
    nor the HIR; phase 4 adds the Babel scope, parent function, context and
    hoisted identifiers, `generateGloballyUniqueIdentifierName` and the
    outlined functions, phase 11 the ProgramContext.
  - Options: `MergeRuleOptions(context.options[0])` then
    `ParsePluginOptions` give the lint options or the `*CompilerError` that
    makes upstream's `create` throw (phase 11 reports it as ESLint does).
    Options that `parsePluginOptions` does not validate keep the values
    of the rule options (`any`). Objects are `jsvalue.Object` (ordered) or
    `map[string]any` (keys read in sorted order). The second
    `parsePluginOptions` call in BabelPlugin.ts gives the same result and
    is not ported.
  - Code frames: `CodeFrameColumns` (a `CodeFrameFunc` variable) must be
    set to an adapter of `babel.CodeFrameColumns` once package `babel`
    builds: `babel.CodeFrameLocation{Start: &babel.CodeFramePosition{Line:
    babel.IntPtr(l), Column: babel.IntPtr(c)}, ...}` and
    `babel.CodeFrameOptions{LinesAbove: babel.IntPtr(2), LinesBelow:
    babel.IntPtr(3), Message: m}`. The tests use the recorded frames.
    Package `babel` does not reproduce upstream's `getMarkerLines` error
    for the middle lines of a location of three or more lines; 36 of the
    507 recorded frames have such locations, so those rule messages will
    differ from upstream's in the marker lines.
  - Global counters: `MakeType` and generated shape ids use process-wide
    counters as upstream; the built-in shapes leave them at 28 and 111,
    as in B.
  - Identity: types are pointers (`Type` interface); `PrimitiveType`,
    `PolyType` and `ObjectMethodType` have a blank `byte` field, since Go
    may give two pointers to zero-size values the same address and
    upstream compares types by identity.
- **Not ported, with cause.** The zod validation of a module type
  configuration (`TypeSchema`): a `moduleTypeProvider` that rule options
  can give is not a function, which is a Config error before any
  configuration is read, and `DefaultModuleTypeProvider`'s configurations
  are valid. A non-null `flowTypeProvider` makes `NewEnvironment` panic with
  upstream's `TypeError: env.config.flowTypeProvider is not a function`
  (a PipelineError upstream).
- **Upstream bug not reproduced.** `Types.ts`'s `phiTypeEquals` has no
  `return true` after comparing the operands, so two PhiTypes are never
  equal upstream. `TypeEquals` returns true for PhiTypes with the same
  operands (test
  `TestTypeEqualsComparesPhiOperandsByIdentityAndReturnsTrueWhereUpstreamCannot`).
  Only InferTypes' `bindVariableTo` can see the difference (two resolved
  operands that are equal PhiTypes); phase 5 records it in
  `testdata/differences.json` if a fixture reaches it.

### Phase 4: HIR and lowering (about 10,000–12,000 lines)

- [x] HIR.ts, HIRBuilder.ts, visitors.ts, PrintHIR.ts,
      FindContextIdentifiers.ts, MergeConsecutiveBlocks, PruneMaybeThrows,
      the assertion passes, Dominator.ts, ComputeUnconditionalBlocks.
- [x] BuildHIR.ts, split by area: [P] statements, [P] expressions,
      [P] assignments and patterns, [P] JSX and fbt, [P] optional chains and
      member expressions, [P] functions, context and hoisting.
- [x] Test: the `HIR` and `PruneMaybeThrows` dumps equal the recorded dumps
      for all fixtures that parse; the Todo, Syntax, UnsupportedSyntax and
      Invariant events raised during lowering match.
- [x] Rule wiring skeleton (can start here): `mayContainReactCode`, Flow
      suppressions, the per-file cache, `makeRule` reporting and suggestions,
      the 26 rules registered, running only the passes ported so far. Test:
      `syntax`, `unsupported-syntax` and the lowering part of `todo` against
      the recorded final diagnostics.

Phase 4 notes:

- **Files.** `hir.go` (HIR.ts without the reactive-function types, which
  phase 9 adds), `hir_builder.go`, `visitors.go`, `print_hir.go` (with
  `printReactiveScopeSummary` and `printDependency`), `build_hir.go`
  (`Lower`, function and context helpers, `LowerType`),
  `build_hir_statements.go`, `build_hir_expressions.go`,
  `build_hir_assignment.go`, `build_hir_jsx.go`, `build_hir_member.go`,
  `build_hir_shared.go`, `find_context_identifiers.go`,
  `merge_consecutive_blocks.go`, `prune_maybe_throws.go`, `assert_*.go`,
  `dominator.go`, `compute_unconditional_blocks.go`, `utils.go`,
  `js_collections.go` (`JSMap`, `JSSet`: insertion order and JavaScript's
  behavior when entries are added or deleted during iteration),
  `program_context.go` (the part of ProgramContext that lowering uses),
  `pipeline.go`, `program.go`, `run_react_compiler.go`,
  `react_compiler_rules.go`. About 9,600 lines of Go and 1,700 of tests.
- **Representation.** A union of object types is an interface with one
  pointer type per member (`Terminal`, `InstructionValue`, `Pattern`,
  `Argument`, `ObjectPropertyOrSpread`, `JsxTag`). A slice that upstream
  allows to be null is nil for null and non-nil for `[]`. `{...place}` is
  `CopyPlace`. `Identifier.MutableRange` is a pointer, because later passes
  share ranges between identifiers. Labels and nullable kinds use "" for
  null. The `each*` visitors return lazy `iter.Seq` values, as upstream's
  generators read the fields as they go. `PrintTerminal` returns
  `[]string`.
- **Environment.** `NewFunctionEnvironment` adds the Babel scope, the
  function path, the context and hoisted identifiers and the program
  context; `GenerateGloballyUniqueIdentifierName` and the outlined
  functions are there. `CodeFrameColumns` is `babel.CodeFrameColumns`
  (decision 8); `code_frame_test.go` checks every recorded frame and lists
  the 26 frames that differ in `testdata/code-frame-differences.json`.
- **Program.** `program.go` ports the lint-mode part of Program.ts
  (function discovery, `getReactFunctionType`, directives, `processFn`,
  `tryCompileFunction`, Suppression.ts, the sources and restricted-import
  checks). Phase 11 adds gating, imports and the options that phase 4 keeps
  in `programCompilation`. `getFunctionName` and the cache of
  RunReactCompiler.ts follow upstream's intended behavior (see "Upstream
  bugs not reproduced" below).
- **Rules.** `Rules` maps `react-hooks/<name>` to the 26 create functions
  in the form of the other plugins. They are not yet in the plugin list of
  `rules/rules.go` and still in `notYetPorted`; phase 11 adds and removes
  them. The pipeline stops after PruneMaybeThrows (`pipeline.go` marks where
  phase 5 continues).
- **Tests.** `TestLowering_matches_the_recorded_hir_and_prune_maybe_throws_dumps_and_lowering_errors`
  (runs when `REACT_COMPILER_IR_DUMPS` names the dumps folder): of the
  default-option runs, 58 are skipped because ESLint's parser rejects the
  file (the Flow fixtures, which the port's hermes conversion also
  rejects); for the others all 967 functions match in both dumps (1,928
  passes), and the 21 lowering errors match (6 of them only after the
  marker lines of decision 8 are removed); 11 functions are not compared
  for errors because a later pass threw upstream. `TestLowering_rules_report_the_recorded_messages_of_lowering_errors`
  compares the lowering messages of `syntax`, `unsupported-syntax` and
  `todo` with `testdata/fixtures.json`: 18 messages equal, and two
  fixtures are listed as exceptions until phase 6, because upstream's
  InferMutationAliasingEffects throws "Expected value kind to be
  initialized" there and the invariant replaces the lowering error.
  (Phase 5 renamed and extended these tests; see its notes.)
- **Deviations.** `path.toString()` (generator output) is the node's
  source text (`nodeText`); they differ only with comments or unusual
  spacing in a private-name or unsupported member property. Throws of the
  `invariant` npm package and `assertExhaustive` are plain panics, which
  become PipelineErrors as upstream's plain Errors do. The printer leaves
  out `printAliases` and the CreateFunction effect (phase 6); its Apply
  effect prints a signature without aliasing as JSON in the Go field order,
  which phase 6 must check against the dumps.
- **Process-wide state.** The rules hold one lock for a whole compiler run,
  so that the type counter advances one compilation at a time. The
  recordings ran all cases in one process, so type ids in later dumps
  (from InferTypes on) depend on the cases recorded before; phase 5 has to
  compare them with that in mind.
- **Upstream bugs not reproduced** (corrected after phase 4, for phase 12's
  `PORT_NOTES.md`). Each is a difference in `testdata/differences.json`,
  recorded by `generate/record-differences.js` (upstream's result and the
  port's), and the recorders can remove it from the code they load
  (`--without-upstream-bugs`, `UPSTREAM_BUGS` in
  `rules/generate/react-compiler-recording.js`). With all three removed,
  the recorded final diagnostics of the 1,953 fixture runs and the 40
  plugin tests are unchanged; the per-pass recordings differ in 5 fixture
  runs, which compile 9 more functions (named by an assignment or a
  default value) without diagnostics. The cases of `differences.json` were
  written to show each difference.
  1. `getFunctionName` (Program.ts) compares `parent.get('operator')`, a
     NodePath, with `'='` and negates `parent.get('computed')`, a NodePath,
     so a function is never named by an assignment, an object property or
     a default value. The port reads the node's `operator` and `computed`
     (`programGetFunctionName`), so compilationMode `infer` compiles such
     functions as components and hooks. Cases: 4 (assignment, member
     assignment, property, default value), where the port reports a
     `hooks` message and upstream nothing; test
     `TestFindFunctionsToCompile_names_a_function_by_declarator_plain_assignment_property_or_default_value`
     and the differences test.
  2. `LRUCache.get` (RunReactCompiler.ts) copies `values[head + i]` to
     `values[head + i + 1]` for increasing `i`, so the slots between the
     head and the found entry become copies of the old head, and counts
     the copies from the found entry's index rather than its distance from
     the head. The port moves the found entry to the head and the entries
     before it one slot back. The cache only saves compiler runs, so no
     message changes; the difference records the slots after 11
     operations with upstream's class and the port's, test
     `TestLRUCache_get_moves_the_found_entry_to_the_head_and_keeps_the_order_of_the_others`.
  3. `validateIdentifierName` (HIR.ts) builds an "Expected a valid
     identifier name" error for a name that `t.isValidIdentifier` rejects
     but not reserved by `isReservedWord` (`yield`, `await`) and does not
     return it. The port returns it, as the reserved-word branch does;
     `makeIdentifierName` then throws it, so the function is not compiled
     and its other diagnostics are dropped, and the error's location is
     the generated source, which no rule reports. Cases: 2 (`var yield`
     and `var await` in a `.ts` script), where upstream reports a `todo`
     and a `hooks` message and the port nothing.

### Phase 5: early passes (about 3,000–4,000 lines; each item `[P]` once phase 4 is done)

- [x] [P] ValidateContextVariableLValues, ValidateUseMemo,
      DropManualMemoization.
- [x] [P] InlineImmediatelyInvokedFunctionExpressions.
- [x] [P] EnterSSA, EliminateRedundantPhi, ConstantPropagation.
- [x] [P] InferTypes.
- [x] [P] ValidateHooksUsage, ValidateNoCapitalizedCalls,
      OptimizePropsMethodCalls.
- [x] Test: dumps up to `OptimizePropsMethodCalls`; rules `hooks`,
      `capitalized-calls`, `use-memo`, `void-use-memo`.

Phase 5 notes:

- **Files.** One Go file per upstream file:
  `validate_context_variable_lvalues.go`, `validate_use_memo.go`,
  `drop_manual_memoization.go` (also exports `CollectMaybeMemoDependencies`
  for ValidatePreservedManualMemoization in phase 9),
  `inline_immediately_invoked_function_expressions.go`, `enter_ssa.go`,
  `eliminate_redundant_phi.go`, `constant_propagation.go`,
  `infer_types.go`, `validate_hooks_usage.go`,
  `validate_no_capitalized_calls.go`, `optimize_props_method_calls.go`;
  `pipeline.go` runs them in upstream's order and under its conditions
  and marks where phase 6 continues. About 2,600 lines of Go and 770 of
  tests. Five forked agents ported the five `[P]` items, each in files
  behind its own build tag until integration.
- **Oracle without the upstream bugs.** The per-pass tests now require a
  recording made with `record-compiler-ir.js --without-upstream-bugs`
  (checked through `<dumps>/recording.json`), since the port follows
  upstream's intended behavior (phase 4's "Upstream bugs not
  reproduced"). `REACT_COMPILER_IR_DUMPS` must name such a folder.
- **Process-wide counters.** Type ids (`typeCounter`) are never printed
  (`printType` prints nothing for a type variable), but generated shape
  ids (`nextAnonId`, printed as `<generated_N>`) are, from InferTypes on:
  runs with `enableCustomTypeDefinitionForReanimated` print
  `<generated_129>`, `<generated_133>` and `<generated_149>`, created by
  earlier runs of the same recorder process. The recorder now loads the
  build with an added export of both counters and records their values at
  the start of each run (`counters`); `withRecordedCounters` in
  `pipeline_test.go` sets the port's counters to them, under the rules'
  lock, before compiling the run. Each run is then compared independently
  of the runs before it and of the runs the test skips.
- **Tests.** `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`
  (was phase 4's lowering test) compares, for every run of
  `fixtures.json` and `plugin-tests.json` that ESLint parses, now with the
  pragma-option runs as rule options too, each function's HIR dumps in
  order from HIR to OptimizePropsMethodCalls, the CompileError events of
  the ported passes (all events of a function when a ported pass threw
  upstream; none when a later pass threw), and, per run, the VoidUseMemo
  errors that ValidateUseMemo logs without a function location: 1,927
  runs, 1,199 functions, 11,952 dumps and 103 errors equal (14 after
  removing the marker lines of decision 8), 10 functions not compared for
  errors; 66 runs skipped because ESLint's parser rejects the file.
  `TestRules_report_the_recorded_messages_of_the_ported_passes` (was the
  lowering rules test) lints the fixtures, pragma runs included, with
  `syntax`, `unsupported-syntax`, `todo`, `hooks`, `capitalized-calls`,
  `use-memo`, `void-use-memo` and `invariant` and compares the messages
  whose reason a ported pass raises: 1,889 runs, 82 messages equal (13
  with decision 8's marker lines). Three fixtures are exceptions until a
  later phase (`portedDiagnosticExceptions`): the two of phase 4, and
  `rules-of-hooks/error.invalid-hook-for.js`, where BuildReactiveFunction
  (phase 9) throws "Unexpected empty block with `goto` terminal" and the
  invariant replaces the hooks errors. `TestDifferences_...` checks the
  cases of `testdata/differences.json` for these rules. Unit tests of each
  pass compile through the real pipeline.
- **Interfaces for later phases.** The reasons each pass raises are
  regexps in the pass's test file (`memoValidationReasons`,
  `voidUseMemoLoggedReasons`, `inlineIIFEReasons`,
  `ssaAndConstantPropagationReasons`, `inferTypesReasons`,
  `hooksAndCapitalizedCallsReasons`), collected in `portedReasons` of
  `pipeline_test.go`; a later phase adds its passes' dumps to
  `portedPasses`, its reasons to `portedReasons` and its rules to
  `portedRules` (`lint_fixtures_test.go`). `SourceLocation.Identity()`
  returns the Babel location a converted location came from, so that
  locations from one Babel node compare as upstream's shared location
  objects do (ValidateHooksUsage keys its errors by it). The port's Babel
  layer gives every node its own location, where @babel/parser shares one
  between a shorthand property's key and value and between an import
  specifier's local and imported names; no ported pass uses those as
  places.
- **Checked differences.** Phase 3's `phiTypeEquals` correction (two
  PhiTypes with the same operands are equal in the port) can only change
  InferTypes' `bindVariableTo`; an instrumented run over all recordings
  found no run that reaches that case, so it is not in
  `differences.json`. No new upstream bug was found in the phase 5
  passes. ValidateNoCapitalizedCalls upper-cases names with
  `golang.org/x/text/cases` (already a module requirement) to follow
  JavaScript's `toUpperCase` (`ß` becomes `SS`).

### Phase 6: mutation and aliasing inference (about 5,000–6,000 lines)

- [x] AliasingEffects.ts, AnalyseFunctions, InferMutationAliasingEffects,
      DeadCodeElimination, InferMutationAliasingRanges.
- [x] Test: dumps up to `InferMutationAliasingRanges`; rules `immutability`
      (inference part), `globals`, `purity`, `incompatible-library`.

Phase 6 notes:

- **Files.** `aliasing_effects.go` (adds `CreateFunctionEffect`,
  `HashEffect`), `analyse_functions.go`, `infer_mutation_aliasing_effects.go`,
  `dead_code_elimination.go`, `infer_mutation_aliasing_ranges.go`, and the
  passes that AnalyseFunctions runs on each inner function, which the plan
  had put in later phases: `rewrite_instruction_kinds_based_on_reassignment.go`
  (phase 7 lists it; phase 7 only adds its call for the outer function),
  `infer_reactive_scope_variables.go` (phase 8 lists it; it also exports
  `FindDisjointMutableValues`, `IsMutable` and `InRange`) and
  `disjoint_set.go` (Utils/DisjointSet.ts). `print_hir.go` gains
  `PrintAliases` and the CreateFunction case of `PrintAliasingEffect`.
  `pipeline.go` runs the passes in upstream's order up to
  InferMutationAliasingRanges and marks where phase 7 continues;
  OptimizeForSSR (ssr mode only) panics. About 3,550 lines of Go and 290
  of tests (with the changes to the harness). The plan marks no part of this phase `[P]`, so one agent
  ported it.
- **Representation.** InferMutationAliasingEffects' abstract values are
  `*aliasingAbstractValue` (kind and an ordered slice of reasons, never
  changed after they are made, compared by identity as upstream's merge
  does); the state maps instruction values (the `InstructionValue`
  interface, whose dynamic types are pointers) to them, and identifiers to
  `*JSSet[InstructionValue]`, which clones share as upstream's do. Effects
  are interned by `HashEffect` as upstream interns them, so the caches
  keyed by effects (`effectInstructionValueCache`, `applySignatureCache`)
  find the effects of earlier iterations. A cached
  `computeEffectsForSignature` result keeps upstream's null
  (`appliedSignature.ok`). `CreateTemporaryPlace` in
  `buildSignatureFromFunctionExpression` and for signature temporaries
  allocates identifier and type ids at the same points as upstream.
  Location identity (`hoistedAccess.loc != effect.value.loc`) uses
  `SourceLocation.Identity()`.
- **Apply printing.** No dump prints an Apply effect:
  InferMutationAliasingEffects replaces each Apply before it stores an
  instruction's effects, and InferMutationAliasingRanges never returns one.
  The JSON form of a signature without aliasing
  (`printFunctionSignatureJSON`) therefore stays unchecked; it is upstream
  debug output only.
- **Tests.** `portedPasses` is now the set of dump names of the ported
  passes, including "AnalyseFunction (inner)" (logged for each inner
  function) and "InferReactiveScopeVariables (invalid scope)"; a function's
  recorded dumps are compared up to the first dump of a pass that is not
  ported. A recorded function whose last dump is `lastPortedPass`
  (InferMutationAliasingRanges) and that did not reach codegen was stopped
  by a phase 7 pass, and its errors are not compared. `inferenceReasons`
  (in `infer_mutation_aliasing_effects_test.go`) holds the reasons of the
  phase 6 passes; `portedRules` adds `immutability`, `globals`, `purity`
  and `incompatible-library`. The cases files are now
  `recordedCaseFiles`: fixtures, plugin tests and `port-cases`
  (`testdata/port-cases.json`, recorded by extract-react-compiler-cases.js
  from `testdata/cases/inference.js`: 18 cases for the four rules, with
  `incompatible-library` cases that the fixtures do not have). The lint
  test now also compares the plugin tests and the port cases.
  - `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`:
    1,945 runs, 1,216 functions, 18,937 dumps and 207 errors equal (14
    after removing the marker lines of decision 8), 6 functions not
    compared for errors; 66 runs skipped because ESLint's parser rejects
    the file.
  - `TestRules_report_the_recorded_messages_of_the_ported_passes`: 1,943
    runs, 198 messages equal (14 with decision 8's marker lines). The two
    phase 4 exceptions (InferMutationAliasingEffects' "Expected value kind
    to be initialized") are removed: their invariants now match.
    `error.bug-invariant-expected-consistent-destructuring.js` is a new
    exception until phase 7: RewriteInstructionKindsBasedOnReassignment
    throws for the outer function there, and its reason is a ported one
    because phase 6 runs that pass for inner functions.
  - Unit tests of the passes (through the pipeline), `HashEffect`,
    `mergeValueKinds`, `mergeAliasingAbstractValues` and `DisjointSet`.
- **Recording.** The dumps were recorded again in one process for all
  three cases files with `record-compiler-ir.js --without-upstream-bugs`
  (2,011 runs); apart from `recording.json` and the counters of the port
  cases (recorded alone before), they are identical to the earlier
  recording, so removing the bug below changes no recorded fixture, plugin
  test or port case.
- **Upstream bug not reproduced** (`edgeOrder`, for phase 12's
  `PORT_NOTES.md`). InferMutationAliasingRanges.ts `AliasingState.mutate`
  walks a node's forward edges with `if (edge.index >= index) break;`, as
  if the edges were sorted by index. The edge from a phi operand that comes
  from a later block (a loop's back edge) to the phi is added at the end of
  that block with the phi's earlier index, after the operand's other edges,
  so a mutation does not reach the phi when the operand has an edge made
  after the mutation, such as a later read of the variable. The loops over
  the node's other edges skip only the edges at or after the mutation
  (`continue`); the port does the same for the forward edges. Effect: the
  phi's mutable range is not extended, and what the phi flows into is not
  reached. The case in `testdata/differences.json` (recorded by
  `generate/record-differences.js`, replacement `edgeOrder` in
  `UPSTREAM_BUGS`) is a function that reassigns a global and captures an
  alias of a loop variable: upstream reports the `globals` error without a
  read of the variable after the mutation and loses it with one; the port
  reports it in both. Test
  `TestInferMutationAliasingRanges_extends_a_loop_phi_to_a_mutation_of_its_operand_whatever_follows_it`
  and the differences test.
- **Interfaces for later phases.** `InferMutationAliasingEffects(fn,
  isFunctionExpression)`, `InferMutationAliasingRanges(fn,
  isFunctionExpression)` (returns the function's effects),
  `DeadCodeElimination`, `HasBackEdge`, `FindBlocksWithBackEdges`,
  `RewriteInstructionKindsBasedOnReassignment`,
  `InferReactiveScopeVariables`, `FindDisjointMutableValues`, `IsMutable`,
  `InRange`, `NewDisjointSet`, `GetFunctionCallSignature`,
  `IsKnownMutableEffect`, `HashEffect`, `PrintAliases`. Phase 7 calls
  RewriteInstructionKindsBasedOnReassignment and phase 8
  InferReactiveScopeVariables for the outer function from `pipeline.go`.
  `getWriteErrorReason` is unexported; ValidateLocalsNotReassignedAfterRender
  and the other phase 7 passes that need it can use it in the package.

### Phase 7: validations after inference (about 4,000–5,000 lines; all `[P]`)

- [x] [P] ValidateLocalsNotReassignedAfterRender,
      ValidateNoFreezingKnownMutableFunctions.
- [x] [P] ValidateNoRefAccessInRender.
- [x] [P] ValidateNoSetStateInRender, ValidateNoSetStateInEffects,
      ValidateNoDerivedComputationsInEffects.
- [x] [P] ValidateNoJSXInTryStatement, ValidateStaticComponents.
- [x] [P] InferReactivePlaces, ControlDominators,
      ValidateExhaustiveDependencies,
      RewriteInstructionKindsBasedOnReassignment (ported in phase 6 for
      AnalyseFunctions; only its call in `pipeline.go` remains).
- [x] Test: dumps up to `RewriteInstructionKindsBasedOnReassignment`; rules
      `refs`, `set-state-in-render`, `set-state-in-effect`,
      `no-deriving-state-in-effects`, `error-boundaries`,
      `static-components`, `memo-dependencies`,
      `exhaustive-effect-dependencies` (with options).

Phase 7 notes:

- **Files.** `control_dominators.go`, `infer_reactive_places.go`,
  `validate_locals_not_reassigned_after_render.go`,
  `validate_no_freezing_known_mutable_functions.go`,
  `validate_no_ref_access_in_render.go`,
  `validate_no_set_state_in_render.go`,
  `validate_no_set_state_in_effects.go`,
  `validate_no_derived_computations_in_effects.go`,
  `validate_no_derived_computations_in_effects_exp.go`,
  `validate_no_jsx_in_try_statement.go`, `validate_static_components.go`,
  `validate_exhaustive_dependencies.go`, each with a `_test.go` file.
  `pipeline.go` runs them, AssertValidMutableRanges (when
  `assertValidMutableRanges` is set) and
  RewriteInstructionKindsBasedOnReassignment for the outer function in
  upstream's order and under its conditions, and marks where phase 8
  continues. About 3,590 lines of Go and 820 of tests. Five forked agents
  ported the five `[P]` items in files behind their own build tags, with
  stubs for the other groups' passes; ControlDominators, which
  InferReactivePlaces and ValidateNoSetStateInEffects share, was ported
  first.
- **Beyond the plan's list.** ValidateNoDerivedComputationsInEffects_exp
  is ported: `pipeline.go` runs it instead of the other derived
  computations validator when a rule option sets
  `validateNoDerivedComputationsInEffects_exp`, and 14 pragma runs of the
  fixtures record its messages. ValidateNoImpureFunctionsInRender is not
  ported: runWithEnvironment never calls it (the `purity` messages come
  from InferMutationAliasingEffects).
- **Representation.** ValidateNoRefAccessInRender's module-level ref id
  counter is `refAccessRefIdCounter` (ids are only compared, never
  printed). ValidateExhaustiveDependencies sorts with
  `exhaustiveDepsV8Sort`, which makes the comparisons of V8's
  `Array.prototype.sort` in the same order (binary insertion up to 7
  items, runs and insertion up to 63, merge sort above), because its
  comparator can raise an invariant; `localeCompare` is
  `golang.org/x/text/collate` with English. Sets of locations
  (ValidateNoDerivedComputationsInEffects_exp) and location equality
  (ValidateNoRefAccessInRender) use `SourceLocation.Identity()`. The
  pretty-format debug output of ValidateExhaustiveDependencies is not
  ported.
- **Tests.** `portedPasses` adds InferReactivePlaces and
  RewriteInstructionKindsBasedOnReassignment, and `lastPortedPass` is
  now RewriteInstructionKindsBasedOnReassignment (a variable).
  `compareFunctionPasses` compares the port's dumps only up to the first
  dump that is not ported. The reasons of the new passes are
  `localsAndFreezingReasons`, `refAccessReasons`, `setStateReasons`,
  `derivedComputationsInEffectsExpReasons`,
  `errorBoundariesAndStaticComponentsReasons` and
  `reactivePlacesAndExhaustiveDependenciesReasons`; `portedRules` adds
  `refs`, `set-state-in-render`, `set-state-in-effect`,
  `no-deriving-state-in-effects`, `error-boundaries`,
  `static-components`, `memo-dependencies` and
  `exhaustive-effect-dependencies`. `lintForTest` now configures the
  rules in the order of the plugin's `rules` object (`pluginRuleOrder`),
  because ESLint gives the messages at one location in the order in which
  the rules run (a fixture has `memo-dependencies` and `immutability`
  messages at the same position). The test loops are now the helpers
  `comparePipelineCases`, `reportPassComparison` and `compareLintCases`.
  `testdata/port-cases.json` is recorded from all of `testdata/cases/*.js`:
  `inference.js` and the six new files `locals-and-freezing.js`,
  `refs.js`, `set-state.js`, `error-boundaries-and-static-components.js`,
  `derived-computations-exp.js` and `exhaustive-dependencies.js` (124
  runs).
  - `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`:
    2,051 runs, 1,322 functions, 23,232 dumps and 608 errors equal (14
    after removing the marker lines of decision 8), 5 functions not
    compared for errors; 66 runs skipped because ESLint's parser rejects
    the file. All InferReactivePlaces and outer
    RewriteInstructionKindsBasedOnReassignment dumps match.
  - `TestRules_report_the_recorded_messages_of_the_ported_passes`: 2,050
    runs, 598 messages equal (14 with decision 8's marker lines). Every
    recorded message of the phase 7 rules in runs that ESLint parses
    matches. In fixtures, plugin tests and port cases: `refs` 42, 1, 31;
    `set-state-in-render` 17, 2, 5; `set-state-in-effect` 67, 0, 28;
    `no-deriving-state-in-effects` 21 (13 of the `_exp` validator), 0, 9;
    `error-boundaries` 10, 1, 6; `static-components` 11, 0, 7;
    `memo-dependencies` 69, 1, 3; `exhaustive-effect-dependencies` 13
    (pragma runs), 0, 9; `immutability` 79, 8, 23.
  - The phase 6 exception
    `error.bug-invariant-expected-consistent-destructuring.js` is removed:
    RewriteInstructionKindsBasedOnReassignment's invariant for the outer
    function now matches.
  - No recorded function stops in a phase 7 pass (no validator throws
    upstream on the recorded cases).
- **Upstream bug not reproduced** (`refAccessChangeReset`, for phase 12's
  `PORT_NOTES.md`). ValidateNoRefAccessInRender.ts validates a function
  expression or object method with the `Env` of the enclosing function,
  and each iteration of the nested validation calls `env.resetChanged()`,
  which clears the changes that the enclosing function's current
  iteration made before it. That iteration then ends as if nothing had
  changed, and the enclosing loop stops before its types are complete.
  The port keeps the enclosing iteration's flag and sets it when the
  nested validation changed the environment (`refAccessEnv.changes`).
  The case in `testdata/differences.json` is a loop in which a ref
  reaches a variable read at the top of the loop on the fourth iteration:
  upstream reports the `refs` error without a function expression in the
  loop and nothing with one; the port reports it in both. Test
  `TestValidateNoRefAccessInRender_keeps_iterating_when_a_function_expression_follows_a_change_in_a_loop`
  and the differences test. The dumps were recorded again with
  `--without-upstream-bugs` (which now removes it, and
  `requireRecordingWithoutUpstreamBugs` requires it); the fixture and
  plugin-test dumps are identical to the earlier recording, so removing
  the bug changes none of them.
- **Behavior ported as upstream has it.** In ValidateExhaustiveDependencies'
  effect path, a global listed in an effect's dependency array becomes a
  manual dependency with `loc: GeneratedSource`, so an error whose first
  detail is that global has the generated location and no rule reports it
  (a port case shows it); upstream builds that location explicitly, so it
  is not treated as a bug. In ValidateNoDerivedComputationsInEffects_exp,
  the cleanup-function check returns from the whole effect, and
  `isFirstPass` and `isSource` never change the result.
- **Interfaces for later phases.** `CreateControlDominators`,
  `InferReactivePlaces` (sets `Place.Reactive`), `IsEffectHook`, and the
  validators' entry points named in `pipeline.go`. Validators that
  upstream wraps in `env.logErrors` return a `*CompilerError` (nil for
  Ok).

### Phase 8: reactive scopes on the HIR (about 5,000–6,000 lines)

- [x] [P] InferReactiveScopeVariables (ported in phase 6 for
      AnalyseFunctions; only its call in `pipeline.go` remains),
      MemoizeFbtAndMacroOperandsInSameScope, OutlineFunctions.
- [x] [P] AlignMethodCallScopes, AlignObjectMethodScopes,
      PruneUnusedLabelsHIR, AlignReactiveScopesToBlockScopesHIR,
      MergeOverlappingReactiveScopesHIR, BuildReactiveScopeTerminalsHIR,
      FlattenReactiveLoopsHIR, FlattenScopesWithHooksOrUseHIR.
- [x] [P] PropagateScopeDependenciesHIR, CollectHoistablePropertyLoads,
      CollectOptionalChainDependencies, DeriveMinimalDependenciesHIR,
      ScopeDependencyUtils (not ported: nothing calls it; see the notes).
- [x] Test: dumps up to `PropagateScopeDependenciesHIR`.

Phase 8 notes:

- **Files.** `memoize_fbt_and_macro_operands_in_same_scope.go`,
  `outline_functions.go`, `align_method_call_scopes.go`,
  `align_object_method_scopes.go`, `prune_unused_labels_hir.go`,
  `align_reactive_scopes_to_block_scopes_hir.go`,
  `merge_overlapping_reactive_scopes_hir.go`,
  `build_reactive_scope_terminals_hir.go`, `flatten_reactive_loops_hir.go`,
  `flatten_scopes_with_hooks_or_use_hir.go`,
  `propagate_scope_dependencies_hir.go`,
  `collect_hoistable_property_loads.go`,
  `collect_optional_chain_dependencies.go`,
  `derive_minimal_dependencies_hir.go`, `stack.go` (Utils/Stack.ts, an
  immutable linked stack whose empty value is nil), and, beyond the plan's
  list, `outline_jsx.go` and `name_anonymous_functions.go` (see below).
  Ten of them have a `_test.go` file. `pipeline.go` runs the passes from
  InferReactiveScopeVariables (when `env.EnableMemoization()`) to
  PropagateScopeDependenciesHIR in upstream's order and under its
  conditions, with the assertions between them (AssertValidBlockNesting
  twice, AssertTerminalSuccessorsExist, AssertTerminalPredsExist), and
  marks where phase 9 continues. About 3,430 lines of Go and 790 of
  tests. One agent ported the first group and set up the harness, with
  stubs behind build tags for the others; three forked agents then ported
  OutlineJSX and NameAnonymousFunctions, the second group and the third
  group in their own files behind their own build tags. The third group
  was written while the second was in progress and compared with the
  dumps after the second was integrated.
- **Beyond the plan's list.** OutlineJSX and NameAnonymousFunctions run
  only when a rule option sets `enableJsxOutlining` or
  `enableNameAnonymousFunctions`; 9 and 2 pragma runs of the fixtures
  set them, so both are ported. OutlineJSX logs no dump of its own; its
  result shows in the OutlineFunctions dump.
- **Not ported.** HIR/ScopeDependencyUtils.ts: its only export,
  `buildDependencyInstructions`, has no caller in `src/`.
- **Representation.** After BuildReactiveScopeTerminalsHIR each scope is a
  `*ReactiveScopeTerminal` whose block ends in a break `*GotoTerminal` to
  the fallthrough, with `GeneratedSource` as its location; the blocks are
  in reverse postorder with ids, predecessors and ranges recomputed.
  FlattenReactiveLoopsHIR and FlattenScopesWithHooksOrUseHIR replace scope
  terminals with `*PrunedScopeTerminal`, or with `*LabelTerminal` for a
  scope that holds only a hook call. MergeOverlappingReactiveScopesHIR
  points each merged identifier's `Scope` at the root scope and widens the
  root's `Range` in place. `fallthrough` is a Go keyword, so variables
  and fields use `fallthroughId` or `fallthroughBlock`. The macro
  definitions of MemoizeFbtAndMacroOperandsInSameScope are looked up by
  name only, so they are Go maps.
- **Tests.** `portedPasses` adds the dumps of the phase 8 passes in the
  order of runWithEnvironment, and `lastPortedPass` is now
  PropagateScopeDependenciesHIR. `REACT_COMPILER_IR_LAST_PASS`, when it
  names a dump of `portedPasses`, makes the per-pass test compare only up
  to that dump (for porting a pass while the passes after it are stubs);
  `innerFunctionPasses` lists the two dumps logged for inner functions,
  which it keeps. The reasons of the new passes are `outliningReasons`
  (matches nothing: OutlineJsx.ts's `invariant` package throws plain
  Errors, which become PipelineErrors, and its CompilerError invariants
  come from helpers whose reasons are lowering reasons),
  `reactiveScopeTerminalReasons` (the second group's passes and the
  assertions that `pipeline.go` calls between them) and
  `scopeDependencyReasons`. All of them raise only invariants, whose rule
  `invariant` was already in `portedRules`, so no rule is added. No
  recorded function stops in a phase 8 pass: the one that stops after
  PropagateScopeDependenciesHIR is
  `rules-of-hooks/error.invalid-hook-for.js`, where BuildReactiveFunction
  throws, and it stays in `portedDiagnosticExceptions`.
  - `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`:
    2,051 runs, 1,322 functions, 38,954 dumps (15,722 more than after
    phase 7) and 608 errors equal (14 after removing the marker lines of
    decision 8), 5 functions not compared for errors; 66 runs skipped
    because ESLint's parser rejects the file. Every recorded dump of the
    phase 8 passes matches, including those of the 11 pragma runs with JSX
    outlining or function naming.
  - `TestRules_report_the_recorded_messages_of_the_ported_passes`: 2,050
    runs, 598 messages equal (14 with decision 8's marker lines),
    unchanged.
  - Unit tests of each group through the real pipeline, and of
    DeriveMinimalDependenciesHIR's tree, the access-type merge table,
    `Stack`, the optional-chain and temporaries sidemaps and
    PropagateScopeDependenciesHIR on hand-built HIR.
- **Upstream bug not reproduced** (`outlineJsxRewriteIndex`, for phase
  12's `PORT_NOTES.md`). OutlineJsx.ts `outlineJsxImpl` stores the
  replacement instructions of a group of JSX elements under the id of the
  group's last element, then rebuilds the block by looking up `i + 1` for
  each index `i` ("InstructionId's are one-indexed"), which equals the
  instruction's id only in a function's first block. In a later block the
  replacement is lost while the outlined component stays registered, or
  an unrelated instruction whose index + 1 equals the key is replaced. The
  port looks the replacement up by the instruction's id. The case in
  `testdata/differences.json` (the rules with the option
  `environment.enableJsxOutlining`; `record-differences.js` now takes
  options per case and the differences test passes them) is a callback
  with a JSX element in its second block followed by property loads:
  upstream replaces the load of `i.b`, codegen throws "[Codegen] No value
  found for temporary", and that invariant replaces the function's
  `hooks` error; the port reports the `hooks` error. Test
  `TestOutlineJSX_rewrites_elements_in_a_block_after_the_first_by_instruction_id`
  and the differences test (until phase 10 ports codegen, the port
  reports the `hooks` error with or without the correction; the unit test
  checks the rewritten block). The dumps were recorded again with
  `--without-upstream-bugs`, which now removes it, and
  `requireRecordingWithoutUpstreamBugs` requires it; every dump is
  identical to the previous recording (kept in the scratch folder as
  `rc-ir-intended-before-p8`), because every rewrite in the recorded
  cases is in a first block.
- **Interfaces for later phases.** `PropagateScopeDependenciesHIR`,
  `FindTemporariesUsedOutsideDeclaringScope`, `CollectTemporariesSidemap`,
  `CollectOptionalChainSidemap` (`*OptionalChainSidemap`),
  `CollectHoistablePropertyLoads` and
  `CollectHoistablePropertyLoadsInInnerFn` (`*JSMap[BlockId,
  *BlockInfo]`), `KeyByScopeId`, `AssertNonNull`,
  `NewReactiveScopeDependencyTreeHIR`, `DependencyCollectionContext` and
  `HandleInstruction`, `Stack` (PruneHoistedContexts uses it in phase 9).
  `MemoizeFbtAndMacroOperandsInSameScope` returns the fbt operands, which
  codegen's context takes in phase 10; `env.GetOutlinedFunctions()` holds
  the functions of OutlineFunctions and OutlineJSX, on which codegen runs
  BuildReactiveFunction and its passes (phase 10).

### Phase 9: reactive function (about 5,000–6,000 lines)

- [x] BuildReactiveFunction, ReactiveScopes/visitors.ts,
      PrintReactiveFunction.
- [x] [P] the Prune*, Merge*, PropagateEarlyReturns, PromoteUsedTemporaries,
      ExtractScopeDeclarationsFromDestructuring, StabilizeBlockIds,
      RenameVariables, PruneHoistedContexts passes.
- [x] [P] ValidatePreservedManualMemoization.
- [x] Test: reactive dumps up to `PruneHoistedContexts`; rule
      `preserve-manual-memoization`.

Phase 9 notes:

- **Files.** `reactive_function.go` (the reactive-function types of
  HIR.ts), `build_reactive_function.go`, `reactive_visitors.go`
  (ReactiveScopes/visitors.ts), `print_reactive_function.go`,
  `assert_well_formed_break_targets.go`,
  `assert_scope_instructions_within_scope.go`, `prune_unused_labels.go`,
  `prune_non_escaping_scopes.go`, `prune_non_reactive_dependencies.go`,
  `collect_reactive_identifiers.go`, `prune_unused_scopes.go`,
  `merge_reactive_scopes_that_invalidate_together.go`,
  `prune_always_invalidating_scopes.go`, `propagate_early_returns.go`,
  `prune_unused_lvalues.go` (PruneTemporaryLValues.ts),
  `promote_used_temporaries.go`,
  `extract_scope_declarations_from_destructuring.go`,
  `stabilize_block_ids.go`, `rename_variables.go`,
  `collect_referenced_globals.go`, `prune_hoisted_contexts.go`,
  `validate_preserved_manual_memoization.go`, with tests in
  `build_reactive_function_test.go` and nine pass test files.
  `pipeline.go` runs BuildReactiveFunction, the two assertions and the
  passes in upstream's order, ValidatePreservedManualMemoization when
  `enablePreserveExistingMemoizationGuarantees` or
  `validatePreserveExistingMemoizationGuarantees` is set, and marks where
  phase 10 continues (codegen with `uniqueIdentifiers` and
  `fbtOperands`). About 4,750 lines of Go (2,090 for the types,
  BuildReactiveFunction, the visitors, the printer and the assertions)
  and 860 of tests. The coordinator ported the first item and set up the
  harness with stubs behind build tags; four forked agents then ported
  the Prune passes up to PruneUnusedScopes, the merging passes up to
  PropagateEarlyReturns, the passes from PruneUnusedLValues to
  PruneHoistedContexts, and ValidatePreservedManualMemoization, each in
  its own files behind its own build tag.
- **Representation.** `ReactiveInstruction` is `Instruction` and
  `ReactiveValue` is `InstructionValue`, because upstream puts the HIR's
  instructions into the reactive function as they are; the four compound
  values (`*ReactiveLogicalValue`, `*ReactiveTernaryValue`,
  `*ReactiveSequenceValue`, `*ReactiveOptionalCallValue`) implement
  `InstructionValue`. A `ReactiveBlock` is a slice used through a pointer,
  as upstream's arrays are references: a transform that replaces a
  block's statements changes them for every holder of the block. The
  visitor classes are the interfaces `ReactiveVisitor[S]` and
  `ReactiveTransform[S]`; a visitor embeds `ReactiveVisitorBase[S]` or
  `ReactiveTransformBase[S]`, overrides methods, and calls `SetSelf`
  before use, so that the base methods call the overrides as upstream's
  `this` does. `visitReactiveFunctionValue` and
  `transformReactiveFunctionValue` are not ported: no method of the
  classes calls them. `Transformed` and `TransformedValue` are structs
  with a kind. The break target kinds are `TargetKindImplicit`,
  `TargetKindLabeled` and `TargetKindUnlabeled`.
- **Tests.** `portedPasses` adds the 14 reactive dumps, and
  `lastPortedPass` is PruneHoistedContexts; the per-pass test now
  compares the `reactive` dumps (printed with
  `PrintReactiveFunctionWithOutlined`) with the `hir` ones.
  `CompilerPipelineValue` has a `Reactive` field. The reasons of the new
  passes are in `reactive_function_reasons_test.go`
  (`reactiveFunctionReasons`, `reactivePruningReasons`,
  `reactiveScopeMergingReasons`, `reactiveRenamingReasons`,
  `preservedManualMemoizationReasons`, the last with printManualMemoDependency's
  "DepsValidation" invariant); `reactivePassReasons` gives each group's
  last dump, so that with `REACT_COMPILER_IR_LAST_PASS` the reasons of
  passes after it are not compared. `portedRules` adds
  `preserve-manual-memoization`, and `portedDiagnosticExceptions` is now
  empty: BuildReactiveFunction's invariant "Unexpected empty block with
  `goto` terminal" in `rules-of-hooks/error.invalid-hook-for.js` matches.
  New port cases in `testdata/cases/preserve-manual-memoization.js` (9
  cases; 6 messages) cover branches of the validator that the fixtures
  do not reach: a ref.current dependency, a plain access where the source
  lists an optional one, a global and an empty source list, a useMemo
  with two returns whose value is mutated, a property of a value of an
  earlier scope, a value declared in the memoized block, and an invalid
  dependency list, which the validator skips. `testdata/port-cases.json`
  was recorded again (133 cases; the 124 earlier cases are unchanged) and
  the dumps again with `--without-upstream-bugs` into a new folder (the
  previous one is kept as `rc-ir-intended-before-p9`); the fixture and
  plugin-test dumps are byte-identical to the previous recording.
  - `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`:
    2,060 runs, 1,331 functions, 57,665 dumps (18,711 more than after
    phase 8; every recorded reactive dump of the 14 passes matches) and
    707 errors equal (35 after removing the marker lines of decision 8),
    2 functions not compared for errors (a codegen error replaced them
    upstream); 66 runs skipped because ESLint's parser rejects the file.
  - `TestRules_report_the_recorded_messages_of_the_ported_passes`: 2,060
    runs, 697 messages equal (35 with decision 8's marker lines). The
    phase 9 reasons give `preserve-manual-memoization` 89 messages in the
    fixtures (including pragma runs) and 6 in the port cases, `todo` 2
    ("[PruneHoistedContexts] Rewrite hoisted function references") and
    `invariant` 1 (the BuildReactiveFunction invariant above); plugin
    tests have none. All match.
  - Unit tests of BuildReactiveFunction, the assertions, the transform
    base, the Writer and each pass through the real pipeline; `go vet`
    and `go test -race` pass with the dumps variable set.
- **Checked differences** (no recorded case reaches them, so they are not
  in `differences.json`, as with phase 5's `phiTypeEquals`):
  - BuildReactiveFunction.ts `Context.unschedule` tests
    `last.ownsBlock !== null`, which is true for every loop (ownsBlock is
    a boolean), so a loop would unschedule a fallthrough that an
    enclosing construct scheduled. The port unschedules it only if the
    loop scheduled it (`ownsBlock`), as the field intends. An
    instrumented run over all recordings found no loop whose fallthrough
    was already scheduled.
  - PruneHoistedContexts.ts `visitScope` calls `state.activeScopes.pop()`
    and drops the result; Stack is immutable, so a closed scope's
    declarations stay active for the rest of the function. The port
    assigns the popped stack. Only a Let or Const StoreContext of a
    variable declared by a closed scope would differ (it would become a
    Reassign upstream); every PruneHoistedContexts dump matches.
  - Ported as upstream has it: PruneUnusedLabels.ts drops the last
    statement of a flattened label only if it is a break whose `target`
    is null, which a reactive break never has, so the trailing implicit
    break stays (as in the dumps; codegen prints nothing for it).
- **Interfaces for later phases.** `BuildReactiveFunction`,
  `PrintReactiveFunctionWithOutlined`, `PrintReactiveFunction`,
  `PrintReactiveValue`, `PrintReactiveTerminal`, `Writer`,
  `VisitReactiveFunction`, `ReactiveVisitor`/`ReactiveVisitorBase`,
  `ReactiveTransform`/`ReactiveTransformBase`, `EachReactiveValueOperand`,
  `MapTerminalBlocks`, `CollectReactiveIdentifiers`,
  `CollectReferencedGlobals`, `IsAlwaysInvalidatingType`, and
  `RenameVariables`'s result (`*JSSet[string]`, the renamed variables
  and the referenced globals), which codegen takes as
  `uniqueIdentifiers`. Upstream's `EARLY_RETURN_SENTINEL`
  (CodegenReactiveFunction.ts) is `propagateEarlyReturnsSentinel` in
  `propagate_early_returns.go`; phase 10 exports or moves it for codegen.
  OutlineFunctions' outlined functions still need BuildReactiveFunction
  and its passes in codegen (phase 10).

### Phase 10: codegen (about 2,500–3,000 lines)

- [x] CodegenReactiveFunction with the Babel builders of phase 2 (including
      their validation errors). The generated AST is not printed; only its
      errors matter.
      (The generated function is compared all the same, as JSON, with the
      one the build records; see the notes.)
- [x] Test: the Codegen Todo and Invariant events; rules `todo` and
      `invariant` against all recorded final diagnostics.

Phase 10 notes:

- **Files.** `codegen_reactive_function.go` (CodegenReactiveFunction.ts,
  with `CodegenFunction`, `OutlinedCodegenFunction`, `MemoCacheSentinel`,
  `EarlyReturnSentinel` and `GuardKind` of RuntimeDiagnosticConstants.ts),
  `validate_source_locations.go` (Validation/ValidateSourceLocations.ts,
  which runs after codegen when a rule option sets
  `validateSourceLocations`; one pragma run of the fixtures does, with 22
  `todo` messages) and `codegen_reactive_function_test.go`. Changed:
  `pipeline.go` runs codegen after ValidatePreservedManualMemoization,
  logs `Codegen` and `Codegen (outlined)` (kind `ast`, the new
  `CompilerPipelineValue.Codegen`), then ValidateSourceLocations and the
  `throwUnknownException__testonly` error, in upstream's order, and returns
  the compiled function; `CodegenFunction` moved there from `pipeline.go`
  and now has upstream's fields (`Id` is a `*babel.Node`; `processFn`
  reads its name). `program_context.go` adds Imports.ts's
  `addMemoCacheImport`, `addImportSpecifier` (the `Imports` map) and
  `assertGlobalBinding`, and `NewProgramContext` takes the runtime module
  of the target option. `propagate_early_returns.go` uses
  `EarlyReturnSentinel`. Package `babel`: wrappers `BreakStatement` and
  `ContinueStatement` added to `builders.go` (codegen calls
  `t.breakStatement` and `t.continueStatement`; phase 2's list of wrappers
  missed them); nothing else changed. About 2,170 lines of Go and 570 of
  tests. The plan marks no part of this phase `[P]`, so one agent ported
  it.
- **What codegen leaves for later steps.** `addMemoCacheImport` calls
  `newUid("_c")`, which can call the program scope's `generateUid` and
  adds `_c` to the known names, so it changes the names of the functions
  compiled later in the file (a unit test compiles two components after a
  `const _c`, and both use `_c2`). `synthesizeName` adds `$` (or `$0`, ...)
  to the renamed variables. The memo slot, block and value counts go to
  the CompileSuccess event.
- **Representation.** Nodes are `*babel.Node` built with the wrappers of
  the plugin's copy of `@babel/types`; `must` panics with the builder's
  `*babel.TypeError`, which `tryCompileFunction` logs as a PipelineError.
  Arrays that upstream changes in place (`body.push`, `unshift`, `pop`,
  `elements.push`, `top.init = ...`) are set again on the node. A
  location is the Babel object the compiler location came from
  (`babelLoc`), so that nodes share locations as upstream's do. `codegenPlace`
  gives an identifier its place's location, which can be the
  `GeneratedSource` symbol: the node's `Loc` is then `codegenGeneratedLoc`,
  which `withLoc` and `createVariableDeclarator` treat as the truthy
  location without fields that the symbol is, and that JSON leaves out.
  Temporaries are a `JSMap` whose nil values stand for null. Scope
  dependencies and declarations are sorted with `exhaustiveDepsV8Sort`
  (phase 7), because the comparators raise invariants and V8 makes no
  comparison for fewer than two items. `"a:b:c".split(':', 2)` drops the
  rest (`splitJsxName`). The client-mode code (enableEmitHookGuards,
  enableEmitInstrumentForget) is ported but no recording runs it: the
  pragma runs that set those options keep outputMode `lint`.
- **Recording.** `loadCompiler` (react-compiler-recording.js) now gives
  the build the plugin bundle's copy of `@babel/types` (through
  `babel/generate/babel-types-load.js`) instead of the installed 7.29.7,
  so that the per-pass oracle's builders and predicates are those of the
  installed plugin and of the port (`babel.Bundled`); the two copies
  differ, but with `BABEL_TYPES_8_BREAKING` unset no recorded case shows
  it (the bundled RegExpLiteral flags check that rejects `d` and `v` is
  behind that variable). `record-compiler-ir.js` records each `ast` value
  as `JSON.stringify` of the CodegenFunction with the keys of every object
  sorted (`sortedJSON`) and writes `babelTypes: "bundled"` to
  `recording.json`; `requireRecordingWithoutUpstreamBugs` requires both.
  The dumps were recorded again (the phase 9 folder is kept as
  `rc-ir-intended-before-p10`); apart from the `ast` texts, the fixture and
  plugin-test dumps are identical to phase 9's. `extract-react-compiler-cases.js
  --without-upstream-bugs` gives `fixtures.json`, `plugin-tests.json` and
  `port-cases.json` byte for byte, so removing the two bugs below changes
  no recorded final diagnostic.
- **Tests.** `portedPasses` adds `Codegen` and `Codegen (outlined)` (the
  latter in `innerFunctionPasses`), `lastPortedPass` is `Codegen`, and
  `isComparedDumpKind` includes `ast`: the port's CodegenFunction is
  written with `codegenFunctionJSON` (babel.JSON with sorted keys, without
  GeneratedSource locations) and compared with the recorded text.
  `codegenReasons` holds the reasons of codegen, assertGlobalBinding and
  ValidateSourceLocations, in `portedReasons` and `reactivePassReasons`.
  A function that reached codegen now has all its recorded errors
  compared, and its CompileSuccess event (name, memo slots, blocks,
  values, pruned blocks and values; `compareCompileSuccess`). New port
  cases in `testdata/cases/codegen.js` (19 cases: loops with labels,
  switch, try, object methods, optional chains, JSX of every kind,
  templates, regular expressions, `import.meta`, updates, deletes,
  spreads, destructuring, sequences, early returns, TypeScript casts, the
  cache reset of enableResetCacheOnSourceFileChanges, named anonymous
  functions, two components in a file, and four that raise codegen
  invariants: a for statement without a declaration in its init, twice,
  and for..in and for..of loops that assign a variable declared before
  them); `port-cases.json` was recorded again (152 cases; the 133 earlier
  cases are unchanged).
  - `TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes`:
    2,079 runs, 1,351 functions, 60,026 dumps equal (1,487 of them
    `Codegen` and `Codegen (outlined)`), 740 errors equal (38 after
    removing the marker lines of decision 8), 928 CompileSuccess events
    equal, no function left uncompared; 66 runs skipped because ESLint's
    parser rejects the file. The fixtures' four codegen errors (the
    MethodCall and unnamed-temporary invariants and the for..in and
    for..of Todos) and the port cases' four invariants match.
  - `TestRules_report_the_recorded_messages_of_the_ported_passes`: 2,079
    runs, 728 messages equal (38 with decision 8's marker lines). The only
    recorded compiler-rule messages it does not compare are those of
    phase 11: `gating` 3, `rule-suppression` 6 and the `todo` "Bailing out
    due to blocklisted import" 1.
  - `TestDifferences_the_port_with_the_upstream_bug_put_back_reports_the_upstream_messages`:
    for `outlineJsxRewriteIndex`, `objectMethodComputed` and
    `validateSourceLocationsGenerated`, an unexported switch puts the bug
    back (`reproduceOutlineJsxRewriteIndex`, `reproduceObjectMethodComputed`,
    `reproduceValidateSourceLocationsGenerated`), and the port then reports
    upstream's recorded messages byte for byte, and the documented ones
    without it. For `outlineJsxRewriteIndex` this is upstream's invariant
    "[Codegen] No value found for temporary" with its description
    `Value for 'capture $90' ...`, so the phase 8 difference now proves its
    fix; for `objectMethodComputed` the builder's TypeError drops the hooks
    error through the ported builder check.
  - Unit tests of the memo cache, the cache reset (HMAC-SHA256 of the
    source), the for..in Todo, the for-init invariant, computed object
    method keys, JSX attribute strings that need an expression container,
    `splitJsxName`, the UTF-16 order of the dependency sort, the logging of
    outlined functions, the memo cache import's name, and
    ValidateSourceLocations. `go vet` and `go test -race` pass with the
    dumps variable set.
- **Upstream bugs not reproduced** (for phase 12's `PORT_NOTES.md`; each
  in `UPSTREAM_BUGS` and `testdata/differences.json`).
  1. `objectMethodComputed`: CodegenReactiveFunction.ts builds an object
     method with `t.objectMethod('method', key, params, body, false)`, so
     computed is false for a computed key as well: `[x]() {}` becomes
     `x() {}`, and a key that is not an identifier or a literal
     (`[props.key]() {}`) fails the builder's check of the key, a TypeError
     that drops the function's diagnostics. The port passes whether the key
     is computed, as the object property beside it does. Cases: the hooks
     error of a component with such a method (upstream reports nothing),
     and an identifier key, which reports nothing either way.
  2. `validateSourceLocationsGenerated`: ValidateSourceLocations.ts reads
     `loc.start.line` of every generated node with a truthy `loc`; an
     identifier whose place's location is the GeneratedSource symbol (44
     nodes in the recorded cases, for example the reassignment of
     destructured props in `repro-reassign-props.js`) makes it throw, which
     drops the function's diagnostics. The port skips such a location, as
     a node without one. Case: that fixture with the option, where the port
     reports four `todo` messages and upstream none.
- **Ported as upstream has it.** The Let case of codegenInstructionNullable
  reports "Const declaration cannot be referenced as an expression"; the
  placeholder string of a declaration in a value block is `TODO handle
  [object Object]`; for-of's test invariant prints the init's kind; a
  switch case without a block would throw upstream's TypeError
  ("block is not iterable").
- **Interfaces for phase 11.** `CodegenFunction` and
  `OutlinedCodegenFunction` (the compiled function that
  `applyCompiledFunctions` would insert in client mode), `codegenFunction`
  (unexported, called by `runWithEnvironment`), `ProgramContext.Imports`,
  `AddMemoCacheImport`, `AddImportSpecifier`, `AssertGlobalBinding`,
  `ReactRuntimeModule` (for `addImportsToProgram` in client mode),
  `NewProgramContext(scope, filename, code, reactRuntimeModule)`,
  `ValidateSourceLocations`, `GuardKind`. Not done here, for phase 11:
  BabelPlugin.ts's `isDev` branch, which sets
  `enableResetCacheOnSourceFileChanges` when `NODE_ENV` is `development`
  (the port behaves as with any other `NODE_ENV`; it changes only the memo
  slot count of CompileSuccess events), and the client output mode
  (`applyCompiledFunctions`, `addImportsToProgram`).

### Phase 11: entry point and options paths (about 2,000–2,500 lines)

- [x] Program.ts (`findFunctionsToCompile`, `getReactFunctionType`,
      directives, `processFn`, `tryCompileFunction`, `CompileError` versus
      `PipelineError`), Suppression.ts, Imports.ts
      (`validateRestrictedImports`, `ProgramContext`), the gating
      validation of Gating.ts used by Program.ts, and every plugin option
      that a rule option can set (`compilationMode`, `panicThreshold`,
      `gating`, `dynamicGating`, `sources`, `customOptOutDirectives`,
      `eslintSuppressionRules`, `flowSuppressions`, `ignoreUseNoForget`,
      `environment`).
      (Also `target`, `logger`, `noEmit` and `outputMode`, with the
      `client` and `ssr` modes and OptimizeForSSR; see the notes.)
- [x] Remove the 26 rules from `notYetPorted`.
- [x] Test: all recorded final diagnostics, with and without pragma options;
      rules `config`, `gating`, `rule-suppression`; the parity and catalog
      tests of `engines/eslint`.

Phase 11 notes:

- **What the earlier phases had done.** Phase 4's `program.go` already
  ported function discovery, directives (dynamic gating directives
  included), `processFn`, `tryCompileFunction`, Suppression.ts, the
  `sources` and blocklisted-import checks and `panicThreshold`. With the
  lint test comparing every message of the 26 rules, the remaining
  recorded messages (gating 3, rule-suppression 6, the blocklisted-import
  `todo` 1) matched without a change; the phase-10 test had left them out
  only because its filter compared the reasons of the ported passes.
- **ProgramContext.** `programCompilation` is gone: `ProgramContext`
  (`program_context.go`) holds the options, the logger, the suppressions,
  `hasModuleScopeOptOut` and `alreadyCompiled` as Imports.ts's class does,
  with `NewProgramContext(ProgramContextOptions{...})` and `LogEvent`.
  `logError` and `handleError` take the options, logger and filename of
  the program context or of the compiler pass (`errorContext`), as
  upstream passes either.
- **Output modes.** A rule option can set `outputMode` (or `noEmit` with
  `outputMode: null`). `processFn` now returns the compiled function
  outside lint mode (null with a module-scope opt-out, or in annotation
  mode without an opt-in directive; it reads the `outputMode` option, not
  the mode `compileProgram` computed, as upstream does), and
  `compileProgram` puts its outlined functions into the program
  (`insertNewOutlinedFunctionNode`: after a function declaration, with
  Babel's `insertAfter` for a declaration in a list, an export or a
  labeled statement, or at the end of the program body, as
  `pushContainer` does) and compiles those that JSX outlining typed as
  components. The insertion splices the node into the parent's list and
  takes the paths of the list again (`NodePath.GetList`), which gives the
  siblings their new indexes (`updateSiblingKeys`) and the new path its
  scope (`setScope`), so the babel package did not change. Codegen's
  `GeneratedSource` locations (`codegenGeneratedLoc`) convert back to
  `GeneratedSource` (`ConvertLoc`) when such a function is lowered.
  `optimize_for_ssr.go` ports Optimization/OptimizeForSSR.ts, which
  `pipeline.go` runs in `ssr` mode in place of the panic of phase 6.
  `applyCompiledFunctions`, Gating.ts's `insertGatedFunctionDeclaration`
  and `addImportsToProgram` are not ported: they run after the last event
  and log none, so no rule sees their effect (`program.go` explains this).
- **BabelPlugin.ts.** `babelPluginOptions` (`run_react_compiler.go`)
  turns on `enableResetCacheOnSourceFileChanges` when `NODE_ENV` is
  `development` and no option turned it off. The Reanimated check
  (`require.resolve('react-native-reanimated')` from the plugin's folder)
  is taken as false, since code analyzer's `node_modules` folder has no
  such package; a rule option can turn the type definitions on.
- **Invalid options.** `create` throws the `CompilerError` of
  `parsePluginOptions`. Its message setter ignores assignments, so
  ESLint's "Error while loading rule" and "Occurred while linting"
  additions do not apply: `linter.FixedMessageError` (implemented by
  `CompilerError.MessageIgnoresAssignment`) keeps the message, and the
  engine names the error `ReactCompilerError` (`ErrorName`), so the
  engine error reads `ReactCompilerError: Error: Not a valid target. ...`
  as in sf, without the stack trace.
- **Engine wiring.** `rules/rules.go` registers `reactcompiler.Rules`;
  `notYetPorted` is empty, and the engine test that expected a
  `RulesNotPorted` warning for two compiler rules now expects none. The
  rules' metadata, schema validation and severities come from
  `catalog.json` as for the other rules. The compiler runs outside the
  cache's lock, in parallel in the engine's goroutines (the counters are
  atomic; their values depend on the files compiled before, in upstream
  as in the port), and the cache has `10 + 2 * GOMAXPROCS` entries: with
  10 entries and the compilation inside the lock, the 26 rules took
  9.0 s on design-system-react with 28 goroutines (files compiled more
  than once for one set of options), 1.5 s now. A test lints 40 files
  concurrently and compares with a sequential run (`-race`).
- **Tests.** `TestRules_report_the_recorded_messages_of_every_case_with_and_without_options`
  (the phase-10 lint test without the filter of ported rules and reasons)
  compares every message of the 26 rules and the errors of invalid
  options (the recordings' `error`): 2,141 runs, 854 messages equal (38
  with decision 8's marker lines), 5 errors equal. New port cases in
  `testdata/cases/program.js` (62 cases: each `compilationMode`,
  `panicThreshold`, suppressions with `eslintSuppressionRules` and
  `flowSuppressions`, opt-out directives with `customOptOutDirectives`
  and `ignoreUseNoForget`, a module-scope opt-out, dynamic gating, gating,
  `sources`, `target`, `logger`, a `moduleTypeProvider` that is not a
  function (`config`), invalid options, and the `client`, `ssr`, unknown
  and `noEmit` output modes, with outlined functions and outlined JSX
  that the client mode compiles); `port-cases.json` was recorded again
  (214 cases; the 152 earlier ones are unchanged), and
  `--without-upstream-bugs` gives the same file. The per-pass dumps were
  recorded again into `rc-ir-p11` in the scratch folder (the fixture and
  plugin-test dumps are identical to `rc-ir-intended`); the per-pass test
  now compares option errors (`optionsError`), the errors of functions
  that were not compiled (an invalid dynamic gating directive) with the
  file's errors, PipelineErrors that upstream logs too (an unknown output
  mode), and the CompileSuccess events of an outlined function by name:
  2,136 runs, 1,495 functions, 66,272 dumps, 880 errors and 958
  CompileSuccess events equal. Engine tests: the `react_compiler` case of
  `testdata/userFlatConfigs` (below), a `ReactCompilerError` case of
  `TestRuleErrorMessage_names_the_javascript_error_type`, and a linter
  test of `FixedMessageError`. `go vet` and `go test -race` pass, with
  and without `REACT_COMPILER_IR_DUMPS`.
- **sf comparisons.** `testdata/userFlatConfigs/reactCompiler`: an
  `eslint.config.mjs` that turns on the 26 rules for `.js`, `.jsx`, `.ts`
  and `.tsx` (config, gating, rule-suppression and
  exhaustive-effect-dependencies with options) and four files that make
  23 of them report (`fbt` and `memoized-effect-dependencies` are never
  raised, and `syntax` needs code that the parsers reject). sf
  code-analyzer 5.16.0 and the port (`force --sf code-analyzer run`, a
  scratch `SF_PLUGINS_DIR`) give the same 552 rules and the same 219
  violations except one `void-use-memo` message, whose marker lines differ
  (decision 8). The case is in `sf_results.json` (`{ws}` for the
  workspace path in messages of TypeScript files) with the port's form of
  that message in `port_differences.json`. design-system-react
  (`2241916`, 1,887 files): 141 compiler violations in both, 3 differing
  in marker lines only; reactodia-workspace (`960941d`, 173 files, its
  solution-style `tsconfig.json` replaced by `tsconfig.lib.json` because
  the port's project service does not follow project references): 163 in
  both, 3 differing in marker lines only. Time and peak memory are in
  `engines/eslint/PORT_NOTES.md` (React Compiler Rules).
- **Not ported** (also in `PORT_NOTES.md`): `applyCompiledFunctions` and
  what it calls; putting an outlined function after a function declaration
  that is the body of an `if` or a loop (sloppy scripts in client or ssr
  mode), where the port stops the file's compilation; the Reanimated
  module check; options that only JavaScript can give (functions).

### Phase 12: documentation

- [x] `PORT_NOTES.md` for the package (sources, versions, licences: React and
      Babel are MIT), the documented differences with cause and test, and
      the README entry.

Phase 12 notes: `engines/eslint/PORT_NOTES.md` has a React Compiler Rules
section (what is ported, the licenses, the tests and their counts, the sf
comparisons, time and memory, the decisions that change results, what is
not ported); rows for the 13 upstream bugs with cases in Upstream Rule
Errors the Port Does Not Reproduce (2 compiler crashes, a hermes-parser
crash and 2 hermes-parser rejections) and Upstream Rule Bugs the Port Does Not
Reproduce (decision 8's marker lines, the 6 other compiler bugs of the
phase notes, the hermes-parser comment), and a paragraph on the 3 bugs
that no case reaches (`phiTypeEquals`, `Context.unschedule`,
PruneHoistedContexts' `pop`); the Remaining Work item of the 251 rules is
done; Differences From Upstream and the Tests and Parity sections name
the compiler rules. The README's eslint row lists the 26 rules as ported,
and its Differences From Upstream list has a line for their upstream bugs.

### Size estimate

| Part | TypeScript or JavaScript lines upstream | Go lines (estimate) |
|---|---|---|
| Compiler, lint-mode files | 37,900 | 45,000–55,000 |
| Babel layer (types tables and helpers, traverse, code-frame, two converters, rejection checks) | about 4,000 used, plus the converters | 7,000–10,000 |
| Options, zod schemas, zod-validation-error format | about 1,000 | 1,500–2,500 |
| Rule glue | about 560 | 600–900 |
| Recording scripts (JavaScript) | — | 1,000–1,500 |
| **Total** | | **55,000–70,000**, plus tests |

## Risks

- **hermes-parser cannot be matched exactly without running it.** The
  rejection check covers the syntax found by the probes and the corpus
  recording; other syntax that Babel accepts and Hermes rejects would give
  diagnostics where upstream gives none. Flow-only differences remain:
  `f<T>(x)` and `a < b > (c)` are a call with type arguments for Hermes and
  two comparisons for Babel, so the compiler sees different code. These
  must be documented with tests.
- **hermes's Babel-shaped AST is not @babel/parser's.** Locations, `extra`
  and some node shapes may differ from what @babel/parser would give; the
  converter for JavaScript must follow hermes, checked against the recorded
  hermes ASTs.
- **TypeScript files go through @babel/parser, not typescript-eslint.** Files
  that typescript-eslint accepts and @babel/parser rejects (angle-bracket
  casts in `.ts` with the `jsx` plugin, redeclarations, other differences of
  Babel's TS plugin) must get no diagnostics; files that Babel's scope crawl
  rejects (duplicate declarations) likewise.
- **Messages contain the absolute filename for `.ts`/`.tsx`.** The port must
  use the same filename string that code analyzer's ESLint passes.
- **JavaScript exceptions inside the compiler.** A `TypeError` or a Babel
  builder validation error in upstream code turns into a `PipelineError` and
  removes all diagnostics of that function. Builder validation is ported. A
  crash caused by an upstream bug is not reproduced (per the standing rule);
  each one is listed in `testdata/differences.json` with its cause and a
  test, and the port reports the diagnostics upstream loses.
- **Iteration order.** The compiler relies on the insertion order of `Map`,
  `Set` and object keys, and on `Array.prototype.sort` being stable with
  JavaScript string comparison (UTF-16 code units). Go maps must be replaced
  by ordered structures everywhere; the per-pass dumps detect mistakes.
- **Numbering.** Identifier, block, scope and instruction ids appear in error
  descriptions (`printPlace`) and dumps; the port must allocate them in the
  same order.
- **Number and string formatting.** `String(number)`, template literals and
  regular expressions used in messages and printers must follow JavaScript.
- **@babel/types version.** The installed plugin bundles its own copy of
  @babel/types; the version should be identified (for example by comparing
  the bundled definitions with N's 7.29.7) before the builder validation is
  generated.
- **Size of the dumps** (decision 5: kept out of the repository).
- **Options-only paths** (gating, `compilationMode`, suppressions, the `_exp`
  validator) have little test material beyond the pragma fixtures.
- **Performance.** The compiler runs the full pipeline for every component
  and hook; large files will be slower than the other rules. Measure on the
  corpus after phase 11.
