package scanner

import (
	"fmt"
	"io"
	"sync"
	"time"
)

// LogLevel is a Python logging level.
type LogLevel int

const (
	LevelDebug    LogLevel = 10
	LevelInfo     LogLevel = 20
	LevelWarning  LogLevel = 30
	LevelError    LogLevel = 40
	LevelCritical LogLevel = 50
)

func (l LogLevel) name() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarning:
		return "WARNING"
	case LevelError:
		return "ERROR"
	}
	return "CRITICAL"
}

var (
	logMu    sync.Mutex
	logOut   io.Writer
	logLevel = LevelWarning
)

// setLogOutput directs log records at or above level to w; nil discards
// them.
func setLogOutput(w io.Writer, level LogLevel) {
	logMu.Lock()
	defer logMu.Unlock()
	logOut = w
	logLevel = level
}

// logf writes a record in the format of the scanner's log file:
// "asctime | logger name | level | message".
func logf(level LogLevel, module, format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	if logOut == nil || level < logLevel {
		return
	}
	now := time.Now()
	stamp := fmt.Sprintf("%s,%03d", now.Format("2006-01-02 15:04:05"), now.Nanosecond()/1e6)
	fmt.Fprintf(logOut, "%s | %s | %s | %s\n", stamp, module, level.name(), fmt.Sprintf(format, args...))
}

func logDebug(module, format string, args ...any)    { logf(LevelDebug, module, format, args...) }
func logInfo(module, format string, args ...any)     { logf(LevelInfo, module, format, args...) }
func logWarning(module, format string, args ...any)  { logf(LevelWarning, module, format, args...) }
func logError(module, format string, args ...any)    { logf(LevelError, module, format, args...) }
func logCritical(module, format string, args ...any) { logf(LevelCritical, module, format, args...) }
