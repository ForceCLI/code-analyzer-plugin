package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// typeShadowsBuiltInNamespace is TypeShadowsBuiltInNamespaceRule (category
// errorprone): a class, enum or interface whose defining type (its
// qualified name) is, in any case, the name of a type of the System or
// Schema namespace.
type typeShadowsBuiltInNamespace struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.TypeShadowsBuiltInNamespaceRule",
		New:   func(Properties) (Rule, error) { return typeShadowsBuiltInNamespace{}, nil },
	})
}

// systemTypes and schemaTypes are the names of the top-level classes of
// the packages com.nawforce.runforce.System and com.nawforce.runforce.Schema,
// which PMD lists from its class path (ClassPath.getTopLevelClasses) and
// compares in lower case. code-analyzer 5.16.0 has them in
// standard-types-65.0.0.jar.
var systemTypes = lowerSet(
	"AccessLevel", "AccessType", "Address", "Answers", "ApexPages", "AppExchangeTrialTemplate",
	"ApplicationReadWriteMode", "Approval", "Assert", "AssertException", "AsyncException", "AsyncInfo",
	"AsyncOptions", "Aura", "AuraHandledException", "BigObjectException", "Blob", "Boolean",
	"BusinessHours", "Callable", "CallbackStatus", "CalloutException", "CanvasException", "Cases",
	"Collator", "Communities", "Comparable", "Comparator", "Continuation", "Cookie",
	"Crypto", "Currency", "Database", "Date", "Datetime", "Decimal",
	"DmlException", "Domain", "DomainCreator", "DomainParser", "DomainType", "Double",
	"DuplicateMessageException", "EmailException", "EmailMessages", "EmailTemplateRenderException", "EncodingUtil", "EventBus",
	"Exception", "ExternalObjectException", "FatalCursorException", "FeatureManagement", "FinalException", "Finalizer",
	"FinalizerContext", "FlexQueue", "FlowException", "Formula", "FormulaRecalcFieldError", "FormulaRecalcResult",
	"HandledException", "Http", "HttpCalloutMock", "HttpRequest", "HttpResponse", "Id",
	"Ideas", "IllegalArgumentException", "InstallContext", "InstallHandler", "Integer", "InvalidHeaderException",
	"InvalidParameterValueException", "InvalidReadOnlyUserDmlException", "Iterable", "Iterator", "JSON", "JSONException",
	"JSONGenerator", "JSONParser", "JSONToken", "Label", "LicenseException", "LimitException",
	"Limits", "List", "ListException", "Location", "LoggingLevel", "Long",
	"Map", "Matcher", "Math", "MathException", "Messaging", "MultiStaticResourceCalloutMock",
	"Network", "NoAccessException", "NoDataFoundException", "NoSuchElementException", "NullPointerException", "OrgLimit",
	"OrgLimits", "PageReference", "ParentJobResult", "Pattern", "PlatformCacheException", "ProcedureException",
	"QueryException", "Queueable", "QueueableContext", "QueueableContextImpl", "QueueableDuplicateSignature", "QuickAction",
	"Quiddity", "RemoteObjectController", "Request", "RequiredFeatureMissingException", "ResetPasswordResult", "RestContext",
	"RestRequest", "RestResponse", "RoundingMode", "SandboxContext", "SandboxPostCopy", "Savepoint",
	"Schedulable", "SchedulableContext", "SchedulableContextImpl", "Schema", "Search", "SearchException",
	"Security", "SecurityException", "SelectOption", "SerializationException", "Set", "SetupScope",
	"Site", "SObject", "SObjectAccessDecision", "SObjectException", "SoqlStubProvider", "StaticResourceCalloutMock",
	"StatusCode", "String", "StringException", "StubProvider", "SupportPredictiveService", "System",
	"Test", "Time", "TimeZone", "TouchHandledException", "TransientCursorException", "Trigger",
	"TriggerOperation", "Type", "TypeException", "UnexpectedException", "UninstallContext", "UninstallHandler",
	"UnsupportedOperationException", "Url", "UserInfo", "UserManagement", "UUID", "Version",
	"VisualforceException", "WaveTemplateException", "WebServiceCallout", "WebServiceCalloutFuture", "WebServiceMock", "XmlException",
	"XmlStreamReader", "XmlStreamWriter", "XmlTag",
)

var schemaTypes = lowerSet(
	"ChildRelationship", "DataCategory", "DataCategoryGroupSobjectTypePair", "DescribeColorResult", "DescribeDataCategoryGroupResult", "DescribeDataCategoryGroupStructureResult",
	"DescribeFieldResult", "DescribeIconResult", "DescribeSObjectResult", "DescribeTabResult", "DescribeTabSetResult", "DisplayType",
	"FieldSet", "FieldSetMember", "FilteredLookupInfo", "PicklistEntry", "RecordTypeInfo", "SoapType",
	"SObjectDescribeOptions", "SObjectField", "SObjectType", "SObjectTypeFields", "SObjectTypeFieldSets",
)

func lowerSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[strings.ToLower(n)] = true
	}
	return set
}

func (typeShadowsBuiltInNamespace) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("UserClass", "UserEnum", "UserInterface") {
		definingType := strings.ToLower(n.DefiningType())
		if systemTypes[definingType] {
			ctx.AddViolation(n, "System")
		}
		if schemaTypes[definingType] {
			ctx.AddViolation(n, "Schema")
		}
	}
}
