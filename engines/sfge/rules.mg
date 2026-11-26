# Graph Engine rules evaluated by aer deduce.
#
# The program reads facts that aer deduce derives from the Apex code: calls,
# belongsTo, type, modifier, extends, implements, implementsMethod,
# containsMember, controllerFor and controllerExtensionFor; the location of
# declarations (sourceFile, line, column, returnType, hasParameter); and the
# code occurrences SoqlQuery, DmlStatement, MethodCall and Loop with occursIn,
# invokes, inLoop, argumentOf, receiverOf, subqueryOf, methodName, calledAs,
# dmlOperation, accessMode, accessType, recordType, setsField, assignsLocal,
# passesLocal, fromObject, selectsField and selectsAllFields; and the SoqlBind
# entities of bind variables with boundIn, bindsVariable and nullChecked.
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
test_scope(C) :- type(C, "TestClass").
test_scope(C) :- test_scope(O), containsMember(O, C).
entry_class(C) :- user_class(C), !test_scope(C).
entry_candidate(M) :- isa(M, "ApexMethod"), belongsTo(M, C), entry_class(C), !type(M, "TestMethod").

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
entry(M) :- entry_candidate(M), annotated_entry(M).
entry(M) :- entry_candidate(M), returnType(M, T), page_reference(T).
entry(M) :- entry_candidate(M), implementsMethod(M, "ApexMethod:Messaging.InboundEmailHandler.handleInboundEmail").
entry(M) :- entry_candidate(M), belongsTo(M, C), vf_controller(C), exposed_method(M), !type(M, "ApexConstructor").

target_entry(E) :- entry(E), sourceFile(E, F), sf_target_file(F).

# Methods reached from each entry point, with the class whose sharing policy
# is in effect: the latest class on the call stack whose applicable policy is
# "with sharing" or "without sharing", or the entry point's class.
effective(E, E, C) :- target_entry(E), belongsTo(E, C).
effective(E, M2, C2) :- effective(E, M1, _), calls(M1, M2), belongsTo(M2, C2), applicable_sharing(C2, P), sets_sharing(P).
effective(E, M2, Ce) :- effective(E, M1, Ce), calls(M1, M2), belongsTo(M2, C2), applicable_sharing(C2, P), passes_sharing(P).
reach(E, M) :- effective(E, M, _).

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
op_reach(E, Op, Ck, Ce) :- effective(E, M, Ce), db_op(Op, M), belongsTo(M, Ck).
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

# Calls and the methods and constructors they invoke.
site_callee(S, M, C) :- type(S, "MethodCall"), occursIn(S, M), invokes(S, C).
site_in_loop(S) :- inLoop(S, _).
op_in_loop(Op) :- inLoop(Op, _).

# The innermost loop around each invocation of a method on a path from an
# entry point; "" when there is none.
loop_context(E, E, "") :- target_entry(E).
loop_context(E, C, L) :- loop_context(E, M, _), site_callee(S, M, C), inLoop(S, L).
loop_context(E, C, L) :- loop_context(E, M, L), site_callee(S, M, C), !site_in_loop(S).

# AvoidDatabaseOperationInLoop
out_db_loop(E, Op, L) :- loop_context(E, M, _), db_op(Op, M), inLoop(Op, L).
out_db_loop(E, Op, L) :- loop_context(E, M, L), L != "", db_op(Op, M), !op_in_loop(Op).

# AvoidMultipleMassSchemaLookups
schema_method("ApexMethod:System.Schema.getGlobalDescribe").
schema_method("ApexMethod:System.Schema.describeSObjects").
schema_call(X, M) :- type(X, "MethodCall"), occursIn(X, M), invokes(X, D), schema_method(D).

out_schema_loop(E, X, L) :- loop_context(E, M, _), schema_call(X, M), inLoop(X, L).
out_schema_loop(E, X, L) :- loop_context(E, M, L), L != "", schema_call(X, M), !op_in_loop(X).

reaches_schema(M, X) :- schema_call(X, M).
reaches_schema(M, X) :- site_callee(_, M, C), reaches_schema(C, X).

# A point in method M, at a line and column, that leads to the schema call X:
# the call itself or a call of a method that reaches it.
schema_event(M, L, Col, X) :- schema_call(X, M), line(X, L), column(X, Col).
schema_event(M, L, Col, X) :- site_callee(S, M, C), line(S, L), column(S, Col), reaches_schema(C, X).

# X runs before the sink in the same method or in a method called earlier.
out_schema_preceded(E, Sink, X) :- reach(E, M), schema_event(M, L1, _, X), schema_event(M, L2, _, Sink), L1 < L2, X != Sink.
out_schema_preceded(E, Sink, X) :- reach(E, M), schema_event(M, L, C1, X), schema_event(M, L, C2, Sink), C1 < C2, X != Sink.

# A method that reaches the sink is called from two places on paths from the
# entry point.
schema_call_site(E, Sink, C, S) :- reach(E, M), site_callee(S, M, C), reaches_schema(C, Sink).
out_schema_call_stack(E, Sink, C, S) :- schema_call_site(E, Sink, C, S), schema_call_site(E, Sink, C, S2), S != S2.

