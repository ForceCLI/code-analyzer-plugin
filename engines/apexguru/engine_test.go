package apexguru

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type engineHarness struct {
	api    *fakeAPI
	clock  *fakeClock
	orgs   *orgRecorder
	events *eventRecorder
	engine *Engine
}

func newEngineHarness(t *testing.T, config Config) *engineHarness {
	h := &engineHarness{api: newFakeAPI(t), clock: newFakeClock(), events: &eventRecorder{}}
	h.orgs = &orgRecorder{org: h.api.org()}
	h.engine = NewEngine(config, h.orgs.provide,
		WithHTTPClient(h.api.server.Client()),
		WithSFAPBaseURL(h.api.sfapBaseURL()),
		withClock(h.clock))
	h.engine.OnEvent(h.events.listen)
	return h
}

// workspaceOf returns a workspace of root that targets the given paths
// under root, or all of root when no paths are given.
func workspaceOf(root string, targets ...string) *engineapi.Workspace {
	var absTargets []string
	for _, target := range targets {
		absTargets = append(absTargets, filepath.Join(root, filepath.FromSlash(target)))
	}
	return engineapi.NewWorkspace("test-workspace", []string{root}, absTargets, nil)
}

func (h *engineHarness) run(t *testing.T, workspace *engineapi.Workspace, rules []string, includeSuggestions bool) engineapi.EngineRunResults {
	t.Helper()
	results, err := h.engine.RunRules(context.Background(), rules, engineapi.RunOptions{
		Workspace:          workspace,
		LogFolder:          t.TempDir(),
		WorkingFolder:      t.TempDir(),
		IncludeSuggestions: includeSuggestions,
	})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

func (h *engineHarness) succeedWith(violations ...map[string]any) {
	report := []any{}
	for _, v := range violations {
		report = append(report, v)
	}
	h.api.poll = respond(ok(pollBody("scan-123", "SUCCEEDED", report, nil, nil)))
}

func violation(rule string, line int, file string) map[string]any {
	return map[string]any{
		"rule":                 rule,
		"message":              rule + " message",
		"locations":            []any{map[string]any{"startLine": line, "file": file}},
		"primaryLocationIndex": 0,
		"severity":             1,
		"resources":            []any{},
	}
}

func ruleNames(violations []engineapi.Violation) []string {
	names := []string{}
	for _, v := range violations {
		names = append(names, v.RuleName)
	}
	return names
}

func TestEngineNameAndVersion(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	if h.engine.Name() != "apexguru" {
		t.Errorf("Name() = %q", h.engine.Name())
	}
	if v, err := h.engine.EngineVersion(context.Background()); err != nil || v != "0.44.0" {
		t.Errorf("EngineVersion() = %q, %v", v, err)
	}
}

func TestDescribeRules(t *testing.T) {
	jsRoot := writeFiles(t, "js/app.js", "js/utils.js", "css/styles.css")
	clsRoot := writeFiles(t, "classes/Account.cls", "js/app.js")
	triggerRoot := writeFiles(t, "triggers/AccountTrigger.trigger", "js/app.js")
	tests := []struct {
		name      string
		workspace *engineapi.Workspace
		wantRules bool
	}{
		{"no workspace", nil, true},
		{"workspace without Apex files", workspaceOf(jsRoot), false},
		{"workspace with a class", workspaceOf(clsRoot), true},
		{"workspace with a trigger", workspaceOf(triggerRoot), true},
		{"workspace whose targets have no Apex files", workspaceOf(clsRoot, "js/app.js"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEngineHarness(t, DefaultConfig)
			rules, err := h.engine.DescribeRules(context.Background(), engineapi.DescribeOptions{
				LogFolder:     "/tmp/logs",
				WorkingFolder: "/tmp/working",
				Workspace:     tt.workspace,
			})
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantRules {
				if !reflect.DeepEqual(rules, Rules()) {
					t.Errorf("rules = %v", rules)
				}
			} else {
				if rules == nil || len(rules) != 0 {
					t.Errorf("rules = %v, want an empty list", rules)
				}
				if !containsString(h.events.logs(engineapi.LogLevelDebug), "No Apex files in target set. Returning no ApexGuru rules.") {
					t.Errorf("debug logs = %q", h.events.logs(engineapi.LogLevelDebug))
				}
			}
			if got := h.events.describeProgress(); !reflect.DeepEqual(got, []float64{0, 100}) {
				t.Errorf("progress = %v", got)
			}
			// Describing the rules does not authenticate.
			if len(h.orgs.calls) != 0 || len(h.api.records) != 0 {
				t.Errorf("describing rules contacted the org: %v", h.orgs.calls)
			}
		})
	}
}

func TestRunRulesWithoutRules(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	results := h.run(t, workspaceOf(writeFiles(t, "Test.cls")), []string{}, false)
	if results.Violations == nil || len(results.Violations) != 0 || results.Insights != nil {
		t.Errorf("results = %+v", results)
	}
	if len(h.orgs.calls) != 0 || len(h.api.records) != 0 {
		t.Error("the engine contacted the org")
	}
}

func TestRunRulesScansTheTargetedApexFiles(t *testing.T) {
	tests := []struct {
		name        string
		files       []string
		targets     []string
		wantEntries []string
	}{
		{"one class", []string{"Test.cls"}, nil, []string{"Test.cls"}},
		{"a trigger", []string{"triggers/AccountTrigger.trigger"}, nil, []string{"triggers/AccountTrigger.trigger"}},
		{
			"classes and triggers",
			[]string{"classes/Test.cls", "triggers/AccountTrigger.trigger"},
			nil,
			[]string{"classes/Test.cls", "triggers/AccountTrigger.trigger"},
		},
		{
			"non-Apex files are left out",
			[]string{"classes/Test.cls", "README.md", "lwc/foo/foo.js"},
			nil,
			[]string{"classes/Test.cls"},
		},
		{
			"only targeted files",
			[]string{"classes/Test.cls", "classes/Other.cls"},
			[]string{"classes/Test.cls"},
			[]string{"classes/Test.cls"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEngineHarness(t, DefaultConfig)
			root := writeFiles(t, tt.files...)
			results := h.run(t, workspaceOf(root, tt.targets...), []string{"SoqlInALoop"}, false)
			if !reflect.DeepEqual(h.orgs.calls, []string{""}) {
				t.Errorf("provider calls = %q", h.orgs.calls)
			}
			if got := h.api.submittedZipEntries(t); !reflect.DeepEqual(got, tt.wantEntries) {
				t.Errorf("zip entries = %v, want %v", got, tt.wantEntries)
			}
			if s := jsonOf(t, results.Insights); s != `{"status":"completed","analysisMode":"full"}` {
				t.Errorf("insights = %s", s)
			}
		})
	}
}

func TestRunRulesPassesTargetOrg(t *testing.T) {
	config := DefaultConfig
	config.TargetOrg = "my-org"
	h := newEngineHarness(t, config)
	h.run(t, workspaceOf(writeFiles(t, "Test.cls")), []string{"SoqlInALoop"}, false)
	if !reflect.DeepEqual(h.orgs.calls, []string{"my-org"}) {
		t.Errorf("provider calls = %q", h.orgs.calls)
	}
}

func TestRunRulesSkips(t *testing.T) {
	unavailable := "Code Analyzer skipped ApexGuru scan because the service is unavailable right now. " +
		"Try again later. If the issue persists, contact Salesforce Support."
	noDefaultOrg := "Code Analyzer skipped ApexGuru scan because no default org is set. " +
		"To continue, do one of the following:\n" +
		"  1. Set a default org: sf config set target-org <org-alias>\n" +
		"  2. Run the scan with a target org: sf code-analyzer run --target-org <org-alias> ...\n" +
		"  3. Authenticate to your org: sf org login web"
	invalidSession := "Code Analyzer skipped ApexGuru scan because your org session is invalid or expired. (401 Unauthorized: invalid session).\n" +
		"Re-authenticate: sf org login web\n" +
		"Then run the scan again."
	tests := []struct {
		name            string
		setup           func(h *engineHarness)
		wantCode        string
		wantMessage     string
		wantRemediation string
		wantNoScan      bool
	}{
		{
			name:            "no org",
			setup:           func(h *engineHarness) { h.orgs.err = errors.New("no org") },
			wantCode:        "NO_ORG_CONNECTION",
			wantMessage:     noDefaultOrg,
			wantRemediation: "Please authenticate with 'sf org login web' or pass --target-org",
			wantNoScan:      true,
		},
		{
			name:            "no org with the provider's message",
			setup:           func(h *engineHarness) { h.orgs.err = &OrgError{Message: "No default org found"} },
			wantCode:        "NO_ORG_CONNECTION",
			wantMessage:     "No default org found",
			wantRemediation: "Please authenticate with 'sf org login web' or pass --target-org",
			wantNoScan:      true,
		},
		{
			name: "expired session",
			setup: func(h *engineHarness) {
				h.api.jwt = respond(cannedResponse{401, `{"message":"Invalid session ID sent, unable to establish login session"}`})
			},
			wantCode:    "INVALID_SESSION",
			wantMessage: invalidSession,
			wantNoScan:  true,
		},
		{
			name: "service unavailable",
			setup: func(h *engineHarness) {
				h.api.poll = respond(cannedResponse{503, "<html><body>Service down</body></html>"})
			},
			wantCode:    "API_UNAVAILABLE",
			wantMessage: unavailable,
		},
		{
			name:        "gateway timeout on submit",
			setup:       func(h *engineHarness) { h.api.submit = respond(cannedResponse{504, ""}) },
			wantCode:    "API_UNAVAILABLE",
			wantMessage: unavailable,
		},
		{
			name: "scan timeout",
			setup: func(h *engineHarness) {
				h.clock.timeout = make(chan time.Time, 1)
				h.clock.timeout <- time.Now()
				h.api.poll = respond(ok(strings.ReplaceAll(pollRunningBodyFormat, "%s", "scan-123")))
			},
			wantCode: "SCAN_TIMEOUT",
			wantMessage: "Code Analyzer skipped ApexGuru scan because the workspace scan timed out after 300 seconds. " +
				"Increase the timeout setting in the Code Analyzer configuration file.",
		},
		{
			name: "unexpected error",
			setup: func(h *engineHarness) {
				h.api.poll = respond(ok(pollBody("scan-123", "FAILED", nil, nil, ptr("Unexpected internal failure"))))
			},
			wantCode:        "UNEXPECTED_ERROR",
			wantMessage:     "An unexpected error occurred: Polling failed: Scan failed: Unexpected internal failure",
			wantRemediation: "An unexpected error occurred. Please try again or file a support ticket if the issue persists.",
		},
		{
			name:            "network error",
			setup:           func(h *engineHarness) { h.engine.service.http.client.Transport = failingTransport{} },
			wantCode:        "NO_ORG_CONNECTION",
			wantMessage:     "Org JWT minting failed: fetch failed",
			wantRemediation: "Please authenticate with 'sf org login web' or pass --target-org",
			wantNoScan:      true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEngineHarness(t, DefaultConfig)
			tt.setup(h)
			results := h.run(t, workspaceOf(writeFiles(t, "Test.cls")), []string{"SoqlInALoop"}, false)
			if results.Violations == nil || len(results.Violations) != 0 {
				t.Errorf("violations = %v", results.Violations)
			}
			want := jsonOf(t, engineapi.ObjectOf("status", "skipped", "error", engineapi.ObjectOf(
				"code", tt.wantCode, "message", tt.wantMessage, "remediation", tt.wantRemediation)))
			if got := jsonOf(t, results.Insights); got != want {
				t.Errorf("insights = %s\nwant %s", got, want)
			}
			if !containsString(h.events.logs(engineapi.LogLevelWarn), tt.wantMessage) {
				t.Errorf("warnings = %q", h.events.logs(engineapi.LogLevelWarn))
			}
			if !containsFloat(h.events.runProgress(), 100) {
				t.Errorf("progress = %v", h.events.runProgress())
			}
			if tt.wantNoScan && len(h.api.requests()) != 0 {
				t.Errorf("the engine scanned after the authentication failed")
			}
		})
	}
}

