package retirejs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func testDataPath(t *testing.T, parts ...string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join(append([]string{"testdata"}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func describeOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.DescribeOptions {
	return engineapi.DescribeOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func runOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.RunOptions {
	return engineapi.RunOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func workspace(id string, files []string, targets []string) *engineapi.Workspace {
	return engineapi.NewWorkspace(id, files, targets, nil)
}

func stringPtr(s string) *string { return &s }

// findingsFromJSON reads findings in the jsonsimple output format of
// retire.
func findingsFromJSON(t *testing.T, file string) []Finding {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := engineapi.ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	var findings []Finding
	for _, f := range parsed.([]any) {
		fo := f.(*engineapi.ConfigObject)
		finding := Finding{File: *optionalString(fo, "file")}
		results, _ := getArray(fo, "results")
		for _, r := range results {
			ro := r.(*engineapi.ConfigObject)
			c := Component{
				Component: *optionalString(ro, "component"),
				Version:   *optionalString(ro, "version"),
				NPMName:   optionalString(ro, "npmname"),
				BasePURL:  optionalString(ro, "basePurl"),
			}
			if d := optionalString(ro, "detection"); d != nil {
				c.Detection = *d
			}
			vulns, _ := getArray(ro, "vulnerabilities")
			for _, v := range vulns {
				vo := v.(*engineapi.ConfigObject)
				vulnerability := Vulnerability{
					Info:      stringArray(vo, "info"),
					AtOrAbove: optionalString(vo, "atOrAbove"),
					CWE:       stringArray(vo, "cwe"),
					Details:   optionalString(vo, "details"),
				}
				if b := optionalString(vo, "below"); b != nil {
					vulnerability.Below = *b
				}
				if s := optionalString(vo, "severity"); s != nil {
					vulnerability.Severity = *s
				}
				if ids, ok := vo.Get("identifiers"); ok {
					vulnerability.Identifiers = ids.(*engineapi.ConfigObject)
				}
				c.Vulnerabilities = append(c.Vulnerabilities, vulnerability)
			}
			finding.Results = append(finding.Results, c)
		}
		findings = append(findings, finding)
	}
	return findings
}
