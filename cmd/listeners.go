package cmd

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// LogEventListener receives the log events of a CodeAnalyzer.
type LogEventListener interface {
	Listen(analyzer *core.CodeAnalyzer)
	StopListening()
}

// logEventDisplayer shows log events of level Info or more important.
type logEventDisplayer struct {
	display Display
	mu      sync.Mutex
}

func newLogEventDisplayer(display Display) *logEventDisplayer {
	return &logEventDisplayer{display: display}
}

func (l *logEventDisplayer) Listen(analyzer *core.CodeAnalyzer) {
	analyzer.OnEvent(core.EventTypeLog, func(e core.Event) {
		event := e.(core.LogEvent)
		l.handle("Code Analyzer", event.Timestamp, event.LogLevel, event.Message)
	})
	analyzer.OnEvent(core.EventTypeEngineLog, func(e core.Event) {
		event := e.(core.EngineLogEvent)
		l.handle("Engine '"+event.EngineName+"'", event.Timestamp, event.LogLevel, event.Message)
	})
}

func (l *logEventDisplayer) StopListening() {}

func (l *logEventDisplayer) handle(source string, timestamp time.Time, level core.LogLevel, message string) {
	if level > core.LogLevelInfo {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	decorated := makeGrey("[" + formatTimestamp(timestamp) + "]")
	formatted := source + " " + decorated + ":\n" + indent(message, 4)
	switch level {
	case core.LogLevelError:
		l.display.DisplayError(formatted)
	case core.LogLevelWarn:
		l.display.DisplayWarning(formatted)
	case core.LogLevelInfo:
		l.display.DisplayInfo(formatted)
	}
	// The blank line is shown with DisplayInfo because the error and
	// warning formats would decorate an empty message.
	l.display.DisplayInfo("")
}

// formatTimestamp formats the local time as H:M:S.ms without zero padding.
func formatTimestamp(t time.Time) string {
	return fmt.Sprintf("%d:%d:%d.%d", t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/int(time.Millisecond))
}

// logEventLogger writes every log event to the log file.
type logEventLogger struct {
	writer LogWriter
	mu     sync.Mutex
}

func newLogEventLogger(writer LogWriter) *logEventLogger {
	return &logEventLogger{writer: writer}
}

func (l *logEventLogger) Listen(analyzer *core.CodeAnalyzer) {
	analyzer.OnEvent(core.EventTypeLog, func(e core.Event) {
		event := e.(core.LogEvent)
		l.handle("Core", event.Timestamp, event.LogLevel, event.Message)
	})
	analyzer.OnEvent(core.EventTypeEngineLog, func(e core.Event) {
		event := e.(core.EngineLogEvent)
		l.handle(event.EngineName, event.Timestamp, event.LogLevel, event.Message)
	})
}

func (l *logEventLogger) StopListening() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writer.WriteToLog("\n" + getMessage(bundleShared, "log.give-us-feedback"))
	l.writer.CloseLog()
}

func (l *logEventLogger) handle(source string, timestamp time.Time, level core.LogLevel, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writer.WriteToLog(fmt.Sprintf("[%s] %s %s - %s\n", timestamp.UTC().Format("2006-01-02T15:04:05.000Z"), level.String(), source, message))
}

// ProgressEventListener receives the progress events of one or more
// CodeAnalyzers.
type ProgressEventListener interface {
	Listen(analyzers ...*core.CodeAnalyzer) error
	StopListening()
}

// progressSpinner drives the Display's spinner, refreshing its status
// every tick so the elapsed time advances.
type progressSpinner struct {
	display    Display
	tick       time.Duration
	spinning   bool
	startTime  time.Time
	stopTicker chan struct{}
	inProgress func() string
	finished   func() string
	mu         *sync.Mutex
}

