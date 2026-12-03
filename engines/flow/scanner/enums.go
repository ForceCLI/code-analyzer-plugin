package scanner

// FlowType is the kind of flow.
type FlowType int

const (
	FlowTypeScreen           FlowType = 0
	FlowTypeAutoLaunched     FlowType = 1
	FlowTypeTrigger          FlowType = 2
	FlowTypeProcessBuilder   FlowType = 4
	FlowTypeWorkflow         FlowType = 5
	FlowTypeInvocableProcess FlowType = 6
	FlowTypeOrchestrator     FlowType = 8
	FlowTypeUnknown          FlowType = 10
)

// Name returns the Python enum member name.
func (f FlowType) Name() string {
	switch f {
	case FlowTypeScreen:
		return "Screen"
	case FlowTypeAutoLaunched:
		return "AutoLaunched"
	case FlowTypeTrigger:
		return "Trigger"
	case FlowTypeProcessBuilder:
		return "ProcessBuilder"
	case FlowTypeWorkflow:
		return "Workflow"
	case FlowTypeInvocableProcess:
		return "InvocableProcess"
	case FlowTypeOrchestrator:
		return "Orchestrator"
	}
	return "Unknown"
}

// TriggerType is the kind of trigger of a flow.
type TriggerType int

const (
	TriggerRecordAfterSave    TriggerType = 1
	TriggerCapability         TriggerType = 2
	TriggerScheduled          TriggerType = 3
	TriggerRecordBeforeSave   TriggerType = 4
	TriggerRecordBeforeDelete TriggerType = 5
	TriggerPlatformEvent      TriggerType = 6
	TriggerSegment            TriggerType = 7
	TriggerNotTrigger         TriggerType = 9
	TriggerUnknown            TriggerType = 10
)

// RunMode is the sharing context a flow runs in.
type RunMode int

const (
	RunModeSystemModeWithoutSharing RunMode = 0
	RunModeSystemModeWithSharing    RunMode = 1
	RunModeDefaultMode              RunMode = 2
	// RunModeUserMode is runInMode UserMode (API v68): the flow runs in
	// the user's context, as in DefaultMode.
	RunModeUserMode RunMode = 3
)

// Name returns the Python enum member name.
func (r RunMode) Name() string {
	switch r {
	case RunModeSystemModeWithoutSharing:
		return "SystemModeWithoutSharing"
	case RunModeSystemModeWithSharing:
		return "SystemModeWithSharing"
	case RunModeUserMode:
		return "UserMode"
	}
	return "DefaultMode"
}

// runModeNamed looks up RunMode[name] as Python's enum indexing does.
func runModeNamed(name string) (RunMode, bool) {
	switch name {
	case "SystemModeWithoutSharing":
		return RunModeSystemModeWithoutSharing, true
	case "SystemModeWithSharing":
		return RunModeSystemModeWithSharing, true
	case "DefaultMode":
		return RunModeDefaultMode, true
	case "UserMode":
		return RunModeUserMode, true
	}
	return 0, false
}

// DataType is the data type of a variable.  DataTypeNone stands for
// Python's None.
type DataType int

const (
	DataTypeNone        DataType = 0
	DataTypeStringValue DataType = 1
	DataTypeObject      DataType = 2
	DataTypeLiteral     DataType = 3
)

// ConnType is the kind of a connector.
type ConnType int

const (
	ConnLoop            ConnType = 1
	ConnGoto            ConnType = 2
	ConnException       ConnType = 3
	ConnTriggeredAction ConnType = 4
	ConnScreenLoad      ConnType = 5
	ConnOther           ConnType = 10
)

// QueryAction says when a query runs.
type QueryAction int

const (
	ActionLexical     QueryAction = 0
	ActionFlowEnter   QueryAction = 20
	ActionProcessElem QueryAction = 10
	ActionScanExit    QueryAction = 30
)

// ReferenceType is the kind of value a named element holds.
// ReferenceNone, the zero value, stands for Python's None; the other values
// do not match the Python enum values, which nothing depends on.
type ReferenceType int

const (
	ReferenceNone ReferenceType = iota
	ReferenceDirect
	ReferenceFormula
	ReferenceCollectionReference
	ReferenceSubflowReference
	ReferenceActionCallReference
	ReferenceElementReference
	ReferenceNodeReference
	ReferenceConstant
	ReferenceGlobal
)

// Severity is the severity of a query.
type Severity int

const (
	SeverityInformational Severity = 0
	SeverityLow           Severity = 10
	SeverityModerate      Severity = 20
	SeverityHigh          Severity = 30
)

// String returns the enum member name, as Severity.__str__ does.
func (s Severity) String() string {
	switch s {
	case SeverityInformational:
		return "Flow_Informational"
	case SeverityLow:
		return "Flow_Low_Severity"
	case SeverityModerate:
		return "Flow_Moderate_Severity"
	}
	return "Flow_High_Severity"
}

// complexValueTypes are the values of ComplexValueType, which "x in
// ComplexValueType" compares after lowering the case of x.
var complexValueTypes = map[string]bool{
	"resourcedescriptor":        true,
	"resourceannotationmap":     true,
	"fieldreference":            true,
	"complexobjectfielddetails": true,
	"joindefinition":            true,
}

// OptBool is a bool that may be None.
type OptBool int8

const (
	BoolNone  OptBool = 0
	BoolFalse OptBool = 1
	BoolTrue  OptBool = 2
)

func optBool(b bool) OptBool {
	if b {
		return BoolTrue
	}
	return BoolFalse
}
