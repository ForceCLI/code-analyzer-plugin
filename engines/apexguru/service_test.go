package apexguru

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type serviceHarness struct {
	api      *fakeAPI
	clock    *fakeClock
	orgs     *orgRecorder
	logs     []string
	progress []float64
	service  *service
	root     string
}

func newServiceHarness(t *testing.T) *serviceHarness {
	h := &serviceHarness{api: newFakeAPI(t), clock: newFakeClock()}
	h.orgs = &orgRecorder{org: h.api.org()}
	h.root = writeFiles(t, "classes/Test.cls", "classes/Test.cls-meta.xml", "triggers/T.trigger", "lwc/a/a.js")
	log := func(level engineapi.LogLevel, message string) {
		h.logs = append(h.logs, level.String()+": "+message)
	}
	h.service = newService(DefaultConfig, h.orgs.provide, log, buildOptions([]Option{
		WithHTTPClient(h.api.server.Client()),
		WithSFAPBaseURL(h.api.sfapBaseURL()),
		withClock(h.clock),
	}))
	return h
}

func (h *serviceHarness) scan(t *testing.T) (scanResult, error) {
	t.Helper()
	if err := h.service.initialize(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	return h.service.scanWorkspace(context.Background(), h.root, []string{h.root})
}

func TestServiceInitialize(t *testing.T) {
	for _, targetOrg := range []string{"myorg", ""} {
		h := newServiceHarness(t)
		if err := h.service.initialize(context.Background(), targetOrg); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.orgs.calls, []string{targetOrg}) {
			t.Errorf("provider calls = %q, want [%q]", h.orgs.calls, targetOrg)
		}
		if n := len(h.api.requestsTo("/ide/auth")); n != 1 {
			t.Errorf("target org %q: %d JWT requests, want 1", targetOrg, n)
		}
	}
}

