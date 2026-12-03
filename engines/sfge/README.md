# sfge engine

This engine takes the place of Salesforce Graph Engine (the `sfge` engine of
code-analyzer-sfge-engine 0.25.0). It evaluates the rules as one Mangle
(Datalog) program, `rules.mg`, with the `aer deduce` command of
[aer](https://aertest.com), and converts the derived facts to violations. aer
is a separate program; the engine only runs it.

## Requirements

aer v1.7.12 or later, whose `aer deduce` gives the facts `rules.mg` reads:
the code occurrence facts (`occursIn`, `invokes`, `inLoop`, `line`,
`column`, `selectsField` and the others listed in `aer deduce --help`), the
per-declaration entities of overloaded methods (`overloadOf`), and the
`Argument` and `Parameter` entities (`position`, `expressionKind`,
`variableName`, `parameterName`, ...), property accesses (`PropertyAccess`,
`accessesProperty`, `accessorBody`), `instantiates`, `sObjectTypeFilter`,
`receiverName`, and the value analysis facts (`rootContext`,
`constructedContext`, `contextOf`, `callFrom`, `callOf`, `callTo`,
`unreachableIn`, `endsInThrow`, `nullDereference`, `operator`, `nullBind`,
`knownBind`, `fieldBind`, the `ParameterFieldBind` entities with
`bindContext`, `bindOf` and `parameterName`, and the `DescribeCheck`
entities with `checkContext`, `checkHoldsAt`, `checkMethod`, `checkObject`
and `checkField`). Configure the command with `engines.sfge.aer_command`: a
command name found on the path or an absolute path (default `aer`).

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
  reach the constructors they run. A call on an object whose class the value
  analysis knows (created with `new` and held in a variable, field or method
  result, as `Cur.getInstance().enabled()` with `getInstance` returning a
  `Cur` it created) runs the method of that class: the one that implements
  an interface or abstract method, or overrides a virtual method, as SFGE
  runs the method of the instance's class. A call of an interface or
  abstract method on an object whose class is not known (a parameter) runs
  nothing, as in SFGE; the engine does not follow every implementation. Reading or assigning a property whose
  accessor has a body runs the accessor, except inside the property's own
  accessors.
- When a path first calls a method or constructor of a class, or creates an
  instance of it, the initializers of the class's static fields and its
  initializer blocks run, under the sharing policy in effect at that call
  (SFGE's `initializeClassStaticScope`).
- Paths SFGE proves impossible from known values are not followed. aer's
  value analysis runs each method in a context: a root context in which its
  parameters are not known, and a context for the known argument and field
  values a call passes. It tracks the values (null, Boolean, number, String
  and enum constants, not null, not known) of:
  - local variables and parameters;
  - static fields, which start with the value their initializer or a static
    initializer block gives them, and instance fields of the object the code
    runs on, which start with the values of the instance field initializers
    (null without one) and of the constructor; an assignment in a called
    method is seen by the caller after the call, so a field a method caches
    (`if (cache == null) { cache = ...; }`) is null on the first call of a
    path and not null on the next;
  - the instance fields of an object created with `new` and held in a
    variable or field or called on directly (`new Selector(false).selectAll()`),
    and the fields a record is created with (`new Account(Name = null)`);
  - the size of a collection created with `new` and changed by `add`,
    `addAll`, `put`, `clear` and the others (`size()`, `isEmpty()`, and
    `contains` and `containsKey`, which are false on an empty collection,
    such as a static map a cache has not yet filled; a for-each loop over an
    empty collection does not run its body). An object or
    collection read from a variable or field into another, or passed to a
    method not declared in the workspace, is no longer tracked; a method the
    workspace declares passes back what it leaves in the objects it is given;
  - the values methods return, `Test.isRunningTest()` (false, as in SFGE),
    `String.valueOf` and `String.format` of known values, `X.class.getName()`,
    `toLowerCase()`, `toUpperCase()` and `trim()` of known Strings, the
    concatenation of known Strings, `String.isBlank` and `isEmpty` (and
    their negations) of null or a known String, and `contains`,
    `startsWith`, `endsWith`, `equals` and their `IgnoreCase` forms of known
    Strings (`name.contains('__') ? name.split('__')[1] : name` with `name`
    a class name);
  - the fields set on a record, in the method that creates it or in a
    method it is passed to, and those of the query it comes from, which give
    the fields of DML on it (as SFGE lists them), and whether a value was
    read from a field of a record a query returned or of a parameter (a bind
    of `n` after `String n = acc.Name` is open when `acc` is);
  - the schema describe values the code builds (see Describe checks below),
    and the `Name` and `getName()` of a describe value.

  A loop's head holds the values before the loop joined with those its body
  leaves, which aer finds by running the body until they settle, so a field
  a call in the loop assigns the value it already holds (a cache) keeps it.

  It decides `if` conditions built from `==`, `!=`, `!`, `&&`, `||`,
  literals and Boolean variables and fields (true in the then branch, false
  in the else branch), `switch on` a known value, and `x == null` checks of
  variables, fields and record fields; like SFGE, it does not decide `<`,
  `>`, `<=` or `>=`. The rules follow only the calls that can run in each
  context and report only the operations that can run in it. An instance
  entry point runs in the contexts aer gives for an object just created by
  each constructor of its class (`constructedContext`). A call that never
  returns (its callee throws on every path) ends the path. As in SFGE, an
  operation of the entry point from which every path ends in a `throw` is not
  reported, nor is what it calls.
- `Database.query` with a String the analysis knows on every path (a method
  returning a literal, concatenated literals, `String.format` with known
  arguments, a variable assigned a different literal on each branch) is
  checked as those queries.

## Rules

| Rule | Compared with SFGE |
| --- | --- |
| UnimplementedType | Same result: abstract classes and interfaces that are not global and that no class extends or implements |
| DatabaseOperationsMustUseWithSharing | Same sharing policy and warning logic over the call graph |
| ApexFlsViolation | READ for inline SOQL and `Database.query`, INSERT/UPDATE/DELETE/UNDELETE/MERGE for DML statements and `Database` DML calls; as in SFGE, an upsert is reported as an INSERT and an UPDATE, and a query of `RecordType` with `SObjectType = 'X'` as reading `X`. As in SFGE: `as user`, and `AccessLevel.USER_MODE` on a `Database` call, run the operation with the user's permissions, and `WITH USER_MODE` and `WITH SECURITY_ENFORCED` protect a query; `stripInaccessible` sanitizes only with the matching `AccessType` and never a delete, undelete or merge, and on a query it gives SFGE's warning at the query; custom settings need no checks; reading a custom metadata type or a standard object SFGE treats as system read-only (`system_read_only_objects.txt`, from SFGE's object lists) needs none; records are named by their type, and a generic `SObject` as `SObject`. `Database.query` with a string literal, or a local variable assigned only that literal, is checked as an inline query; with any other argument it is reported as a query that cannot be resolved, whatever describe checks the code has. A describe check sanitizes an operation as in SFGE: when a condition on the path before the operation found it true, for the operation's object, with the kind and level the operation needs, and, for a field-level operation, naming each of its fields; the message lists the fields left unchecked (see Describe checks below). Custom settings are those the metadata declares and, as in SFGE, each `X__c` on which the code calls `getInstance()` or `getValues()` with at most one argument, or `getOrgDefaults()` or `getAll()` |
| AvoidDatabaseOperationInLoop | Innermost loop around the operation or around a call that reaches it. A for loop's initializer and a for-each loop's collection count as outside the loop |
| AvoidMultipleMassSchemaLookups | Loop, preceded-by and call-stack cases. A call in a method that runs twice on the paths from the entry point (two calls invoke it, or the method calling it runs twice) is listed twice, as SFGE lists each time a call runs. "Preceded by" compares the source positions of the two lookups, or of the calls that lead to them, in the method that reaches both, and counts only lookups that can run in the contexts the calls run in; it does not compare path order (a lookup in the then branch and one in the else branch of an `if` count as one preceding the other) |
| MissingNullCheckOnSoqlVariable | Reports, at the variable as SFGE does, a bind variable or field path (`:acc.Name`, also in LIMIT and OFFSET) whose value can be null or unknown and that no null check guards: a parameter of the entry point or of a constructor run before it, a parameter whose argument is null or such a value not null-checked at the call, a local variable assigned a query result or the result of a call to a method not declared in the workspace (unless the value analysis knows the value, as for `X.class.getName()`), a variable the method only declares without a value or assigns null, a field of the class initialized to null, a bind the value analysis finds can be null where the query runs (`:acc.Name` after `acc = new Account(Name = null)`, or in the then branch of `if (acc.Name == null)`), and a variable assigned a field of a record a query returned, or of such a parameter (`String n = acc.Name;`) |
| ApexNullPointerException | A method call on a local variable, parameter or method result, an arithmetic operand (`+`, `-`, `*`, `/`) that is not a String, or the argument of `Integer.valueOf` (and `Long`, `Decimal`, `Double`, `Boolean`) whose value is null on a path from the entry point: a variable declared without a value or assigned `null`, a null argument, a method that returns `null`, or the then branch of `x == null`. Fields are not tracked, as SFGE does not report them. `x == null \|\| x.isEmpty()` and `x != null && x.isEmpty()` are not reported. SFGE stops following a path at the dereference, so it reports nothing after it on that path for the other rules; the engine does not (see below) |

## SFGE bugs the engine does not reproduce

Where SFGE misses or misreports an operation because of a limitation in its
code, the engine reports what the rule is meant to report. The tests list the
differences these cause in `testdata/sfge/<sample>.bugs`, after the name used
here.

| Name | SFGE behavior | Cause in SFGE's source | The engine's result |
| --- | --- | --- | --- |
| `sfge-bug-mdt-not-sobject` | Does not follow a call that passes a custom metadata record, platform event or other object whose name ends in a suffix other than `__c` (or a list of them) as an `SObject` (or `List<SObject>`), nor calls on an object such a constructor call creates. In DLRS this hides everything `new RollupSummaries(List<LookupRollupSummary2__mdt>)` reaches | `TypeableUtil.isDataObject` counts only standard objects in its list, names ending in `__c`, custom settings and `SObject`, so the type hierarchy of `X__mdt` lacks `SObject` and `MethodTypeMatchUtil.parameterTypesMatch` returns `NOT_A_MATCH`; `MethodUtil.getInvoked` then finds no method, and the variable never holds an instance (`MethodUtil.getPaths` logs "Ignoring method that was called on a type which isn't available in source") | Follows the call, as Apex does |
| `sfge-bug-untyped-argument` | Does not follow a call when it cannot determine the type of an argument: a field path of three or more names (`save(h.inner.name)`), a field of an SObject parameter (`byId(a.Id)`), the variable of the enclosing `catch` (`ERR_Handler.processError(e, ...)`), a property read through a variable (`checkJobAlreadyRunning(lookupId, lookup.Name)` in DLRS `RollupService`), the result of a standard-library method (`m.keySet()`, `ApexPages.currentPage().getParameters().get('x')`, `Database.query(q)`, `Type.forName(...)`) or of a method called on a for-each loop variable, a class literal (`byType(ArgKinds.class)`), a nested enum value named by the enum's simple name (`logLocal(Local.A)`), an element of a list indexed by the counter of an enclosing `for` loop (`hasNamed(names[i])` in `for (Integer i = 0; i < names.size(); i++)`; `names.get(i)` and `names[0]` are followed), a field of the variable of an enclosing for-each loop (`Lookup.run(a.Name)` in `for (Account a : accounts)`), and an exception created with arguments (`handle(new Problem('x'))`, `handle(new DmlException('x'))` for `handle(Exception e)`; `new Problem()` and a local holding the exception are followed). In NPSP this skips `ERR_Handler.processError(new ValidationException(System.Label...), ...)` in `ADDR_Validator`. Because the call is skipped, what it would change keeps its earlier value: in NPSP `STG_InstallScript`, `logger.add(e)` in a `catch` never runs, so `logger.log()` sees an empty list and returns | `MethodTypeMatchUtil.getMatchRank` returns `NOT_A_MATCH` when the argument's `Typeable` is null; `PathScopeVisitor.getTypedVertex` logs "TODO: ... can currently only support chains of length 2 or lower" for longer paths; for a property it calls `ApexClassUtil.getField`, which looks for a `Field` vertex that is a direct child of the `UserClass`, and a property's `Field` is a child of its `Property` vertex; no scope declares a catch variable (`PathScopeVisitor.visit(CatchBlockStatementVertex)` only records the visit); `ApexEnumValueFactory.VARIABLE_EXPRESSION_BUILDER_FUNCTION` looks the enum up by the name as written (`MetadataInfo.getEnum("Local")`), and a nested enum is registered only under its qualified name (`PathArgs.Local`); `PathScopeVisitor.afterVisit(ArrayLoadExpressionVertex)` turns `names[i]` in a counter loop (`isSimpleIncrementingTypeForLoop`) into an `ApexForLoopValue` to which `ApexValueBuilder.buildForLoopValue(ApexListValue)` copies the list's declaration, so `MethodTypeMatchUtil.getTypeFromInvocableVertexReturnValue` gives the argument the type `List<String>` (SFGE follows the call when the parameter is a `List<String>`). Why the other expressions have no type was not traced | Follows the call |
| `sfge-bug-unknown-query-string` | Reports nothing for `Database.query(q)` when it does not know the string `q` holds (a parameter, a variable built from unknown values, a method returning such a string, a String built in a local by a loop (`q += ', ' + f`), with `String.join`, or by a builder class (`new QueryBuilder().withField(field).build()`)), while it reports the same unknown query as unresolved when written as a concatenation in the call; reports a field named `SFGE_Unresolved_Argument_0` for a `String.format` query | `ValidationConverter.extractFromStringValue` creates validations only when `isValuePresent()`, and creates no unresolved violation otherwise; `FlsValidationCentral.createExpectedValidations` creates the unresolved violation only when the argument has no value at all | Reports the call as a query that cannot be resolved |
| `sfge-bug-unresolved-user-mode` | Reports `Database.query(<unresolved query>, AccessLevel.USER_MODE)` as unresolved | `FlsValidationCentral.createExpectedValidations` adds the unresolved violation before the access level (`hasUserModeAccessLevelSpecified`, documented as making the operation safe) is applied | No violation |
| `sfge-bug-database-dml-user-mode` | Reports `Database.insert(records, AccessLevel.USER_MODE)` and the other `Database` DML calls with `USER_MODE` | `hasUserModeAccessLevelSpecified` is computed for every `Database` operation and passed to `ValidationConverter`, but `userModeOverride` is read only in `convertSoqlQueryInfo`, for queries | No violation |
| `sfge-bug-database-dml-arguments` | Does not check a `Database` DML call with more than one argument after the records (two records for merge), such as `Database.upsert(records, Account.Name, false)` | `FlsValidationCentral.createExpectedValidations` returns when the parameter count differs from its expectations: "Only the following formats are supported" | Checks the call |
| `sfge-bug-loop-variable-records` | Does not check DML whose records are the variable of an enclosing for-each loop (`for (Account a : accounts) { update a; }`) | `ValidationConverter.getHolder` reads an `ApexForLoopValue` through `getForLoopValues()`; in the cases observed (a loop over a parameter, and over an inline query) that yields no values, so no validation is created and no unresolved violation either | Checks the DML; the object is the loop variable's type |
| `sfge-bug-field-records-name` | Names the object of DML records read from a field after the field (`update h.Acct` with `Acct` an `Account` field is reported "on [Acct]"; `update h.Record` "on [Record]"), and reports a longer path (`update h.Parent.Acct`) as a parameter it cannot resolve. SFGE's test `testDmlOnSecondLevelObject` asserts the field-name form | `ValidationConverter.getObjectName` takes the value's declared type, which for a field read through a variable holds the field's name | Names the records' type (`Account`, `SObject`) |
| `sfge-bug-code-after-loop` | Reports nothing after a loop whose condition compares a counter (`while (i < 3)` after `i = 0`; `do { } while (i < 5)`) | Not established; the observed paths through the loop never leave it | Reports the code after the loop |
| `sfge-bug-ternary-value` | Gives `cond ? a : b` the value of its first branch, whether or not it knows the condition (`n.contains('__') ? n.split('__')[1] : n` with `n` a class name without `__` gives an index past the end of the list, so a bind of `n` is reported), so after `String t = String.isBlank(x) ? '' : x.toLowerCase();` a `switch on t` runs only the blocks that match `''`. In NPSP's `Callable_API.call` every path through the `switch` is excluded (`ApexPathCaseStatementExcluder` on `cleanActionText` in the log) | Not traced beyond the exclusions in the log | Both branches' values are possible; every matching block runs |
| `sfge-bug-vf-attribute-end-of-line` | Does not read the `controller` or `extensions` attribute of a Visualforce page or component when the closing quote ends its line (`<apex:page controller="X"` followed by a line break), so the class's public methods are not entry points. In NPSP this leaves out the entry points of `PMT_PaymentWizard_CTRL`, `CON_ContactMerge_CTRL` and four other controllers | `VisualForceHandlerImpl`: `CONTROLLER_CAPTURE_PATTERN` and `EXTENSIONS_CAPTURE_PATTERN` end in `"\W`, which needs a character after the quote on the same line | Reads the attribute; the methods are entry points |
| `sfge-bug-property-in-chain` | Does not run a property's getter when the property is the receiver of a method call or followed by a field (`config.get('a')`, `store.account.Description`, `Other.records.isEmpty()`), and runs neither getter of `PropertyHolder.shared.size`. It uses the property's field instead, null when not assigned, which for a collection it treats as empty: in NPSP `OPP_SendAcknowledgmentBTN_CTRL.SendAcknowledgment` stops at `if (oppsToAcknowledge.isEmpty()) return null;` | `MethodUtil.getPaths` resolves a getter only for a `VariableExpressionVertex.Single`, the vertex of a name used as a whole value; a receiver or a name followed by a field is part of another vertex and is never resolved as a property. In `PropertyHolder.shared.size`, `shared` is part of the vertex of `size`; as the value of `PropertyHolder.shared` is not an `ApexClassInstanceValue`, `MethodUtil.getPaths` looks for the getter of `size` in the calling class (a calling class with its own `size` property has that getter run instead) | Runs the getter |
| `sfge-bug-static-property-other-class` | Does not run the getter of a static property of another class (`List<Opportunity> o = PropertyStore.records;`) | `MethodUtil.getPaths` looks the getter up in the class of the closest class instance scope, the class of the calling code, when the value is not a class instance, so it looks for `__sfdc_records` in the calling class | Runs the getter |
| `sfge-bug-unknown-receiver` | Does not follow an instance method call when it does not hold the receiver as an instance of a class created on the path: a parameter of the entry point (`p.five()`), a static field assigned only in another method, and a static property whose getter it did not run (`stgService.saveAll()`, see `sfge-bug-property-in-chain`) | `MethodUtil.getPaths` resolves an instance method only when the receiver's value is an `ApexClassInstanceValue`, `ApexStandardValue` or `ApexForLoopValue`, and otherwise logs "Ignoring method that was called on a type which isn't available in source" | Follows the call to the method the receiver's declared type has |
| `sfge-bug-property-in-loop-header` | Reports a query or DML in a property getter that a for-each loop's header reads (`for (Lead l : leads)`) as inside that loop, though the header runs once; for a method call in the header (`for (Contact c : contacts())`) it does not | `LoopDetectionVisitor.createOverridableLoopExclusion`, which excludes what the header calls from the loop, runs only from `visit(MethodCallExpressionVertex)` and `visit(SoqlExpressionVertex)`; reading a property is a `VariableExpressionVertex` | Does not report it as inside the loop |
| `sfge-bug-uninitialized-static-scope` | Does not know the value of another class's static field, even a `static final` constant, until the path has called a method of that class, so `String openLabel = BindConstants.OPEN;` followed by a query binding `:openLabel` is reported as missing a null check | `ApexPathExpander` initializes a class's static scope (`initializeClassStaticScope`) when a path calls into the class; reading a static field before that gives an indeterminant value. Calling `BindConstants.touch()` first removes the report | Reports nothing: the local holds a constant |
| `sfge-bug-null-check-in-conjunction` | Does not count `s != null` as a null check when it is an operand of `&&` (`if (flag && s != null)`), so a query binding `:s` inside the `if` is reported as missing a null check | `NullApexValueConstrainer.constrainBooleanExpression` constrains a variable only when the condition itself is `x != null`, `x == null` or the reverse; for `a && b` neither operand of the top expression is a null literal | Counts the check |
| `sfge-bug-tested-boolean-becomes-null` | After `if (flag)` with `flag` not known, treats `flag` as null in the then branch, so a later `if (flag)` is false and `if (!flag)` true on every path; a method that tests a Boolean and then returns it returns false. In NPSP `ADV_PackageInfo_SVC.setup()` tests `useAdv` before `useAdv()` returns it, so every `ADV_Adapter` entry point stops at `if (!ADV_PackageInfo_SVC.useAdv()) throw` | `NullApexValueConstrainer.constrainVariableExpression` adds `Constraint.Null` as a positive constraint in the then branch of `if (x)`; a positive Null constraint means the value is null (`ApexValue.isNull()`). `BooleanValuePathConditionExcluder.asTruthyBoolean` returns false when `apexValue.isNull()` and otherwise returns `hasPositiveConstraint(Constraint.Null)`, so both branches leave the variable false | `flag` is true in the then branch and false in the else branch |
| `sfge-bug-foreach-runs-once` | Runs the body of a for-each loop exactly once, whatever the collection holds: reports a database operation in a loop over a collection it knows is empty, and treats a list the loop adds to as not empty after it (`if (kept.size() == 0)` after `for (Account a : source) { kept.add(a); }` is false on every path) | `MethodPathBuilderVisitor.visitForEachStatement` adds control flow edges from the loop to its collection expression and from the loop variable to the body, and none that goes past the body | A loop over an empty collection does not run its body; after a loop that adds to a collection, its size is not known |
| `sfge-bug-loop-boundary` | Reports a query in a for-each loop's header as inside an earlier, separate loop of the method (`[ForEachStatement at LoopEntry:3]` for a query on line 6) | Not established; the loop stack of `LoopDetectionVisitor`, which pops a loop only at a vertex whose end scopes name it, is where the earlier loop stays | Reports the query only when a loop repeats it |
| `sfge-bug-ternary-condition` | Does not run a method call or a property getter in the condition of `?:` (`return noAccounts() ? 'a' : 'b';`, `enabled ? 'a' : 'b'`, `enabled == true ? 'a' : 'b'`), so what they reach is not reported; a call in a branch, and a property in an `if` condition, are run. In NPSP this hides 6 operations that `STG_PanelRDBatch_CTRL` reaches through `return isRD2Enabled ? ... : ...;` | The condition of a ternary expression is a `StandardConditionVertex.Unknown`: `ApexPathUtil` converts only the conditions on a path's control flow edges to `Positive` or `Negative`. `Unknown.visit(SymbolProviderVertexVisitor)` returns false, so `ApexPathExpander.visit` (`shouldVisitChildren`) does not visit the condition's children and does not call `handleMethodCall` for them | Runs the call or getter and reports what it reaches |
| `sfge-bug-soql-where-parenthesis` | Leaves out of a query's fields every WHERE field that follows `(`: `WHERE (Name = null)` gives no field, `WHERE (Name = null OR Phone = null) AND Fax = null` none of the three, `WHERE Fax = 'x' AND (Phone = null)` only `Fax`; a query that selects only `Id` is then not reported. The same holds for a string passed to `Database.query` | `SoqlParserUtil.determineFieldsInWhereClause`: `WHERE_PATTERN` (`WHERE\s+\b([^\s!=><]*)\b`) and `EXTENDED_WHERE_PATTERN` (`(?:AND\|OR)\s+\b([^\s!=><]*)\b`) need a word boundary after the spaces, and `(` gives none; the AND/OR fields are read only when `WHERE_PATTERN` matches | Lists every field of the WHERE clause |
| `sfge-bug-this-value` | Does not follow a call on a local, parameter or field that holds `this` (`ThisValueService s = this; s.rows();`, `new Runner(this).run()` where `run` calls `service.rows()`); a call on `this` returned by a method (`self().rows()` with `return this;`) is followed | `ScopeUtil.resolveToApexValue` has no case for `ThisVariableExpressionVertex`, which is neither a `VariableExpressionVertex` nor an `InvocableVertex`, so the value is not an `ApexClassInstanceValue`; only `InnerScope.visit(ReturnStatementVertex)` builds one for `return this;`. `MethodUtil.getPaths` then finds no method (see `sfge-bug-unknown-receiver`) | Follows the call to the class of `this` |
| `sfge-bug-dml-unresolved-records` | Reports DML on `m.get(k)` as a parameter it cannot resolve when it has no value for `m`: a field not assigned on the path, or a property whose getter it does not run (`delete settingsByName.get(currentName)`, see `sfge-bug-property-in-chain`). For a map of custom settings, which need no check (a local assigned from `Naming_Settings__c.getAll()` gives no violation), the report is false; in NPSP `STG_PanelOppNaming_CTRL` line 114, and `update STG_Panel.stgService.stgErr` in `STG_PanelHealthCheck_CTRL` line 87 | `FlsValidationCentral.createExpectedValidations(DmlStatementVertex, SymbolProvider)` adds `FlsViolationCreatorUtil.createUnresolvedCrudFlsViolation` whenever `ScopeUtil.resolveToApexValue` of the records is empty, without using the declared value type of the map | Uses the map's value type: no violation for a custom setting; a missing CRUD check on `Account` for `Map<String, Account>` |
| `sfge-bug-while-false-condition` | Reports nothing in a method that reaches a `while` loop whose condition is false at that point (`Boolean again = false; while (again)`, `while (names.contains(name))` with `names` empty), including the database operations before the loop | `MethodPathBuilderVisitor.visitWhileLoopStatement` adds control flow edges only from the loop to its condition and from the condition to the body, so `ApexPathUtil` converts the condition to `StandardConditionVertex.Positive` on every path, and `BooleanValuePathConditionExcluder` excludes every path when the condition is false. This may also cause `sfge-bug-code-after-loop` | Reports the operations before the loop |
| `sfge-bug-list-contains-unknown` | Gives `list.contains(x)` a known value when `x` or an element is a String it does not know: false when the other is known (`new List<String>{ 'a' }.contains(name)`, `names.add(name); names.contains('a')`), true when both are unknown (`names.add(a); names.contains(b)`), so the `if` or `while` it controls runs on one branch only | `ApexListValue.apply`, `METHOD_CONTAINS`: `builder.buildBoolean(values.contains(apexValue))` compares with `ApexStringValue.equals`, which compares `getValue().orElse(null)`: an unknown String equals every other unknown String and no known String | `contains` is not known when the value or an element is not known; both branches run |
| `sfge-bug-describe-result-fields` | Treats a field check made through a describe result, `describe.fields.Name.isAccessible()` with `describe` a `DescribeSObjectResult`, as a check of the object, so it does not sanitize reading, inserting or updating `Name`, and `describe.fields.Name.isDeletable()` sanitizes a delete | `DescribeSObjectResult.apply` handles only `getMap`; `_applyMethod` then builds the Boolean of an object check and ignores the names `fields.Name` | A field check of `Account.Name` |
| `sfge-bug-sobjecttype-chain-without-schema` | Does not count `SObjectType.Account.fields.Name.isAccessible()`, written without `Schema.`, as a check, though it counts `Schema.SObjectType.Account.fields.Name.isAccessible()`, the object check `SObjectType.Account.isAccessible()`, and the same field held in a variable (`DescribeFieldResult d = SObjectType.Account.fields.Name;`) | `DescribeFieldResultFactory.METHOD_CALL_BUILDER_FUNCTION` accepts only a chain of five names, and `SObjectTypeChainUtil.getSObjectName` for a method call only chains of two or three; the factory's variable builder, whose comment names this form, accepts it | A field check of `Account.Name` |
| `sfge-bug-method-result-in-object-field` | Does not see a method's result assigned to a field of an object held in a variable (`view.ok = check();`): a later read of `view.ok` gives the field's earlier value (null), so `if (!view.ok) return;` ends every path. A literal or a local assigned to the field is seen. In NPSP `RD2_EntryFormController.getInitialView` stops at `if (!view.hasRequiredPermissions)` | `PathScopeVisitor.afterMethodCall` (and `afterVisit(MethodCallExpressionVertex)`) store the result with `updateInstanceApexValue(key, ...)` where `key` is the whole name `view.ok` rather than the field name `keys[1]`, so the field `ok` keeps its value | Reads the result |
| `sfge-bug-deserialized-collection-empty` | Treats a map or list that `JSON.deserialize` returns as empty: `containsKey` is false, `isEmpty()` true. In NPSP `CRLP_RollupUI_SVC.getDeploymentStatus` stops at `if (deploymentStatus.containsKey(jobId))` | `JSONDeserializeFactory.METHOD_CALL_BUILDER_FUNCTION` builds the value with status `INITIALIZED` and no entries, so `ApexMapValue.apply` and `ApexListValue.apply` answer from the empty contents instead of the indeterminant providers. `JSON.deserializeUntyped` is not affected | Not known |
| `sfge-bug-catch-after-try` | Never follows a path that runs the statements of a `try` block and then a `catch` block: a `catch` block runs only from the start of the `try`, so a schema lookup in the `try` followed by one in the `catch` is not reported, and in NPSP `ERR_Handler.processError(e, ...)` in a `catch` never follows a lookup the `try` made | `MethodPathBuilderVisitor.visitTryCatchFinallyBlockStatement` adds a control flow edge from the statement to the `try` block and `visitCatchBlockStatement` one from the statement to each `catch` block, so a path takes either the `try` block or a `catch` block | A `catch` block can follow any part of its `try` block |
| `sfge-bug-enum-contains` | Gives `contains` of an enum value false on a set or list that holds it when the collection reaches the code through a parameter or field (`new Validator(new Set<Level>{ Level.READ_LEVEL })`, then `levels.contains(Level.READ_LEVEL)`), so the branch never runs; on a local literal it does not decide | `ApexEnumValue.equals` calls `ApexValue.equals`, which also compares the value vertex, so two occurrences of `Level.READ_LEVEL` are not equal | Not known |

## Describe checks

SFGE counts a describe check (`isAccessible`, `isCreateable`,
`isUpdateable`, `isDeletable`, `isUndeletable`, `isMergeable`) for an
operation only when an `if`, `while` or `for` condition on the path before
the operation found it true, and matches it with the operation
(`SchemaBasedValidationAnalyzer`, `ValidationVerifier`). The engine does the
same with aer's `DescribeCheck` facts:

- aer tracks the describe values the code builds (`Schema.SObjectType.Account`,
  `Account.SObjectType.getDescribe()`, `Schema.getGlobalDescribe().get('Account')`,
  `Schema.SObjectType.Account.fields.Name`, `Account.Name.getDescribe()`,
  `<describe>.fields.getMap().get('Name')`), through variables, fields,
  parameters, method results and the maps the code caches describe results in
  with String or SObjectType keys (NPSP's `UTIL_Describe.getObjectDescribe`),
  and gives, for each context, the
  checks that hold where each query, DML statement and call runs.
- A check holds in the branch that implies it passed, with SFGE's reading of
  the condition: `c`, `a && b` and `c == true` where true; `!c`, `!a || !b`
  and `c == false` where false; nothing for `a || b` where true. After
  `if (!check) { throw ...; }` or `return`, the check holds. A Boolean
  variable assigned a check, a method that returns a check, and a method
  that returns true only after a check (`UTIL_Permissions.canRead`) count; a
  method that throws when a check fails counts after the call. A check
  written as a statement of its own, or in a ternary condition, does not.
- A check that holds at a call holds in the code the call runs; one made in
  a constructor holds in the instance entry point that runs after it.
- READ, INSERT and UPDATE (and each half of an upsert) need field checks of
  the matching kind (`isAccessible`, `isCreateable`, `isUpdateable`) on the
  operation's object, compared without regard to case, naming each field the
  operation reads or sets; an object check does not sanitize them. With no
  such check every field is reported; with some, the message lists the
  fields left. A DML statement whose fields the code does not set is
  sanitized by any field check of its kind and object. DELETE, UNDELETE and
  MERGE need an object check of the matching kind. A query that cannot be
  resolved is reported whatever checks hold.
- An operation reached in several contexts is sanitized only when the checks
  of each context cover it, and its message lists the fields any context
  leaves unchecked, as SFGE merges the paths of an entry point and sink.

The engine differs from SFGE where SFGE's matching is itself a bug (table
above: `sfge-bug-describe-result-fields`, `sfge-bug-sobjecttype-chain-without-schema`),
and in these approximations:

- A check that holds at a call counts in everything the call reaches from
  that entry point, even when the entry point also reaches the same code
  through a call where the check does not hold.
- Describe values aer does not track are not checks: field names held in a
  list other than a literal, and field sets.

## Other differences from SFGE

`testdata/sfge/<sample>.diff` lists the differences that remain. They have
these causes:

- Values the analysis does not compute: the object of
  `stripInaccessible(...).getRecords()`, the field `Unknown` SFGE adds to DML
  on a record it does not know all fields of (a custom setting a
  `getInstance` with two arguments returns), a null String concatenated into
  a query (SFGE lists `null` among the fields), and a String a builder object
  builds.
- "Preceded by" and "executed multiple times in the call stack" in
  AvoidMultipleMassSchemaLookups compare source positions and call sites,
  not path order across calls: two lookups, or two calls of a method that
  reaches a lookup, on different branches of one `if` count as one after the
  other. aer's facts give the order of calls only by their line and column;
  path order needs a fact relating two occurrences of a code unit when the
  second can run after the first on one path (control flow reachability that
  excludes the other branch of an `if`), which rules.mg would then use in
  place of the position comparison in `out_schema_preceded` and the call
  sites of `out_schema_call_stack`. As in SFGE, a repeated call counts only
  when the lookup can run under one of the calls.

## Comparison with SFGE

Violations are compared by rule, entry point and primary location, over the
entry points SFGE finished (it timed out on 138 NPSP entry points).

| Corpus | SFGE | Engine | Common | SFGE only | Engine only |
| --- | --- | --- | --- | --- | --- |
| Example project | 20 | 19 | 19 | 1 | 0 |
| DLRS | 24 | 77 | 24 | 0 | 53 |
| NPSP | 261 | 2488 | 253 | 8 | 2235 |

Before the value analysis covered String tests on known Strings, record types
of fields of objects outside the workspace, describe names and describe
results cached by `SObjectType`, field binds, loop heads and contains on
empty collections, NPSP had 2548 engine and 2295 engine-only violations (89 of
them counted as values the engine did not track, 4 as describe checks aer did
not resolve); DLRS and the example project are unchanged. Before the changes
for interface calls, custom settings found by use and describe checks the
counts were: DLRS 92 engine, 68 engine only; NPSP 2549 engine, 244 common, 17
SFGE only, 2305 engine only.

The causes of the differences were found by computing, for each
engine-only violation, the chain of calls (and static initializations) the
engine follows from the entry point to the operation, running SFGE's jar on
the entry point with trace logging of path expansion, and finding the first
call of the chain SFGE did not start, or the condition SFGE excluded a path
at; each kind of cause was then reproduced in a small workspace. Where SFGE
started every call of the chain, the difference was traced to the operation
itself.

| Cause | NPSP engine only | DLRS engine only |
| --- | --- | --- |
| SFGE bugs (table above) | 2232 | 53 |
| `sfge-bug-untyped-argument` | 682 | 18 |
| `sfge-bug-property-in-chain` | 633 | 1 |
| `sfge-bug-vf-attribute-end-of-line` | 487 | 0 |
| `sfge-bug-ternary-value` | 147 | 0 |
| `sfge-bug-unknown-receiver` | 97 | 29 |
| `sfge-bug-tested-boolean-becomes-null` | 87 | 0 |
| `sfge-bug-static-property-other-class` | 66 | 0 |
| `sfge-bug-unknown-query-string` | 11 | 4 |
| `sfge-bug-ternary-condition` | 9 | 0 |
| `sfge-bug-deserialized-collection-empty` | 6 | 0 |
| `sfge-bug-method-result-in-object-field` | 3 | 0 |
| `sfge-bug-this-value` | 2 | 0 |
| `sfge-bug-catch-after-try` | 1 | 0 |
| `sfge-bug-soql-where-parenthesis` | 1 | 0 |
| `sfge-bug-while-false-condition` with `sfge-bug-list-contains-unknown` | 0 | 1 |
| Engine approximations: "preceded by" and call stacks by source position and call site (see Other differences) | 3 | 0 |

A difference is counted under the first call of the engine's chain that
SFGE did not start, or under the SFGE bug that decided the condition SFGE
excluded the path at. Of the 94 NPSP differences counted before as values
the engine did not track (89), describe checks aer did not resolve (4) and
"preceded by" (1), 25 now match SFGE (String tests on known Strings, record
types, describe names, describe checks through `UTIL_Describe`'s caches,
cached static values in loops). The others were traced to SFGE bugs: 22
`sfge-bug-untyped-argument` (an exception created with arguments, a field of
a for-each loop variable, the catch variable), 17 `sfge-bug-property-in-chain`,
9 `sfge-bug-static-property-other-class`, 6 `sfge-bug-deserialized-collection-empty`,
5 `sfge-bug-ternary-condition`, 3 `sfge-bug-unknown-query-string`, 3
`sfge-bug-method-result-in-object-field` and 1 `sfge-bug-catch-after-try`;
3 remain engine approximations (lookups or calls on different branches of
one `if`, and the earlier "preceded by"). The DLRS one is
`sfge-bug-untyped-argument` (a property read through a variable).

The 8 NPSP SFGE-only violations: 3 `sfge-bug-property-in-loop-header`, 2
`sfge-bug-uninitialized-static-scope`, 1 `sfge-bug-null-check-in-conjunction`
and 2 `sfge-bug-dml-unresolved-records` (`STG_PanelOppNaming_CTRL` line 114
and `STG_PanelHealthCheck_CTRL` line 87). The example project's SFGE-only
violation is `sfge-bug-database-dml-user-mode` (`Database.insert(acct,
AccessLevel.USER_MODE)` in `SecureAccountService`).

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
- `fieldvalues`, `collections` and `methodvalues` hold the values the
  analysis tracks (fields, collection sizes, method results and query
  Strings); `testedboolean`, `argvalues` and `collections` also show
  `sfge-bug-tested-boolean-becomes-null`, `sfge-bug-untyped-argument` and
  `sfge-bug-foreach-runs-once`.
- `describechecks` holds the describe-check cases (conditions, negation,
  helpers, callers, object and field levels, a cached describe map), with
  the two SFGE bugs in matching; `customsettings` the custom settings found
  by use; `interfaces` calls on an interface or overridden method of an
  object whose class is known; `properties` also a read of a property whose
  setter has a body, which runs only the getter.
- `stringtests`, `unknownrecordtypes`, `describenames`, `recordfields`
  and `loopvalues` hold String tests on known Strings, DML on fields whose
  object the workspace does not declare, describe names and a describe
  result cached by `SObjectType`, record fields set in other methods and
  field binds, and static values kept across loops and empty-map lookups;
  `objectfields`, `deserialize`, `trycatch` and `exceptionargs` show
  `sfge-bug-method-result-in-object-field`, `sfge-bug-deserialized-collection-empty`,
  `sfge-bug-catch-after-try` and the exception and loop-variable forms of
  `sfge-bug-untyped-argument`; `loopvalues` also shows `sfge-bug-enum-contains`.
- `ternarycondition`, `soqlwhere`, `thisvalue`, `mapgetrecords`,
  `whileloops`, `listcontains`, `indexargs`, `propertychains` and
  `querystrings` show the SFGE bugs of the same names.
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