# ApexFlsViolation.  A describe check anywhere on the paths from the entry
# point counts as sanitizing the operations the entry point reaches.
check_name("isAccessible", "isaccessible").
check_name("isaccessible", "isaccessible").
check_name("isCreateable", "iscreateable").
check_name("iscreateable", "iscreateable").
check_name("isUpdateable", "isupdateable").
check_name("isupdateable", "isupdateable").
check_name("isDeletable", "isdeletable").
check_name("isdeletable", "isdeletable").
check_name("isUndeletable", "isundeletable").
check_name("isundeletable", "isundeletable").
check_name("isMergeable", "ismergeable").
check_name("ismergeable", "ismergeable").
entry_has_check(E, Check) :- reach(E, M), occursIn(S, M), methodName(S, Name), check_name(Name, Check).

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
strip_of(Q, S) :- top_query(Q), argumentOf(Q, S), strip_call(S, "READABLE").
strip_of(Q, S) :- top_query(Q), assignsLocal(Q, V), occursIn(Q, M), occursIn(S, M), passesLocal(S, V), strip_call(S, "READABLE").
has_strip(Q) :- strip_of(Q, _).

out_fls_read(E, Q) :- reach(E, M), occursIn(Q, M), top_query(Q), !has_strip(Q), !entry_has_check(E, "isaccessible").
out_fls_strip(E, Q, S) :- reach(E, M), occursIn(Q, M), top_query(Q), strip_of(Q, S).

dml_kind(Op, K) :- type(Op, "DmlStatement"), dmlOperation(Op, K).
dml_kind(Op, "insert") :- invokes(Op, "ApexMethod:System.Database.insert").
dml_kind(Op, "update") :- invokes(Op, "ApexMethod:System.Database.update").
dml_kind(Op, "upsert") :- invokes(Op, "ApexMethod:System.Database.upsert").
dml_kind(Op, "delete") :- invokes(Op, "ApexMethod:System.Database.delete").
dml_kind(Op, "undelete") :- invokes(Op, "ApexMethod:System.Database.undelete").
dml_kind(Op, "merge") :- invokes(Op, "ApexMethod:System.Database.merge").

check_for("insert", "iscreateable").
check_for("update", "isupdateable").
check_for("upsert", "iscreateable").
check_for("upsert", "isupdateable").
check_for("delete", "isdeletable").
check_for("undelete", "isundeletable").
check_for("merge", "ismergeable").

strip_type_for("insert", "CREATABLE").
strip_type_for("update", "UPDATABLE").
strip_type_for("upsert", "UPSERTABLE").

# As in SFGE, "as user" makes a DML statement safe, and AccessLevel.USER_MODE
# makes Database.query safe; SFGE does not read the access level of the
# Database DML methods, so Database.insert(record, AccessLevel.USER_MODE)
# still needs checks.
user_mode(Op) :- type(Op, "DmlStatement"), accessMode(Op, "user").
query_user_mode(Op) :- accessMode(Op, "user").
dml_stripped(Op) :- dml_kind(Op, K), strip_type_for(K, T), argumentOf(X, Op), strip_value(X, T).
dml_stripped(Op) :- dml_kind(Op, K), strip_type_for(K, T), passesLocal(Op, V), occursIn(Op, M), local_from_strip(M, V, T).
dml_unchecked(E, Op) :- reach(E, M), occursIn(Op, M), dml_kind(Op, K), check_for(K, Check), !entry_has_check(E, Check).

out_fls_dml(E, Op, K) :- dml_unchecked(E, Op), dml_kind(Op, K), !user_mode(Op), !dml_stripped(Op).
out_fls_dbquery(E, Op) :- reach(E, M), occursIn(Op, M), invokes(Op, "ApexMethod:System.Database.query"), !query_user_mode(Op),
    !entry_has_check(E, "isaccessible").

# MissingNullCheckOnSoqlVariable: a bind variable that is a parameter of the
# method with the query and that no null check guards.  The violation is at
# the variable, as SFGE reports it.
out_null_check(E, B, V) :- reach(E, M), occursIn(B, M), type(B, "SoqlBind"), bindsVariable(B, V), !nullChecked(B, V), hasParameter(M, V).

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
reported(E) :- out_fls_read(E, _).
reported(X) :- out_fls_read(_, X).
reported(E) :- out_fls_strip(E, _, _).
reported(X) :- out_fls_strip(_, X, _).
reported(X) :- out_fls_strip(_, _, X).
reported(E) :- out_fls_dml(E, _, _).
reported(X) :- out_fls_dml(_, X, _).
reported(E) :- out_fls_dbquery(E, _).
reported(X) :- out_fls_dbquery(_, X).
reported(E) :- out_null_check(E, _, _).
reported(X) :- out_null_check(_, X, _).
reported(S) :- reported(Q), subqueryOf(S, Q).

out_location(X, F, L, C) :- reported(X), sourceFile(X, F), line(X, L), column(X, C).
out_class(X, C) :- reported(X), occursIn(X, M), belongsTo(M, C).
out_class(X, C) :- reported(X), occursIn(X, C), user_class(C).
out_attr(X, "type", V) :- reported(X), type(X, V).
out_attr(X, "fromObject", V) :- reported(X), fromObject(X, V).
out_attr(X, "selectsField", V) :- reported(X), selectsField(X, V).
out_attr(X, "selectsAllFields", V) :- reported(X), selectsAllFields(X, V).
out_attr(X, "accessMode", V) :- reported(X), accessMode(X, V).
out_attr(X, "subqueryOf", V) :- reported(X), subqueryOf(X, V).
out_attr(X, "recordType", V) :- reported(X), recordType(X, V).
out_attr(X, "setsField", V) :- reported(X), setsField(X, V).
out_attr(X, "calledAs", V) :- reported(X), calledAs(X, V).
