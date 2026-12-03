# sfge parity checklist

Work to bring the sfge engine's results closer to Salesforce Graph Engine
(SFGE) 5.17.0 (code-analyzer-sfge-engine 0.26.0, code-analyzer-core commit
d8ede21; the rules are those of 0.25.0, as 0.26.0 changes only SFGE's
collection classes and dependency versions).

## 1. Identified gaps

- [x] Overloads: aer gives each overload of a class's method its own entity
      (`overloadOf`), and code occurrences and calls use it; rules.mg builds
      the call graph from call sites (`occursIn`, `invokes`) instead of `calls`
- [x] Constructors before instance entry methods (all instance entry points,
      as in SFGE, not only Visualforce controllers); field initializers and
      initializer blocks too
- [x] `Database.query`: literal parsed as SOQL; concatenation and chained
      calls of workspace methods unresolved and never sanitized; other
      arguments not reported
- [x] MissingNullCheckOnSoqlVariable across calls (parameters, null
      arguments, null checks at the call), null and query-result locals,
      null fields, field-path and LIMIT/OFFSET binds

## 2. Entry points where SFGE reports nothing

- [x] Calls SFGE does not follow: non-data SObject types (`__mdt`, ...) as
      `SObject` arguments; calls on objects from those constructors;
      three-part name arguments (found to be SFGE bugs; no longer
      reproduced, see section 8)
- [x] `this(...)`/`super(...)` constructor calls
- [x] Custom settings need no FLS checks; system read-only objects and
      `__mdt` need no READ checks
- [x] DLRS differences explained (README, Differences from SFGE)
- [x] Value-dependent path exclusion: aer contexts (`rootContext`,
      `callFrom`/`callOf`/`callTo`, `unreachableIn`, `endsInThrow`); rules
      follow only calls and report only operations that can run
- [x] Field values, collection sizes and method-returned strings: aer
      tracks static and instance fields (with `constructedContext` for
      instance entry points), objects created with `new`, record fields,
      collection sizes, method results, `Test.isRunningTest()`, String
      concatenation and `String.format`; `nullBind`/`knownBind` for
      MissingNullCheckOnSoqlVariable; samples `fieldvalues`, `collections`,
      `methodvalues`

## 3. Approximations in the README table

- [x] Describe checks per object and field, only in conditions, only before
      the operation: aer `DescribeCheck` facts (`checkContext`,
      `checkHoldsAt`, `checkMethod`, `checkObject`, `checkField`) from
      describe values the value analysis tracks; rules.mg carries checks
      into callees; fls.go matches kind, level, object and fields (sample
      `describechecks`). A check at a call counts in everything the call
      reaches from the entry point (not per path); describe results cached
      by `SObjectType` are not resolved
- [x] `Database` DML calls with more arguments than records plus one (SFGE
      bug; checked, see section 8)
- [ ] "Preceded by" ordering across methods: aer gives no control-flow order
      of occurrences, only line and column; needs a fact relating two
      occurrences of a code unit when the second can run after the first on
      one path. Lookups are now counted only when they can run in the
      contexts the calls run in (`ctx_schema`)
- [x] Fields written in other methods: a callee's field values reach the
      caller after the call
- [x] SObject fields set on records in other methods (`setsField`), and
      fields of queried records read through variables: aer tracks the
      field names of records (set, or selected by their query) across calls
      and writes them as `setsField`; `fieldBind` and `ParameterFieldBind`
      give binds of values read from fields of query records and of open
      parameters (samples `recordfields`, `nullcheck`, `properties`)
- [x] Field-access records, generic SObject; DML on for-each loop variables
      is checked (SFGE bug, see section 8)

## 4. ApexNullPointerException

- [x] Read SFGE's implementation (method call, arithmetic operand and
      `valueOf` on a value null on the path; short-circuit exception; fields
      excluded)
- [x] aer `nullDereference`/`nullOrigin`/`Operator` facts; rule in rules.mg
- [x] SFGE's tests transcribed (`upstream_npe`, 48 cases): same results
- [x] Path cut after a dereference not modelled; no dereference on the
      corpora, so no effect measured

## 5. aer capability check

- [x] `aer deduce <empty folder> --quiet --predicates`, compared with the
      predicates rules.mg reads; missing ones are named when rules run

## 6. Tests

- [x] aer-deduce-sfge tests for overload entities, arguments and parameters,
      literal queries, this/super calls, field-path binds, loop variables
- [x] Plugin samples for each fix, with SFGE's recorded results and the
      documented differences
- [x] SFGE's MissingNullCheckOnSoqlVariable tests transcribed
- [x] aer tests for the value analysis facts; `values` sample

## 8. SFGE bugs not reproduced

- [x] Classify each SFGE behavior the engine followed: kept the rule
      semantics, removed the bugs (README, SFGE bugs the engine does not
      reproduce)
