package uibundle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

func writeFile(t *testing.T, root, relPath, contents string) string {
	t.Helper()
	abs := filepath.Join(root, relPath)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return abs
}

// mapJSON encodes a source map object as JSON.stringify does for the
// plain values the tests use.
func mapJSON(t *testing.T, m map[string]any) string {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// encode encodes mappings given as lines of segments of 1, 4 or 5 values.
func encode(lines ...[][]int64) string {
	decoded := make([][]sourcemap.Segment, len(lines))
	for i, line := range lines {
		for _, values := range line {
			decoded[i] = append(decoded[i], sourcemap.Seg(values...))
		}
	}
	return sourcemap.Encode(decoded)
}

func seg(values ...int64) []int64 {
	return values
}

func line(segments ...[]int64) [][]int64 {
	return segments
}

func traceMap(t *testing.T, m map[string]any) *sourcemap.TraceMap {
	t.Helper()
	tracer, err := sourcemap.NewTraceMap(mapJSON(t, m))
	if err != nil {
		t.Fatal(err)
	}
	return tracer
}

func runEngine(t *testing.T, ruleNames []string, root string) (engineapi.EngineRunResults, []engineapi.Event) {
	t.Helper()
	engine := NewEngine()
	var events []engineapi.Event
	engine.OnEvent(func(e engineapi.Event) { events = append(events, e) })
	results, err := engine.RunRules(context.Background(), ruleNames, engineapi.RunOptions{
		LogFolder:     t.TempDir(),
		WorkingFolder: t.TempDir(),
		Workspace:     engineapi.NewWorkspace("id", []string{root}, nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	return results, events
}

func messages(findings []validatorFinding) []string {
	var out []string
	for _, f := range findings {
		out = append(out, f.Message)
	}
	return out
}
