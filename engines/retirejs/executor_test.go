package retirejs

import (
	"context"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func expectedJQueryResults(detection string) []Component {
	ids := func(keysAndValues ...any) *engineapi.ConfigObject { return engineapi.ObjectOf(keysAndValues...) }
	return []Component{{
		Component: "jquery",
		Detection: detection,
		NPMName:   stringPtr("jquery"),
		Version:   "3.1.0",
		Vulnerabilities: []Vulnerability{
			{
				AtOrAbove: stringPtr("1.1.4"),
				Below:     "3.4.0",
				CWE:       []string{"CWE-1321", "CWE-79"},
				Identifiers: ids("summary", "jQuery before 3.4.0, as used in Drupal, Backdrop CMS, and other products, mishandles jQuery.extend(true, {}, ...) because of Object.prototype pollution",
					"CVE", []any{"CVE-2019-11358"}, "PR", "4333", "githubID", "GHSA-6c3j-c64m-qhgq"),
				Info: []string{
					"https://blog.jquery.com/2019/04/10/jquery-3-4-0-released/",
					"https://github.com/jquery/jquery/commit/753d591aea698e57d6db58c9f722cd0808619b1b",
					"https://nvd.nist.gov/vuln/detail/CVE-2019-11358",
				},
				Severity: "medium",
			},
			{
				AtOrAbove: stringPtr("1.0.3"),
				Below:     "3.5.0",
				CWE:       []string{"CWE-79"},
				Identifiers: ids("summary", "passing HTML containing <option> elements from untrusted sources - even after sanitizing it - to one of jQuery's DOM manipulation methods (i.e. .html(), .append(), and others) may execute untrusted code.",
					"CVE", []any{"CVE-2020-11023"}, "issue", "4647", "githubID", "GHSA-jpcq-cgw6-v4j6"),
				Info:     []string{"https://blog.jquery.com/2020/04/10/jquery-3-5-0-released/"},
				Severity: "medium",
			},
			{
				AtOrAbove: stringPtr("1.12.0"),
				Below:     "3.5.0",
				CWE:       []string{"CWE-79"},
				Identifiers: ids("summary", "Regex in its jQuery.htmlPrefilter sometimes may introduce XSS",
					"CVE", []any{"CVE-2020-11022"}, "issue", "4642", "githubID", "GHSA-gxr4-xjj5-5px2"),
				Info:     []string{"https://blog.jquery.com/2020/04/10/jquery-3-5-0-released/"},
				Severity: "medium",
			},
		},
	}}
}

// equalComponents compares components ignoring the order of identifier
// keys, as toEqual does.
func equalComponents(a, b []Component) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Component != y.Component || x.Version != y.Version || x.Detection != y.Detection ||
			!reflect.DeepEqual(x.NPMName, y.NPMName) || !reflect.DeepEqual(x.BasePURL, y.BasePURL) ||
			len(x.Vulnerabilities) != len(y.Vulnerabilities) {
			return false
		}
		for j := range x.Vulnerabilities {
			v, w := x.Vulnerabilities[j], y.Vulnerabilities[j]
			if !reflect.DeepEqual(v.AtOrAbove, w.AtOrAbove) || v.Below != w.Below || !reflect.DeepEqual(v.CWE, w.CWE) ||
				!reflect.DeepEqual(v.Info, w.Info) || v.Severity != w.Severity || !reflect.DeepEqual(v.Details, w.Details) ||
				v.Identifiers.Len() != w.Identifiers.Len() {
				return false
			}
			for _, k := range v.Identifiers.Keys() {
				p, _ := v.Identifiers.Get(k)
				q, _ := w.Identifiers.Get(k)
				if !reflect.DeepEqual(p, q) {
					return false
				}
			}
		}
	}
	return true
}

func containsFinding(findings []Finding, file string, results []Component) bool {
	for _, f := range findings {
		if f.File == file && equalComponents(f.Results, results) {
			return true
		}
	}
	return false
}

