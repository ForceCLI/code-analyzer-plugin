package apexguru

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

const (
	testSFAPPath          = "/platform/scale/v1-beta.1"
	testAPIVersion        = "64.0"
	testProductionOrgID   = "00D5g000005FGSeEAO"
	testAccessToken       = "test-token"
	testJwt               = "mock-jwt-token"
	resolvePath           = "/services/data/v" + testAPIVersion + "/apexguru/org/resolve"
	submitPath            = testSFAPPath + "/apex-guru/scan"
	pollPathPrefix        = testSFAPPath + "/apex-guru/scan/"
	defaultResolveBody    = `{"fullCopySandboxOrgIds":[],"inputOrgId":"00DC4000003sEyjMAE","message":null,"productionOrgId":"` + testProductionOrgID + `","status":"SUCCESS"}`
	defaultJwtBody        = `{"jwt":"` + testJwt + `"}`
	pollRunningBodyFormat = `{"scanId":"%s","status":"RUNNING","analysisMode":"full","createdMs":1,"updatedMs":1,"processingStartMs":1,"processingEndMs":null,"scanMetadata":null,"report":null,"reportS3Key":null,"message":null}`
)

// fakeClock records the waits of the poll loop and returns at once.  The
// scan timeout fires when the test sends on timeout.
type fakeClock struct {
	mu      sync.Mutex
	now     time.Time
	sleeps  []time.Duration
	afters  []time.Duration
	timeout chan time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1700000000, 0)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	c.mu.Unlock()
	return ctx.Err()
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.afters = append(c.afters, d)
	return c.timeout
}

func (c *fakeClock) recordedSleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

type cannedResponse struct {
	status int
	body   string
}

func ok(body string) cannedResponse { return cannedResponse{http.StatusOK, body} }

// responder returns the given responses in turn and repeats the last.
type responder struct {
	mu        sync.Mutex
	responses []cannedResponse
}

func (r *responder) next() cannedResponse {
	r.mu.Lock()
	defer r.mu.Unlock()
	response := r.responses[0]
	if len(r.responses) > 1 {
		r.responses = r.responses[1:]
	}
	return response
}

func respond(responses ...cannedResponse) *responder {
	return &responder{responses: responses}
}

type recordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

// fakeAPI stands in for the org's /ide/auth and org resolve endpoints and
// for the ApexGuru scan API.
type fakeAPI struct {
	server  *httptest.Server
	mu      sync.Mutex
	records []recordedRequest

	jwt     *responder
	resolve *responder
	submit  *responder
	poll    *responder
	// pollHandler, when set, answers the polls in place of poll.
	pollHandler http.HandlerFunc
}

func newFakeAPI(t *testing.T) *fakeAPI {
	api := &fakeAPI{
		jwt:     respond(ok(defaultJwtBody)),
		resolve: respond(ok(defaultResolveBody)),
		submit:  respond(ok(submitBody("scan-123"))),
		poll:    respond(ok(pollBody("scan-123", "SUCCEEDED", nil, nil, nil))),
	}
	api.server = httptest.NewServer(http.HandlerFunc(api.handle))
	t.Cleanup(api.server.Close)
	return api
}

func (a *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	a.mu.Lock()
	a.records = append(a.records, recordedRequest{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), body: body})
	a.mu.Unlock()

	var source *responder
	switch {
	case r.Method == "POST" && r.URL.Path == "/ide/auth":
		source = a.jwt
	case r.Method == "POST" && r.URL.Path == resolvePath:
		source = a.resolve
	case r.Method == "POST" && r.URL.Path == submitPath:
		source = a.submit
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, pollPathPrefix):
		if a.pollHandler != nil {
			a.pollHandler(w, r)
			return
		}
		source = a.poll
	default:
		http.NotFound(w, r)
		return
	}
	response := source.next()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.status)
	_, _ = w.Write([]byte(response.body))
}