func TestScanWorkspace(t *testing.T) {
	soqlInLoop := []map[string]any{{
		"rule":                 "SoqlInALoop",
		"message":              "SOQL in loop",
		"locations":            []any{map[string]any{"startLine": 10, "file": "classes/Test.cls"}},
		"primaryLocationIndex": 0,
		"resources":            []any{},
		"severity":             1,
	}}
	wantSoqlInLoop := []apexGuruViolation{{
		Rule:                 ptr("SoqlInALoop"),
		Message:              "SOQL in loop",
		Locations:            []apexGuruLocation{{StartLine: ptr(10.0), File: ptr("classes/Test.cls")}},
		PrimaryLocationIndex: ptr(0.0),
		Resources:            []string{},
		Severity:             ptr(1.0),
	}}
	dmlInLoop := []map[string]any{{
		"rule":                 "DmlInALoop",
		"message":              "DML in loop",
		"locations":            []any{map[string]any{"startLine": 20, "file": "classes/Controller.cls"}},
		"primaryLocationIndex": 0,
		"resources":            []any{},
		"severity":             2,
	}}
	metadata := `{"analysis_mode":"full","files_scanned":1,"violation_breakdown":{"SoqlInALoop":1},"violation_count":1,"report_generated_ms":1234567890}`
	emptyMetadata := `{"analysis_mode":"full","files_scanned":1,"violation_breakdown":{},"violation_count":0,"report_generated_ms":5}`

	tests := []struct {
		name           string
		resolve        []cannedResponse
		submit         []cannedResponse
		poll           []cannedResponse
		wantViolations []apexGuruViolation
		wantMetadata   string
		wantMode       any
		wantErr        string
		wantRequests   int
		wantSleeps     []time.Duration
		wantWarning    string
	}{
		{
			name:           "returns the violations",
			poll:           []cannedResponse{ok(pollBody("scan-123", "SUCCEEDED", soqlInLoop, &metadata, nil))},
			wantViolations: wantSoqlInLoop,
			wantMetadata:   metadata,
			wantMode:       "full",
			wantRequests:   3,
		},
		{
			name:   "polls until the scan succeeds",
			submit: []cannedResponse{ok(submitBody("scan-456"))},
			poll: []cannedResponse{
				ok(`{"scanId":"scan-456","status":"RUNNING","analysisMode":"full","createdMs":1,"updatedMs":1,"processingStartMs":1,"processingEndMs":null,"scanMetadata":null,"report":null,"reportS3Key":null,"message":null}`),
				ok(pollBody("scan-456", "SUCCEEDED", dmlInLoop, nil, nil)),
			},
			wantViolations: []apexGuruViolation{{
				Rule:                 ptr("DmlInALoop"),
				Message:              "DML in loop",
				Locations:            []apexGuruLocation{{StartLine: ptr(20.0), File: ptr("classes/Controller.cls")}},
				PrimaryLocationIndex: ptr(0.0),
				Resources:            []string{},
				Severity:             ptr(2.0),
			}},
			wantMode:     "full",
			wantRequests: 4,
			wantSleeps:   []time.Duration{2 * time.Second},
		},
		{
			name:    "fails when the scan fails",
			poll:    []cannedResponse{ok(pollBody("scan-789", "FAILED", nil, nil, ptr("Analysis failed due to invalid Apex syntax")))},
			wantErr: "Polling failed: Scan failed: Analysis failed due to invalid Apex syntax",
		},
		{
			name:    "fails when the scan fails without a message",
			poll:    []cannedResponse{ok(pollBody("scan-789", "FAILED", nil, nil, nil))},
			wantErr: "Polling failed: Scan failed: Unknown error",
		},
		{
			name:    "fails when the submit fails",
			submit:  []cannedResponse{{401, "Unauthorized"}},
			wantErr: "Failed to submit scan: 401 Unauthorized: Unauthorized",
		},
		{
			name:         "continues without the production org id when the org resolve fails",
			resolve:      []cannedResponse{{403, "Forbidden"}},
			poll:         []cannedResponse{ok(pollBody("scan-no-org", "SUCCEEDED", nil, nil, nil))},
			wantMode:     "full",
			wantRequests: 3,
			wantWarning:  "Warn: Failed to resolve production org id: 403 Forbidden: Forbidden",
		},
		{
			name:         "continues without the production org id when the org resolve has none",
			resolve:      []cannedResponse{ok(`{"productionOrgId":null}`)},
			wantMode:     "full",
			wantRequests: 3,
			wantWarning:  "Warn: Failed to resolve production org id: Org resolve response missing productionOrgId field",
		},
		{
			name:    "fails when a poll returns an HTTP error",
			poll:    []cannedResponse{{500, "Internal Server Error"}},
			wantErr: "Polling failed: 500 Internal Server Error: Internal Server Error",
		},
		{
			name:           "returns no violations from an empty report",
			poll:           []cannedResponse{ok(pollBody("scan-empty", "SUCCEEDED", []any{}, &emptyMetadata, nil))},
			wantViolations: []apexGuruViolation{},
			wantMetadata:   emptyMetadata,
			wantMode:       "full",
		},
		{
			name:           "returns no violations from a null report",
			poll:           []cannedResponse{ok(pollBody("scan-null-report", "SUCCEEDED", nil, nil, nil))},
			wantViolations: []apexGuruViolation{},
			wantMode:       "full",
		},
		{
			name:    "fails on a report that is not base64 JSON",
			poll:    []cannedResponse{ok(`{"status":"SUCCEEDED","report":"bm90IGpzb24="}`)},
			wantErr: "Failed to decode report: ",
		},
		{
			name:    "fails on a poll response that is not JSON",
			poll:    []cannedResponse{ok(`<html>`)},
			wantErr: "Polling failed: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newServiceHarness(t)
			if tt.resolve != nil {
				h.api.resolve = respond(tt.resolve...)
			}
			if tt.submit != nil {
				h.api.submit = respond(tt.submit...)
			}
			if tt.poll != nil {
				h.api.poll = respond(tt.poll...)
			}
			result, err := h.scan(t)
			if tt.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantViolations != nil && !reflect.DeepEqual(result.Violations, tt.wantViolations) {
				t.Errorf("violations = %+v, want %+v", result.Violations, tt.wantViolations)
			}
			if tt.wantMetadata == "" {
				if result.ScanMetadata != nil {
					t.Errorf("scan metadata = %v, want none", result.ScanMetadata)
				}
			} else if got := jsonOf(t, result.ScanMetadata); got != tt.wantMetadata {
				t.Errorf("scan metadata = %s, want %s", got, tt.wantMetadata)
			}
			if tt.wantMode != nil && result.AnalysisMode != tt.wantMode {
				t.Errorf("analysis mode = %v, want %v", result.AnalysisMode, tt.wantMode)
			}
			if tt.wantRequests != 0 {
				if n := len(h.api.requests()); n != tt.wantRequests {
					t.Errorf("%d requests, want %d", n, tt.wantRequests)
				}
			}
			if !reflect.DeepEqual(h.clock.recordedSleeps(), tt.wantSleeps) {
				t.Errorf("sleeps = %v, want %v", h.clock.recordedSleeps(), tt.wantSleeps)
			}
			if tt.wantWarning != "" {
				if !containsString(h.logs, tt.wantWarning) {
					t.Errorf("logs = %q, want %q", h.logs, tt.wantWarning)
				}
				body := string(h.api.requestsTo(submitPath)[0].body)
				if strings.Contains(body, `name="productionOrgId"`) {
					t.Error("the submit body has a productionOrgId field")
				}
			}
		})
	}
}

