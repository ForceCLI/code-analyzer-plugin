package eslint

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// upstreamCases is testdata/upstream_describe_cases.json, written by
// generate/capture-upstream.js from runs of the upstream engine.
type upstreamCases struct {
	Names []string `json:"names"`
	Cases []struct {
		Flags          map[string]bool     `json:"flags"`
		FileExtensions map[string][]string `json:"file_extensions"`
		Workspace      []string            `json:"workspace"`
		Error          string              `json:"error"`
		Count          int                 `json:"count"`
		Rules          string              `json:"rules"`
	} `json:"cases"`
}

func decodeRuleSet(t *testing.T, names []string, bits string) []string {
	t.Helper()
	var result []string
	for i, c := range bits {
		nibble, err := strconv.ParseUint(string(c), 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		for bit := 0; bit < 4; bit++ {
			if nibble&(1<<bit) != 0 {
				result = append(result, names[i*4+bit])
			}
		}
	}
	return result
}

// TestDescribeRules_matches_the_upstream_engine compares the names of the
// rules this port describes with those the upstream engine described for
// every combination of the disable_*_base_config fields with several
// file_extensions values and no workspace, and for workspaces of a few
// files with some of the combinations.
func TestDescribeRules_matches_the_upstream_engine(t *testing.T) {
	data, err := os.ReadFile(testDataPath(t, "upstream_describe_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases upstreamCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Cases) == 0 {
		t.Fatal("no cases")
	}
	for i, c := range cases.Cases {
		root := t.TempDir()
		configRoot := filepath.Join(root, "config-root")
		if err := os.Mkdir(configRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		config := Config{
			ConfigRoot:                  configRoot,
			DisableJavaScriptBaseConfig: c.Flags["disable_javascript_base_config"],
			DisableLWCBaseConfig:        c.Flags["disable_lwc_base_config"],
			DisableSLDSBaseConfig:       c.Flags["disable_slds_base_config"],
			DisableTypeScriptBaseConfig: c.Flags["disable_typescript_base_config"],
			DisableReactBaseConfig:      c.Flags["disable_react_base_config"],
			FileExtensions:              DefaultFileExtensions(),
		}
		for language, exts := range c.FileExtensions {
			*config.FileExtensions.forLanguage(language) = exts
		}
		var workspace *engineapi.Workspace
		if c.Workspace != nil {
			folder := filepath.Join(root, "ws")
			var files []string
			for _, file := range c.Workspace {
				path := filepath.Join(folder, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				files = append(files, path)
			}
			workspace = newWorkspace(files...)
		}
		t.Chdir(configRoot)
		descriptions, err := NewEngine(config).DescribeRules(context.Background(), describeOptions(t, workspace))
		name := caseName(i, c.Flags, c.FileExtensions, c.Workspace)
		if c.Error != "" {
			want := strings.ReplaceAll(c.Error, "<root>", root)
			if err == nil || err.Error() != want {
				t.Errorf("%s: err = %v, want %s", name, err, want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got []string
		for _, d := range descriptions {
			got = append(got, d.Name)
		}
		want := decodeRuleSet(t, cases.Names, c.Rules)
		slices.Sort(got)
		if len(want) != c.Count {
			t.Fatalf("%s: the case lists %d rules but its count is %d", name, len(want), c.Count)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n extra   %v\n missing %v", name, difference(got, want), difference(want, got))
		}
	}
}

func caseName(i int, flags map[string]bool, exts map[string][]string, workspace []string) string {
	var parts []string
	for _, flag := range []string{"disable_javascript_base_config", "disable_lwc_base_config", "disable_slds_base_config",
		"disable_typescript_base_config", "disable_react_base_config"} {
		if flags[flag] {
			parts = append(parts, flag)
		}
	}
	for _, language := range languages {
		if list, ok := exts[language]; ok {
			parts = append(parts, language+"="+strings.Join(list, ","))
		}
	}
	if workspace != nil {
		parts = append(parts, "workspace="+strings.Join(workspace, ","))
	}
	return "case " + strconv.Itoa(i) + " [" + strings.Join(parts, " ") + "]"
}

func difference(a, b []string) []string {
	var result []string
	for _, v := range a {
		if !slices.Contains(b, v) {
			result = append(result, v)
		}
	}
	return result
}

// sfRules is the JSON file that "sf code-analyzer rules -f <file>.json"
// writes.
type sfRules struct {
	Rules []struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Engine      string   `json:"engine"`
		Severity    int      `json:"severity"`
		Tags        []string `json:"tags"`
		Resources   []string `json:"resources"`
	} `json:"rules"`
}

func expectSfListing(t *testing.T, file string, descriptions []engineapi.RuleDescription) {
	t.Helper()
	data, err := os.ReadFile(testDataPath(t, file))
	if err != nil {
		t.Fatal(err)
	}
	var listing sfRules
	if err := json.Unmarshal(data, &listing); err != nil {
		t.Fatal(err)
	}
	want := make([]engineapi.RuleDescription, len(listing.Rules))
	for i, r := range listing.Rules {
		if r.Engine != EngineName {
			t.Fatalf("rule %s of engine %s", r.Name, r.Engine)
		}
		want[i] = engineapi.RuleDescription{Name: r.Name, SeverityLevel: engineapi.SeverityLevel(r.Severity), Tags: r.Tags,
			Description: r.Description, ResourceURLs: r.Resources}
	}
	expectDescriptions(t, descriptions, want)
}

// TestDescribeRules_matches_the_sf_rule_listing compares the rules with
// testdata/sf_rules_eslint.json, the output of
// "sf code-analyzer rules -r eslint -f sf_rules_eslint.json" of code
// analyzer 5.16.0 run in an empty folder.
func TestDescribeRules_matches_the_sf_rule_listing(t *testing.T) {
	t.Chdir(t.TempDir())
	expectSfListing(t, "sf_rules_eslint.json", describe(t, NewEngine(DefaultConfig()), nil))
}

// TestDescribeRules_matches_the_sf_rule_listing_of_a_workspace compares the
// rules with testdata/sf_rules_eslint_workspace.json, the output of
// "sf code-analyzer rules -r eslint -w ws -c code-analyzer.yml -f ..." in
// testdata/sfProject.
func TestDescribeRules_matches_the_sf_rule_listing_of_a_workspace(t *testing.T) {
	project := testDataPath(t, "sfProject")
	t.Chdir(project)
	data, err := os.ReadFile(filepath.Join(project, "code-analyzer.yml"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := engineapi.ParseYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	engines, _ := parsed.(*engineapi.ConfigObject).Get("engines")
	eslintConfig, _ := engines.(*engineapi.ConfigObject).Get(EngineName)
	extractor := engineapi.NewConfigValueExtractor(eslintConfig.(*engineapi.ConfigObject), "engines.eslint", project)
	resolved, err := NewPlugin().CreateEngineConfig(context.Background(), EngineName, extractor)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := NewPlugin().CreateEngine(context.Background(), EngineName, resolved)
	if err != nil {
		t.Fatal(err)
	}
	expectSfListing(t, "sf_rules_eslint_workspace.json", describe(t, engine, newWorkspace(filepath.Join(project, "ws"))))
}
