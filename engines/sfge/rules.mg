# Graph Engine rules evaluated by aer deduce.
#
# The program reads facts that aer deduce derives from the Apex code:
# belongsTo, overloadOf, type, modifier, extends, implements, implementsMethod,
# containsMember, controllerFor and controllerExtensionFor; the location of
# declarations (sourceFile, line, column, returnType, hasParameter); and the
# code occurrences SoqlQuery, DmlStatement, MethodCall, PropertyAccess and
# Loop with occursIn, invokes, accessesProperty, inLoop, argumentOf,
# receiverOf, subqueryOf, methodName, calledAs, receiverName, dmlOperation, accessMode,
# accessType, recordType, setsField, assignsLocal, passesLocal, fromObject,
# sObjectTypeFilter, selectsField and selectsAllFields; accessorBody of
# properties and instantiates of code; the SoqlBind
# entities of bind variables with boundIn, bindsVariable and nullChecked; and
# the value analysis: contexts (rootContext, constructedContext, contextOf,
# and ContextCall entities with callFrom, callOf and callTo), unreachableIn,
# endsInThrow, nullDereference, operator, nullBind, knownBind, fieldBind and
# the ParameterFieldBind entities with bindContext, bindOf and parameterName.
#
# The engine appends sf_target_file(File) for each targeted file.
#
# Premise order matters: the engine joins a rule's premises in the order
# written and keeps every partial match. After a premise that binds a
# method M, put a premise that looks up by M, such as occursIn(X, M), before
# one that lists every fact of a type, such as type(X, "MethodCall").  Each rule
# ends in an out_ predicate; out_location, out_attr and out_class give the
# engine what it needs to write the messages of the reported entities.

Decl sf_target_file(File).

# Classes declared in the workspace and their sharing policies.
user_class(C) :- isa(C, "ApexClass"), sourceFile(C, _).

explicit_sharing(C, "with") :- user_class(C), modifier(C, "with sharing").
explicit_sharing(C, "without") :- user_class(C), modifier(C, "without sharing").
explicit_sharing(C, "inherited") :- user_class(C), modifier(C, "inherited sharing").
has_explicit_sharing(C) :- explicit_sharing(C, _).
own_sharing(C, P) :- explicit_sharing(C, P).
own_sharing(C, "omitted") :- user_class(C), !has_explicit_sharing(C).

user_superclass(C, P) :- user_class(C), extends(C, P), user_class(P).
has_user_superclass(C) :- user_superclass(C, _).

# The class whose policy applies to C: C when it declares one, otherwise the
# nearest superclass that declares one, otherwise the topmost superclass.
applicable_class(C, C) :- has_explicit_sharing(C).
applicable_class(C, A) :- user_class(C), !has_explicit_sharing(C), user_superclass(C, P), applicable_class(P, A).
applicable_class(C, C) :- user_class(C), !has_explicit_sharing(C), !has_user_superclass(C).
applicable_sharing(C, P) :- applicable_class(C, A), own_sharing(A, P).

sets_sharing("with").
sets_sharing("without").
passes_sharing("inherited").
passes_sharing("omitted").
safe_sharing("with").
safe_sharing("inherited").

# Entry points, as SFGE's ApexPathSource types: global methods, methods
# with @AuraEnabled, @InvocableMethod, @NamespaceAccessible or @RemoteAction,
# public and global methods of Visualforce controllers, methods that return
# PageReference, and InboundEmailHandler.handleInboundEmail.  Methods of test
# classes and test methods are not entry points.
#
# Each overload of a class's method has an entity of its own, linked to the
# method's entity by overloadOf; code occurs in, and calls invoke, the
# overload's entity.  method_entity(M) holds for the entity of each
# declaration.
overloaded(M) :- overloadOf(_, M).
method_entity(M) :- isa(M, "ApexMethod"), !overloaded(M).
implements_method(M, I) :- implementsMethod(M, I), method_entity(M).
implements_method(D, I) :- overloadOf(D, M), implementsMethod(M, I).

test_scope(C) :- type(C, "TestClass").
test_scope(C) :- test_scope(O), containsMember(O, C).
entry_class(C) :- user_class(C), !test_scope(C).
entry_candidate(M) :- method_entity(M), belongsTo(M, C), entry_class(C), !type(M, "TestMethod").

page_reference("PageReference").
page_reference("pageReference").
page_reference("Pagereference").
page_reference("pagereference").
page_reference("PAGEREFERENCE").
page_reference("System.PageReference").

