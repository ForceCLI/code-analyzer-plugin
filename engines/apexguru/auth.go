package apexguru

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

const (
	defaultFeatureID   = "CodeAnalyzer"
	orgJwtEndpointPath = "/ide/auth"
	defaultAPIVersion  = "64.0"
)

type logFunc func(level engineapi.LogLevel, message string)

// authService holds the org connection and mints the Org JWT that the
// ApexGuru scan API accepts.
type authService struct {
	orgs   OrgProvider
	log    logFunc
	http   *httpCaller
	org    *Org
	orgJwt string
}

func newAuthService(orgs OrgProvider, log logFunc, http *httpCaller) *authService {
	return &authService{orgs: orgs, log: log, http: http}
}

// initialize obtains the org to scan with: the org named by targetOrg, or
// the default org when targetOrg is empty.
func (a *authService) initialize(ctx context.Context, targetOrg string) error {
	if targetOrg != "" {
		a.log(engineapi.LogLevelFine, "Authenticating with org: "+targetOrg)
		org, err := a.provide(ctx, targetOrg)
		if err != nil {
			a.log(engineapi.LogLevelFine, fmt.Sprintf("Failed to authenticate with org '%s': %s", targetOrg, err.Error()))
			if message, ok := orgErrorMessage(err); ok {
				return errors.New(message)
			}
			return fmt.Errorf("We couldn't find the org '%s', or it isn't authenticated.\n\n"+
				"Run sf org list to see available orgs.\n"+
				"Run sf org login web --alias %s to authenticate a new org.", targetOrg, targetOrg)
		}
		a.org = &org
		a.log(engineapi.LogLevelFine, "Successfully authenticated to org")
		return nil
	}

	a.log(engineapi.LogLevelFine, "No target org specified, using default org")
	org, err := a.provide(ctx, "")
	if err != nil {
		a.log(engineapi.LogLevelFine, "Failed to authenticate: No default org found: "+err.Error())
		if message, ok := orgErrorMessage(err); ok {
			return errors.New(message)
		}
		return errors.New("Code Analyzer skipped ApexGuru scan because no default org is set. " +
			"To continue, do one of the following:\n" +
			"  1. Set a default org: sf config set target-org <org-alias>\n" +
			"  2. Run the scan with a target org: sf code-analyzer run --target-org <org-alias> ...\n" +
			"  3. Authenticate to your org: sf org login web")
	}
	a.org = &org
	a.log(engineapi.LogLevelFine, "Successfully authenticated to default org")
	return nil
}

func (a *authService) provide(ctx context.Context, targetOrg string) (Org, error) {
	if a.orgs == nil {
		return Org{}, errors.New("no org provider")
	}
	return a.orgs(ctx, targetOrg)
}

func orgErrorMessage(err error) (string, bool) {
	var orgErr *OrgError
	if errors.As(err, &orgErr) {
		return orgErr.Message, true
	}
	return "", false
}

func (a *authService) connection() (*Org, error) {
	if a.org == nil {
		return nil, errors.New("Auth service not initialized. Call initialize() first.")
	}
	return a.org, nil
}

func (a *authService) accessToken() (string, error) {
	org, err := a.connection()
	if err != nil {
		return "", err
	}
	if org.AccessToken == "" {
		return "", errors.New("Access token not available")
	}
	return org.AccessToken, nil
}

func (a *authService) instanceURL() (string, error) {
	org, err := a.connection()
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(org.InstanceURL, "/"), nil
}

func (a *authService) apiVersion() (string, error) {
	org, err := a.connection()
	if err != nil {
		return "", err
	}
	version := strings.TrimPrefix(org.APIVersion, "v")
	if version == "" {
		return defaultAPIVersion, nil
	}
	return version, nil
}

// mintOrgJwt requests a new Org JWT for the scan API.
func (a *authService) mintOrgJwt(ctx context.Context) (string, error) {
	token, err := a.accessToken()
	if err != nil {
		return "", err
	}
	instanceURL, _ := a.instanceURL()
	jwt, err := a.requestOrgJwt(ctx, instanceURL+orgJwtEndpointPath, token)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("Org JWT minting failed: %s", err.Error())
	}
	a.orgJwt = jwt
	return jwt, nil
}

func (a *authService) requestOrgJwt(ctx context.Context, endpoint, token string) (string, error) {
	response, err := a.http.do(ctx, "POST", endpoint, []header{
		{"Accept", "application/json"},
		{"Authorization", "Bearer " + token},
		{"X-Feature-Id", defaultFeatureID},
		{"Content-Type", "application/json"},
	}, nil)
	if err != nil {
		return "", err
	}
	if !response.ok() {
		return "", fmt.Errorf("Failed to mint Org JWT: %d %s. Response: %s", response.status, response.statusText, bodyText(response.body))
	}
	data, err := parseJSONBody(response.body)
	if err != nil {
		return "", err
	}
	jwt, _, err := property(data, "jwt")
	if err != nil {
		return "", err
	}
	if !truthy(jwt) {
		return "", errors.New("Org JWT response missing jwt field")
	}
	return engineapi.JSString(jwt), nil
}
