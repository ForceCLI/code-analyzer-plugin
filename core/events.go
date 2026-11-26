package core

import (
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EventType names a kind of event that CodeAnalyzer emits.
type EventType string

const (
	EventTypeLog                   EventType = "LogEvent"
	EventTypeTelemetry             EventType = "TelemetryEvent"
	EventTypeRuleSelectionProgress EventType = "RuleSelectionProgressEvent"
	EventTypeEngineLog             EventType = "EngineLogEvent"
	EventTypeEngineTelemetry       EventType = "EngineTelemetryEvent"
	EventTypeEngineRunProgress     EventType = "EngineRunProgressEvent"
	EventTypeEngineResults         EventType = "EngineResultsEvent"
)

// LogLevel is the level of a log message: 1 (Error) is the most important
// and 5 (Fine) the least.
type LogLevel = engineapi.LogLevel

const (
	LogLevelError = engineapi.LogLevelError
	LogLevelWarn  = engineapi.LogLevelWarn
	LogLevelInfo  = engineapi.LogLevelInfo
	LogLevelDebug = engineapi.LogLevelDebug
	LogLevelFine  = engineapi.LogLevelFine
)

// TelemetryData holds the values of a telemetry event: strings, booleans and
// numbers.
type TelemetryData = *engineapi.ConfigObject

// Event is one of LogEvent, TelemetryEvent, RuleSelectionProgressEvent,
// EngineLogEvent, EngineTelemetryEvent, EngineRunProgressEvent and
// EngineResultsEvent.
type Event interface {
	Type() EventType
}

// LogEvent is a log message from code analyzer.
type LogEvent struct {
	Timestamp time.Time
	LogLevel  LogLevel
	Message   string
}

// TelemetryEvent carries telemetry data from code analyzer.
type TelemetryEvent struct {
	Timestamp time.Time
	EventName string
	UUID      string
	Data      TelemetryData
}

// RuleSelectionProgressEvent reports the progress of SelectRules, from 0 to
// 100.
type RuleSelectionProgressEvent struct {
	Timestamp       time.Time
	PercentComplete float64
}

// EngineLogEvent is a log message from an engine.
type EngineLogEvent struct {
	Timestamp  time.Time
	EngineName string
	LogLevel   LogLevel
	Message    string
}

// EngineTelemetryEvent carries telemetry data from an engine.
type EngineTelemetryEvent struct {
	Timestamp  time.Time
	EngineName string
	EventName  string
	UUID       string
	Data       TelemetryData
}

// EngineRunProgressEvent reports the progress of one engine's run, from 0
// to 100.  Message is empty when the engine gave none.
type EngineRunProgressEvent struct {
	Timestamp       time.Time
	EngineName      string
	PercentComplete float64
	Message         string
}

// EngineResultsEvent delivers the results of one engine as soon as the engine
// finishes.
type EngineResultsEvent struct {
	Timestamp time.Time
	Results   *EngineRunResults
}

func (LogEvent) Type() EventType                   { return EventTypeLog }
func (TelemetryEvent) Type() EventType             { return EventTypeTelemetry }
func (RuleSelectionProgressEvent) Type() EventType { return EventTypeRuleSelectionProgress }
func (EngineLogEvent) Type() EventType             { return EventTypeEngineLog }
func (EngineTelemetryEvent) Type() EventType       { return EventTypeEngineTelemetry }
func (EngineRunProgressEvent) Type() EventType     { return EventTypeEngineRunProgress }
func (EngineResultsEvent) Type() EventType         { return EventTypeEngineResults }