vf_controller(C) :- controllerFor(C, _).
vf_controller(C) :- controllerExtensionFor(C, _).
exposed_method(M) :- modifier(M, "public").
exposed_method(M) :- modifier(M, "global").
annotated_entry(M) :- type(M, "AuraEnabledMethod").
annotated_entry(M) :- type(M, "InvocableMethod").
annotated_entry(M) :- type(M, "RemoteActionMethod").
annotated_entry(M) :- modifier(M, "@NamespaceAccessible").

entry(M) :- entry_candidate(M), modifier(M, "global"), !modifier(M, "abstract").
# A webService method is global in Apex; SFGE's parser marks it global.
entry(M) :- entry_candidate(M), modifier(M, "webservice").
entry(M) :- entry_candidate(M), annotated_entry(M).
entry(M) :- entry_candidate(M), returnType(M, T), page_reference(T).
entry(M) :- entry_candidate(M), implements_method(M, "ApexMethod:Messaging.InboundEmailHandler.handleInboundEmail").
entry(M) :- entry_candidate(M), belongsTo(M, C), vf_controller(C), exposed_method(M), !type(M, "ApexConstructor").

# A property's getter and setter are methods for SFGE (__sfdc_name), so a
# global property whose accessor has a body, and a public or global one of a
# Visualforce controller, is an entry point, located at the property's name.
entry_property(P) :- accessorBody(P, _), belongsTo(P, C), entry_class(C).
entry(P) :- entry_property(P), modifier(P, "global").
entry(P) :- entry_property(P), belongsTo(P, C), vf_controller(C), exposed_method(P).

target_entry(E) :- entry(E), sourceFile(E, F), sf_target_file(F).

# Calls and the methods and constructors they run: the one a call resolves
# to, and, for a call on an object whose class the value analysis knows (an
# interface method, or a method a subclass overrides), the method of that
# class, as SFGE runs the method of the instance's class.
call_target(S, C) :- type(S, "MethodCall"), invokes(S, C).
call_target(S, C) :- callOf(K, S), type(S, "MethodCall"), callTo(K, X), contextOf(X, C).
site_callee(S, M, C) :- type(S, "MethodCall"), occursIn(S, M), call_target(S, C).
# Reading or writing a property whose accessor has a body runs the accessor,
# as SFGE runs it.
site_callee(S, M, C) :- type(S, "PropertyAccess"), occursIn(S, M), accessesProperty(S, C).
site_in_loop(S) :- inLoop(S, _).
op_in_loop(Op) :- inLoop(Op, _).

# As in SFGE, an entry point that is an instance method runs after one of
# its class's constructors: each path from the entry point starts with a
# path through a constructor the class declares.
instance_entry(E) :- target_entry(E), !modifier(E, "static"), !type(E, "ApexConstructor").
declared_constructor(C, K) :- type(K, "ApexConstructor"), method_entity(K), belongsTo(K, C), sourceFile(K, _).
entry_constructor(E, K) :- instance_entry(E), belongsTo(E, C), declared_constructor(C, K).
entry_root(E, E) :- target_entry(E).
entry_root(E, K) :- entry_constructor(E, K).

# Before the entry point, SFGE runs the initializers of its class's static
# fields and its initializer blocks, and for an instance entry point the
# initializers of the instance fields.  A property's accessors run only when
# it is read or written, so properties are left out.
field_initializer(C, F) :- isa(F, "ApexField"), !type(F, "ApexProperty"), belongsTo(F, C).
entry_root(E, F) :- target_entry(E), belongsTo(E, C), field_initializer(C, F), modifier(F, "static").
entry_root(E, F) :- instance_entry(E), belongsTo(E, C), field_initializer(C, F), !modifier(F, "static").
entry_root(E, C) :- target_entry(E), belongsTo(E, C).

# Contexts.  aer runs each method in a root context, in which its
# parameters hold values that are not known, and in a context for the known
# argument values a call passes it.  A call that cannot run in a context,
# because known values make the branch it is in impossible, has no
# ContextCall, and unreachableIn lists the queries, DML and calls that cannot
# run in it.  SFGE excludes the same paths.
ctx_call(X, S, X2) :- callFrom(K, X), callOf(K, S), callTo(K, X2).
entry_context(E, X) :- entry_root(E, R), R != E, rootContext(R, X).
entry_context(E, X) :- target_entry(E), !instance_entry(E), rootContext(E, X).
# An instance entry point runs on an object one of its class's constructors
# has just created, with the field values that constructor and the instance
# field initializers leave (constructedContext).  When every constructor
# throws, it never runs.
entry_context(E, X) :- instance_entry(E), constructedContext(E, X).