- [x] Removed: `__mdt` and other non-`__c` objects as `SObject` arguments,
      untyped arguments (three-part names), unknown `Database.query` strings,
      USER_MODE ignored for unresolved queries and `Database` DML, `Database`
      DML calls with extra arguments, for-each loop variable records
- [x] `.bugs` files attribute the sample differences to these bugs
- [x] Decided by the user: records named by their type
      (`sfge-bug-field-records-name`), code after a counter-controlled loop
      reported (`sfge-bug-code-after-loop`), schema calls counted for each
      run of their method (kept)
- [x] Found while measuring: `sfge-bug-ternary-value`

## 9. Causes of the NPSP differences

- [x] Group the engine-only and SFGE-only violations by entry point and sink;
      compute the engine's call chain for each and find, in SFGE's trace
      log, the first call SFGE did not start
- [x] SFGE bugs found and documented with samples: `sfge-bug-vf-attribute-end-of-line`,
      `sfge-bug-property-in-chain`, `sfge-bug-static-property-other-class`,
      `sfge-bug-unknown-receiver`, `sfge-bug-property-in-loop-header`,
      `sfge-bug-uninitialized-static-scope`, `sfge-bug-null-check-in-conjunction`;
      `sfge-bug-untyped-argument` extended (catch variables, SObject fields
      of parameters, standard-library results, class literals, nested enums
      traced to `ApexEnumValueFactory`)
- [x] SFGE semantics the engine did not follow, fixed with samples: property
      accessors run when a property is read or assigned (`properties`),
      global properties and public properties of Visualforce controllers as
      entry points, static initializers of classes a path calls into
      (`statics`), `webService` methods as entry points (`types`), upsert
      checked as INSERT and UPDATE (`dml`), `RecordType` queries filtered by
      `SObjectType` checked as that object (`fls`)
- [x] Value tracking (fields, collection sizes, method results): built;
      NPSP engine-only 2372 -> 2305, DLRS 85 -> 68, Common unchanged
- [x] SFGE bugs found while tracking values: `sfge-bug-tested-boolean-becomes-null`
      (NPSP `ADV_Adapter`), `sfge-bug-foreach-runs-once`;
      `sfge-bug-untyped-argument` extended (catch variable in NPSP
      `STG_InstallScript`, property argument in DLRS `RollupService`)
- [x] 89 NPSP and 1 DLRS engine-only violations still excluded by SFGE at a
      condition on values the engine does not decide: 25 now match (aer
      decides String tests on known Strings, contains/containsKey on empty
      collections, describe names, record types of fields of objects outside
      the workspace, loop-head values, and keeps more contexts); the rest
      traced to SFGE bugs, new ones `sfge-bug-method-result-in-object-field`,
      `sfge-bug-deserialized-collection-empty`, `sfge-bug-catch-after-try`,
      `sfge-bug-enum-contains`, and new forms of `sfge-bug-untyped-argument`
      (samples `stringtests`, `unknownrecordtypes`, `describenames`,
      `loopvalues`, `objectfields`, `deserialize`, `trycatch`,
      `exceptionargs`); call-stack lookups now need the lookup to run under
      one of the calls (rules.mg `schema_runs_under`)
- [x] Describe checks matched by object, field and path: 8 of the 9 NPSP
      SFGE-only violations now common; the ninth is
      `sfge-bug-dml-unresolved-records`
- [x] Undetermined differences classified (investigation in the scratchpad
      `sfgeundet`): E1 (property reads run only the getter, writes only the
      setter; sample `properties`), E2 (custom settings found by use: aer
      `receiverName`, sample `customsettings`), E3 (calls on an object whose
      class is known run that class's method: aer value analysis, sample
      `interfaces`); new SFGE bugs `sfge-bug-ternary-condition`,
      `sfge-bug-soql-where-parenthesis`, `sfge-bug-this-value`,
      `sfge-bug-dml-unresolved-records`, `sfge-bug-while-false-condition`,
      `sfge-bug-list-contains-unknown`, `sfge-bug-describe-result-fields`,
      `sfge-bug-sobjecttype-chain-without-schema` with samples; additions to
      `sfge-bug-untyped-argument`, `sfge-bug-property-in-chain` and
      `sfge-bug-unknown-query-string` (samples `indexargs`, `propertychains`,
      `querystrings`)
- [x] Static initializations in the cause chains (the 8 differences without
      a call chain); `String.isBlank` of null decided (removes the one NPSP
      ApexNullPointerException difference)
- [x] 4 NPSP engine-only violations from describe checks aer does not
      resolve: aer tracks describe values in maps keyed by `SObjectType`;
      the 4 came from the 64-context limit on `UTIL_Describe` (now 256, with
      undecided field values left out of callee contexts) and now match
- [ ] "Preceded by" and call stacks across branches: 3 NPSP engine-only
      violations (see section 3)

## 7. Parity runs

- [x] sf-plugin-use-example
- [x] DLRS
- [x] Nonprofit Success Pack