func (s *progressSpinner) startSpinning(action string) {
	if s.spinning {
		return
	}
	s.startTime = time.Now()
	s.display.SpinnerStart(action, s.inProgress())
	if s.tick > 0 {
		stop := make(chan struct{})
		s.stopTicker = stop
		ticker := time.NewTicker(s.tick)
		go func() {
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					s.mu.Lock()
					if s.stopTicker == stop {
						s.display.SpinnerUpdate(s.inProgress())
					}
					s.mu.Unlock()
				case <-stop:
					return
				}
			}
		}()
	}
	s.spinning = true
}

func (s *progressSpinner) updateSpinner() {
	s.display.SpinnerUpdate(s.inProgress())
}

func (s *progressSpinner) stopSpinning() {
	if s.stopTicker != nil {
		close(s.stopTicker)
		s.stopTicker = nil
	}
	if s.spinning {
		s.display.SpinnerStop(s.finished())
		s.spinning = false
	}
}

func (s *progressSpinner) secondsSpentSpinning() int {
	return int(time.Since(s.startTime) / time.Second)
}

// ruleSelectionProgressSpinner shows the progress of rule selection,
// aggregated over every CodeAnalyzer it listens to.
type ruleSelectionProgressSpinner struct {
	progressSpinner
	mu          sync.Mutex
	listening   bool
	engineNames []string
	percentages []float64
}

// newRuleSelectionProgressSpinner creates the spinner; a tick of zero or
// less turns off the automatic refresh.
func newRuleSelectionProgressSpinner(display Display, tick time.Duration) *ruleSelectionProgressSpinner {
	s := &ruleSelectionProgressSpinner{}
	s.progressSpinner = progressSpinner{display: display, tick: tick, mu: &s.mu, inProgress: s.inProgressStatus, finished: s.finishedStatus}
	return s
}

func (s *ruleSelectionProgressSpinner) Listen(analyzers ...*core.CodeAnalyzer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listening {
		return nil
	}
	s.listening = true
	for index, analyzer := range analyzers {
		for _, name := range analyzer.EngineNames() {
			if !containsString(s.engineNames, name) {
				s.engineNames = append(s.engineNames, name)
			}
		}
		s.percentages = append(s.percentages, 0)
		idx := index
		analyzer.OnEvent(core.EventTypeRuleSelectionProgress, func(e core.Event) {
			s.handle(e.(core.RuleSelectionProgressEvent), idx)
		})
	}
	return nil
}

func (s *ruleSelectionProgressSpinner) StopListening() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopListeningLocked()
}

func (s *ruleSelectionProgressSpinner) stopListeningLocked() {
	if s.listening {
		s.listening = false
		s.stopSpinning()
	}
}

func (s *ruleSelectionProgressSpinner) handle(e core.RuleSelectionProgressEvent, idx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.listening {
		return
	}
	if !s.spinning {
		s.startSpinning(getMessage(bundleProgressEventListener, "selection-spinner.action"))
	}
	s.percentages[idx] = math.Floor(e.PercentComplete)
	s.updateSpinner()
	for _, p := range s.percentages {
		if p != 100 {
			return
		}
	}
	s.stopListeningLocked()
}

func (s *ruleSelectionProgressSpinner) inProgressStatus() string {
	total := 0.0
	for _, p := range s.percentages {
		total += p
	}
	aggregate := math.Floor(total / float64(len(s.percentages)))
	return getMessage(bundleProgressEventListener, "selection-spinner.in-progress-status",
		strings.Join(s.engineNames, ", "), aggregate, s.secondsSpentSpinning())
}

func (s *ruleSelectionProgressSpinner) finishedStatus() string {
	return getMessage(bundleProgressEventListener, "selection-spinner.finished-status")
}

type engineProgress struct {
	percentComplete float64
	message         string
}

// engineRunProgressSpinner shows the progress of each engine's run.
type engineRunProgressSpinner struct {
	progressSpinner
	mu        sync.Mutex
	listening bool
	names     []string
	progress  map[string]engineProgress
}

func newEngineRunProgressSpinner(display Display, tick time.Duration) *engineRunProgressSpinner {
	s := &engineRunProgressSpinner{}
	s.progressSpinner = progressSpinner{display: display, tick: tick, mu: &s.mu, inProgress: s.inProgressStatus, finished: s.finishedStatus}
	return s
}