# As in SFGE, the paths of the entry point that end in a throw are not
# followed (in Apex the exception also undoes the transaction's DML).
thrown(E, X, Y) :- entry_context(E, X), contextOf(X, E), endsInThrow(Y, E).

# Contexts reached from each entry point, with the class whose sharing policy
# is in effect: the latest class on the call stack whose applicable policy is
# "with sharing" or "without sharing", or the entry point's class.
effective(E, X, C) :- entry_context(E, X), belongsTo(E, C).
effective(E, X2, C2) :- effective(E, X, _), ctx_call(X, S, X2), !thrown(E, X, S), contextOf(X2, M2), belongsTo(M2, C2),
    applicable_sharing(C2, P), sets_sharing(P).
effective(E, X2, Ce) :- effective(E, X, Ce), ctx_call(X, S, X2), !thrown(E, X, S), contextOf(X2, M2), belongsTo(M2, C2),
    applicable_sharing(C2, P), passes_sharing(P).
# When a path first uses a class, SFGE initializes the class's static scope
# (ApexPathExpander.initializeClassStaticScope): the initializers of its
# static fields and its initializer blocks run, under the sharing policy in
# effect where the class is first used.  The engine runs them when an entry
# point calls a method or constructor of the class or creates an instance of
# it.
static_root(C, F) :- field_initializer(C, F), modifier(F, "static").
static_root(C, C) :- type(C, "ApexClass").
uses_class(E, X, C) :- effective(E, X, _), ctx_call(X, S, X2), !thrown(E, X, S), contextOf(X2, M2), belongsTo(M2, C).
uses_class(E, X, C) :- effective(E, X, _), contextOf(X, M), instantiates(M, C).
effective(E, X2, Ce) :- effective(E, X, Ce), uses_class(E, X, C), static_root(C, R), rootContext(R, X2).
ctx_reach(E, X) :- effective(E, X, _).
reach(E, M) :- ctx_reach(E, X), contextOf(X, M).

# Database operations: SOQL queries, DML statements and calls of Database
# methods.
database_method("ApexMethod:System.Database.convertLead").
database_method("ApexMethod:System.Database.countQuery").
database_method("ApexMethod:System.Database.countQueryWithBinds").
database_method("ApexMethod:System.Database.delete").
database_method("ApexMethod:System.Database.deleteAsync").
database_method("ApexMethod:System.Database.deleteImmediate").
database_method("ApexMethod:System.Database.emptyRecycleBin").
database_method("ApexMethod:System.Database.executeBatch").
database_method("ApexMethod:System.Database.getAsyncDeleteResult").
database_method("ApexMethod:System.Database.getAsyncLocator").
database_method("ApexMethod:System.Database.getAsyncSaveResult").
database_method("ApexMethod:System.Database.getDeleted").
database_method("ApexMethod:System.Database.getQueryLocator").
database_method("ApexMethod:System.Database.getQueryLocatorWithBinds").
database_method("ApexMethod:System.Database.getUpdated").
database_method("ApexMethod:System.Database.insert").
database_method("ApexMethod:System.Database.insertAsync").
database_method("ApexMethod:System.Database.insertImmediate").
database_method("ApexMethod:System.Database.merge").
database_method("ApexMethod:System.Database.query").
database_method("ApexMethod:System.Database.queryWithBinds").
database_method("ApexMethod:System.Database.rollback").
database_method("ApexMethod:System.Database.setSavepoint").
database_method("ApexMethod:System.Database.undelete").
database_method("ApexMethod:System.Database.update").
database_method("ApexMethod:System.Database.updateAsync").
database_method("ApexMethod:System.Database.updateImmediate").
database_method("ApexMethod:System.Database.upsert").

top_query(Q) :- type(Q, "SoqlQuery"), occursIn(Q, _).
db_op(Op, M) :- top_query(Op), occursIn(Op, M).
db_op(Op, M) :- type(Op, "DmlStatement"), occursIn(Op, M).
db_op(Op, M) :- type(Op, "MethodCall"), occursIn(Op, M), invokes(Op, D), database_method(D).

# DatabaseOperationsMustUseWithSharing
live_in(E, X, Op) :- ctx_reach(E, X), contextOf(X, M), db_op(Op, M), !unreachableIn(X, Op), !thrown(E, X, Op).
live_op(E, Op) :- live_in(E, _, Op).
op_reach(E, Op, Ck, Ce) :- effective(E, X, Ce), contextOf(X, M), db_op(Op, M), !unreachableIn(X, Op), !thrown(E, X, Op), belongsTo(M, Ck).
class_pair(Ck, Ce) :- op_reach(_, _, Ck, Ce).