func TestScanWorkspaceBackoff(t *testing.T) {
	h := newServiceHarness(t)
	running := ok(strings.ReplaceAll(pollRunningBodyFormat, "%s", "scan-123"))
	h.api.poll = respond(running, running, running, running, running, running, running, ok(pollBody("scan-123", "SUCCEEDED", nil, nil, nil)))
	if _, err := h.scan(t); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 60 * time.Second, 60 * time.Second}
	if got := h.clock.recordedSleeps(); !reflect.DeepEqual(got, want) {
		t.Errorf("sleeps = %v, want %v", got, want)
	}
}

func TestScanWorkspaceTimeout(t *testing.T) {
	h := newServiceHarness(t)
	h.clock.timeout = make(chan time.Time, 1)
	pollStarted := make(chan struct{}, 1)
	h.api.pollHandler = func(w http.ResponseWriter, r *http.Request) {
		select {
		case pollStarted <- struct{}{}:
		default:
		}
		// The scan never completes; the poll waits until the client gives up.
		<-r.Context().Done()
	}
	go func() {
		<-pollStarted
		h.clock.timeout <- time.Now()
	}()
	_, err := h.scan(t)
	if err == nil || err.Error() != "Workspace scan timed out after 300000ms" {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(h.clock.afters, []time.Duration{300 * time.Second}) {
		t.Errorf("timeouts = %v", h.clock.afters)
	}
}

func TestScanWorkspaceProgress(t *testing.T) {
	h := newServiceHarness(t)
	running := ok(strings.ReplaceAll(pollRunningBodyFormat, "%s", "scan-123"))
	h.api.poll = respond(running, ok(pollBody("scan-123", "SUCCEEDED", []any{}, nil, nil)))
	h.service.setProgressCallback(func(p float64) { h.progress = append(h.progress, p) })
	if _, err := h.scan(t); err != nil {
		t.Fatal(err)
	}
	// The first poll is at 0 ms; the second is 2000 ms later, and the
	// progress is 100 * (1 - e^(-2000/150000)).
	if len(h.progress) != 3 || h.progress[0] != 0 || h.progress[2] != 100 {
		t.Fatalf("progress = %v", h.progress)
	}
	if got := engineapi.RoundToHundredths(h.progress[1]); got != 1.32 {
		t.Errorf("second progress = %v, want 1.32", got)
	}
}

func TestScanWorkspaceRequests(t *testing.T) {
	h := newServiceHarness(t)
	h.api.submit = respond(ok(submitBody("scan-endpoint-check")))
	h.api.poll = respond(ok(pollBody("scan-endpoint-check", "SUCCEEDED", nil, nil, nil)))
	if _, err := h.scan(t); err != nil {
		t.Fatal(err)
	}
	requests := h.api.requests()
	if len(requests) != 3 {
		t.Fatalf("requests = %d", len(requests))
	}
	type want struct {
		method  string
		path    string
		headers map[string]string
	}
	wants := []want{
		{"POST", resolvePath, map[string]string{"Authorization": "Bearer " + testAccessToken, "Accept": "application/json", "x-apexguru-client": ""}},
		{"POST", submitPath, map[string]string{"Authorization": "Bearer " + testJwt, "x-apexguru-client": "CodeAnalyzer"}},
		{"GET", pollPathPrefix + "scan-endpoint-check", map[string]string{"Authorization": "Bearer " + testJwt, "x-apexguru-client": "CodeAnalyzer"}},
	}
	for i, w := range wants {
		r := requests[i]
		if r.method != w.method || r.path != w.path {
			t.Errorf("request %d = %s %s, want %s %s", i, r.method, r.path, w.method, w.path)
		}
		for name, value := range w.headers {
			if got := r.header.Get(name); got != value {
				t.Errorf("request %d header %s = %q, want %q", i, name, got, value)
			}
		}
	}

	// The Org JWT is minted again for the submit and for the polling.
	if n := len(h.api.requestsTo("/ide/auth")); n != 3 {
		t.Errorf("%d JWT requests, want 3", n)
	}

	submit := requests[1]
	contentType := submit.header.Get("Content-Type")
	boundary, found := strings.CutPrefix(contentType, "multipart/form-data; boundary=")
	if !found || len(boundary) != 50 || !strings.HasPrefix(boundary, strings.Repeat("-", 26)) {
		t.Fatalf("content type = %q", contentType)
	}
	zipData := formFile(t, submit)
	wantBody := "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"project.zip\"\r\n" +
		"Content-Type: application/zip\r\n\r\n" +
		string(zipData) + "\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"analysisModeHint\"\r\n\r\n" +
		"full\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"productionOrgId\"\r\n\r\n" +
		testProductionOrgID + "\r\n" +
		"--" + boundary + "--\r\n"
	if string(submit.body) != wantBody {
		t.Errorf("submit body = %q, want %q", submit.body, wantBody)
	}
	if got := submit.header.Get("Content-Length"); got == "" {
		t.Error("the submit request has no Content-Length")
	}

	// Only Apex sources are zipped, named relative to the workspace root.
	entries := zipEntries(t, zipData)
	if want := []string{"classes/Test.cls", "triggers/T.trigger"}; !reflect.DeepEqual(entries, want) {
		t.Errorf("zip entries = %v, want %v", entries, want)
	}
	reader, _ := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	for _, f := range reader.File {
		if f.Method != zip.Deflate {
			t.Errorf("%s is not deflated", f.Name)
		}
	}
}

func TestCreateWorkspaceZip(t *testing.T) {
	root := writeFiles(t, "a/One.cls", "a/One.cls-meta.xml", "a/b/Two.TRIGGER", "c/Three.cls", "readme.md")
	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"files", []string{root + "/a/One.cls", root + "/c/Three.cls", root + "/readme.md"}, []string{"a/One.cls", "c/Three.cls"}},
		{"a folder", []string{root + "/a"}, []string{"a/One.cls", "a/b/Two.TRIGGER"}},
		{"the root folder", []string{root}, []string{"a/One.cls", "a/b/Two.TRIGGER", "c/Three.cls"}},
		{"the root as a file", []string{root + "/c/Three.cls"}, []string{"c/Three.cls"}},
	}
	h := newServiceHarness(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := h.service.createWorkspaceZip(context.Background(), root, tt.paths)
			if err != nil {
				t.Fatal(err)
			}
			if got := zipEntries(t, data); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("entries = %v, want %v", got, tt.want)
			}
		})
	}

	file := root + "/c/Three.cls"
	data, err := h.service.createWorkspaceZip(context.Background(), file, []string{file})
	if err != nil {
		t.Fatal(err)
	}
	if got := zipEntries(t, data); !reflect.DeepEqual(got, []string{"Three.cls"}) {
		t.Errorf("entries of a zip of the root file = %v", got)
	}

	if _, err := h.service.createWorkspaceZip(context.Background(), root, []string{root + "/missing.cls"}); err == nil {
		t.Error("zipping a missing file did not fail")
	}
}

