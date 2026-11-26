package apexguru

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type orgRecorder struct {
	calls []string
	org   Org
	err   error
}

func (r *orgRecorder) provide(ctx context.Context, targetOrg string) (Org, error) {
	r.calls = append(r.calls, targetOrg)
	return r.org, r.err
}

func newTestAuthService(api *fakeAPI, orgs OrgProvider, logs *[]string) *authService {
	log := func(level engineapi.LogLevel, message string) {
		if logs != nil {
			*logs = append(*logs, level.String()+": "+message)
		}
	}
	client := http.DefaultClient
	if api != nil {
		client = api.server.Client()
	}
	return newAuthService(orgs, log, &httpCaller{client: client})
}

func TestAuthInitialize(t *testing.T) {
	connection := Org{InstanceURL: "https://test.salesforce.com", AccessToken: "mock_access_token", APIVersion: "64.0"}
	tests := []struct {
		name      string
		targetOrg string
		org       Org
		orgErr    error
		wantCall  string
		wantErr   string
		wantLogs  []string
	}{
		{
			name:      "target org",
			targetOrg: "myorg",
			org:       connection,
			wantCall:  "myorg",
			wantLogs:  []string{"Fine: Authenticating with org: myorg", "Fine: Successfully authenticated to org"},
		},
		{
			name:      "target org that cannot be found",
			targetOrg: "invalid-org",
			orgErr:    errors.New("Org not found"),
			wantCall:  "invalid-org",
			wantErr: "We couldn't find the org 'invalid-org', or it isn't authenticated.\n\n" +
				"Run sf org list to see available orgs.\n" +
				"Run sf org login web --alias invalid-org to authenticate a new org.",
			wantLogs: []string{"Fine: Authenticating with org: invalid-org", "Fine: Failed to authenticate with org 'invalid-org': Org not found"},
		},
		{
			name:      "target org rejected with an OrgError",
			targetOrg: "other",
			orgErr:    &OrgError{Message: "Pass --target-org other to code-analyzer run."},
			wantCall:  "other",
			wantErr:   "Pass --target-org other to code-analyzer run.",
		},
		{
			name:     "default org",
			org:      connection,
			wantCall: "",
			wantLogs: []string{"Fine: No target org specified, using default org", "Fine: Successfully authenticated to default org"},
		},
		{
			name:     "no default org",
			orgErr:   errors.New("No default org"),
			wantCall: "",
			wantErr: "Code Analyzer skipped ApexGuru scan because no default org is set. " +
				"To continue, do one of the following:\n" +
				"  1. Set a default org: sf config set target-org <org-alias>\n" +
				"  2. Run the scan with a target org: sf code-analyzer run --target-org <org-alias> ...\n" +
				"  3. Authenticate to your org: sf org login web",
			wantLogs: []string{"Fine: No target org specified, using default org", "Fine: Failed to authenticate: No default org found: No default org"},
		},
		{
			name:     "no default org with an OrgError",
			orgErr:   &OrgError{Message: "No org was passed."},
			wantCall: "",
			wantErr:  "No org was passed.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &orgRecorder{org: tt.org, err: tt.orgErr}
			var logs []string
			auth := newTestAuthService(nil, recorder.provide, &logs)
			err := auth.initialize(context.Background(), tt.targetOrg)
			if len(recorder.calls) != 1 || recorder.calls[0] != tt.wantCall {
				t.Errorf("provider calls = %q, want [%q]", recorder.calls, tt.wantCall)
			}
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if url, _ := auth.instanceURL(); url != "https://test.salesforce.com" {
				t.Errorf("instance URL = %q", url)
			}
			if tt.wantLogs != nil && strings.Join(logs, "|") != strings.Join(tt.wantLogs, "|") {
				t.Errorf("logs = %q, want %q", logs, tt.wantLogs)
			}
		})
	}
}