# The class with the operation implicitly inherits a policy from its
# superclass.
warn_current_parent(Ck, Ce, A) :- class_pair(Ck, Ce), own_sharing(Ck, "omitted"), applicable_class(Ck, A), own_sharing(A, "with").
warn_current_parent(Ck, Ce, A) :- class_pair(Ck, Ce), own_sharing(Ck, "omitted"), applicable_class(Ck, A), own_sharing(A, "inherited"),
    own_sharing(Ce, P), safe_sharing(P).
warn_current_parent(Ck, Ce, A) :- class_pair(Ck, Ce), own_sharing(Ck, "omitted"), applicable_class(Ck, A), own_sharing(A, "inherited"),
    own_sharing(Ce, "omitted"), applicable_sharing(Ce, P), safe_sharing(P).
has_warn_current_parent(Ck, Ce) :- warn_current_parent(Ck, Ce, _).

# The calling class implicitly inherits a policy from its superclass.
warn_calling_parent(Ck, Ce, A) :- class_pair(Ck, Ce), own_sharing(Ck, "inherited"), own_sharing(Ce, "omitted"),
    applicable_class(Ce, A), own_sharing(A, P), safe_sharing(P).
has_warn_calling_parent(Ck, Ce) :- warn_calling_parent(Ck, Ce, _).

# The class with the operation implicitly inherits the calling class's
# policy.
warn_calling(Ck, Ce, Ce) :- class_pair(Ck, Ce), own_sharing(Ck, "omitted"), applicable_sharing(Ck, "omitted"),
    own_sharing(Ce, P), safe_sharing(P).
warn_calling(Ck, Ce, Ce) :- class_pair(Ck, Ce), own_sharing(Ck, "omitted"), applicable_sharing(Ck, "omitted"),
    own_sharing(Ce, "omitted"), applicable_sharing(Ce, P), safe_sharing(P).

sharing_warning(Ck, Ce, "parent", A) :- warn_current_parent(Ck, Ce, A).
sharing_warning(Ck, Ce, "parent", A) :- warn_calling_parent(Ck, Ce, A), !has_warn_current_parent(Ck, Ce).
sharing_warning(Ck, Ce, "calling", A) :- warn_calling(Ck, Ce, A), !has_warn_current_parent(Ck, Ce), !has_warn_calling_parent(Ck, Ce).
sharing_warned(Ck, Ce) :- sharing_warning(Ck, Ce, _, _).

out_sharing(E, Op, "violation", "", "") :- op_reach(E, Op, _, Ce), applicable_sharing(Ce, "without").
out_sharing(E, Op, "violation", "", "") :- op_reach(E, Op, Ck, Ce), applicable_sharing(Ce, "omitted"), !sharing_warned(Ck, Ce).
out_sharing(E, Op, "warning", Kind, A) :- op_reach(E, Op, Ck, Ce), applicable_sharing(Ce, P), P != "without", sharing_warning(Ck, Ce, Kind, A).

# The innermost loop around each invocation of a method on a path from an
# entry point; "" when there is none.
loop_context(E, X, "") :- entry_context(E, X).
loop_context(E, X2, L) :- loop_context(E, X, _), ctx_call(X, S, X2), !thrown(E, X, S), inLoop(S, L).
loop_context(E, X2, L) :- loop_context(E, X, L), ctx_call(X, S, X2), !thrown(E, X, S), !site_in_loop(S).

# AvoidDatabaseOperationInLoop
out_db_loop(E, Op, L) :- loop_context(E, X, _), contextOf(X, M), db_op(Op, M), inLoop(Op, L), !unreachableIn(X, Op), !thrown(E, X, Op).
out_db_loop(E, Op, L) :- loop_context(E, X, L), L != "", contextOf(X, M), db_op(Op, M), !op_in_loop(Op), !unreachableIn(X, Op),
    !thrown(E, X, Op).

# AvoidMultipleMassSchemaLookups
schema_method("ApexMethod:System.Schema.getGlobalDescribe").
schema_method("ApexMethod:System.Schema.describeSObjects").
schema_call(X, M) :- type(X, "MethodCall"), occursIn(X, M), invokes(X, D), schema_method(D).

out_schema_loop(E, Y, L) :- loop_context(E, X, _), contextOf(X, M), schema_call(Y, M), inLoop(Y, L), !unreachableIn(X, Y), !thrown(E, X, Y).
out_schema_loop(E, Y, L) :- loop_context(E, X, L), L != "", contextOf(X, M), schema_call(Y, M), !op_in_loop(Y), !unreachableIn(X, Y),
    !thrown(E, X, Y).