func TestIsAPIUnavailableError(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{"connect ECONNREFUSED 127.0.0.1:443", true},
		{"Request timeout after 300000ms", true},
		{"getaddrinfo ENOTFOUND api.salesforce.com", true},
		{"socket hang up", true},
		{"Network unreachable", true},
		{"Polling failed: 502 Bad Gateway", true},
		{"Unexpected internal failure", false},
		{"Failed to submit scan: fetch failed", false},
	}
	for _, tt := range tests {
		if got := isAPIUnavailableError(errors.New(tt.message)); got != tt.want {
			t.Errorf("isAPIUnavailableError(%q) = %v, want %v", tt.message, got, tt.want)
		}
	}
}

func TestIsInvalidSessionError(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{"Org JWT minting failed: Failed to mint Org JWT: 401 Unauthorized. Response: x", true},
		{"INVALID SESSION", true},
		{"Bad Session ID", true},
		{"Org JWT minting failed: fetch failed", false},
	}
	for _, tt := range tests {
		if got := isInvalidSessionError(errors.New(tt.message)); got != tt.want {
			t.Errorf("isInvalidSessionError(%q) = %v, want %v", tt.message, got, tt.want)
		}
	}
}

func TestRunRulesWithoutApexFiles(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	results := h.run(t, workspaceOf(writeFiles(t, "Test.js", "Test.java")), []string{"SoqlInALoop"}, false)
	if results.Violations == nil || len(results.Violations) != 0 || results.Insights != nil {
		t.Errorf("results = %+v", results)
	}
	if len(h.api.requests()) != 0 {
		t.Error("the engine submitted a scan")
	}
}

