package core

import (
	"context"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/code-analyzer.test.ts.
//
// Not ported: the constructor tests for the Node version check (5 cases) and
// the PATH change (1 case); the Go port has neither.

// caPlain converts ConfigObjects to maps, recursively, so that values can be
// compared without regard to key order, as Jest's toEqual does.
func caPlain(value any) any {
	switch v := value.(type) {
	case *engineapi.ConfigObject:
		if v == nil {
			return nil
		}
		m := map[string]any{}
		for _, key := range v.Keys() {
			element, _ := v.Get(key)
			m[key] = caPlain(element)
		}
		return m
	case []any:
		out := make([]any, len(v))
		for i, element := range v {
			out[i] = caPlain(element)
		}
		return out
	}
	return value
}

func caExpectPlainEqual(t *testing.T, actual, expected any) {
	t.Helper()
	if a, e := caPlain(actual), caPlain(expected); !reflect.DeepEqual(a, e) {
		t.Fatalf("values differ:\nactual:   %#v\nexpected: %#v", a, e)
	}
}

func caExpectStrings(t *testing.T, actual, expected []string) {
	t.Helper()
	if len(actual) == 0 && len(expected) == 0 {
		return
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("strings differ:\nactual:   %q\nexpected: %q", actual, expected)
	}
}

func caExpectErrEquals(t *testing.T, err error, message string) {
	t.Helper()
	expectErrContains(t, err, message)
}

func caNewAnalyzer(t *testing.T, config *CodeAnalyzerConfig) *CodeAnalyzer {
	t.Helper()
	return NewCodeAnalyzerWithFileSystem(config, newFakeFileSystem())
}

func caConfigFromObject(t *testing.T, object *engineapi.ConfigObject) *CodeAnalyzerConfig {
	t.Helper()
	config, err := ConfigFromObject(object, "")
	mustNoErr(t, err)
	return config
}

func caSample(segments ...string) string {
	return filepath.Join(append([]string{sampleWorkspaceFolder()}, segments...)...)
}

func caResolve(segments ...string) string {
	return filepath.Join(append([]string{packageRoot}, segments...)...)
}

func TestCodeAnalyzerGetConfig(t *testing.T) {
	cases := []struct {
		name   string
		config func(t *testing.T) *CodeAnalyzerConfig
	}{
		{"withDefaults", func(*testing.T) *CodeAnalyzerConfig { return ConfigWithDefaults() }},
		{"fromObject with log_folder", func(t *testing.T) *CodeAnalyzerConfig {
			return caConfigFromObject(t, engineapi.ObjectOf("log_folder", testDir))
		}},
	}
	for _, tc := range cases {
		t.Run("When getConfig is called, it returns the exact CodeAnalyzerConfig that was passed to the constructor: "+tc.name, func(t *testing.T) {
			config := tc.config(t)
			analyzer := caNewAnalyzer(t, config)
			if analyzer.Config() != config {
				t.Fatalf("Config() did not return the configuration passed to the constructor")
			}
		})
	}
}

func TestCodeAnalyzerCreateWorkspace(t *testing.T) {
	ctx := context.Background()
	analyzer := caNewAnalyzer(t, ConfigWithDefaults())

	t.Run("When creating multiple workspaces, then they each get a unique id", func(t *testing.T) {
		workspace1, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()}, nil)
		mustNoErr(t, err)
		workspace2, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()}, nil)
		mustNoErr(t, err)
		if workspace1.ID() == workspace2.ID() {
			t.Fatalf("both workspaces have the id %q", workspace1.ID())
		}
	})

	t.Run("When creating a workspace with no files or folders or targets, then error", func(t *testing.T) {
		_, err := analyzer.CreateWorkspace(ctx, []string{}, nil)
		caExpectErrEquals(t, err, getMessage("AtLeastOneFileOrFolderMustBeIncludedInWorkspace"))
	})

	t.Run("When creating a workspace with no files or folders but some targets, then still error", func(t *testing.T) {
		_, err := analyzer.CreateWorkspace(ctx, []string{}, []string{sampleWorkspaceFolder()})
		caExpectErrEquals(t, err, getMessage("AtLeastOneFileOrFolderMustBeIncludedInWorkspace"))
	})

	t.Run("When creating a workspace with a file or folder that does not exist, then error", func(t *testing.T) {
		_, err := analyzer.CreateWorkspace(ctx, []string{"/some/missing/folder"}, nil)
		if err == nil {
			t.Fatal("expected an error")
		}
		if !regexp.MustCompile(`The file or folder .*some.*missing.*folder.* does not exist.`).MatchString(err.Error()) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("When creating a workspace with a target that does not exist, then error", func(t *testing.T) {
		_, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()},
			[]string{caSample("someFile.cls"), caSample("doesNotExist.cls")})
		caExpectErrEquals(t, err, getMessage("FileOrFolderDoesNotExist", caSample("doesNotExist.cls")))
	})

	t.Run("When a target does not live underneath of the workspace files and folders, then error", func(t *testing.T) {
		target := filepath.Join(testDir, "code-analyzer.test.ts")
		_, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()}, []string{target})
		caExpectErrEquals(t, err, getMessage("TargetMustLiveWithinWorkspace", target,
			jsonStringify([]string{sampleWorkspaceFolder()}, "")))
	})

	// Upstream uses the package's "src" folder, which testdata does not
	// have; package.json is a relative path that sorts in the same place.
	t.Run("When workspace files and folders are provided as relative paths, then they are converted to absolute paths", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder(), "package.json", "test/code-analyzer.test.ts"}, nil)
		mustNoErr(t, err)
		caExpectStrings(t, workspace.RawFilesAndFolders(), []string{
			caResolve("package.json"),
			caResolve("test", "code-analyzer.test.ts"),
			sampleWorkspaceFolder(),
		})
	})

	t.Run("When targets are provided as relative paths, then they are converted to absolute paths", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{"test"}, []string{
			"test/code-analyzer.test.ts",
			"test/test-data/sampleWorkspace/someFile.cls"})
		mustNoErr(t, err)
		targets, ok := workspace.RawTargets()
		if !ok {
			t.Fatal("expected targets")
		}
		caExpectStrings(t, targets, []string{
			caResolve("test", "code-analyzer.test.ts"),
			caResolve("test", "test-data", "sampleWorkspace", "someFile.cls"),
		})
	})

	t.Run("When provided a windows based path, it resolves correctly", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{`test\code-analyzer.test.ts`}, nil)
		mustNoErr(t, err)
		caExpectStrings(t, workspace.RawFilesAndFolders(), []string{caResolve("test", "code-analyzer.test.ts")})
	})

	t.Run("When including a parent folder and child paths under that folder, then the redundant children are removed", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{"test/test-data", "test", "test/code-analyzer.test.ts"}, nil)
		mustNoErr(t, err)
		caExpectStrings(t, workspace.RawFilesAndFolders(), []string{caResolve("test")})
	})

	t.Run("When explicitly including files that we normally would ignore, then they are still included since they were explicitly added", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{
			"test/test-data/sampleWorkspace/node_modules/place_holder.txt",
			"test/test-data/sampleWorkspace/someFile.cls",
			"test/test-data/sampleWorkspace/.gitignore"}, nil)
		mustNoErr(t, err)
		expected := []string{
			caResolve("test", "test-data", "sampleWorkspace", "node_modules", "place_holder.txt"),
			caResolve("test", "test-data", "sampleWorkspace", "someFile.cls"),
			caResolve("test", "test-data", "sampleWorkspace", ".gitignore"),
		}
		sort.Strings(expected)
		caExpectStrings(t, workspace.RawFilesAndFolders(), expected)
	})

	t.Run("When providing files, folders, and targets, then returned workspace can expand everything correctly and remove redundant information", func(t *testing.T) {
		workspace, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()}, []string{
			caSample("sub1", "sub3"),
			caSample("sub1", "sub3", "someFileInSub3.cls"),
			caSample("someFile.cls"),
			caSample("someFile.cls"),
		})
		mustNoErr(t, err)
		workspaceFiles, err := workspace.WorkspaceFiles()
		mustNoErr(t, err)
		caExpectStrings(t, workspaceFiles, []string{
			caSample("folderWithExt.cls", "placeholder.txt"),
			caSample("someFile.cls"),
			caSample("sub1", "someFileInSub1.txt"),
			caSample("sub1", "sub2", "someFile1InSub2.txt"),
			caSample("sub1", "sub2", "someFile2InSub2.txt"),
			caSample("sub1", "sub3", "someFileInSub3.cls"),
		})
		targetedFiles, err := workspace.TargetedFiles()
		mustNoErr(t, err)
		caExpectStrings(t, targetedFiles, []string{
			caSample("someFile.cls"),
			caSample("sub1", "sub3", "someFileInSub3.cls"),
		})
	})
}

