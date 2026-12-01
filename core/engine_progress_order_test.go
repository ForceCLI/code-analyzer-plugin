package core

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// orderPlugin creates a slow engine, which comes first in the engine
// order, and a fast one. The slow engine finishes when release is closed,
// or after a timeout.
type orderPlugin struct {
	release chan struct{}
}

func (p *orderPlugin) AvailableEngineNames() []string { return []string{"aSlowEngine", "bFastEngine"} }

func (p *orderPlugin) DescribeEngineConfig(string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{}
}

func (p *orderPlugin) CreateEngineConfig(_ context.Context, _ string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return extractor.Object().Clone(), nil
}

func (p *orderPlugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	switch engineName {
	case "aSlowEngine":
		return &orderEngine{name: engineName, release: p.release}, nil
	case "bFastEngine":
		return &orderEngine{name: engineName}, nil
	}
	return nil, fmt.Errorf("Unsupported engine name: %s", engineName)
}

type orderEngine struct {
	engineapi.EventEmitter
	name    string
	release chan struct{}
}

func (e *orderEngine) Name() string { return e.name }

func (e *orderEngine) EngineVersion(context.Context) (string, error) { return "1.0.0", nil }

func (e *orderEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return []engineapi.RuleDescription{{Name: e.name + "Rule", SeverityLevel: engineapi.SeverityLow,
		Tags: []string{"Recommended"}, Description: "A rule", ResourceURLs: []string{}}}, nil
}

func (e *orderEngine) RunRules(context.Context, []string, engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	if e.release != nil {
		select {
		case <-e.release:
		case <-time.After(10 * time.Second):
		}
	}
	return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
}

func TestRun_reports_an_engine_finished_while_an_engine_before_it_still_runs(t *testing.T) {
	f := &caRunFixture{t: t, ctx: context.Background()}
	f.createCodeAnalyzer(nil)
	workspace, err := f.analyzer.CreateWorkspace(f.ctx, []string{testDir}, nil)
	mustNoErr(t, err)
	plugin := &orderPlugin{release: make(chan struct{})}
	mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, plugin))
	selection := f.selectRules()
	if names := selection.EngineNames(); len(names) != 2 || names[0] != "aSlowEngine" {
		t.Fatalf("engine order %v", names)
	}

	var mu sync.Mutex
	var finished []string
	var once sync.Once
	f.analyzer.OnEvent(EventTypeEngineRunProgress, func(event Event) {
		progress := event.(EngineRunProgressEvent)
		if progress.PercentComplete != 100 {
			return
		}
		mu.Lock()
		finished = append(finished, progress.EngineName)
		mu.Unlock()
		if progress.EngineName == "bFastEngine" {
			once.Do(func() { close(plugin.release) })
		}
	})
	start := time.Now()
	_, err = f.analyzer.Run(f.ctx, selection, RunOptions{Workspace: workspace})
	mustNoErr(t, err)

	mu.Lock()
	defer mu.Unlock()
	if len(finished) != 2 || finished[0] != "bFastEngine" || finished[1] != "aSlowEngine" {
		t.Errorf("engines finished in the order %v", finished)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("the fast engine was reported only when the slow engine's timeout ended it, after %v", elapsed)
	}
}