reaches_schema(M, X) :- schema_call(X, M).
reaches_schema(M, X) :- site_callee(_, M, C), reaches_schema(C, X).
# The schema calls that can run in a context or in the contexts its calls
# run in.
ctx_schema(X, Y) :- schema_call(Y, M), contextOf(X, M), !unreachableIn(X, Y).
ctx_schema(X, Y) :- ctx_call(X, _, X2), ctx_schema(X2, Y).

# A point that can run in context X, at a line and column, that leads to the
# schema call Y: the call itself or a call of a method that reaches it.  Y
# runs before the sink when its point comes first in the same context.
live_event(E, X, L, Col, Y) :- ctx_reach(E, X), contextOf(X, M), schema_call(Y, M), !unreachableIn(X, Y), !thrown(E, X, Y), line(Y, L), column(Y, Col).
live_event(E, X, L, Col, Y) :- ctx_reach(E, X), ctx_call(X, S, X2), !thrown(E, X, S), ctx_schema(X2, Y), line(S, L), column(S, Col).
out_schema_preceded(E, Sink, Y) :- live_event(E, X, L1, _, Y), live_event(E, X, L2, _, Sink), L1 < L2, Y != Sink.
out_schema_preceded(E, Sink, Y) :- live_event(E, X, L, C1, Y), live_event(E, X, L, C2, Sink), C1 < C2, Y != Sink.

# A method that reaches the sink is called from two places on paths from the
# entry point.  As in SFGE, which counts a repeated call only when the sink
# ran while the method was on the call stack, the sink must be able to run
# in a context of one of the calls (ctx_schema), though not of every one.
schema_call_site(E, Sink, C, S) :- ctx_reach(E, X), ctx_call(X, S, X2), !thrown(E, X, S), contextOf(X2, C), reaches_schema(C, Sink).
schema_runs_under(E, Sink, C) :- ctx_reach(E, X), ctx_call(X, S, X2), !thrown(E, X, S), contextOf(X2, C), ctx_schema(X2, Sink).
out_schema_call_stack(E, Sink, C, S) :- schema_call_site(E, Sink, C, S), schema_call_site(E, Sink, C, S2), S != S2, schema_runs_under(E, Sink, C).

# SFGE counts each time a call runs on a path, so a call in a method that
# runs twice on paths from the entry point, because two calls invoke it or
# because the method calling it runs twice, counts twice.
schema_reaching(M) :- reaches_schema(M, _).
called_from(E, M, S) :- schema_reaching(M), contextOf(X2, M), ctx_call(X, S, X2), ctx_reach(E, X).
runs_twice(E, M) :- called_from(E, M, S1), called_from(E, M, S2), S1 != S2.
runs_twice(E, M) :- runs_twice(E, N), site_callee(_, N, M), schema_reaching(M).
out_schema_call_repeat(E, Sink, C, S) :- schema_call_site(E, Sink, C, S), occursIn(S, N), runs_twice(E, N), schema_runs_under(E, Sink, C).

# ApexFlsViolation.  As in SFGE, a describe check (isAccessible,
# isCreateable, ...) sanitizes an operation when a condition on the path
# before the operation found it true.  aer gives, for each context, the
# DescribeCheck entities that hold where an occurrence runs, on every path of
# the context to it (checkHoldsAt the occurrence), or where the code ends
# (checkHoldsAt the code), with checkMethod, checkObject and, for a field,
# checkField.  A check that holds at a call holds in the code the call runs,
# on the paths from the entry point through the call.  The engine matches the
# checks with the object, the fields and the kind of each operation
# (fls.go).
check_at(X, Y, C) :- checkHoldsAt(C, Y), checkContext(C, X).
guard_in(E, X2, C) :- check_at(X, S, C), ctx_call(X, S, X2), ctx_reach(E, X), !thrown(E, X, S).
guard_in(E, X2, C) :- guard_in(E, X, C), ctx_call(X, S, X2), !thrown(E, X, S).

# stripInaccessible with its AccessType, which must match the operation as
# in SFGE: READABLE for reads, CREATABLE for inserts, UPDATABLE for updates
# and UPSERTABLE for upserts.  It sanitizes no delete, undelete or merge.
strip_call(S, T) :- type(S, "MethodCall"), methodName(S, "stripInaccessible"), accessType(S, T).
# A value that stripInaccessible returns or that is read from what it
# returns, such as Security.stripInaccessible(...).getRecords().
strip_value(S, T) :- strip_call(S, T).
strip_value(Y, T) :- receiverOf(X, Y), strip_value(X, T).
local_from_strip(M, V, T) :- strip_value(X, T), occursIn(X, M), assignsLocal(X, V).