func TestCodeAnalyzerIgnoresInCreateWorkspace(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name        string
		ignores     *engineapi.ConfigObject
		useTargeted bool
		contains    []string
		notContains []string
	}{
		{
			name:        "When ignores.files contains glob patterns, then workspace files are NOT filtered (for complete graph building)",
			ignores:     engineapi.ObjectOf("files", []any{"**/*.cls"}),
			useTargeted: false,
			contains: []string{
				caSample("someFile.cls"),
				caSample("sub1", "sub3", "someFileInSub3.cls"),
				caSample("sub1", "someFileInSub1.txt"),
				caSample("folderWithExt.cls", "placeholder.txt"),
			},
		},
		{
			name:        "When ignores.files contains glob patterns, then matching files are excluded from targeted files",
			ignores:     engineapi.ObjectOf("files", []any{"**/*.txt"}),
			useTargeted: true,
			notContains: []string{
				caSample("sub1", "someFileInSub1.txt"),
				caSample("sub1", "sub2", "someFile1InSub2.txt"),
				caSample("folderWithExt.cls", "placeholder.txt"),
			},
			contains: []string{
				caSample("someFile.cls"),
				caSample("sub1", "sub3", "someFileInSub3.cls"),
			},
		},
		{
			name:        "When ignores.files contains specific file patterns, then only those targeted files are excluded",
			ignores:     engineapi.ObjectOf("files", []any{"someFile.cls"}),
			useTargeted: true,
			notContains: []string{caSample("someFile.cls")},
			contains:    []string{caSample("sub1", "sub3", "someFileInSub3.cls")},
		},
		{
			name:        "When ignores.files contains folder patterns, then targeted files in matching folders are excluded",
			ignores:     engineapi.ObjectOf("files", []any{"sub1/sub2/**"}),
			useTargeted: true,
			notContains: []string{
				caSample("sub1", "sub2", "someFile1InSub2.txt"),
				caSample("sub1", "sub2", "someFile2InSub2.txt"),
			},
			contains: []string{
				caSample("sub1", "someFileInSub1.txt"),
				caSample("sub1", "sub3", "someFileInSub3.cls"),
			},
		},
		{
			name:        "When ignores.files contains multiple patterns, then all matching targeted files are excluded",
			ignores:     engineapi.ObjectOf("files", []any{"**/*.cls", "**/*InSub2*"}),
			useTargeted: true,
			notContains: []string{
				caSample("someFile.cls"),
				caSample("sub1", "sub3", "someFileInSub3.cls"),
				caSample("sub1", "sub2", "someFile1InSub2.txt"),
				caSample("sub1", "sub2", "someFile2InSub2.txt"),
			},
			contains: []string{
				caSample("sub1", "someFileInSub1.txt"),
				caSample("folderWithExt.cls", "placeholder.txt"),
			},
		},
		{
			name:        "When ignores.files is empty, then no files are excluded",
			ignores:     engineapi.ObjectOf("files", []any{}),
			useTargeted: false,
			contains: []string{
				caSample("someFile.cls"),
				caSample("sub1", "someFileInSub1.txt"),
				caSample("sub1", "sub3", "someFileInSub3.cls"),
			},
		},
		{
			name:        "When no ignores config is provided, then default behavior is used (no extra exclusions)",
			ignores:     nil,
			useTargeted: false,
			contains: []string{
				caSample("someFile.cls"),
				caSample("sub1", "someFileInSub1.txt"),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := ConfigWithDefaults()
			if tc.ignores != nil {
				config = caConfigFromObject(t, engineapi.ObjectOf("ignores", tc.ignores))
			}
			analyzer := caNewAnalyzer(t, config)
			workspace, err := analyzer.CreateWorkspace(ctx, []string{sampleWorkspaceFolder()}, nil)
			mustNoErr(t, err)
			var files []string
			if tc.useTargeted {
				files, err = workspace.TargetedFiles()
			} else {
				files, err = workspace.WorkspaceFiles()
			}
			mustNoErr(t, err)
			for _, f := range tc.contains {
				if !containsStr(files, f) {
					t.Errorf("expected %s in %q", f, files)
				}
			}
			for _, f := range tc.notContains {
				if containsStr(files, f) {
					t.Errorf("did not expect %s in %q", f, files)
				}
			}
		})
	}
}

// caRunFixture holds the state that the upstream "run method" tests keep in
// variables shared by beforeEach and the tests.
type caRunFixture struct {
	t           *testing.T
	ctx         context.Context
	fileSystem  *fakeFileSystem
	timestamp   time.Time
	clock       engineapi.FixedClock
	analyzer    *CodeAnalyzer
	stubEngine1 *stubEngine1
	stubEngine2 *stubEngine2
	selection   *RuleSelection
	runOptions  RunOptions
}

var (
	caExpectedStubEngine1RuleNames = []string{"stub1RuleA", "stub1RuleB", "stub1RuleC"}
	caExpectedStubEngine2RuleNames = []string{"stub2RuleA", "stub2RuleC"}
)

func (f *caRunFixture) createCodeAnalyzer(config *CodeAnalyzerConfig) *CodeAnalyzer {
	if config == nil {
		config = ConfigWithDefaults()
	}
	f.fileSystem = newFakeFileSystem()
	f.analyzer = NewCodeAnalyzerWithFileSystem(config, f.fileSystem)
	f.timestamp = time.Now()
	f.clock = engineapi.FixedClock{Time: f.timestamp}
	f.analyzer.SetClock(f.clock)
	f.analyzer.SetUniqueIDGenerator(fixedUniqueIDGenerator{})
	return f.analyzer
}

func (f *caRunFixture) setupWithStubs(config *CodeAnalyzerConfig) {
	t := f.t
	t.Helper()
	f.createCodeAnalyzer(config)
	workspace, err := f.analyzer.CreateWorkspace(f.ctx, []string{testDir}, nil)
	mustNoErr(t, err)
	f.runOptions = RunOptions{Workspace: workspace}
	plugin := newStubEnginePlugin()
	mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, plugin))
	f.stubEngine1 = plugin.getCreatedEngine("stubEngine1").(*stubEngine1)
	f.stubEngine2 = plugin.getCreatedEngine("stubEngine2").(*stubEngine2)
	f.selection = f.selectRules()
}