func (a *fakeAPI) sfapBaseURL() string {
	return a.server.URL + testSFAPPath
}

func (a *fakeAPI) org() Org {
	return Org{InstanceURL: a.server.URL, AccessToken: testAccessToken, APIVersion: testAPIVersion}
}

// requests returns the recorded requests other than those to /ide/auth.
func (a *fakeAPI) requests() []recordedRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	var result []recordedRequest
	for _, r := range a.records {
		if r.path != "/ide/auth" {
			result = append(result, r)
		}
	}
	return result
}

func (a *fakeAPI) requestsTo(path string) []recordedRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	var result []recordedRequest
	for _, r := range a.records {
		if r.path == path {
			result = append(result, r)
		}
	}
	return result
}

func (a *fakeAPI) submittedZipEntries(t *testing.T) []string {
	t.Helper()
	submits := a.requestsTo(submitPath)
	if len(submits) != 1 {
		t.Fatalf("expected one submit request, got %d", len(submits))
	}
	return zipEntries(t, formFile(t, submits[0]))
}

func formFile(t *testing.T, request recordedRequest) []byte {
	t.Helper()
	_, params, err := mime.ParseMediaType(request.header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(bytes.NewReader(request.body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			t.Fatalf("no file part: %v", err)
		}
		if part.FormName() == "file" {
			data, err := io.ReadAll(part)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
	}
}

func zipEntries(t *testing.T, data []byte) []string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range reader.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

func submitBody(scanID string) string {
	return `{"scanId":"` + scanID + `","status":"QUEUED","analysisMode":"full","createdMs":1}`
}

// pollBody returns a poll response.  violations is encoded as the base64
// report unless it is nil; scanMetadata is raw JSON unless it is nil.
func pollBody(scanID, status string, violations any, scanMetadata *string, message *string) string {
	report := "null"
	if violations != nil {
		encoded, _ := json.Marshal(violations)
		report = `"` + base64.StdEncoding.EncodeToString(encoded) + `"`
	}
	metadata := "null"
	if scanMetadata != nil {
		metadata = *scanMetadata
	}
	messageJSON := "null"
	if message != nil {
		encoded, _ := json.Marshal(*message)
		messageJSON = string(encoded)
	}
	return `{"scanId":"` + scanID + `","status":"` + status + `","analysisMode":"full","createdMs":1,"updatedMs":2,` +
		`"processingStartMs":1,"processingEndMs":2,"scanMetadata":` + metadata + `,"report":` + report +
		`,"reportS3Key":null,"message":` + messageJSON + `}`
}

func ptr[T any](v T) *T { return &v }

// writeFiles creates the files, with Apex content, under a new folder and
// returns the folder.
func writeFiles(t *testing.T, relPaths ...string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range relPaths {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("public class X {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type eventRecorder struct {
	mu     sync.Mutex
	events []engineapi.Event
}

func (r *eventRecorder) listen(event engineapi.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *eventRecorder) logs(level engineapi.LogLevel) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var messages []string
	for _, e := range r.events {
		if log, ok := e.(engineapi.LogEvent); ok && log.LogLevel == level {
			messages = append(messages, log.Message)
		}
	}
	return messages
}

func (r *eventRecorder) runProgress() []float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var values []float64
	for _, e := range r.events {
		if p, ok := e.(engineapi.RunRulesProgressEvent); ok {
			values = append(values, p.PercentComplete)
		}
	}
	return values
}

func (r *eventRecorder) describeProgress() []float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var values []float64
	for _, e := range r.events {
		if p, ok := e.(engineapi.DescribeRulesProgressEvent); ok {
			values = append(values, p.PercentComplete)
		}
	}
	return values
}

func containsString(values []string, substring string) bool {
	for _, v := range values {
		if strings.Contains(v, substring) {
			return true
		}
	}
	return false
}

func containsFloat(values []float64, want float64) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	encoded, err := engineapi.MarshalJSONNoEscape(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