# A query whose results are passed to stripInaccessible with READABLE.
strip_of(Q, S) :- read_query(Q), argumentOf(Q, S), strip_call(S, "READABLE").
strip_of(Q, S) :- read_query(Q), assignsLocal(Q, V), occursIn(Q, M), occursIn(S, M), passesLocal(S, V), strip_call(S, "READABLE").
has_strip(Q) :- strip_of(Q, _).

out_fls_read(E, Q) :- live_op(E, Q), read_query(Q), !has_strip(Q).
out_fls_strip(E, Q, S) :- live_op(E, Q), read_query(Q), strip_of(Q, S).

dml_kind(Op, K) :- type(Op, "DmlStatement"), dmlOperation(Op, K).
dml_kind(Op, "insert") :- invokes(Op, "ApexMethod:System.Database.insert").
dml_kind(Op, "update") :- invokes(Op, "ApexMethod:System.Database.update").
dml_kind(Op, "upsert") :- invokes(Op, "ApexMethod:System.Database.upsert").
dml_kind(Op, "delete") :- invokes(Op, "ApexMethod:System.Database.delete").
dml_kind(Op, "undelete") :- invokes(Op, "ApexMethod:System.Database.undelete").
dml_kind(Op, "merge") :- invokes(Op, "ApexMethod:System.Database.merge").

strip_type_for("insert", "CREATABLE").
strip_type_for("update", "UPDATABLE").
strip_type_for("upsert", "UPSERTABLE").

# "as user" on a DML statement, and AccessLevel.USER_MODE on a Database DML
# call, make the operation run with the user's permissions, so it needs no
# checks.  (SFGE reads the access level only for Database.query; see
# README.md, SFGE bugs the engine does not reproduce.)
user_mode(Op) :- dml_kind(Op, _), accessMode(Op, "user").
dml_stripped(Op) :- dml_kind(Op, K), strip_type_for(K, T), argumentOf(X, Op), strip_value(X, T).
dml_stripped(Op) :- dml_kind(Op, K), strip_type_for(K, T), passesLocal(Op, V), occursIn(Op, M), local_from_strip(M, V, T).
out_fls_dml(E, Op, K) :- live_op(E, Op), dml_kind(Op, K), !user_mode(Op), !dml_stripped(Op).

# The contexts in which a reported read or DML runs for an entry point, and
# the checks that hold there.  The operation is sanitized when the checks
# of every context cover it.
fls_context(E, Op, X) :- out_fls_read(E, Op), live_in(E, X, Op).
fls_context(E, Op, X) :- out_fls_dml(E, Op, _), live_in(E, X, Op).
out_fls_context(E, Op, X) :- fls_context(E, Op, X).
out_fls_check(E, Op, X, C) :- fls_context(E, Op, X), check_at(X, Op, C).
out_fls_check(E, Op, X, C) :- fls_context(E, Op, X), guard_in(E, X, C).

# Database.query.  A string literal, or a local variable the code assigns
# only that literal, is parsed and checked as an inline query is (aer gives
# the call the facts of the query).  Any other query argument is one the
# engine cannot resolve: as SFGE does for a query it cannot resolve, it
# reports the call whatever describe checks the code has, unless
# AccessLevel.USER_MODE runs it with the user's permissions.
dbquery(Op) :- invokes(Op, "ApexMethod:System.Database.query").
literal_query(Op) :- dbquery(Op), fromObject(Op, _).
read_query(Q) :- top_query(Q).
read_query(Op) :- literal_query(Op).
query_user_mode(Op) :- accessMode(Op, "user").
unresolved_query(Op) :- dbquery(Op), !literal_query(Op), !query_user_mode(Op).

out_fls_dbquery(E, Op) :- live_op(E, Op), unresolved_query(Op).