func (f *caRunFixture) selectRules(selectors ...string) *RuleSelection {
	f.t.Helper()
	selection, err := f.analyzer.SelectRules(f.ctx, selectors, SelectOptions{})
	mustNoErr(f.t, err)
	return selection
}

func (f *caRunFixture) run() *RunResults {
	f.t.Helper()
	results, err := f.analyzer.Run(f.ctx, f.selection, f.runOptions)
	mustNoErr(f.t, err)
	return results
}

func (f *caRunFixture) runFolder(segments ...string) string {
	return filepath.Join(append([]string{tempDir(), "code-analyzer-0", "run-" + engineapi.FormatDateTime(f.clock)}, segments...)...)
}

func caNewRunFixture(t *testing.T, config *CodeAnalyzerConfig) *caRunFixture {
	t.Helper()
	f := &caRunFixture{t: t, ctx: context.Background()}
	f.setupWithStubs(config)
	return f
}

func caExpectEquivalentRunOptions(t *testing.T, actual engineapi.RunOptions, logFolder, workingFolder, workspaceID string,
	rawFilesAndFolders []string, rawTargets []string, hasTargets bool) {
	t.Helper()
	if actual.LogFolder != logFolder {
		t.Errorf("LogFolder = %q, expected %q", actual.LogFolder, logFolder)
	}
	if actual.WorkingFolder != workingFolder {
		t.Errorf("WorkingFolder = %q, expected %q", actual.WorkingFolder, workingFolder)
	}
	if actual.Workspace.ID() != workspaceID {
		t.Errorf("workspace id = %q, expected %q", actual.Workspace.ID(), workspaceID)
	}
	caExpectStrings(t, actual.Workspace.RawFilesAndFolders(), rawFilesAndFolders)
	targets, ok := actual.Workspace.RawTargets()
	if ok != hasTargets {
		t.Fatalf("workspace has targets = %v, expected %v", ok, hasTargets)
	}
	caExpectStrings(t, targets, rawTargets)
}

func caAssertCodeLocation(t *testing.T, location CodeLocation, file string, startLine, startColumn int, endLine, endColumn *int) {
	t.Helper()
	if location.File() != file {
		t.Errorf("file = %q, expected %q", location.File(), file)
	}
	caExpectIntPtr(t, "startLine", location.StartLine(), &startLine)
	caExpectIntPtr(t, "startColumn", location.StartColumn(), &startColumn)
	caExpectIntPtr(t, "endLine", location.EndLine(), endLine)
	caExpectIntPtr(t, "endColumn", location.EndColumn(), endColumn)
}

func caExpectIntPtr(t *testing.T, name string, actual, expected *int) {
	t.Helper()
	if actual == nil && expected == nil {
		return
	}
	if actual == nil || expected == nil || *actual != *expected {
		t.Errorf("%s = %s, expected %s", name, caIntPtrString(actual), caIntPtrString(expected))
	}
}

func caIntPtrString(p *int) string {
	if p == nil {
		return "undefined"
	}
	return engineapi.JSString(*p)
}

func caExpectZeroViolations(t *testing.T, count func(SeverityLevel) int) {
	t.Helper()
	for _, severity := range AllSeverityLevels {
		if n := count(severity); n != 0 {
			t.Errorf("violation count of severity %d = %d, expected 0", severity, n)
		}
	}
}

func caExpectCounts(t *testing.T, count func(SeverityLevel) int, critical, high, moderate, low, info int) {
	t.Helper()
	expected := []int{critical, high, moderate, low, info}
	for i, severity := range AllSeverityLevels {
		if n := count(severity); n != expected[i] {
			t.Errorf("violation count of severity %d = %d, expected %d", severity, n, expected[i])
		}
	}
}