func TestRunRulesWithoutWorkspaceRoot(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	root := writeFiles(t, "Test.cls")
	workspace := engineapi.NewWorkspace("test-workspace", []string{}, []string{filepath.Join(root, "Test.cls")}, nil)
	_, err := h.engine.RunRules(context.Background(), []string{"SoqlInALoop"}, engineapi.RunOptions{Workspace: workspace})
	if err == nil || !strings.Contains(err.Error(), "ApexGuru requires a common workspace root") {
		t.Errorf("error = %v", err)
	}
}

func TestRunRulesViolations(t *testing.T) {
	tests := []struct {
		name               string
		files              []string
		targets            []string
		rules              []string
		includeSuggestions bool
		report             []map[string]any
		wantRules          []string
		wantFiles          []string
		wantWarnings       []string
		check              func(t *testing.T, root string, violations []engineapi.Violation)
	}{
		{
			name:  "keeps the violations of the selected rules",
			files: []string{"classes/Test.cls"},
			rules: []string{"SoqlInALoop", "DmlInALoop"},
			report: []map[string]any{
				violation("SoqlInALoop", 10, "classes/Test.cls"),
				violation("DmlInALoop", 20, "classes/Test.cls"),
				violation("SoqlWithWildcardFilter", 30, "classes/Test.cls"),
			},
			wantRules: []string{"SoqlInALoop", "DmlInALoop"},
			wantFiles: []string{"classes/Test.cls", "classes/Test.cls"},
		},
		{
			name:      "reports unknown rules under apexguru-other",
			files:     []string{"classes/Test.cls"},
			rules:     []string{"apexguru-other", "SoqlInALoop"},
			report:    []map[string]any{violation("BrandNewRule", 3, "classes/Test.cls")},
			wantRules: []string{"apexguru-other"},
			wantFiles: []string{"classes/Test.cls"},
		},
		{
			name:  "includes suggestions when asked",
			files: []string{"classes/Test.cls"},
			rules: []string{"SoqlInALoop"},
			report: []map[string]any{func() map[string]any {
				v := violation("SoqlInALoop", 10, "classes/Test.cls")
				v["suggestions"] = []any{map[string]any{
					"location": map[string]any{"startLine": 10, "file": "classes/Test.cls"},
					"message":  "// Move query outside loop\nList<Account> accounts = [SELECT Id FROM Account];",
				}}
				return v
			}()},
			includeSuggestions: true,
			wantRules:          []string{"SoqlInALoop"},
			wantFiles:          []string{"classes/Test.cls"},
			check: func(t *testing.T, root string, violations []engineapi.Violation) {
				want := []engineapi.Suggestion{{
					Location: engineapi.CodeLocation{File: filepath.Join(root, "classes/Test.cls"), StartLine: 10, StartColumn: 1},
					Message:  "// Move query outside loop\nList<Account> accounts = [SELECT Id FROM Account];",
				}}
				if !reflect.DeepEqual(violations[0].Suggestions, want) {
					t.Errorf("suggestions = %+v", violations[0].Suggestions)
				}
			},
		},
		{
			name:  "leaves out suggestions unless asked",
			files: []string{"Test.cls"},
			rules: []string{"SoqlInALoop"},
			report: []map[string]any{func() map[string]any {
				v := violation("SoqlInALoop", 10, "Test.cls")
				v["suggestions"] = []any{map[string]any{"location": map[string]any{"startLine": 10}, "message": "x"}}
				return v
			}()},
			wantRules: []string{"SoqlInALoop"},
			wantFiles: []string{"Test.cls"},
			check: func(t *testing.T, root string, violations []engineapi.Violation) {
				if violations[0].Suggestions != nil {
					t.Errorf("suggestions = %+v", violations[0].Suggestions)
				}
			},
		},
		{
			name:      "resolves a returned path against the workspace root",
			files:     []string{"Test.cls", "force-app/main/default/classes/Test.cls"},
			targets:   []string{"Test.cls"},
			rules:     []string{"SoqlInALoop"},
			report:    []map[string]any{violation("SoqlInALoop", 10, "force-app/main/default/classes/Test.cls")},
			wantRules: []string{"SoqlInALoop"},
			wantFiles: []string{"force-app/main/default/classes/Test.cls"},
		},
		{
			name:      "finds the zipped file when the service strips a common leading folder",
			files:     []string{"unpackaged/config/foo/classes/Bar.cls"},
			rules:     []string{"SoqlInALoop"},
			report:    []map[string]any{violation("SoqlInALoop", 5, "config/foo/classes/Bar.cls")},
			wantRules: []string{"SoqlInALoop"},
			wantFiles: []string{"unpackaged/config/foo/classes/Bar.cls"},
		},
		{
			name:    "drops violations in files that do not exist",
			files:   []string{"Test.cls", "force-app/main/default/classes/Real.cls"},
			targets: []string{"Test.cls"},
			rules:   []string{"SoqlInALoop"},
			report: []map[string]any{
				violation("SoqlInALoop", 10, "force-app/main/default/classes/Real.cls"),
				violation("SoqlInALoop", 20, "force-app/main/default/classes/Foo.InnerHelper.cls"),
			},
			wantRules:    []string{"SoqlInALoop"},
			wantFiles:    []string{"force-app/main/default/classes/Real.cls"},
			wantWarnings: []string{"Dropping SoqlInALoop violation: primary location file does not exist on disk: {root}/force-app/main/default/classes/Foo.InnerHelper.cls"},
		},
		{
			name:  "drops violations without a valid primary location",
			files: []string{"Test.cls"},
			rules: []string{"SoqlInALoop"},
			report: []map[string]any{func() map[string]any {
				v := violation("SoqlInALoop", 10, "Test.cls")
				v["primaryLocationIndex"] = 1
				return v
			}()},
			wantRules:    []string{},
			wantWarnings: []string{"Dropping SoqlInALoop violation: primary location file does not exist on disk: (missing)"},
		},
		{
			name:  "converts every location",
			files: []string{"classes/A.cls", "classes/B.cls"},
			rules: []string{"SoqlInALoopOneHop"},
			report: []map[string]any{{
				"rule":    "SoqlInALoopOneHop",
				"message": "one hop",
				"locations": []any{
					map[string]any{"startLine": 4, "startColumn": 9, "endLine": 6, "endColumn": 2, "comment": "loop", "file": "classes/A.cls"},
					map[string]any{"startLine": 12, "file": "B.cls"},
					map[string]any{"startLine": 1},
				},
				"primaryLocationIndex": 1,
				"resources":            []any{"https://example.com/a"},
			}},
			wantRules: []string{"SoqlInALoopOneHop"},
			check: func(t *testing.T, root string, violations []engineapi.Violation) {
				want := engineapi.Violation{
					RuleName: "SoqlInALoopOneHop",
					Message:  "one hop",
					CodeLocations: []engineapi.CodeLocation{
						{File: filepath.Join(root, "classes/A.cls"), StartLine: 4, StartColumn: 9, EndLine: engineapi.Int(6), EndColumn: engineapi.Int(2), Comment: "loop"},
						{File: filepath.Join(root, "classes/B.cls"), StartLine: 12, StartColumn: 1},
						{File: filepath.Join(root, "classes/B.cls"), StartLine: 1, StartColumn: 1},
					},
					PrimaryLocationIndex: 1,
					ResourceURLs:         []string{"https://example.com/a"},
				}
				if !reflect.DeepEqual(violations[0], want) {
					t.Errorf("violation = %+v\nwant %+v", violations[0], want)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEngineHarness(t, DefaultConfig)
			root := writeFiles(t, tt.files...)
			h.succeedWith(tt.report...)
			results := h.run(t, workspaceOf(root, tt.targets...), tt.rules, tt.includeSuggestions)
			if got := ruleNames(results.Violations); !reflect.DeepEqual(got, tt.wantRules) {
				t.Errorf("rules = %v, want %v", got, tt.wantRules)
			}
			if tt.wantFiles != nil {
				var files []string
				for _, v := range results.Violations {
					files = append(files, v.CodeLocations[v.PrimaryLocationIndex].File)
				}
				var want []string
				for _, f := range tt.wantFiles {
					want = append(want, filepath.Join(root, filepath.FromSlash(f)))
				}
				if !reflect.DeepEqual(files, want) {
					t.Errorf("files = %v, want %v", files, want)
				}
			}
			for _, warning := range tt.wantWarnings {
				warning = strings.ReplaceAll(warning, "{root}", root)
				if !containsString(h.events.logs(engineapi.LogLevelWarn), warning) {
					t.Errorf("warnings = %q, want %q", h.events.logs(engineapi.LogLevelWarn), warning)
				}
			}
			if tt.check != nil && len(results.Violations) > 0 {
				tt.check(t, root, results.Violations)
			}
		})
	}
}

func TestRunRulesDiagnosticLogs(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	root := writeFiles(t, "classes/Test.cls")
	noFile := violation("DmlInALoop", 7, "")
	delete(noFile["locations"].([]any)[0].(map[string]any), "file")
	h.succeedWith(violation("SoqlInALoop", 10, "classes/Test.cls"), noFile)
	h.run(t, workspaceOf(root), []string{"SoqlInALoop"}, false)
	fine := h.events.logs(engineapi.LogLevelFine)
	wantZipping := `[apexguru-diag] Zipping 1 file(s) for SFAP: ["` + filepath.Join(root, "classes/Test.cls") + `"]`
	wantRaw := `[apexguru-diag] Raw SFAP violation paths (2): [{"rule":"SoqlInALoop","file":"classes/Test.cls","startLine":10},{"rule":"DmlInALoop","startLine":7}]`
	for _, want := range []string{wantZipping, wantRaw} {
		if !containsString(fine, want) {
			t.Errorf("fine logs = %q, want %q", fine, want)
		}
	}
}

func TestRunRulesInsights(t *testing.T) {
	metadata := `{"analysis_mode":"full","files_scanned":1,"violation_breakdown":{"SoqlInALoop":1},"violation_count":1,"report_generated_ms":1234567890}`
	tests := []struct {
		name string
		poll string
		want string
	}{
		{
			name: "with analysis mode and scan metadata",
			poll: pollBody("scan-123", "SUCCEEDED", []any{}, &metadata, nil),
			want: `{"status":"completed","analysisMode":"full","scan":` + metadata + `}`,
		},
		{
			name: "without analysis mode or scan metadata",
			poll: `{"status":"SUCCEEDED","report":null,"analysisMode":null}`,
			want: `{"status":"completed"}`,
		},
		{
			name: "with an empty analysis mode",
			poll: `{"status":"SUCCEEDED","analysisMode":"","scanMetadata":{}}`,
			want: `{"status":"completed","scan":{}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEngineHarness(t, DefaultConfig)
			h.api.poll = respond(ok(tt.poll))
			results := h.run(t, workspaceOf(writeFiles(t, "Test.cls")), []string{"SoqlInALoop"}, false)
			if got := jsonOf(t, results.Insights); got != tt.want {
				t.Errorf("insights = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestRunRulesProgress(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	h.run(t, workspaceOf(writeFiles(t, "Test.cls")), []string{"SoqlInALoop"}, false)
	if got := h.events.runProgress(); !reflect.DeepEqual(got, []float64{0, 100}) {
		t.Errorf("progress = %v", got)
	}
}

func TestRunRulesCancelled(t *testing.T) {
	h := newEngineHarness(t, DefaultConfig)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := h.engine.RunRules(ctx, []string{"SoqlInALoop"}, engineapi.RunOptions{Workspace: workspaceOf(writeFiles(t, "Test.cls"))})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}