func (s *engineRunProgressSpinner) Listen(analyzers ...*core.CodeAnalyzer) error {
	if len(analyzers) > 1 {
		return fmt.Errorf("Developer Error: EngineRunProgressSpinner cannot listen to multiple Code Analyzers")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listening {
		return nil
	}
	s.listening = true
	s.progress = map[string]engineProgress{}
	s.names = nil
	analyzers[0].OnEvent(core.EventTypeEngineRunProgress, func(e core.Event) {
		s.handle(e.(core.EngineRunProgressEvent))
	})
	return nil
}

func (s *engineRunProgressSpinner) StopListening() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listening {
		s.listening = false
		s.stopSpinning()
	}
}

func (s *engineRunProgressSpinner) handle(e core.EngineRunProgressEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.listening {
		return
	}
	if _, ok := s.progress[e.EngineName]; !ok {
		s.names = append(s.names, e.EngineName)
	}
	s.progress[e.EngineName] = engineProgress{percentComplete: e.PercentComplete, message: e.Message}
	if !s.spinning {
		s.startSpinning(getMessage(bundleProgressEventListener, "execution-spinner.action"))
	}
	s.updateSpinner()
}

func (s *engineRunProgressSpinner) inProgressStatus() string {
	unfinished := 0
	var lines []string
	for _, name := range s.names {
		progress := s.progress[name]
		if progress.percentComplete != 100 {
			unfinished++
		}
		if progress.message != "" {
			lines = append(lines, getMessage(bundleProgressEventListener, "execution-spinner.engine-progress-with-message", name, progress.percentComplete, progress.message))
		} else {
			lines = append(lines, getMessage(bundleProgressEventListener, "execution-spinner.engine-progress", name, progress.percentComplete))
		}
	}
	total := len(s.names)
	summary := getMessage(bundleProgressEventListener, "execution-spinner.progress-summary", total-unfinished, total, s.secondsSpentSpinning())
	return strings.Join(append([]string{summary}, lines...), "\n")
}

func (s *engineRunProgressSpinner) finishedStatus() string {
	return getMessage(bundleProgressEventListener, "execution-spinner.finished-status", strings.Join(s.names, ", "))
}

// TelemetryEmitter receives telemetry.  The sf-compatible mode of force has
// no telemetry, so the command uses noTelemetry; the interface keeps the
// structure of upstream's actions, whose tests check what is emitted.
type TelemetryEmitter interface {
	EmitTelemetry(source, eventName string, data *engineapi.ConfigObject)
}

type noTelemetry struct{}

func (noTelemetry) EmitTelemetry(string, string, *engineapi.ConfigObject) {}

const (
	telemetryEventName = "plugin-code-analyzer"
	telemetrySource    = "CLI"
)

// telemetryEventListener passes the telemetry events of a CodeAnalyzer to
// an emitter.
type telemetryEventListener struct {
	emitter TelemetryEmitter
}

func (l telemetryEventListener) Listen(analyzer *core.CodeAnalyzer) {
	analyzer.OnEvent(core.EventTypeTelemetry, func(e core.Event) {
		event := e.(core.TelemetryEvent)
		l.handle("Core", event.EventName, event.Timestamp, event.UUID, event.Data)
	})
	analyzer.OnEvent(core.EventTypeEngineTelemetry, func(e core.Event) {
		event := e.(core.EngineTelemetryEvent)
		l.handle(event.EngineName, event.EventName, event.Timestamp, event.UUID, event.Data)
	})
}

func (l telemetryEventListener) handle(source, eventName string, timestamp time.Time, uuid string, data *engineapi.ConfigObject) {
	merged := engineapi.NewConfigObject()
	if data != nil {
		merged = data.Clone()
	}
	merged.Set("sfcaEvent", eventName)
	merged.Set("timestamp", float64(timestamp.UnixMilli()))
	merged.Set("uuid", uuid)
	l.emitter.EmitTelemetry(source, telemetryEventName, merged)
}

func containsString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