func TestScanWorkspaceTooLarge(t *testing.T) {
	h := newServiceHarness(t)
	h.service.maxZipSizeBytes = 10
	_, err := h.scan(t)
	if err == nil || !strings.HasPrefix(err.Error(), "Project is too large to scan: zipped Apex sources are 0.00 MB, which exceeds the 0.0000095367431640625 MB limit.") {
		t.Fatalf("error = %v", err)
	}
	if len(h.api.requests()) != 0 {
		t.Error("the zip was submitted")
	}
}

func TestFormatHTTPError(t *testing.T) {
	long := strings.Repeat("x", 301)
	tests := []struct {
		status int
		body   string
		want   string
	}{
		{401, "", "401 Unauthorized"},
		{418, "teapot", "418 Error: teapot"},
		{503, `{"message":"  down for maintenance  "}`, "503 Service Unavailable: down for maintenance"},
		{400, `{"error":"bad","message":null}`, "400 Bad Request: bad"},
		{400, `{"detail":"no detail field first","error_description":"x"}`, "400 Bad Request: no detail field first"},
		{400, `{"message":42}`, `400 Bad Request: {"message":42}`},
		{400, `[1,2]`, "400 Bad Request: [1,2]"},
		{502, "<html><head><style>p{}</style><script>var a = '<b>';</script></head><body><h1>Bad&nbsp;Gateway</h1>\n<p>Try &amp; retry &lt;later&gt; &QUOT;soon&quot;</p></body></html>",
			`502 Bad Gateway: Bad Gateway Try & retry <later> "soon"`},
		{504, "  line one\n\n\tline two  ", "504 Gateway Timeout: line one line two"},
		{500, long, "500 Internal Server Error: " + strings.Repeat("x", 300) + "…"},
		{500, strings.Repeat("é", 300), "500 Internal Server Error: " + strings.Repeat("é", 300)},
	}
	for _, tt := range tests {
		if got := formatHTTPError(tt.status, tt.body); got != tt.want {
			t.Errorf("formatHTTPError(%d, %q) = %q, want %q", tt.status, tt.body, got, tt.want)
		}
	}
}

func TestDecodeBase64(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"aGVsbG8=", "hello"},
		{"aGVsbG8", "hello"},
		{"aGVs\nbG8=", "hello"},
		{"_-8=", "\xff\xef"},
		{"/+8=", "\xff\xef"},
		{"aGk=aGk=", "hi"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := string(decodeBase64(tt.in)); got != tt.want {
			t.Errorf("decodeBase64(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestServiceCleanup(t *testing.T) {
	h := newServiceHarness(t)
	h.service.cleanup()
}
