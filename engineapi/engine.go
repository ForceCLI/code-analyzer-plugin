// Package engineapi is the interface between code analyzer and its engines:
// rule descriptions, violations, events, engine configuration and the
// workspace of files to analyze.  It is a port of
// @salesforce/code-analyzer-engine-api 0.43.0.
package engineapi

import (
	"context"
	"math"
	"sync"
)

// APIVersion is the version of the engine API.
const APIVersion = 1.0

// DescribeOptions are the options of Engine.DescribeRules.
type DescribeOptions struct {
	// LogFolder is where an engine may write log files of its own.
	LogFolder string
	// WorkingFolder is a temporary folder for this engine.
	WorkingFolder string
	// Workspace is nil when no workspace is available.  When it is set, an
	// engine should describe only the rules that apply to its files.
	Workspace *Workspace
}

// RunOptions are the options of Engine.RunRules.
type RunOptions struct {
	LogFolder     string
	WorkingFolder string
	Workspace     *Workspace
	// IncludeFixes asks the engine to include fixes when it has them.
	IncludeFixes bool
	// IncludeSuggestions asks the engine to include suggestions when it has
	// them.
	IncludeSuggestions bool
}

// Engine is an analysis engine.
type Engine interface {
	// Name returns the name of the engine.
	Name() string
	// DescribeRules returns the rules available for selection.
	DescribeRules(ctx context.Context, options DescribeOptions) ([]RuleDescription, error)
	// RunRules runs the named rules on the workspace of the options.
	RunRules(ctx context.Context, ruleNames []string, options RunOptions) (EngineRunResults, error)
	// EngineVersion returns the version of the engine.
	EngineVersion(ctx context.Context) (string, error)
	// OnEvent adds a listener for the events the engine emits.
	OnEvent(listener func(Event))
}

// EventEmitter delivers events to listeners.  Engines embed it to implement
// Engine.OnEvent.  It is safe for concurrent use.
type EventEmitter struct {
	mu        sync.Mutex
	listeners []*registeredListener
}

type registeredListener struct {
	listener func(Event)
}

// OnEvent adds a listener.
func (e *EventEmitter) OnEvent(listener func(Event)) {
	e.AddListener(listener)
}

// AddListener adds a listener and returns a function that removes it, the
// counterpart of upstream's removeEventListener.
func (e *EventEmitter) AddListener(listener func(Event)) (remove func()) {
	registered := &registeredListener{listener: listener}
	e.mu.Lock()
	e.listeners = append(e.listeners, registered)
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, l := range e.listeners {
			if l == registered {
				e.listeners = append(e.listeners[:i:i], e.listeners[i+1:]...)
				return
			}
		}
	}
}

// EmitEvent sends an event to every listener.
func (e *EventEmitter) EmitEvent(event Event) {
	e.mu.Lock()
	listeners := make([]*registeredListener, len(e.listeners))
	copy(listeners, e.listeners)
	e.mu.Unlock()
	for _, l := range listeners {
		l.listener(event)
	}
}

// EmitLogEvent emits a LogEvent.
func (e *EventEmitter) EmitLogEvent(level LogLevel, message string) {
	e.EmitEvent(LogEvent{LogLevel: level, Message: message})
}

// EmitTelemetryEvent emits a TelemetryEvent.
func (e *EventEmitter) EmitTelemetryEvent(eventName string, data *ConfigObject) {
	e.EmitEvent(TelemetryEvent{EventName: eventName, Data: data})
}

// EmitDescribeRulesProgressEvent emits a DescribeRulesProgressEvent with the
// percentage rounded to hundredths.
func (e *EventEmitter) EmitDescribeRulesProgressEvent(percentComplete float64) {
	e.EmitEvent(DescribeRulesProgressEvent{PercentComplete: RoundToHundredths(percentComplete)})
}

// EmitRunRulesProgressEvent emits a RunRulesProgressEvent with the
// percentage rounded to hundredths.
func (e *EventEmitter) EmitRunRulesProgressEvent(percentComplete float64, message string) {
	e.EmitEvent(RunRulesProgressEvent{PercentComplete: RoundToHundredths(percentComplete), Message: message})
}

// RoundToHundredths rounds as Math.round(n*100)/100 does, with halves
// rounded up.
func RoundToHundredths(n float64) float64 {
	return MathRound(n*100) / 100
}

// MathRound rounds as JavaScript's Math.round does: to the nearest
// integer, with halves rounded toward positive infinity.
func MathRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

// EventType names a kind of event.
type EventType string

const (
	EventTypeLog                   = EventType("LogEvent")
	EventTypeTelemetry             = EventType("TelemetryEvent")
	EventTypeRunRulesProgress      = EventType("RunRulesProgressEvent")
	EventTypeDescribeRulesProgress = EventType("DescribeRulesProgressEvent")
)

// LogLevel is the level of a log message: 1 is the most important.
type LogLevel int

const (
	LogLevelError LogLevel = 1
	LogLevelWarn  LogLevel = 2
	LogLevelInfo  LogLevel = 3
	LogLevelDebug LogLevel = 4
	LogLevelFine  LogLevel = 5
)

var logLevelNames = []string{"", "Error", "Warn", "Info", "Debug", "Fine"}

// String returns the name of the level, such as "Warn".
func (l LogLevel) String() string {
	if l >= 1 && int(l) < len(logLevelNames) {
		return logLevelNames[l]
	}
	return ""
}

// Event is one of LogEvent, TelemetryEvent, RunRulesProgressEvent and
// DescribeRulesProgressEvent.
type Event interface {
	Type() EventType
}

// LogEvent is a log message from an engine.
type LogEvent struct {
	LogLevel LogLevel
	Message  string
}

// TelemetryEvent carries telemetry data from an engine.  The values of Data
// are strings, booleans or numbers.
type TelemetryEvent struct {
	EventName string
	Data      *ConfigObject
}

// RunRulesProgressEvent reports progress of RunRules, from 0 to 100.
type RunRulesProgressEvent struct {
	Message         string
	PercentComplete float64
}

// DescribeRulesProgressEvent reports progress of DescribeRules, from 0 to
// 100.
type DescribeRulesProgressEvent struct {
	PercentComplete float64
}

func (LogEvent) Type() EventType                   { return EventTypeLog }
func (TelemetryEvent) Type() EventType             { return EventTypeTelemetry }
func (RunRulesProgressEvent) Type() EventType      { return EventTypeRunRulesProgress }
func (DescribeRulesProgressEvent) Type() EventType { return EventTypeDescribeRulesProgress }
