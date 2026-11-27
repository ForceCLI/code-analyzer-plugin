# sfge engine

This engine takes the place of Salesforce Graph Engine (the `sfge` engine of
code-analyzer-sfge-engine 0.25.0). It evaluates the rules as one Mangle
(Datalog) program, `rules.mg`, with the `aer deduce` command of
[aer](https://aertest.com), and converts the derived facts to violations. aer
is a separate program; the engine only runs it.

## Requirements

An aer whose `aer deduce` gives the facts `rules.mg` reads: the code
occurrence facts (`occursIn`, `invokes`, `inLoop`, `line`, `column`,
`selectsField` and the others listed in `aer deduce --help`), the
per-declaration entities of overloaded methods (`overloadOf`), and the
`Argument` and `Parameter` entities (`position`, `expressionKind`,
`variableName`, `parameterName`, ...), property accesses (`PropertyAccess`,
`accessesProperty`, `accessorBody`), `instantiates`, `sObjectTypeFilter`,
and the value analysis facts
(`rootContext`, `contextOf`, `callFrom`, `callOf`, `callTo`, `unreachableIn`,
`endsInThrow`, `nullDereference`, `operator`). Configure the command with
`engines.sfge.aer_command`: a command name found on the path or an absolute
path (default `aer`).

The engine runs `aer deduce <empty folder> --quiet --predicates` once to check
the command. If the command cannot be run, rule description and runs fail
with a message naming it. If its `aer deduce` does not list every predicate
the rules read, runs fail with a message naming the missing ones; the list is
derived from `rules.mg` (the predicates its rules use and do not define).

## How it runs

`aer deduce <workspace files and folders> --quiet --program - --query ...`
reads the program from standard input. The engine appends one
`sf_target_file(File)` fact for each targeted `.cls` and `.trigger` file; aer
reads the whole workspace, and violations are reported for entry points and
types declared in the targeted files. The output is parsed from aer's default
(mangle) format.

## Paths from an entry point

SFGE expands every path from an entry point, tracking the values variables
hold, and runs the rules on each path. The engine instead computes, for each
entry point, the methods it can reach and the facts of the code in them. It
follows SFGE in these respects:

- Entry points are SFGE's: global and `webService` methods, methods annotated `@AuraEnabled`,
  `@InvocableMethod`, `@NamespaceAccessible` or `@RemoteAction`, public and
  global methods of Visualforce controllers, methods that return
  `PageReference`, and `InboundEmailHandler.handleInboundEmail`, outside test
  classes. Each overload of a method is a separate entry point. A property
  whose `get` or `set` accessor has a body is an entry point, located at the
  property's name, when it is global, or public or global in a Visualforce
  controller (SFGE names it `__sfdc_<name>`).
- An instance entry point runs after each constructor its class declares, so
  what a constructor reaches is reported from every instance entry point.
  The initializers of the class's static fields and its initializer blocks,
  and for an instance entry point those of its instance fields, run first too.
- A call reaches the overload it resolves to, and `this(...)` and `super(...)`
  reach the constructors they run. Reading or assigning a property whose
  accessor has a body runs the accessor, except inside the property's own
  accessors.
- When a path first calls a method or constructor of a class, or creates an
  instance of it, the initializers of the class's static fields and its
  initializer blocks run, under the sharing policy in effect at that call
  (SFGE's `initializeClassStaticScope`).
- Paths SFGE proves impossible from known values are not followed. aer's
  value analysis runs each method in a context: a root context in which its
  parameters are not known, and a context for the known argument values a
  call passes. It tracks the values of local variables and parameters
  (null, Boolean, number, String and enum constants, not null, not known),
  decides `if` conditions built from `==`, `!=`, `!`, `&&`, `||`, literals and
  Boolean variables, `switch on` a known value, and `x == null` checks; the
  rules follow only the calls that can run in each context and report only
  the operations that can run in it. As in SFGE, an operation of the entry
  point from which every path ends in a `throw` is not reported, nor is what
  it calls.

## Rules

| Rule | Compared with SFGE |
| --- | --- |
| UnimplementedType | Same result: abstract classes and interfaces that are not global and that no class extends or implements |
| DatabaseOperationsMustUseWithSharing | Same sharing policy and warning logic over the call graph |
| ApexFlsViolation | READ for inline SOQL and `Database.query`, INSERT/UPDATE/DELETE/UNDELETE/MERGE for DML statements and `Database` DML calls; as in SFGE, an upsert is reported as an INSERT and an UPDATE, and a query of `RecordType` with `SObjectType = 'X'` as reading `X`. As in SFGE: `as user`, and `AccessLevel.USER_MODE` on a `Database` call, run the operation with the user's permissions, and `WITH USER_MODE` and `WITH SECURITY_ENFORCED` protect a query; `stripInaccessible` sanitizes only with the matching `AccessType` and never a delete, undelete or merge, and on a query it gives SFGE's warning at the query; custom settings need no checks; reading a custom metadata type or a standard object SFGE treats as system read-only (`system_read_only_objects.txt`, from SFGE's object lists) needs none; records are named by their type, and a generic `SObject` as `SObject`. `Database.query` with a string literal, or a local variable assigned only that literal, is checked as an inline query; with any other argument it is reported as a query that cannot be resolved, whatever describe checks the code has. A describe check (`isAccessible`, `isCreateable`, ...) anywhere in the code an entry point reaches counts as sanitizing every operation it reaches, whatever object or field it checks (see below) |
| AvoidDatabaseOperationInLoop | Innermost loop around the operation or around a call that reaches it. A for loop's initializer and a for-each loop's collection count as outside the loop |
| AvoidMultipleMassSchemaLookups | Loop, preceded-by and call-stack cases. A call in a method that runs twice on the paths from the entry point (two calls invoke it, or the method calling it runs twice) is listed twice, as SFGE lists each time a call runs. "Preceded by" compares source positions within one method, not path order |
| MissingNullCheckOnSoqlVariable | Reports, at the variable as SFGE does, a bind variable or field path (`:acc.Name`, also in LIMIT and OFFSET) whose value can be null or unknown and that no null check guards: a parameter of the entry point or of a constructor run before it, a parameter whose argument is null or such a value not null-checked at the call, a local variable assigned a query result or the result of a call to a method not declared in the workspace, a variable the method only declares without a value or assigns null, and a field of the class initialized to null |
| ApexNullPointerException | A method call on a local variable, parameter or method result, an arithmetic operand (`+`, `-`, `*`, `/`) that is not a String, or the argument of `Integer.valueOf` (and `Long`, `Decimal`, `Double`, `Boolean`) whose value is null on a path from the entry point: a variable declared without a value or assigned `null`, a null argument, a method that returns `null`, or the then branch of `x == null`. Fields are not tracked, as SFGE does not report them. `x == null \|\| x.isEmpty()` and `x != null && x.isEmpty()` are not reported. SFGE stops following a path at the dereference, so it reports nothing after it on that path for the other rules; the engine does not (see below) |

## SFGE bugs the engine does not reproduce

Where SFGE misses or misreports an operation because of a limitation in its
code, the engine reports what the rule is meant to report. The tests list the
differences these cause in `testdata/sfge/<sample>.bugs`, after the name used
here.

| Name | SFGE behavior | Cause in SFGE's source | The engine's result |
| --- | --- | --- | --- |
| `sfge-bug-mdt-not-sobject` | Does not follow a call that passes a custom metadata record, platform event or other object whose name ends in a suffix other than `__c` (or a list of them) as an `SObject` (or `List<SObject>`), nor calls on an object such a constructor call creates. In DLRS this hides everything `new RollupSummaries(List<LookupRollupSummary2__mdt>)` reaches | `TypeableUtil.isDataObject` counts only standard objects in its list, names ending in `__c`, custom settings and `SObject`, so the type hierarchy of `X__mdt` lacks `SObject` and `MethodTypeMatchUtil.parameterTypesMatch` returns `NOT_A_MATCH`; `MethodUtil.getInvoked` then finds no method, and the variable never holds an instance (`MethodUtil.getPaths` logs "Ignoring method that was called on a type which isn't available in source") | Follows the call, as Apex does |
| `sfge-bug-untyped-argument` | Does not follow a call when it cannot determine the type of an argument: a field path of three or more names (`save(h.inner.name)`), a field of an SObject parameter (`byId(a.Id)`), the variable of the enclosing `catch` (`ERR_Handler.processError(e, ...)`), the result of a standard-library method (`m.keySet()`, `ApexPages.currentPage().getParameters().get('x')`, `Database.query(q)`, `Type.forName(...)`) or of a method called on a for-each loop variable, a class literal (`byType(ArgKinds.class)`), and a nested enum value named by the enum's simple name (`logLocal(Local.A)`) | `MethodTypeMatchUtil.getMatchRank` returns `NOT_A_MATCH` when the argument's `Typeable` is null; `PathScopeVisitor.getTypedVertex` logs "TODO: ... can currently only support chains of length 2 or lower" for longer paths; `ApexEnumValueFactory.VARIABLE_EXPRESSION_BUILDER_FUNCTION` looks the enum up by the name as written (`MetadataInfo.getEnum("Local")`), and a nested enum is registered only under its qualified name (`PathArgs.Local`). Why the other expressions have no type was not traced | Follows the call |
| `sfge-bug-unknown-query-string` | Reports nothing for `Database.query(q)` when it does not know the string `q` holds (a parameter, a variable built from unknown values, a method returning such a string), while it reports the same unknown query as unresolved when written as a concatenation in the call; reports a field named `SFGE_Unresolved_Argument_0` for a `String.format` query | `ValidationConverter.extractFromStringValue` creates validations only when `isValuePresent()`, and creates no unresolved violation otherwise; `FlsValidationCentral.createExpectedValidations` creates the unresolved violation only when the argument has no value at all | Reports the call as a query that cannot be resolved |
| `sfge-bug-unresolved-user-mode` | Reports `Database.query(<unresolved query>, AccessLevel.USER_MODE)` as unresolved | `FlsValidationCentral.createExpectedValidations` adds the unresolved violation before the access level (`hasUserModeAccessLevelSpecified`, documented as making the operation safe) is applied | No violation |
| `sfge-bug-database-dml-user-mode` | Reports `Database.insert(records, AccessLevel.USER_MODE)` and the other `Database` DML calls with `USER_MODE` | `hasUserModeAccessLevelSpecified` is computed for every `Database` operation and passed to `ValidationConverter`, but `userModeOverride` is read only in `convertSoqlQueryInfo`, for queries | No violation |
| `sfge-bug-database-dml-arguments` | Does not check a `Database` DML call with more than one argument after the records (two records for merge), such as `Database.upsert(records, Account.Name, false)` | `FlsValidationCentral.createExpectedValidations` returns when the parameter count differs from its expectations: "Only the following formats are supported" | Checks the call |
| `sfge-bug-loop-variable-records` | Does not check DML whose records are the variable of an enclosing for-each loop (`for (Account a : accounts) { update a; }`) | `ValidationConverter.getHolder` reads an `ApexForLoopValue` through `getForLoopValues()`; in the cases observed (a loop over a parameter, and over an inline query) that yields no values, so no validation is created and no unresolved violation either | Checks the DML; the object is the loop variable's type |
| `sfge-bug-field-records-name` | Names the object of DML records read from a field after the field (`update h.Acct` with `Acct` an `Account` field is reported "on [Acct]"; `update h.Record` "on [Record]"), and reports a longer path (`update h.Parent.Acct`) as a parameter it cannot resolve. SFGE's test `testDmlOnSecondLevelObject` asserts the field-name form | `ValidationConverter.getObjectName` takes the value's declared type, which for a field read through a variable holds the field's name | Names the records' type (`Account`, `SObject`) |
| `sfge-bug-code-after-loop` | Reports nothing after a loop whose condition compares a counter (`while (i < 3)` after `i = 0`; `do { } while (i < 5)`) | Not established; the observed paths through the loop never leave it | Reports the code after the loop |
| `sfge-bug-ternary-value` | Gives `cond ? a : b` the value of its first branch when the condition is not known, so after `String t = String.isBlank(x) ? '' : x.toLowerCase();` a `switch on t` runs only the blocks that match `''`. In NPSP's `Callable_API.call` every path through the `switch` is excluded (`ApexPathCaseStatementExcluder` on `cleanActionText` in the log) | Not traced beyond the exclusions in the log | Both branches' values are possible; every matching block runs |
| `sfge-bug-vf-attribute-end-of-line` | Does not read the `controller` or `extensions` attribute of a Visualforce page or component when the closing quote ends its line (`<apex:page controller="X"` followed by a line break), so the class's public methods are not entry points. In NPSP this leaves out the entry points of `PMT_PaymentWizard_CTRL`, `CON_ContactMerge_CTRL` and four other controllers | `VisualForceHandlerImpl`: `CONTROLLER_CAPTURE_PATTERN` and `EXTENSIONS_CAPTURE_PATTERN` end in `"\W`, which needs a character after the quote on the same line | Reads the attribute; the methods are entry points |
| `sfge-bug-property-in-chain` | Does not run a property's getter when the property is the receiver of a method call or followed by a field (`config.get('a')`, `store.account.Description`, `Other.records.isEmpty()`) | `MethodUtil.getPaths` resolves a getter only for a `VariableExpressionVertex.Single`, the vertex of a name used as a whole value; a receiver or a name followed by a field is part of another vertex and is never resolved as a property | Runs the getter |
| `sfge-bug-static-property-other-class` | Does not run the getter of a static property of another class (`List<Opportunity> o = PropertyStore.records;`) | `MethodUtil.getPaths` looks the getter up in the class of the closest class instance scope, the class of the calling code, when the value is not a class instance, so it looks for `__sfdc_records` in the calling class | Runs the getter |
| `sfge-bug-unknown-receiver` | Does not follow an instance method call when it does not hold the receiver as an instance of a class created on the path: a parameter of the entry point (`p.five()`), a static field assigned only in another method, and a static property whose getter it did not run (`stgService.saveAll()`, see `sfge-bug-property-in-chain`) | `MethodUtil.getPaths` resolves an instance method only when the receiver's value is an `ApexClassInstanceValue`, `ApexStandardValue` or `ApexForLoopValue`, and otherwise logs "Ignoring method that was called on a type which isn't available in source" | Follows the call to the method the receiver's declared type has |
| `sfge-bug-property-in-loop-header` | Reports a query or DML in a property getter that a for-each loop's header reads (`for (Lead l : leads)`) as inside that loop, though the header runs once; for a method call in the header (`for (Contact c : contacts())`) it does not | `LoopDetectionVisitor.createOverridableLoopExclusion`, which excludes what the header calls from the loop, runs only from `visit(MethodCallExpressionVertex)` and `visit(SoqlExpressionVertex)`; reading a property is a `VariableExpressionVertex` | Does not report it as inside the loop |
| `sfge-bug-uninitialized-static-scope` | Does not know the value of another class's static field, even a `static final` constant, until the path has called a method of that class, so `String openLabel = BindConstants.OPEN;` followed by a query binding `:openLabel` is reported as missing a null check | `ApexPathExpander` initializes a class's static scope (`initializeClassStaticScope`) when a path calls into the class; reading a static field before that gives an indeterminant value. Calling `BindConstants.touch()` first removes the report | Reports nothing: the local holds a constant |
| `sfge-bug-null-check-in-conjunction` | Does not count `s != null` as a null check when it is an operand of `&&` (`if (flag && s != null)`), so a query binding `:s` inside the `if` is reported as missing a null check | `NullApexValueConstrainer.constrainBooleanExpression` constrains a variable only when the condition itself is `x != null`, `x == null` or the reverse; for `a && b` neither operand of the top expression is a null literal | Counts the check |
| `sfge-bug-loop-boundary` | Reports a query in a for-each loop's header as inside an earlier, separate loop of the method (`[ForEachStatement at LoopEntry:3]` for a query on line 6) | Not established; the loop stack of `LoopDetectionVisitor`, which pops a loop only at a vertex whose end scopes name it, is where the earlier loop stays | Reports the query only when a loop repeats it |

## Other differences from SFGE

`testdata/sfge/<sample>.diff` lists the differences that remain. They have
these causes:

- Field values: aer's value analysis tracks local variables and parameters,
  not fields, so a branch SFGE excludes because of a field's value (`if
  (this.forEdit)` after a constructor sets `forEdit = false`, a null check of
  a field initialized to `null`) is followed.
- Values the analysis does not compute: collection sizes (`list.size() == 0`
  on a list SFGE knows is empty), the object of
  `stripInaccessible(...).getRecords()`, the string a method returns
  (`Database.query(build())` with `build()` returning a literal is checked as
  that query by SFGE; the engine reports it as unresolved), the fields set on
  records in other methods, null values of fields set by `new Account(Name =
  null)` or a query, and locals assigned from field reads (`String n =
  acc.Name`).
- Describe checks: SFGE counts a check only in a condition on the path before
  the operation, and matches it with the object and fields the operation
  needs (`Schema.sObjectType.Account.isAccessible()` does not sanitize reading
  `Account.Name`). The engine counts any check the entry point reaches.

## Comparison with SFGE

Violations are compared by rule, entry point and primary location, over the
entry points SFGE finished (it timed out on 138 NPSP entry points).

| Corpus | SFGE | Engine | Common | SFGE only | Engine only |
| --- | --- | --- | --- | --- | --- |
| Example project | 20 | 19 | 19 | 1 | 0 |
| DLRS | 24 | 109 | 24 | 0 | 85 |
| NPSP | 261 | 2616 | 244 | 17 | 2372 |

The causes of the NPSP differences were found by computing, for each
engine-only violation, the chain of calls the engine follows from the entry
point to the operation, running SFGE's jar on the entry point with trace
logging of path expansion, and finding the first call of the chain SFGE did
not start; each kind of cause was then reproduced in a small workspace.

| Cause | NPSP engine only | DLRS engine only |
| --- | --- | --- |
| SFGE bugs (table above) | 2088 | 54 |
| `sfge-bug-property-in-chain` | 669 | 2 |
| `sfge-bug-untyped-argument` | 665 | 13 |
| `sfge-bug-vf-attribute-end-of-line` | 448 | 0 |
| `sfge-bug-ternary-value` | 152 | 0 |
| `sfge-bug-unknown-receiver` | 103 | 39 |
| `sfge-bug-static-property-other-class` | 51 | 0 |
| Values the engine does not track | 233 | 23 |
| field values (static and instance fields, including cached `if (x == null)` getters) | 156 | 18 |
| collection sizes and contents | 22 | 4 |
| values returned from methods, strings, `Test.isRunningTest()` | 55 | 1 |
| Not determined (groups of 1 to 6) | 51 | 8 |

The 17 NPSP SFGE-only violations: 9 FLS violations the engine treats as
sanitized by a describe check elsewhere on the entry point's paths (see
above), 3 `sfge-bug-property-in-loop-header`, 2
`sfge-bug-uninitialized-static-scope`, 1 `sfge-bug-null-check-in-conjunction`,
1 call on an interface instance a method returns (the engine does not follow
it to the implementing class) and 1 not determined.

## ApexNullPointerException

SFGE reports this rule when path expansion meets a value known to be null
(`ApexValue.checkForNullAccess` for a method call, `ApexValueUtil.checkNullAccess`
for an arithmetic operand, `checkForUseAsNullParameter` for `valueOf`), and
then rejects the path, so the other rules report nothing on that path after
the dereference. The engine reports the dereference with aer's
`nullDereference` facts and does not cut the path. On the corpora measured
(the example project, DLRS and NPSP) neither SFGE nor the engine reports a
dereference, so cutting the path would change no result there.

The sample `upstream_npe` holds SFGE's ApexNullPointerException tests
(code-analyzer-core, BSD-3-Clause), one class per case; the engine's results
equal SFGE's.

## Tests

`go test ./engines/sfge/...` replays aer output recorded in
`testdata/recorded`.

- `TestRunRules_recorded_samples_match_expected_violations` compares the
  violations of each workspace in `testdata/samples` with
  `testdata/expected/<sample>.json`.
- `TestRunRules_recorded_samples_differ_from_SFGE_only_as_documented` compares
  them with what SFGE 5.16.0 reports for the same workspace, recorded in
  `testdata/sfge/<sample>.txt` by running SFGE's jar on it, and checks that
  each difference (`<` lines only SFGE reports, `>` lines only the engine
  reports) is listed in `testdata/sfge/<sample>.bugs` after the name of an
  SFGE bug this file describes, or in `testdata/sfge/<sample>.diff`.
- `upstream_npe` and `upstream_nullcheck` hold SFGE's ApexNullPointerException
  and MissingNullCheckOnSoqlVariable tests
  (code-analyzer-core, BSD-3-Clause), one class per case with `foo` made a
  global entry point.
- `TestAer_upstream_workspaces_match_goldfiles` runs aer on upstream's sample
  workspaces (copied from code-analyzer-core under `testdata/upstream`,
  BSD-3-Clause) and compares with upstream's goldfiles; it uses
  `SFGE_AER_COMMAND` or `aer` on the path and is skipped when that aer lacks
  the facts the rules read.

`SFGE_RECORD=1` reruns aer and rewrites the recordings, `testdata/expected`
and the `.diff` files; the `.bugs` files are written by hand.
