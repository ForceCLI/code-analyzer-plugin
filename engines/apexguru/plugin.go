// Package apexguru is the ApexGuru engine of code analyzer: it sends the
// targeted Apex classes and triggers to the Salesforce ApexGuru service and
// reports the antipatterns the service finds.  It is a port of
// @salesforce/code-analyzer-apexguru-engine 0.43.0.
//
// The engine needs an org.  Upstream resolves the org with
// @salesforce/core; here the caller supplies an OrgProvider.
package apexguru

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the ApexGuru engine.
const EngineName = "apexguru"

// EngineVersion is the version of the upstream package this engine ports.
const EngineVersion = "0.43.0"

// DefaultSFAPBaseURL is the base URL of the ApexGuru scan API.
const DefaultSFAPBaseURL = "https://api.salesforce.com/platform/scale/v1-beta.1"

// Org is the connection to an org: an access token for requests to
// InstanceURL.  APIVersion is a version number such as "64.0"; empty means
// 64.0.
type Org struct {
	InstanceURL string
	AccessToken string
	APIVersion  string
	Username    string
	OrgID       string
}

// OrgProvider returns the org to scan with.  targetOrg is the target_org
// value of the engine configuration, an alias or username, or empty when
// the default org should be used.
//
// When the provider fails, the engine reports upstream's message for a
// missing org, unless the error is an *OrgError, whose Message is reported
// instead.
type OrgProvider func(ctx context.Context, targetOrg string) (Org, error)

// OrgError is an error an OrgProvider returns when its message, rather than
// upstream's message for a missing org, should be shown to the user.
type OrgError struct {
	Message string
}

func (e *OrgError) Error() string {
	return e.Message
}

// Option changes how the engine reaches the ApexGuru service.
type Option func(*options)

type options struct {
	httpClient  *http.Client
	sfapBaseURL string
	clock       clock
}

// WithHTTPClient sets the client the engine sends its requests with.
func WithHTTPClient(client *http.Client) Option {
	return func(o *options) { o.httpClient = client }
}

// WithSFAPBaseURL sets the base URL of the ApexGuru scan API.
func WithSFAPBaseURL(url string) Option {
	return func(o *options) { o.sfapBaseURL = url }
}

// withClock sets the clock that times the polls and the scan timeout.
func withClock(c clock) Option {
	return func(o *options) { o.clock = c }
}

func buildOptions(opts []Option) options {
	o := options{sfapBaseURL: DefaultSFAPBaseURL, clock: realClock{}}
	for _, opt := range opts {
		opt(&o)
	}
	if o.httpClient == nil {
		o.httpClient = defaultHTTPClient()
	}
	return o
}

// defaultHTTPClient returns a client that, like Node's fetch, waits at
// most 300 seconds for the headers of a response.
func defaultHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 300 * time.Second
	return &http.Client{Transport: transport}
}

type plugin struct {
	orgs    OrgProvider
	options []Option
}

// NewPlugin returns the plugin that creates the ApexGuru engine.  orgs
// supplies the org the engine scans with.
func NewPlugin(orgs OrgProvider, opts ...Option) engineapi.EnginePlugin {
	return &plugin{orgs: orgs, options: opts}
}

func (p *plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig returns an empty description for an engine name
// other than EngineName; upstream throws "Unsupported engine name".
func (p *plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if engineName != EngineName {
		return engineapi.ConfigDescription{}
	}
	return ConfigDescription
}

func (p *plugin) CreateEngineConfig(ctx context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if engineName != EngineName {
		return nil, unsupportedEngine(engineName)
	}
	return validateAndNormalizeConfig(extractor)
}

func (p *plugin) CreateEngine(ctx context.Context, engineName string, resolvedConfig *engineapi.ConfigObject) (engineapi.Engine, error) {
	if engineName != EngineName {
		return nil, unsupportedEngine(engineName)
	}
	return NewEngine(configFromObject(resolvedConfig), p.orgs, p.options...), nil
}

func unsupportedEngine(engineName string) error {
	return fmt.Errorf("Unsupported engine name: %s", engineName)
}
