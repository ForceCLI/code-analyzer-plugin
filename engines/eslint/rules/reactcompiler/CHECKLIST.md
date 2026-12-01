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

- [ ] Port `component-hook-factories` as an empty deprecated rule (in
      `rules/reacthooks`, next to the other plugin rules), with the
      metadata of catalog.json; remove it from `notYetPorted`.
- [ ] Test: catalog and metadata tests pass; a case with the rule on reports
      nothing.

### Phase 1: recording tools (all `[P]`)

- [ ] [P] Build script and README section for the per-pass oracle (the
      commands above), and `generate/record-compiler-ir.js` writing the pass
      dumps and the event list of each case.
- [ ] [P] `generate/extract-react-compiler-cases.js` (or an extension of
      `extract-react-rule-cases.js`) for the final diagnostics, with and
      without pragma options.
- [ ] [P] `generate/record-babel-ast.js` for ASTs, scopes and parser
      acceptance.
- [ ] [P] `generate/extract-babel-types-tables.js` writing the @babel/types
      7.29.7 tables (VISITOR_KEYS, ALIAS_KEYS, builder field validators) as
      `*_gen.go`.
- [ ] Test: each script runs over the fixtures; the recorded final
      diagnostics agree with the counts in Finding 5.

### Phase 2: Babel layer, package `reactcompiler/babel` (about 7,000–10,000 lines)

- [ ] Node representation that keeps Babel's field order and `extra`, and
      the generated tables (VISITOR_KEYS, aliases, `is<Type>` predicates).
- [ ] [P] Converter from skyfire's Babel-flavored ESTree to the AST that
      hermes-parser produces with `babel: true` (types, fields, locations).
      Test: equal to the recorded hermes ASTs for the corpus.
- [ ] [P] Converter from skyfire's typescript-estree tree to the AST that
      @babel/parser produces with `typescript` and `jsx`, with
      `sourceType: 'unambiguous'`. Test: equal to the recorded @babel/parser
      ASTs.
- [ ] [P] Rejection checks: syntax that hermes-parser rejects (decorators,
      static blocks, `using`, import attributes, top-level `await`, string
      module names, and whatever the corpus recording adds), and syntax that
      @babel/parser with these options rejects but typescript-eslint accepts
      (for example `<T>expr` casts in `.ts`, redeclarations). Test: the
      recorded acceptance of the corpus.
- [ ] [P] @babel/types helpers: `isReferenced`, `isBinding`, `isScope`,
      `getBindingIdentifiers`, `isValidIdentifier`, `isNodesEquivalent`,
      and the builders codegen uses, with Babel's validation errors. Test:
      table tests recorded from N's @babel/types.
- [ ] [P] @babel/traverse: NodePath (`get` with dotted paths, `parentPath`,
      `key`, `listKey`, `container`, `find`, `getFunctionParent`,
      `getProgramParent`, predicates, `isReferencedIdentifier`, `traverse`
      with visitors by type and alias, `enter`/`exit`, `skip`, `stop`), Scope
      (the collector visitor, bindings in insertion order, `getBinding`,
      `hasBinding`, `parent`, the duplicate-declaration error, `rename` with
      Babel's Renamer, `generateUid`/`generateUidIdentifier` with `uids`,
      `hasLabel`, `hasGlobal`, `hasReference`), Binding (`kind`,
      `identifier`, `path`, `scope`, references, constant violations). Test:
      the recorded scope dumps for the corpus.
- [ ] [P] @babel/code-frame `codeFrameColumns` without highlighting. Test:
      cases recorded from N's @babel/code-frame (multi-line ranges, tabs,
      CRLF, a range past the end, line-number widths).

### Phase 3: errors, options and environment (about 3,000–4,000 lines; `[P]` with phase 2)

- [ ] CompilerError.ts: categories, rule table, `CompilerDiagnostic`,
      `CompilerErrorDetail`, `CompilerError`, `printErrorMessage`,
      suggestions. Test: messages built from recorded details equal the
      recorded rule messages.
- [ ] Options.ts, the `EnvironmentConfigSchema` and other schemas written by
      hand, and the `fromZodError` message format of zod-validation-error v4.
      Test: recorded `config` rule cases with invalid options, and table
      tests recorded from zod.
- [ ] Environment.ts, Globals.ts, ObjectShape.ts, TypeSchema.ts,
      DefaultModuleTypeProvider.ts, Types.ts. Test: shapes and globals
      compared with a dump from the build.

### Phase 4: HIR and lowering (about 10,000–12,000 lines)

- [ ] HIR.ts, HIRBuilder.ts, visitors.ts, PrintHIR.ts,
      FindContextIdentifiers.ts, MergeConsecutiveBlocks, PruneMaybeThrows,
      the assertion passes, Dominator.ts, ComputeUnconditionalBlocks.
- [ ] BuildHIR.ts, split by area: [P] statements, [P] expressions,
      [P] assignments and patterns, [P] JSX and fbt, [P] optional chains and
      member expressions, [P] functions, context and hoisting.
- [ ] Test: the `HIR` and `PruneMaybeThrows` dumps equal the recorded dumps
      for all fixtures that parse; the Todo, Syntax, UnsupportedSyntax and
      Invariant events raised during lowering match.