# MissingNullCheckOnSoqlVariable.  SFGE reports a bind variable whose value
# on a path from the entry point is null or one it does not know, unless a
# null check on the path guards it.  open_value(E, M, V) holds for a variable
# V of method M that can hold such a value: a parameter of the entry point,
# or of a constructor run before it; a parameter of a method called on a
# path with null, or with a variable that can hold such a value and that no
# null check guards at the call; a local variable assigned the result of a
# query, or of a call of a method that is not declared in the workspace; and
# a variable the method only declares without a value or assigns null.  A
# field of the method's class initialized to null, bound by its name or as
# this.name where no local variable or parameter has the name, is null.  A
# bind of a field path such as acc.Name binds such a value when its variable
# does.  The violation is at the variable, as SFGE reports it.
open_value(E, R, V) :- entry_root(E, R), hasParameter(R, V).
open_value(E, M, V) :- open_argument(E, S, I), call_target(S, M), parameterOf(P, M), position(P, I), parameterName(P, V).
open_argument(E, S, I) :- ctx_reach(E, X), ctx_call(X, S, _), argumentOf(A, S), type(A, "Argument"), expressionKind(A, "Null"), position(A, I).
open_argument(E, S, I) :- open_value(E, M, V), contextOf(X, M), ctx_call(X, S, _), ctx_reach(E, X), argumentOf(A, S), type(A, "Argument"), variableName(A, V), !nullChecked(A, V),
    position(A, I).
declared(C) :- sourceFile(C, _).
open_value(E, M, V) :- reach(E, M), occursIn(S, M), type(S, "MethodCall"), assignsLocal(S, V), invokes(S, C), !declared(C).
open_value(E, M, V) :- reach(E, M), assignsNull(M, V).
open_value(E, M, V) :- reach(E, M), occursIn(Q, M), type(Q, "SoqlQuery"), assignsLocal(Q, V).
null_field(C, N) :- isa(F, "ApexField"), belongsTo(F, C), assignsNull(F, N).
local_name(M, N) :- hasParameter(M, N).
local_name(M, N) :- declaresLocal(M, N).
local_name(D, N) :- overloadOf(D, M), declaresLocal(M, N).
null_field_bind(B) :- type(B, "SoqlBind"), bindsRoot(B, R), occursIn(B, M), belongsTo(M, C), null_field(C, R), !local_name(M, R).
this_bind(B) :- bindsVariable(B, V), :string:matches(V, "(?i)^this\\.").
null_field_bind(B) :- this_bind(B), bindsRoot(B, R), occursIn(B, M), belongsTo(M, C), null_field(C, R).
query_bind(Q, B) :- boundIn(B, Q), top_query(Q).
query_bind(Q, B) :- boundIn(B, S), subqueryOf(S, Q).
# A bind whose value the value analysis knows to be a String or number
# wherever the query runs (knownBind, such as X.class.getName()) is not open.
unknown_bind(E, B) :- live_in(E, X, Q), query_bind(Q, B), !knownBind(X, B).
out_null_check(E, B, V) :- live_op(E, Q), query_bind(Q, B), occursIn(B, M), bindsRoot(B, R), open_value(E, M, R), !this_bind(B), bindsVariable(B, V),
    !nullChecked(B, V), unknown_bind(E, B).
out_null_check(E, B, V) :- live_op(E, Q), query_bind(Q, B), null_field_bind(B), bindsVariable(B, V), !nullChecked(B, V).
# A bind whose value the value analysis finds can be null where the query
# runs: a field of a record created with that field set to null, or a value
# in the then branch of a check that it is null.
out_null_check(E, B, V) :- live_in(E, X, Q), query_bind(Q, B), nullBind(X, B), bindsVariable(B, V), !nullChecked(B, V).
# A bind whose value the value analysis finds was read from a field of a
# record a query returned (n after Account x = [SELECT ...]; String n =
# x.Name;), or from a field of a parameter whose value is open (n after
# String n = acc.Name;): SFGE does not know the value either.
out_null_check(E, B, V) :- live_in(E, X, Q), query_bind(Q, B), fieldBind(X, B), bindsVariable(B, V), !nullChecked(B, V).
out_null_check(E, B, V) :- live_in(E, X, Q), query_bind(Q, B), bindOf(P, B), bindContext(P, X), parameterName(P, N), contextOf(X, M),
    open_value(E, M, N), bindsVariable(B, V), !nullChecked(B, V).

# ApexNullPointerException: a call on a local variable or parameter, an
# arithmetic operand, or an Integer.valueOf-style argument whose value is
# null on a path from the entry point (aer's nullDereference, computed in the
# context the path runs the code in).
out_npe(E, Y) :- ctx_reach(E, X), nullDereference(X, Y).

# UnimplementedType
extended_type(T) :- extends(_, T).
extended_type(T) :- implements(_, T).
target_type(T) :- sourceFile(T, F), sf_target_file(F).
out_unimplemented(T, "interface") :- target_type(T), type(T, "ApexInterface"), !modifier(T, "global"), !extended_type(T).
out_unimplemented(T, "abstract class") :- target_type(T), user_class(T), modifier(T, "abstract"), !modifier(T, "global"), !extended_type(T).