func TestCodeAnalyzerRun(t *testing.T) {
	t.Run("When run options contains workspace with targets, then they are passed to each engine successfully", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		workspace, err := f.analyzer.CreateWorkspace(f.ctx, []string{sampleWorkspaceFolder()}, []string{caSample("someFile.cls")})
		mustNoErr(t, err)
		_, err = f.analyzer.Run(f.ctx, f.selection, RunOptions{Workspace: workspace})
		mustNoErr(t, err)

		runs1 := f.stubEngine1.runs()
		if len(runs1) != 1 {
			t.Fatalf("stubEngine1 ran %d times", len(runs1))
		}
		caExpectStrings(t, runs1[0].ruleNames, caExpectedStubEngine1RuleNames)
		caExpectEquivalentRunOptions(t, runs1[0].runOptions, f.analyzer.Config().LogFolder(), f.runFolder("stubEngine1"),
			"FixedId", []string{sampleWorkspaceFolder()}, []string{caSample("someFile.cls")}, true)

		runs2 := f.stubEngine2.runs()
		if len(runs2) != 1 {
			t.Fatalf("stubEngine2 ran %d times", len(runs2))
		}
		caExpectStrings(t, runs2[0].ruleNames, caExpectedStubEngine2RuleNames)
		caExpectEquivalentRunOptions(t, runs2[0].runOptions, f.analyzer.Config().LogFolder(), f.runFolder("stubEngine2"),
			"FixedId", []string{sampleWorkspaceFolder()}, []string{caSample("someFile.cls")}, true)
	})

	t.Run("When the workspace provided is one that is not constructed from CodeAnalyzer's createWorkspace method, then it should still work", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		dummyWorkspace := stubWorkspace{}
		_, err := f.analyzer.Run(f.ctx, f.selection, RunOptions{Workspace: dummyWorkspace})
		mustNoErr(t, err)

		runs := f.stubEngine1.runs()
		if len(runs) != 1 {
			t.Fatalf("stubEngine1 ran %d times", len(runs))
		}
		caExpectStrings(t, runs[0].ruleNames, caExpectedStubEngine1RuleNames)
		targets, _ := dummyWorkspace.RawTargets()
		caExpectEquivalentRunOptions(t, runs[0].runOptions, f.analyzer.Config().LogFolder(), f.runFolder("stubEngine1"),
			dummyWorkspace.ID(), dummyWorkspace.RawFilesAndFolders(), targets, true)
		if runs[0].runOptions.IncludeFixes || runs[0].runOptions.IncludeSuggestions {
			t.Errorf("expected IncludeFixes and IncludeSuggestions to be false")
		}
	})

	t.Run("When no rules are selected for an engine, then when running, that engine is skipped", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.selection = f.selectRules("stubEngine1:Recommended")
		f.run()

		runs := f.stubEngine1.runs()
		if len(runs) != 1 {
			t.Fatalf("stubEngine1 ran %d times", len(runs))
		}
		caExpectStrings(t, runs[0].ruleNames, caExpectedStubEngine1RuleNames)
		caExpectEquivalentRunOptions(t, runs[0].runOptions, f.analyzer.Config().LogFolder(), f.runFolder("stubEngine1"),
			"FixedId", []string{testDir}, nil, false)
		if n := len(f.stubEngine2.runs()); n != 0 {
			t.Fatalf("stubEngine2 ran %d times", n)
		}
	})

	t.Run("When zero rules are selected, then all engines should be skipped and returned results contain no violations", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.selection = f.selectRules("doesNotExist")
		results := f.run()

		if len(f.stubEngine1.runs()) != 0 || len(f.stubEngine2.runs()) != 0 {
			t.Fatal("expected no engine to run")
		}
		if results.ViolationCount() != 0 {
			t.Fatalf("violation count = %d", results.ViolationCount())
		}
		caExpectZeroViolations(t, results.ViolationCountOfSeverity)
		if len(results.Violations()) != 0 {
			t.Fatal("expected no violations")
		}
		caExpectStrings(t, results.EngineNames(), []string{})
	})

	t.Run("When an engine did not run, then attempting to get that engine's run results gives an error", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.selection = f.selectRules("stubEngine2")
		results := f.run()

		caExpectStrings(t, results.EngineNames(), []string{"stubEngine2"})
		_, err := results.EngineRunResults("stubEngine1")
		caExpectErrEquals(t, err, getMessage("EngineRunResultsMissing", "stubEngine1"))
		engineResults, err := results.EngineRunResults("stubEngine2")
		mustNoErr(t, err)
		if engineResults == nil {
			t.Fatal("expected results for stubEngine2")
		}
	})

	t.Run("When no zero violations occurred, then results have no violations for the engines that ran", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		overallResults := f.run()

		caExpectStrings(t, overallResults.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		if overallResults.ViolationCount() != 0 {
			t.Fatalf("violation count = %d", overallResults.ViolationCount())
		}
		caExpectZeroViolations(t, overallResults.ViolationCountOfSeverity)
		if len(overallResults.Violations()) != 0 {
			t.Fatal("expected no violations")
		}
		for _, engine := range []struct{ name, version string }{
			{"stubEngine1", "0.0.1"}, {"stubEngine2", "0.1.0"}, {"stubEngine3", "1.0.0"},
		} {
			engineResults, err := overallResults.EngineRunResults(engine.name)
			mustNoErr(t, err)
			if engineResults.EngineName() != engine.name {
				t.Errorf("engine name = %q", engineResults.EngineName())
			}
			if engineResults.EngineVersion() != engine.version {
				t.Errorf("engine version of %s = %q, expected %q", engine.name, engineResults.EngineVersion(), engine.version)
			}
			if engineResults.ViolationCount() != 0 {
				t.Errorf("violation count of %s = %d", engine.name, engineResults.ViolationCount())
			}
			caExpectZeroViolations(t, engineResults.ViolationCountOfSeverity)
			if len(engineResults.Violations()) != 0 {
				t.Errorf("expected no violations for %s", engine.name)
			}
		}
	})

	t.Run("When an engines return violations, then they are correctly included in the run results", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{
			Violations: []engineapi.Violation{sampleViolationForStub1RuleA(), sampleViolationForStub1RuleC()},
		}
		f.stubEngine2.resultsToReturn = engineapi.EngineRunResults{
			Violations: []engineapi.Violation{sampleViolationForStub2RuleC()},
		}
		overallResults := f.run()

		caExpectStrings(t, overallResults.EngineNames(), []string{"stubEngine1", "stubEngine2", "stubEngine3"})
		if overallResults.ViolationCount() != 3 {
			t.Fatalf("violation count = %d", overallResults.ViolationCount())
		}
		caExpectCounts(t, overallResults.ViolationCountOfSeverity, 0, 1, 1, 1, 0)

		engine1Results, err := overallResults.EngineRunResults("stubEngine1")
		mustNoErr(t, err)
		if engine1Results.EngineName() != "stubEngine1" || engine1Results.EngineVersion() != "0.0.1" {
			t.Errorf("unexpected engine name or version: %s %s", engine1Results.EngineName(), engine1Results.EngineVersion())
		}
		if engine1Results.ViolationCount() != 2 {
			t.Fatalf("stubEngine1 violation count = %d", engine1Results.ViolationCount())
		}
		caExpectCounts(t, engine1Results.ViolationCountOfSeverity, 0, 0, 1, 1, 0)
		engine1Violations := engine1Results.Violations()
		if len(engine1Violations) != 2 {
			t.Fatalf("stubEngine1 has %d violations", len(engine1Violations))
		}
		ruleA, err := f.selection.Rule("stubEngine1", "stub1RuleA")
		mustNoErr(t, err)
		if engine1Violations[0].Rule() != ruleA {
			t.Errorf("first violation has rule %s", engine1Violations[0].Rule().Name())
		}
		if engine1Violations[0].Message() != "SomeViolationMessage1" {
			t.Errorf("message = %q", engine1Violations[0].Message())
		}
		locations := engine1Violations[0].CodeLocations()
		if len(locations) != 1 {
			t.Fatalf("%d code locations", len(locations))
		}
		caAssertCodeLocation(t, locations[0], caResolve("test", "config.test.ts"), 3, 6, intp(11), intp(8))
		if !reflect.DeepEqual(engine1Violations[0].PrimaryLocation(), locations[0]) {
			t.Error("primary location differs from the first code location")
		}
		if engine1Violations[0].PrimaryLocationIndex() != 0 {
			t.Errorf("primary location index = %d", engine1Violations[0].PrimaryLocationIndex())
		}
		caExpectStrings(t, engine1Violations[0].ResourceURLs(), []string{"https://example.com/stub1RuleA"})

		ruleC, err := f.selection.Rule("stubEngine1", "stub1RuleC")
		mustNoErr(t, err)
		if engine1Violations[1].Rule() != ruleC {
			t.Errorf("second violation has rule %s", engine1Violations[1].Rule().Name())
		}
		if engine1Violations[1].Message() != "SomeViolationMessage2" {
			t.Errorf("message = %q", engine1Violations[1].Message())
		}
		locations = engine1Violations[1].CodeLocations()
		if len(locations) != 1 {
			t.Fatalf("%d code locations", len(locations))
		}
		caAssertCodeLocation(t, locations[0], caResolve("test", "code-analyzer.test.ts"), 21, 7, intp(25), intp(4))
		if engine1Violations[1].PrimaryLocationIndex() != 0 {
			t.Errorf("primary location index = %d", engine1Violations[1].PrimaryLocationIndex())
		}
		caExpectStrings(t, engine1Violations[1].ResourceURLs(), []string{
			"https://example.com/stub1RuleC",
			"https://example.com/aViolationSpecificUrl1",
			"https://example.com/violationSpecificUrl2",
		})

		engine2Results, err := overallResults.EngineRunResults("stubEngine2")
		mustNoErr(t, err)
		if engine2Results.EngineName() != "stubEngine2" || engine2Results.EngineVersion() != "0.1.0" {
			t.Errorf("unexpected engine name or version: %s %s", engine2Results.EngineName(), engine2Results.EngineVersion())
		}
		if engine2Results.ViolationCount() != 1 {
			t.Fatalf("stubEngine2 violation count = %d", engine2Results.ViolationCount())
		}
		caExpectCounts(t, engine2Results.ViolationCountOfSeverity, 0, 1, 0, 0, 0)
		engine2Violations := engine2Results.Violations()
		if len(engine2Violations) != 1 {
			t.Fatalf("stubEngine2 has %d violations", len(engine2Violations))
		}
		rule2C, err := f.selection.Rule("stubEngine2", "stub2RuleC")
		mustNoErr(t, err)
		if engine2Violations[0].Rule() != rule2C {
			t.Errorf("violation has rule %s", engine2Violations[0].Rule().Name())
		}
		if engine2Violations[0].Message() != "SomeViolationMessage3" {
			t.Errorf("message = %q", engine2Violations[0].Message())
		}
		locations = engine2Violations[0].CodeLocations()
		if len(locations) != 3 {
			t.Fatalf("%d code locations", len(locations))
		}
		caAssertCodeLocation(t, locations[0], caResolve("test", "stubs.ts"), 4, 13, nil, nil)
		caAssertCodeLocation(t, locations[1], caResolve("test", "test-helpers.ts"), 9, 1, nil, nil)
		caAssertCodeLocation(t, locations[2], caResolve("test", "stubs.ts"), 76, 8, nil, nil)
		if !reflect.DeepEqual(engine2Violations[0].PrimaryLocation(), locations[2]) {
			t.Error("primary location differs from the third code location")
		}
		if engine2Violations[0].PrimaryLocationIndex() != 2 {
			t.Errorf("primary location index = %d", engine2Violations[0].PrimaryLocationIndex())
		}
		caExpectStrings(t, engine2Violations[0].ResourceURLs(), []string{})

		all := overallResults.Violations()
		expected := append(append([]*Violation{}, engine1Violations...), engine2Violations...)
		if !reflect.DeepEqual(all, expected) {
			t.Error("overall violations are not the engine violations in engine order")
		}
	})

	// The invalid violation cases each set the results of one engine and
	// expect Run to fail with a message.
	invalidCases := []struct {
		name     string
		modify   func(f *caRunFixture)
		expected string
	}{
		{
			name: "When an engine returns a violation for a rule that was not actually selected, then an error is thrown",
			modify: func(f *caRunFixture) {
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationForStub1RuleC()}}
				f.selection = f.selectRules("stub1RuleA")
			},
			expected: getMessage("EngineReturnedViolationForUnselectedRule", "stubEngine1", "stub1RuleC"),
		},
		{
			name: "When an engine returns a violation that has a primary location index that is too large, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub1RuleC()
				v.PrimaryLocationIndex = 1
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithInvalidPrimaryLocationIndex", "stubEngine1", "stub1RuleC", 1, 1),
		},
		{
			name: "When an engine returns a violation that has a primary location index that is negative, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub2RuleC()
				v.PrimaryLocationIndex = -2
				f.stubEngine2.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithInvalidPrimaryLocationIndex", "stubEngine2", "stub2RuleC", -2, 3),
		},
		{
			name: "When an engine returns a violatoin that has zero code locations, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := engineapi.Violation{
					RuleName:             "stub1RuleC",
					Message:              "SomeViolationMessage2",
					CodeLocations:        []engineapi.CodeLocation{},
					PrimaryLocationIndex: 0,
					ResourceURLs:         []string{"https://example.com/aViolationSpecificUrl1"},
				}
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithEmptyCodeLocationArray", "stubEngine1", "stub1RuleC"),
		},
		{
			name: "When an engine returns a code location file that does not exist, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub2RuleC()
				v.CodeLocations[1].File = "test/doesNotExist"
				f.stubEngine2.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationFileThatDoesNotExist",
				"stubEngine2", "stub2RuleC", caResolve("test", "doesNotExist")),
		},
		{
			name: "When an engine returns a code location file that is a folder, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub2RuleC()
				v.CodeLocations[1].File = "test/test-data"
				f.stubEngine2.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationFileAsFolder",
				"stubEngine2", "stub2RuleC", caResolve("test", "test-data")),
		},
		{
			name: "When an engine returns a code location with a endLine before a startLine, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub1RuleA()
				v.CodeLocations[0].StartLine = 4
				v.CodeLocations[0].EndLine = intp(2)
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationWithEndLineBeforeStartLine", "stubEngine1", "stub1RuleA", 2, 4),
		},
		{
			name: "When an engine returns a code location with equal startLine and endLine with an endColumn before a startColumn, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationForStub1RuleA()
				v.CodeLocations[0].StartLine = 4
				v.CodeLocations[0].StartColumn = 5
				v.CodeLocations[0].EndLine = intp(4)
				v.CodeLocations[0].EndColumn = intp(2)
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationWithEndColumnBeforeStartColumnOnSameLine", "stubEngine1", "stub1RuleA", 2, 5),
		},
		{
			name: "When an engine returns a fix with a code location file that does not exist, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationWithFixes()
				v.Fixes[0].Location.File = "test/doesNotExist"
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationFileThatDoesNotExist",
				"stubEngine1", "stub1RuleA", caResolve("test", "doesNotExist")),
		},
		{
			name: "When an engine returns a fix with an invalid startLine, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationWithFixes()
				v.Fixes[0].Location.StartLine = -1
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", "stubEngine1", "stub1RuleA", "startLine", -1),
		},
		{
			name: "When an engine returns a fix with endLine before startLine, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationWithFixes()
				v.Fixes[0].Location.StartLine = 10
				v.Fixes[0].Location.EndLine = intp(5)
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationWithEndLineBeforeStartLine", "stubEngine1", "stub1RuleA", 5, 10),
		},
		{
			name: "When an engine returns a suggestion with a code location file that does not exist, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationWithSuggestions()
				v.Suggestions[0].Location.File = "test/doesNotExist"
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationFileThatDoesNotExist",
				"stubEngine1", "stub1RuleA", caResolve("test", "doesNotExist")),
		},
		{
			name: "When an engine returns a suggestion with an invalid startColumn, then an error is thrown",
			modify: func(f *caRunFixture) {
				v := sampleViolationWithSuggestions()
				v.Suggestions[0].Location.StartColumn = 0
				f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			},
			expected: getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn", "stubEngine1", "stub1RuleA", "startColumn", 0),
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			f := caNewRunFixture(t, nil)
			tc.modify(f)
			_, err := f.analyzer.Run(f.ctx, f.selection, f.runOptions)
			caExpectErrEquals(t, err, tc.expected)
		})
	}

	// Upstream also has cases with the non-integer values startLine 1.5,
	// startColumn 3.124 and endLine -1.2, which an int cannot hold.  The
	// endLine -1 case stands in for the endLine -1.2 case.
	lineOrColumnCases := []struct {
		startLine, startColumn, endLine, endColumn int
		expectedBadField                           string
		expectedBadValue                           int
	}{
		{-1, 2, 3, 4, "startLine", -1},
		{1, 0, 3, 4, "startColumn", 0},
		{1, 2, -1, 4, "endLine", -1},
		{1, 2, 3, 0, "endColumn", 0},
	}
	for _, tc := range lineOrColumnCases {
		name := "When an engine returns a code location that has an invalid line or column, then an error is thrown: " + tc.expectedBadField + " " + engineapi.JSString(tc.expectedBadValue)
		t.Run(name, func(t *testing.T) {
			f := caNewRunFixture(t, nil)
			v := sampleViolationForStub1RuleA()
			v.CodeLocations[0].StartLine = tc.startLine
			v.CodeLocations[0].StartColumn = tc.startColumn
			v.CodeLocations[0].EndLine = intp(tc.endLine)
			v.CodeLocations[0].EndColumn = intp(tc.endColumn)
			f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
			_, err := f.analyzer.Run(f.ctx, f.selection, f.runOptions)
			caExpectErrEquals(t, err, getMessage("EngineReturnedViolationWithCodeLocationWithInvalidLineOrColumn",
				"stubEngine1", "stub1RuleA", tc.expectedBadField, tc.expectedBadValue))
		})
	}

	t.Run("When an engine returns a code location with an endColumn but no endLine, then the endColumn is simply not used", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		v := sampleViolationForStub1RuleA()
		v.CodeLocations[0].StartLine = 4
		v.CodeLocations[0].StartColumn = 5
		v.CodeLocations[0].EndLine = nil
		v.CodeLocations[0].EndColumn = intp(4)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{v}}
		violations := f.run().Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		location := violations[0].CodeLocations()[0]
		caExpectIntPtr(t, "startLine", location.StartLine(), intp(4))
		caExpectIntPtr(t, "startColumn", location.StartColumn(), intp(5))
		caExpectIntPtr(t, "endLine", location.EndLine(), nil)
		caExpectIntPtr(t, "endColumn", location.EndColumn(), nil)
	})

	t.Run("When an engine returns a violation with fixes, then getFixes returns the correct data", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationWithFixes()}}
		violations := f.run().Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		fixes := violations[0].Fixes()
		if len(fixes) != 1 {
			t.Fatalf("%d fixes", len(fixes))
		}
		if fixes[0].FixedCode() != "const correctedValue = true;" {
			t.Errorf("fixed code = %q", fixes[0].FixedCode())
		}
		caAssertCodeLocation(t, fixes[0].Location(), caResolve("test", "config.test.ts"), 3, 6, intp(3), intp(20))
	})

	t.Run("When an engine returns a violation with suggestions, then getSuggestions returns the correct data", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationWithSuggestions()}}
		violations := f.run().Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		suggestions := violations[0].Suggestions()
		if len(suggestions) != 2 {
			t.Fatalf("%d suggestions", len(suggestions))
		}
		if suggestions[0].Message() != "Consider using a boolean literal instead" {
			t.Errorf("first suggestion = %q", suggestions[0].Message())
		}
		if suggestions[0].Location().File() != caResolve("test", "config.test.ts") {
			t.Errorf("first suggestion file = %q", suggestions[0].Location().File())
		}
		if suggestions[1].Message() != "Consider removing this unused variable" {
			t.Errorf("second suggestion = %q", suggestions[1].Message())
		}
	})

	t.Run("When an engine returns a violation with both fixes and suggestions, then both are accessible", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationWithFixesAndSuggestions()}}
		violations := f.run().Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		if len(violations[0].Fixes()) != 2 {
			t.Errorf("%d fixes", len(violations[0].Fixes()))
		}
		if len(violations[0].Suggestions()) != 1 {
			t.Errorf("%d suggestions", len(violations[0].Suggestions()))
		}
	})

	t.Run("When an engine returns a violation without fixes or suggestions, then getFixes and getSuggestions return empty arrays", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationForStub1RuleA()}}
		violations := f.run().Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		if violations[0].Fixes() == nil || len(violations[0].Fixes()) != 0 {
			t.Errorf("fixes = %#v, expected an empty slice", violations[0].Fixes())
		}
		if violations[0].Suggestions() == nil || len(violations[0].Suggestions()) != 0 {
			t.Errorf("suggestions = %#v, expected an empty slice", violations[0].Suggestions())
		}
	})

	t.Run("When includeFixes and includeSuggestions are specified in RunOptions, they are forwarded to the engine", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationForStub1RuleA()}}
		options := f.runOptions
		options.IncludeFixes = true
		options.IncludeSuggestions = true
		_, err := f.analyzer.Run(f.ctx, f.selection, options)
		mustNoErr(t, err)
		runOptions := f.stubEngine1.runs()[0].runOptions
		if !runOptions.IncludeFixes || !runOptions.IncludeSuggestions {
			t.Errorf("IncludeFixes = %v, IncludeSuggestions = %v", runOptions.IncludeFixes, runOptions.IncludeSuggestions)
		}
	})

	// Upstream expects undefined; the Go options are false when not set.
	t.Run("When includeFixes and includeSuggestions are not specified in RunOptions, they are undefined in the engine run options", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.stubEngine1.resultsToReturn = engineapi.EngineRunResults{Violations: []engineapi.Violation{sampleViolationForStub1RuleA()}}
		f.run()
		runOptions := f.stubEngine1.runs()[0].runOptions
		if runOptions.IncludeFixes || runOptions.IncludeSuggestions {
			t.Errorf("IncludeFixes = %v, IncludeSuggestions = %v", runOptions.IncludeFixes, runOptions.IncludeSuggestions)
		}
	})

	t.Run("When an engine throws an exception when running, then a result is returned with a Critical violation of type UnexpectedError", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.createCodeAnalyzer(nil)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newThrowingEnginePlugin()))
		f.selection = f.selectRules()
		overallResults := f.run()

		caExpectRunDirectory(t, overallResults)
		if overallResults.ViolationCount() != 1 {
			t.Fatalf("violation count = %d", overallResults.ViolationCount())
		}
		if n := overallResults.ViolationCountOfSeverity(SeverityCritical); n != 1 {
			t.Errorf("critical count = %d", n)
		}
		if n := overallResults.ViolationCountOfSeverity(SeverityHigh); n != 0 {
			t.Errorf("high count = %d", n)
		}
		caExpectStrings(t, overallResults.EngineNames(), []string{"throwingEngine"})
		violations := overallResults.Violations()
		if len(violations) != 1 {
			t.Fatalf("%d violations", len(violations))
		}
		engineRunResults, err := overallResults.EngineRunResults("throwingEngine")
		mustNoErr(t, err)
		if engineRunResults.EngineVersion() != "3.0.0" {
			t.Errorf("engine version = %q", engineRunResults.EngineVersion())
		}
		if !reflect.DeepEqual(engineRunResults.Violations(), violations) {
			t.Error("engine violations differ from overall violations")
		}
		caExpectErrorViolation(t, violations[0], newUnexpectedEngineErrorRule("throwingEngine"), "throwingEngine",
			"UnexpectedEngineError", getMessage("UnexpectedEngineErrorRuleDescription", "throwingEngine"), "SomeErrorMessageFromThrowingEngine")
	})

	uninstantiableCases := []struct {
		plugin    func() engineapi.EnginePlugin
		msg       string
		caseLabel string
	}{
		{func() engineapi.EnginePlugin { return throwingPlugin2{} }, "SomeErrorFromDescribeEngineConfig", "error in #describeEngineConfig"},
		{func() engineapi.EnginePlugin { return throwingPlugin3{} }, "SomeErrorFromCreateEngineConfig", "error in #createEngineConfig"},
		{func() engineapi.EnginePlugin { return throwingPlugin4{} }, "SomeErrorFromCreateEngine", "error in #createEngine"},
		{newThrowingEnginePlugin2, "SomeErrorFromDescribeRules", "error in #describeRules"},
	}
	for _, tc := range uninstantiableCases {
		t.Run("When an engine could not be instantiated, running rules produces a Critical violation of type UninstantiableEngineError. Case: "+tc.caseLabel, func(t *testing.T) {
			f := caNewRunFixture(t, nil)
			f.createCodeAnalyzer(nil)
			mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, tc.plugin()))
			f.selection = f.selectRules()
			overallResults := f.run()

			caExpectRunDirectory(t, overallResults)
			if overallResults.ViolationCount() != 1 {
				t.Fatalf("violation count = %d", overallResults.ViolationCount())
			}
			if n := overallResults.ViolationCountOfSeverity(SeverityCritical); n != 1 {
				t.Errorf("critical count = %d", n)
			}
			if n := overallResults.ViolationCountOfSeverity(SeverityHigh); n != 0 {
				t.Errorf("high count = %d", n)
			}
			caExpectStrings(t, overallResults.EngineNames(), []string{"someEngine"})
			violations := overallResults.Violations()
			if len(violations) != 1 {
				t.Fatalf("%d violations", len(violations))
			}
			engineRunResults, err := overallResults.EngineRunResults("someEngine")
			mustNoErr(t, err)
			if engineRunResults.EngineVersion() != "unknown" {
				t.Errorf("engine version = %q", engineRunResults.EngineVersion())
			}
			if !reflect.DeepEqual(engineRunResults.Violations(), violations) {
				t.Error("engine violations differ from overall violations")
			}
			caExpectErrorViolation(t, violations[0], newUninstantiableEngineErrorRule("someEngine"), "someEngine",
				"UninstantiableEngineError", getMessage("UninstantiableEngineErrorRuleDescription", "someEngine"), tc.msg)
		})
	}

	t.Run("When running engines, then the log events should include the start and end of each engine run", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.run()

		logEvents := recorder.logEvents()
		if len(logEvents) < 4 {
			t.Fatalf("%d log events", len(logEvents))
		}
		for _, message := range []string{
			getMessage("RunningEngineWithRules", "stubEngine1", `["stub1RuleA","stub1RuleB","stub1RuleC"]`),
			getMessage("RunningEngineWithRules", "stubEngine2", `["stub2RuleA","stub2RuleC"]`),
			getMessage("FinishedRunningEngine", "stubEngine1"),
			getMessage("FinishedRunningEngine", "stubEngine2"),
		} {
			caExpectLogEvent(t, logEvents, LogEvent{Timestamp: f.timestamp, LogLevel: LogLevelDebug, Message: message})
		}
	})

	t.Run("When running, any core level events that are greater than the user defined level should not be emitted", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.createCodeAnalyzer(caConfigFromObject(t, engineapi.ObjectOf("log_level", float64(LogLevelWarn))))
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.run()
		if n := len(recorder.logEvents()); n != 0 {
			t.Fatalf("%d log events: %v", n, recorder.logEvents())
		}
	})

	t.Run("When running engines, then run progress events are wired up and emitted correctly from the engines", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeEngineRunProgress)
		f.run()

		events := recorder.all()
		if len(events) != 13 {
			t.Fatalf("%d run progress events", len(events))
		}
		byEngine := map[string][]EngineRunProgressEvent{}
		for _, e := range events {
			progress := e.(EngineRunProgressEvent)
			byEngine[progress.EngineName] = append(byEngine[progress.EngineName], progress)
		}
		type progress struct {
			percent float64
			message string
		}
		expected := map[string][]progress{
			// Core and stubEngine1 both emit 0 and 100.
			"stubEngine1": {{0, ""}, {0, ""}, {50, "someProgressMessage"}, {100, ""}, {100, ""}},
			// Only core emits 0 and 100.
			"stubEngine2": {{0, ""}, {5, ""}, {63, ""}, {100, ""}},
			"stubEngine3": {{0, ""}, {5, ""}, {80, ""}, {100, ""}},
		}
		for engineName, expectedEvents := range expected {
			actual := byEngine[engineName]
			if len(actual) != len(expectedEvents) {
				t.Fatalf("%s has %d run progress events, expected %d", engineName, len(actual), len(expectedEvents))
			}
			for i, e := range expectedEvents {
				want := EngineRunProgressEvent{Timestamp: f.timestamp, EngineName: engineName, PercentComplete: e.percent, Message: e.message}
				if actual[i] != want {
					t.Errorf("%s event %d = %+v, expected %+v", engineName, i, actual[i], want)
				}
			}
		}
	})

	t.Run("When running engines, then engine run results events are emitted correctly when the engines complete", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeEngineResults)
		runResults := f.run()

		events := recorder.all()
		if len(events) != 3 {
			t.Fatalf("%d engine results events", len(events))
		}
		for _, engineName := range []string{"stubEngine1", "stubEngine2", "stubEngine3"} {
			engineResults, err := runResults.EngineRunResults(engineName)
			mustNoErr(t, err)
			found := false
			for _, e := range events {
				resultsEvent := e.(EngineResultsEvent)
				if resultsEvent.Timestamp == f.timestamp && resultsEvent.Results == engineResults {
					found = true
				}
			}
			if !found {
				t.Errorf("no engine results event for %s", engineName)
			}
		}
	})

	engineLogCases := []struct {
		name     string
		logLevel LogLevel
		expected []EngineLogEvent
	}{
		{
			name:     "When running engines, then engine-specific log events are wired up and emitted correctly (but only up to debug log level by default) from the engines",
			logLevel: 0,
			expected: []EngineLogEvent{
				{EngineName: "stubEngine2", LogLevel: LogLevelInfo, Message: "someMiscInfoMessageFromStubEngine2"},
				{EngineName: "stubEngine3", LogLevel: LogLevelInfo, Message: "someMiscInfoMessageFromStubEngine3"},
			},
		},
		{
			name:     "When running engines, then engine-specific log events are wired up and emitted fully from the engines when using fine level debugging",
			logLevel: LogLevelFine,
			expected: []EngineLogEvent{
				{EngineName: "stubEngine1", LogLevel: LogLevelFine, Message: "someMiscFineMessageFromStubEngine1"},
				{EngineName: "stubEngine2", LogLevel: LogLevelInfo, Message: "someMiscInfoMessageFromStubEngine2"},
				{EngineName: "stubEngine3", LogLevel: LogLevelInfo, Message: "someMiscInfoMessageFromStubEngine3"},
			},
		},
		{
			name:     "When running engines, then engine-specific log events do not get emitted if they are greater than the user defined log level",
			logLevel: LogLevelError,
			expected: []EngineLogEvent{},
		},
	}
	for _, tc := range engineLogCases {
		t.Run(tc.name, func(t *testing.T) {
			f := caNewRunFixture(t, nil)
			if tc.logLevel != 0 {
				f.createCodeAnalyzer(caConfigFromObject(t, engineapi.ObjectOf("log_level", float64(tc.logLevel))))
				mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, newStubEnginePlugin()))
			}
			recorder := recordEvents(f.analyzer, EventTypeEngineLog)
			f.run()

			actual := recorder.engineLogEvents()
			if len(actual) != len(tc.expected) {
				t.Fatalf("%d engine log events, expected %d: %+v", len(actual), len(tc.expected), actual)
			}
			for _, e := range tc.expected {
				e.Timestamp = f.timestamp
				found := false
				for _, a := range actual {
					if a == e {
						found = true
					}
				}
				if !found {
					t.Errorf("missing engine log event %+v in %+v", e, actual)
				}
			}
		})
	}

	t.Run("When running engines, then engine-level telemetry events are wired up and emitted correctly from the engines", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		recorder := recordEvents(f.analyzer, EventTypeEngineTelemetry)
		f.run()

		events := recorder.all()
		if len(events) != 2 {
			t.Fatalf("%d telemetry events", len(events))
		}
		expected := []struct {
			engineName, eventName string
			data                  map[string]any
		}{
			{"stubEngine1", "Engine1RunKey", map[string]any{"someProperty": float64(1), "someOtherProperty": "abcde", "someThirdProperty": true}},
			{"stubEngine2", "Engine2RunKey", map[string]any{"someProperty": float64(2), "someOtherProperty": "fghij", "someThirdProperty": false}},
		}
		for _, e := range expected {
			found := false
			for _, event := range events {
				te := event.(EngineTelemetryEvent)
				if te.Timestamp == f.timestamp && te.EngineName == e.engineName && te.EventName == e.eventName &&
					te.UUID == "FixedUUID" && reflect.DeepEqual(caPlain(te.Data), e.data) {
					found = true
				}
			}
			if !found {
				t.Errorf("missing telemetry event %s from %s", e.eventName, e.engineName)
			}
		}
	})

	workingFolderCases := []struct {
		name   string
		config func(t *testing.T) *CodeAnalyzerConfig
		root   func(f *caRunFixture) string
	}{
		{
			name:   "When running rules, if no engine errors, then we fully remove the run working folder and its associated engine run folders",
			config: func(*testing.T) *CodeAnalyzerConfig { return nil },
			root:   func(f *caRunFixture) string { return f.runFolder() },
		},
		{
			name: "When running rules, the root_working_folder config property designates where working folders are created",
			config: func(t *testing.T) *CodeAnalyzerConfig {
				return caConfigFromObject(t, engineapi.ObjectOf("root_working_folder", filepath.Join(testDir, "test-data")))
			},
			root: func(f *caRunFixture) string {
				return filepath.Join(testDir, "test-data", "code-analyzer-0", "run-"+engineapi.FormatDateTime(f.clock))
			},
		},
	}
	for _, tc := range workingFolderCases {
		t.Run(tc.name, func(t *testing.T) {
			f := caNewRunFixture(t, tc.config(t))
			f.run()

			root := tc.root(f)
			folders := []string{root, filepath.Join(root, "stubEngine1"), filepath.Join(root, "stubEngine2"), filepath.Join(root, "stubEngine3")}
			created, removed := f.fileSystem.created(), f.fileSystem.removed()
			for _, folder := range folders {
				if !containsStr(created, folder) {
					t.Errorf("%s was not created", folder)
				}
				if !containsStr(removed, folder) {
					t.Errorf("%s was not removed", folder)
				}
				if f.fileSystem.hasFile(folder) {
					t.Errorf("%s still exists", folder)
				}
			}
		})
	}

	t.Run("When running rules, if the top-level preserve_all_working_folders flag is true, all run working folders are preserved and a log is issued", func(t *testing.T) {
		f := caNewRunFixture(t, caConfigFromObject(t, engineapi.ObjectOf("preserve_all_working_folders", true)))
		recorder := recordEvents(f.analyzer, EventTypeLog)
		f.run()

		root := f.runFolder()
		folders := []string{root, filepath.Join(root, "stubEngine1"), filepath.Join(root, "stubEngine2"), filepath.Join(root, "stubEngine3")}
		created, removed := f.fileSystem.created(), f.fileSystem.removed()
		for _, folder := range folders {
			if !containsStr(created, folder) {
				t.Errorf("%s was not created", folder)
			}
			if containsStr(removed, folder) {
				t.Errorf("%s was removed", folder)
			}
			if !f.fileSystem.hasFile(folder) {
				t.Errorf("%s does not exist", folder)
			}
		}
		count := 0
		for _, e := range recorder.logEvents() {
			if e.LogLevel == LogLevelDebug && strings.Contains(e.Message, "all temporary working folders in") && strings.Contains(e.Message, root) {
				count++
			}
		}
		if count != 1 {
			t.Errorf("%d log messages about kept working folders, expected 1", count)
		}
	})

	t.Run("When running rules, if an engine issues an error, then we preserve that run working folder and issue a log pointing to it", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.createCodeAnalyzer(nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, &flexibleEnginePlugin{engines: []engineapi.Engine{&engineWithRunMethodThatIssuesErrorLog{}}}))
		f.selection = f.selectRules("all")
		f.run()

		root := f.runFolder()
		engineFolder := filepath.Join(root, "engineWithRunMethodThatIssuesErrorLog")
		created, removed := f.fileSystem.created(), f.fileSystem.removed()
		for _, folder := range []string{root, engineFolder} {
			if !containsStr(created, folder) {
				t.Errorf("%s was not created", folder)
			}
			if containsStr(removed, folder) {
				t.Errorf("%s was removed", folder)
			}
			if !f.fileSystem.hasFile(folder) {
				t.Errorf("%s does not exist", folder)
			}
		}
		if n := caCountKeptFolderLogs(recorder, engineFolder); n != 1 {
			t.Errorf("%d log messages about keeping %s, expected 1", n, engineFolder)
		}
	})

	t.Run("When running rules, if an engine throws an exception, then we preserve that run working folder and issue a log pointing to it", func(t *testing.T) {
		f := caNewRunFixture(t, nil)
		f.createCodeAnalyzer(nil)
		recorder := recordEvents(f.analyzer, EventTypeLog)
		mustNoErr(t, f.analyzer.AddEnginePlugin(f.ctx, &flexibleEnginePlugin{engines: []engineapi.Engine{
			newThrowingEngine(engineapi.NewConfigObject()),
			newStubEngine2(engineapi.NewConfigObject()),
		}}))
		f.selection = f.selectRules("all")
		f.run()

		root := f.runFolder()
		throwingFolder := filepath.Join(root, "throwingEngine")
		stub2Folder := filepath.Join(root, "stubEngine2")
		created, removed := f.fileSystem.created(), f.fileSystem.removed()
		for _, folder := range []string{root, throwingFolder, stub2Folder} {
			if !containsStr(created, folder) {
				t.Errorf("%s was not created", folder)
			}
		}
		for _, folder := range []string{root, throwingFolder} {
			if containsStr(removed, folder) {
				t.Errorf("%s was removed", folder)
			}
			if !f.fileSystem.hasFile(folder) {
				t.Errorf("%s does not exist", folder)
			}
		}
		if !containsStr(removed, stub2Folder) {
			t.Errorf("%s was not removed", stub2Folder)
		}
		if f.fileSystem.hasFile(stub2Folder) {
			t.Errorf("%s still exists", stub2Folder)
		}
		if n := caCountKeptFolderLogs(recorder, throwingFolder); n != 1 {
			t.Errorf("%d log messages about keeping %s, expected 1", n, throwingFolder)
		}
		if n := caCountKeptFolderLogs(recorder, stub2Folder); n != 0 {
			t.Errorf("%d log messages about keeping %s, expected 0", n, stub2Folder)
		}
	})
}