- [ ] Rule wiring skeleton (can start here): `mayContainReactCode`, Flow
      suppressions, the per-file cache, `makeRule` reporting and suggestions,
      the 26 rules registered, running only the passes ported so far. Test:
      `syntax`, `unsupported-syntax` and the lowering part of `todo` against
      the recorded final diagnostics.

### Phase 5: early passes (about 3,000–4,000 lines; each item `[P]` once phase 4 is done)

- [ ] [P] ValidateContextVariableLValues, ValidateUseMemo,
      DropManualMemoization.
- [ ] [P] InlineImmediatelyInvokedFunctionExpressions.
- [ ] [P] EnterSSA, EliminateRedundantPhi, ConstantPropagation.
- [ ] [P] InferTypes.
- [ ] [P] ValidateHooksUsage, ValidateNoCapitalizedCalls,
      OptimizePropsMethodCalls.
- [ ] Test: dumps up to `OptimizePropsMethodCalls`; rules `hooks`,
      `capitalized-calls`, `use-memo`, `void-use-memo`.

### Phase 6: mutation and aliasing inference (about 5,000–6,000 lines)

- [ ] AliasingEffects.ts, AnalyseFunctions, InferMutationAliasingEffects,
      DeadCodeElimination, InferMutationAliasingRanges.
- [ ] Test: dumps up to `InferMutationAliasingRanges`; rules `immutability`
      (inference part), `globals`, `purity`, `incompatible-library`.

### Phase 7: validations after inference (about 4,000–5,000 lines; all `[P]`)

- [ ] [P] ValidateLocalsNotReassignedAfterRender,
      ValidateNoFreezingKnownMutableFunctions.
- [ ] [P] ValidateNoRefAccessInRender.
- [ ] [P] ValidateNoSetStateInRender, ValidateNoSetStateInEffects,
      ValidateNoDerivedComputationsInEffects.
- [ ] [P] ValidateNoJSXInTryStatement, ValidateStaticComponents.
- [ ] [P] InferReactivePlaces, ControlDominators,
      ValidateExhaustiveDependencies,
      RewriteInstructionKindsBasedOnReassignment.
- [ ] Test: dumps up to `RewriteInstructionKindsBasedOnReassignment`; rules
      `refs`, `set-state-in-render`, `set-state-in-effect`,
      `no-deriving-state-in-effects`, `error-boundaries`,
      `static-components`, `memo-dependencies`,
      `exhaustive-effect-dependencies` (with options).

### Phase 8: reactive scopes on the HIR (about 5,000–6,000 lines)

- [ ] [P] InferReactiveScopeVariables, MemoizeFbtAndMacroOperandsInSameScope,
      OutlineFunctions.
- [ ] [P] AlignMethodCallScopes, AlignObjectMethodScopes,
      PruneUnusedLabelsHIR, AlignReactiveScopesToBlockScopesHIR,
      MergeOverlappingReactiveScopesHIR, BuildReactiveScopeTerminalsHIR,
      FlattenReactiveLoopsHIR, FlattenScopesWithHooksOrUseHIR.
- [ ] [P] PropagateScopeDependenciesHIR, CollectHoistablePropertyLoads,
      CollectOptionalChainDependencies, DeriveMinimalDependenciesHIR,
      ScopeDependencyUtils.
- [ ] Test: dumps up to `PropagateScopeDependenciesHIR`.

### Phase 9: reactive function (about 5,000–6,000 lines)

- [ ] BuildReactiveFunction, ReactiveScopes/visitors.ts,
      PrintReactiveFunction.
- [ ] [P] the Prune*, Merge*, PropagateEarlyReturns, PromoteUsedTemporaries,
      ExtractScopeDeclarationsFromDestructuring, StabilizeBlockIds,
      RenameVariables, PruneHoistedContexts passes.
- [ ] [P] ValidatePreservedManualMemoization.
- [ ] Test: reactive dumps up to `PruneHoistedContexts`; rule
      `preserve-manual-memoization`.

### Phase 10: codegen (about 2,500–3,000 lines)

- [ ] CodegenReactiveFunction with the Babel builders of phase 2 (including
      their validation errors). The generated AST is not printed; only its
      errors matter.
- [ ] Test: the Codegen Todo and Invariant events; rules `todo` and
      `invariant` against all recorded final diagnostics.

### Phase 11: entry point and options paths (about 2,000–2,500 lines)

- [ ] Program.ts (`findFunctionsToCompile`, `getReactFunctionType`,
      directives, `processFn`, `tryCompileFunction`, `CompileError` versus
      `PipelineError`), Suppression.ts, Imports.ts
      (`validateRestrictedImports`, `ProgramContext`), the gating
      validation of Gating.ts used by Program.ts, and every plugin option
      that a rule option can set (`compilationMode`, `panicThreshold`,
      `gating`, `dynamicGating`, `sources`, `customOptOutDirectives`,
      `eslintSuppressionRules`, `flowSuppressions`, `ignoreUseNoForget`,
      `environment`).
- [ ] Remove the 26 rules from `notYetPorted`.
- [ ] Test: all recorded final diagnostics, with and without pragma options;
      rules `config`, `gating`, `rule-suppression`; the parity and catalog
      tests of `engines/eslint`.

### Phase 12: documentation

- [ ] `PORT_NOTES.md` for the package (sources, versions, licences: React and
      Babel are MIT), the documented differences with cause and test, and
      the README entry.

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