# What the engine needs to write messages: the location of every entity in a
# result, its attributes, and the class its code belongs to.
reported(X) :- out_unimplemented(X, _).
reported(E) :- out_sharing(E, _, _, _, _).
reported(X) :- out_sharing(_, X, _, _, _).
reported(E) :- out_db_loop(E, _, _).
reported(X) :- out_db_loop(_, X, _).
reported(X) :- out_db_loop(_, _, X).
reported(E) :- out_schema_loop(E, _, _).
reported(X) :- out_schema_loop(_, X, _).
reported(X) :- out_schema_loop(_, _, X).
reported(E) :- out_schema_preceded(E, _, _).
reported(X) :- out_schema_preceded(_, X, _).
reported(X) :- out_schema_preceded(_, _, X).
reported(E) :- out_schema_call_stack(E, _, _, _).
reported(X) :- out_schema_call_stack(_, X, _, _).
reported(X) :- out_schema_call_stack(_, _, _, X).
reported(E) :- out_schema_call_repeat(E, _, _, _).
reported(X) :- out_schema_call_repeat(_, X, _, _).
reported(X) :- out_schema_call_repeat(_, _, _, X).
reported(E) :- out_fls_read(E, _).
reported(X) :- out_fls_read(_, X).
reported(E) :- out_fls_strip(E, _, _).
reported(X) :- out_fls_strip(_, X, _).
reported(X) :- out_fls_strip(_, _, X).
reported(E) :- out_fls_dml(E, _, _).
reported(X) :- out_fls_dml(_, X, _).
reported(C) :- out_fls_check(_, _, _, C).
reported(E) :- out_fls_dbquery(E, _).
reported(X) :- out_fls_dbquery(_, X).
reported(E) :- out_null_check(E, _, _).
reported(X) :- out_null_check(_, X, _).
reported(E) :- out_npe(E, _).
reported(X) :- out_npe(_, X).
reported(S) :- reported(Q), subqueryOf(S, Q).

out_location(X, F, L, C) :- reported(X), sourceFile(X, F), line(X, L), column(X, C).
out_class(X, C) :- reported(X), occursIn(X, M), belongsTo(M, C).
out_class(X, C) :- reported(X), occursIn(X, C), user_class(C).
out_attr(X, "type", V) :- reported(X), type(X, V).
out_attr(X, "fromObject", V) :- reported(X), fromObject(X, V).
out_attr(X, "selectsField", V) :- reported(X), selectsField(X, V).
out_attr(X, "selectsAllFields", V) :- reported(X), selectsAllFields(X, V).
out_attr(X, "sObjectTypeFilter", V) :- reported(X), sObjectTypeFilter(X, V).
out_attr(X, "accessMode", V) :- reported(X), accessMode(X, V).
out_attr(X, "subqueryOf", V) :- reported(X), subqueryOf(X, V).
out_attr(X, "recordType", V) :- reported(X), recordType(X, V).
out_attr(X, "setsField", V) :- reported(X), setsField(X, V).
out_attr(X, "calledAs", V) :- reported(X), calledAs(X, V).
out_attr(X, "operator", V) :- reported(X), operator(X, V).
out_attr(X, "checkMethod", V) :- reported(X), checkMethod(X, V).
out_attr(X, "checkObject", V) :- reported(X), checkObject(X, V).
out_attr(X, "checkField", V) :- reported(X), checkField(X, V).

# The custom settings, which SFGE requires no CRUD or FLS check for: those
# the metadata declares, and, as SFGE also finds them in the code
# (AbstractMetadataInfoImpl.findCustomSettings), each name ending in __c on
# which the code calls getInstance or getValues with at most one argument, or
# getOrgDefaults or getAll with none (X__c.getInstance()).
out_custom_setting(N) :- type(X, "CustomSetting"), apiName(X, N).
call_has_argument(S, I) :- argumentOf(A, S), type(A, "Argument"), position(A, I).
out_custom_setting(N) :- receiverName(S, N), :string:matches(N, "(?i)__c$"), methodName(S, M), :string:matches(M, "(?i)^(getinstance|getvalues)$"),
    !call_has_argument(S, 1).
out_custom_setting(N) :- receiverName(S, N), :string:matches(N, "(?i)__c$"), methodName(S, M), :string:matches(M, "(?i)^(getorgdefaults|getall)$"),
    !call_has_argument(S, 0).