func TestAuthConnectionValues(t *testing.T) {
	uninitialized := newTestAuthService(nil, nil, nil)
	for name, get := range map[string]func() (string, error){
		"accessToken": uninitialized.accessToken,
		"instanceURL": uninitialized.instanceURL,
		"apiVersion":  uninitialized.apiVersion,
	} {
		if _, err := get(); err == nil || !strings.Contains(err.Error(), "Auth service not initialized") {
			t.Errorf("%s before initialize: error = %v", name, err)
		}
	}
	if _, err := uninitialized.connection(); err == nil || err.Error() != "Auth service not initialized. Call initialize() first." {
		t.Errorf("connection before initialize: error = %v", err)
	}

	tests := []struct {
		name        string
		org         Org
		wantToken   string
		wantVersion string
		wantURL     string
		wantErr     string
	}{
		{
			name:        "all values",
			org:         Org{InstanceURL: "https://test.salesforce.com", AccessToken: "mock_access_token", APIVersion: "64.0"},
			wantToken:   "mock_access_token",
			wantVersion: "64.0",
			wantURL:     "https://test.salesforce.com",
		},
		{
			name:        "no API version",
			org:         Org{InstanceURL: "https://test.salesforce.com", AccessToken: "mock_access_token"},
			wantToken:   "mock_access_token",
			wantVersion: "64.0",
			wantURL:     "https://test.salesforce.com",
		},
		{
			name:        "API version with a v and an instance URL with a slash",
			org:         Org{InstanceURL: "https://test.salesforce.com/", AccessToken: "t", APIVersion: "v62.0"},
			wantToken:   "t",
			wantVersion: "62.0",
			wantURL:     "https://test.salesforce.com",
		},
		{
			name:        "no access token",
			org:         Org{InstanceURL: "https://test.salesforce.com"},
			wantErr:     "Access token not available",
			wantVersion: "64.0",
			wantURL:     "https://test.salesforce.com",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &orgRecorder{org: tt.org}
			auth := newTestAuthService(nil, recorder.provide, nil)
			if err := auth.initialize(context.Background(), ""); err != nil {
				t.Fatal(err)
			}
			token, err := auth.accessToken()
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("accessToken error = %v, want %q", err, tt.wantErr)
				}
			} else if token != tt.wantToken {
				t.Errorf("accessToken = %q, want %q", token, tt.wantToken)
			}
			if v, _ := auth.apiVersion(); v != tt.wantVersion {
				t.Errorf("apiVersion = %q, want %q", v, tt.wantVersion)
			}
			if u, _ := auth.instanceURL(); u != tt.wantURL {
				t.Errorf("instanceURL = %q, want %q", u, tt.wantURL)
			}
		})
	}
}

func TestMintOrgJwt(t *testing.T) {
	tests := []struct {
		name    string
		jwt     cannedResponse
		want    string
		wantErr string
	}{
		{name: "success", jwt: ok(`{"jwt":"mock-jwt-token-12345"}`), want: "mock-jwt-token-12345"},
		{
			name:    "non-ok response",
			jwt:     cannedResponse{401, "Invalid credentials"},
			wantErr: "Org JWT minting failed: Failed to mint Org JWT: 401 Unauthorized. Response: Invalid credentials",
		},
		{
			name:    "jwt missing",
			jwt:     ok(`{"message":"Some message"}`),
			wantErr: "Org JWT minting failed: Org JWT response missing jwt field",
		},
		{
			name:    "jwt empty",
			jwt:     ok(`{"jwt":""}`),
			wantErr: "Org JWT minting failed: Org JWT response missing jwt field",
		},
		{
			name:    "null response",
			jwt:     ok(`null`),
			wantErr: "Org JWT minting failed: Cannot read properties of null (reading 'jwt')",
		},
		{
			name:    "empty response",
			jwt:     ok(``),
			wantErr: "Org JWT minting failed: Unexpected end of JSON input",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.jwt = respond(tt.jwt)
			org := api.org()
			org.AccessToken = "mock_access_token"
			auth := newTestAuthService(api, (&orgRecorder{org: org}).provide, nil)
			if err := auth.initialize(context.Background(), ""); err != nil {
				t.Fatal(err)
			}
			jwt, err := auth.mintOrgJwt(context.Background())
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				if auth.orgJwt != "" {
					t.Errorf("orgJwt = %q after a failure", auth.orgJwt)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if jwt != tt.want || auth.orgJwt != tt.want {
				t.Errorf("jwt = %q, cached %q, want %q", jwt, auth.orgJwt, tt.want)
			}
			requests := api.requestsTo("/ide/auth")
			if len(requests) != 1 || requests[0].method != "POST" {
				t.Fatalf("requests = %+v", requests)
			}
			wantHeaders := map[string]string{
				"Accept":        "application/json",
				"Authorization": "Bearer mock_access_token",
				"X-Feature-Id":  "CodeAnalyzer",
				"Content-Type":  "application/json",
			}
			for name, value := range wantHeaders {
				if got := requests[0].header.Get(name); got != value {
					t.Errorf("header %s = %q, want %q", name, got, value)
				}
			}
			if requests[0].header.Get("x-apexguru-client") != "" {
				t.Error("the /ide/auth request carries the x-apexguru-client header")
			}
		})
	}
}

func TestMintOrgJwtBeforeInitialize(t *testing.T) {
	auth := newTestAuthService(nil, nil, nil)
	if _, err := auth.mintOrgJwt(context.Background()); err == nil || !strings.Contains(err.Error(), "Auth service not initialized") {
		t.Errorf("error = %v", err)
	}
	if auth.orgJwt != "" {
		t.Errorf("orgJwt = %q before minting", auth.orgJwt)
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial tcp: connect: connection refused")
}

func TestMintOrgJwtNetworkError(t *testing.T) {
	recorder := &orgRecorder{org: Org{InstanceURL: "https://test.salesforce.com", AccessToken: "t"}}
	auth := newAuthService(recorder.provide, func(engineapi.LogLevel, string) {}, &httpCaller{client: &http.Client{Transport: failingTransport{}}})
	if err := auth.initialize(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	// Node's fetch reports every network error as "fetch failed".
	if _, err := auth.mintOrgJwt(context.Background()); err == nil || err.Error() != "Org JWT minting failed: fetch failed" {
		t.Errorf("error = %v", err)
	}
}