func caCountKeptFolderLogs(recorder *eventRecorder, folder string) int {
	count := 0
	for _, e := range recorder.logEvents() {
		if e.LogLevel == LogLevelDebug && strings.Contains(e.Message, "the following temporary working folder will not be removed") &&
			strings.HasSuffix(e.Message, folder) {
			count++
		}
	}
	return count
}

func caExpectLogEvent(t *testing.T, events []LogEvent, expected LogEvent) {
	t.Helper()
	for _, e := range events {
		if e == expected {
			return
		}
	}
	t.Errorf("missing log event %+v", expected)
}

func caExpectRunDirectory(t *testing.T, results *RunResults) {
	t.Helper()
	if expected := packageRoot + string(filepath.Separator); results.RunDirectory() != expected {
		t.Errorf("run directory = %q, expected %q", results.RunDirectory(), expected)
	}
}

func caExpectErrorViolation(t *testing.T, violation *Violation, expectedRule *Rule, engineName, ruleName, description, messagePart string) {
	t.Helper()
	rule := violation.Rule()
	if !reflect.DeepEqual(rule, expectedRule) {
		t.Errorf("rule = %+v, expected %+v", rule, expectedRule)
	}
	if rule.Description() != description {
		t.Errorf("rule description = %q", rule.Description())
	}
	if rule.EngineName() != engineName {
		t.Errorf("rule engine name = %q", rule.EngineName())
	}
	if rule.Name() != ruleName {
		t.Errorf("rule name = %q", rule.Name())
	}
	caExpectStrings(t, rule.ResourceURLs(), []string{})
	if rule.SeverityLevel() != SeverityCritical {
		t.Errorf("rule severity = %d", rule.SeverityLevel())
	}
	caExpectStrings(t, rule.Tags(), []string{})
	if !reflect.DeepEqual(violation.PrimaryLocation(), undefinedCodeLocation()) {
		t.Errorf("primary location = %+v", violation.PrimaryLocation())
	}
	if violation.PrimaryLocationIndex() != 0 {
		t.Errorf("primary location index = %d", violation.PrimaryLocationIndex())
	}
	if !reflect.DeepEqual(violation.CodeLocations(), []CodeLocation{undefinedCodeLocation()}) {
		t.Errorf("code locations = %+v", violation.CodeLocations())
	}
	if !strings.Contains(violation.Message(), messagePart) {
		t.Errorf("message %q does not contain %q", violation.Message(), messagePart)
	}
}
