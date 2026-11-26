package core

import (
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/conversion-safety.test.ts.  In Go, LogLevel and
// SeverityLevel are aliases of the engine API types; these tests check that
// the types and the values of their constants stay the same.

func TestConversionSafety(t *testing.T) {
	t.Run("When converting engApi.LogLevel to LogLevel or vice-verca, make sure the enums are the same", func(t *testing.T) {
		if reflect.TypeOf(LogLevel(0)) != reflect.TypeOf(engineapi.LogLevel(0)) {
			t.Fatalf("LogLevel is %v, engine API LogLevel is %v", reflect.TypeOf(LogLevel(0)), reflect.TypeOf(engineapi.LogLevel(0)))
		}
		pairs := []struct {
			name      string
			core, api LogLevel
			value     int
		}{
			{"Error", LogLevelError, engineapi.LogLevelError, 1},
			{"Warn", LogLevelWarn, engineapi.LogLevelWarn, 2},
			{"Info", LogLevelInfo, engineapi.LogLevelInfo, 3},
			{"Debug", LogLevelDebug, engineapi.LogLevelDebug, 4},
			{"Fine", LogLevelFine, engineapi.LogLevelFine, 5},
		}
		for _, p := range pairs {
			if p.core != p.api || int(p.core) != p.value {
				t.Errorf("%s: core %d, engine API %d, expected %d", p.name, p.core, p.api, p.value)
			}
		}
	})

	t.Run("When converting engApi.SeverityLevel to SeverityLevel or vice-verca, make sure the enums are the same", func(t *testing.T) {
		if reflect.TypeOf(SeverityLevel(0)) != reflect.TypeOf(engineapi.SeverityLevel(0)) {
			t.Fatalf("SeverityLevel is %v, engine API SeverityLevel is %v", reflect.TypeOf(SeverityLevel(0)), reflect.TypeOf(engineapi.SeverityLevel(0)))
		}
		pairs := []struct {
			name      string
			core, api SeverityLevel
			value     int
		}{
			{"Critical", SeverityCritical, engineapi.SeverityCritical, 1},
			{"High", SeverityHigh, engineapi.SeverityHigh, 2},
			{"Moderate", SeverityModerate, engineapi.SeverityModerate, 3},
			{"Low", SeverityLow, engineapi.SeverityLow, 4},
			{"Info", SeverityInfo, engineapi.SeverityInfo, 5},
		}
		for _, p := range pairs {
			if p.core != p.api || int(p.core) != p.value {
				t.Errorf("%s: core %d, engine API %d, expected %d", p.name, p.core, p.api, p.value)
			}
		}
	})
}
