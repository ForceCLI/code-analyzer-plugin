# sfge engine

This engine takes the place of Salesforce Graph Engine (the `sfge` engine of
code-analyzer-sfge-engine 0.25.0). It evaluates the rules as one Mangle
(Datalog) program, `rules.mg`, with the `aer deduce` command of
[aer](https://aertest.com), and converts the derived facts to violations. aer
is a separate program; the engine only runs it.

## Requirements

An aer whose `aer deduce` gives the code occurrence facts (`occursIn`,
`inLoop`, `line`, `column`, `sourceFile`, `invokes`, `selectsField` and the
others listed in `aer deduce --help`). Configure the command with
`engines.sfge.aer_command`: a command name found on the path or an absolute
path (default `aer`). If the command cannot be run, rule description and runs
fail with a message naming it.

## How it runs

`aer deduce <workspace files and folders> --quiet --program - --query ...`
reads the program from standard input. The engine appends one
`sf_target_file(File)` fact for each targeted `.cls` and `.trigger` file; aer
reads the whole workspace, and violations are reported for entry points and
types declared in the targeted files. The output is parsed from aer's default
(mangle) format.

## Rules

| Rule | Compared with SFGE |
| --- | --- |
| UnimplementedType | Same result: abstract classes and interfaces that are not global and that no class extends or implements |
| DatabaseOperationsMustUseWithSharing | Same sharing policy and warning logic over the call graph. Paths are not distinguished: an operation in code that runs only on a branch SFGE finds infeasible is still reported |
| ApexFlsViolation | READ for inline SOQL, INSERT/UPDATE/UPSERT/DELETE/UNDELETE/MERGE for DML statements and Database methods. A describe check (`isAccessible`, `isCreateable`, ...) anywhere in the code an entry point reaches counts as sanitizing every operation it reaches, whatever object or field it checks. Fields written are those set by `new X(F = ...)` or `v.F = ...` in the same method. `Database.query` is reported as unresolved even when its argument is a literal. As in SFGE, `as user` sanitizes a DML statement and `AccessLevel.USER_MODE` sanitizes `Database.query` but not the `Database` DML methods, and `stripInaccessible` sanitizes only with the matching `AccessType` (READABLE, CREATABLE, UPDATABLE, UPSERTABLE) and never a delete, undelete or merge. SFGE counts a describe check only inside a condition; here any call counts. SFGE skips `Database` DML calls with more arguments than records plus one (such as `Database.insert(r, false, AccessLevel.USER_MODE)`); here they are checked |
| AvoidDatabaseOperationInLoop | Innermost loop around the operation or around a call that reaches it. A for loop's initializer counts as outside the loop |
| AvoidMultipleMassSchemaLookups | Loop, preceded-by and call-stack cases. "Preceded by" compares source positions within one method, not path order |
| MissingNullCheckOnSoqlVariable | Reports, at the variable's name as SFGE does, a bind variable that is a parameter of the method containing the query when no `!= null` check, `== null` early return, or `== null` else branch guards the query. SFGE tracks values across calls instead |
| ApexNullPointerException | Not provided: it needs the values variables hold along each path |

Overloaded methods share one entity in aer's facts, so a call to one
overload reaches the operations of all of them.

## Tests

`go test ./engines/sfge/...` replays aer output recorded in
`testdata/recorded`. `TestAer_upstream_workspaces_match_goldfiles` runs aer
on upstream's sample workspaces (copied from code-analyzer-core under
`testdata/upstream`, BSD-3-Clause) and compares with upstream's goldfiles; it
uses `SFGE_AER_COMMAND` or `aer` on the path and is skipped when that aer
lacks the occurrence facts. `SFGE_RECORD=1` reruns aer and rewrites the
recordings and `testdata/expected`.