func execute(t *testing.T, ws *engineapi.Workspace) []Finding {
	t.Helper()
	files, err := ws.TargetedFiles()
	if err != nil {
		t.Fatal(err)
	}
	findings, err := NewAdvancedExecutor(nil).Execute(context.Background(), files, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func scenario(t *testing.T, parts ...string) string {
	return testDataPath(t, append([]string{"scenarios"}, parts...)...)
}

func TestExecutorOnFolderWithoutViolations(t *testing.T) {
	findings := execute(t, workspace("id", []string{t.TempDir()}, nil))
	if findings == nil || len(findings) != 0 {
		t.Errorf("findings = %#v", findings)
	}
}

func TestExecutorFindsVulnerableLibrary(t *testing.T) {
	findings := execute(t, workspace("id", []string{scenario(t, "1_hasJsLibraryWithVulnerability")}, nil))
	if len(findings) != 1 || !containsFinding(findings, scenario(t, "1_hasJsLibraryWithVulnerability", "jquery-3.1.0.js"), expectedJQueryResults("filename")) {
		t.Errorf("findings = %#v", findings)
	}
}

func TestExecutorFindsNothing(t *testing.T) {
	for _, folder := range []string{"2_hasJsLibraryWithoutVulnerability", "3_hasNoJsLibraries", "4_hasResourceFilesWithoutVulnerabilities"} {
		if findings := execute(t, workspace("id", []string{scenario(t, folder)}, nil)); len(findings) != 0 {
			t.Errorf("%s: findings = %#v", folder, findings)
		}
	}
}

func TestExecutorFindsVulnerabilitiesInFilesWithOddOrNoExtension(t *testing.T) {
	folder := "5_hasVulnerabilitiesInFilesWithOddExtOrNoExt"
	findings := execute(t, workspace("id", []string{scenario(t, folder)}, nil))
	if len(findings) != 2 {
		t.Errorf("got %d findings", len(findings))
	}
	for _, file := range []string{"JsResWithOddExt.foo", "JsResWithoutExt"} {
		if !containsFinding(findings, scenario(t, folder, file), expectedJQueryResults("filecontent")) {
			t.Errorf("missing finding for %s", file)
		}
	}
}

func TestExecutorFindsVulnerabilitiesInZipFiles(t *testing.T) {
	folder := "6_hasVulnerableResourceAndZipFiles"
	findings := execute(t, workspace("id", []string{scenario(t, folder)}, nil))
	if len(findings) != 8 {
		t.Errorf("got %d findings", len(findings))
	}
	for _, zipFile := range []string{"ZipFile.zip", "ZipFileAsResource.resource", "ZipFileWithOddExt.foo", "ZipFileWithNoExt"} {
		for _, entry := range []string{"JsFileWithoutExt", "JsFileWithOddExt.foo"} {
			if !containsFinding(findings, scenario(t, folder, zipFile)+ZippedFileMarker+entry, expectedJQueryResults("filecontent")) {
				t.Errorf("missing finding for %s %s", zipFile, entry)
			}
		}
	}
}

func TestExecutorFindsVulnerabilitiesInZipChildFolders(t *testing.T) {
	zipFile := scenario(t, "7_hasZipFolderWithVulnFileInChildFolders", "ZipWithDirectories.zip")
	findings := execute(t, workspace("id", []string{scenario(t, "7_hasZipFolderWithVulnFileInChildFolders")}, nil))
	if len(findings) != 2 {
		t.Errorf("got %d findings", len(findings))
	}
	for _, entry := range []string{"FilledParentFolder/ChildFolderWithText/JsFileWithoutExt", "FilledParentFolder/ChildFolderWithText/JsFileWithOddExt.foo"} {
		if !containsFinding(findings, zipFile+ZippedFileMarker+entry, expectedJQueryResults("filecontent")) {
			t.Errorf("missing finding for %s", entry)
		}
	}
}

func TestExecutorScansOnlyTheGivenFiles(t *testing.T) {
	findings := execute(t, workspace("id", []string{
		scenario(t, "1_hasJsLibraryWithVulnerability", "jquery-3.1.0.js"),
		scenario(t, "6_hasVulnerableResourceAndZipFiles", "ImageFileWithNoExt"),
		scenario(t, "6_hasVulnerableResourceAndZipFiles", "ZipFileWithNoExt"),
		scenario(t, "6_hasVulnerableResourceAndZipFiles", "ZipFileWithNoExt.resource-meta.xml"),
	}, nil))
	if len(findings) != 3 {
		t.Errorf("got %d findings", len(findings))
	}
	zipFile := scenario(t, "6_hasVulnerableResourceAndZipFiles", "ZipFileWithNoExt")
	if !containsFinding(findings, scenario(t, "1_hasJsLibraryWithVulnerability", "jquery-3.1.0.js"), expectedJQueryResults("filename")) ||
		!containsFinding(findings, zipFile+ZippedFileMarker+"JsFileWithoutExt", expectedJQueryResults("filecontent")) ||
		!containsFinding(findings, zipFile+ZippedFileMarker+"JsFileWithOddExt.foo", expectedJQueryResults("filecontent")) {
		t.Errorf("findings = %#v", findings)
	}
}
