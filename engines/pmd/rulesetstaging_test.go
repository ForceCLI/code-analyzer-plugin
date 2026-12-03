package pmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests transcribed from test/ruleset-staging.test.ts of
// code-analyzer-pmd-engine 0.48.0. The port stages a map from class path
// names to files instead of copies in a folder.

func stagingTestFolder(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(base, "scanner"), 0o755); err != nil {
		t.Fatal(err)
	}
	return base
}

func rulesetWithRefs(refs ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><ruleset name="x">`)
	for _, r := range refs {
		b.WriteString(`<rule ref="` + r + `"/>`)
	}
	b.WriteString(`</ruleset>`)
	return b.String()
}

func writeStagingFile(t *testing.T, file, content string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stagedNames(staged map[string]string) []string {
	var names []string
	for name := range staged {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestStageReferencedRulesets_stages_only_the_referenced_sibling_xml_file(t *testing.T) {
	base := stagingTestFolder(t)
	writeStagingFile(t, filepath.Join(base, "scanner", "full.xml"), rulesetWithRefs())
	writeStagingFile(t, filepath.Join(base, "scanner", "unrelated.xml"), rulesetWithRefs())
	writeStagingFile(t, filepath.Join(base, "Evil.class"), "not really a class")
	wrapper := filepath.Join(base, "wrapper.xml")
	writeStagingFile(t, wrapper, rulesetWithRefs("scanner/full.xml/MyRule"))

	staged := stageReferencedRulesets([]string{wrapper}, base)
	if got := stagedNames(staged); !slices.Equal(got, []string{"scanner/full.xml"}) {
		t.Errorf("staged %v", got)
	}
	if staged["scanner/full.xml"] != filepath.Join(base, "scanner", "full.xml") {
		t.Errorf("staged %v", staged)
	}
}

func TestStageReferencedRulesets_stages_transitively_and_tolerates_cycles(t *testing.T) {
	base := stagingTestFolder(t)
	writeStagingFile(t, filepath.Join(base, "a.xml"), rulesetWithRefs("b.xml/R"))
	writeStagingFile(t, filepath.Join(base, "b.xml"), rulesetWithRefs("a.xml/R", "scanner/c.xml"))
	writeStagingFile(t, filepath.Join(base, "scanner", "c.xml"), rulesetWithRefs())
	wrapper := filepath.Join(base, "wrapper.xml")
	writeStagingFile(t, wrapper, rulesetWithRefs("a.xml/R"))

	got := stagedNames(stageReferencedRulesets([]string{wrapper}, base))
	if !slices.Equal(got, []string{"a.xml", "b.xml", "scanner/c.xml"}) {
		t.Errorf("staged %v", got)
	}
}

func TestStageReferencedRulesets_stages_a_relative_ruleset_given_directly(t *testing.T) {
	base := stagingTestFolder(t)
	writeStagingFile(t, filepath.Join(base, "scanner", "full.xml"), rulesetWithRefs())
	got := stagedNames(stageReferencedRulesets([]string{"scanner/full.xml"}, base))
	if !slices.Equal(got, []string{"scanner/full.xml"}) {
		t.Errorf("staged %v", got)
	}
}

func TestStageReferencedRulesets_stages_nothing_outside_the_base_folder_absolute_or_not_xml(t *testing.T) {
	base := stagingTestFolder(t)
	outside := filepath.Join(filepath.Dir(base), "outside.xml")
	writeStagingFile(t, outside, rulesetWithRefs())
	writeStagingFile(t, filepath.Join(base, "Evil.class"), "x")
	wrapper := filepath.Join(base, "wrapper.xml")
	writeStagingFile(t, wrapper, rulesetWithRefs("../outside.xml/R", outside+"/R", "Evil.class", "does/not/exist.xml/R"))
	if staged := stageReferencedRulesets([]string{wrapper}, base); staged != nil {
		t.Errorf("staged %v", staged)
	}
}

func TestStageReferencedRulesets_does_not_stage_a_symbolic_link_to_a_file_outside_the_base_folder(t *testing.T) {
	base := stagingTestFolder(t)
	outside := filepath.Join(filepath.Dir(base), "secret.xml")
	writeStagingFile(t, outside, rulesetWithRefs())
	if err := os.Symlink(outside, filepath.Join(base, "link.xml")); err != nil {
		t.Skip(err)
	}
	wrapper := filepath.Join(base, "wrapper.xml")
	writeStagingFile(t, wrapper, rulesetWithRefs("link.xml/R"))
	if staged := stageReferencedRulesets([]string{wrapper}, base); staged != nil {
		t.Errorf("staged %v", staged)
	}
}

func TestStageReferencedRulesets_ignores_rulesets_that_are_not_files_on_disk(t *testing.T) {
	base := stagingTestFolder(t)
	if staged := stageReferencedRulesets([]string{filepath.Join(base, "missing.xml"), "category/apex/design.xml"}, base); staged != nil {
		t.Errorf("staged %v", staged)
	}
}

// The class path resource names that find a staged file.
func TestStagedResourceName_resolves_dot_segments_inside_the_staging_folder(t *testing.T) {
	for name, want := range map[string]string{"scanner/full.xml": "scanner/full.xml", "./scanner/./full.xml": "scanner/full.xml",
		"scanner/../a.xml": "a.xml", "/a.xml": "a.xml"} {
		if got, ok := stagedResourceName(name); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{"../a.xml", ".", "a/../../b.xml"} {
		if got, ok := stagedResourceName(name); ok {
			t.Errorf("%q: %q", name, got)
		}
	}
}

func TestResolveSibling_resolves_relative_references_against_the_folder_of_an_absolute_ruleset(t *testing.T) {
	dir := t.TempDir()
	writeStagingFile(t, filepath.Join(dir, "other.xml"), rulesetWithRefs())
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStagingFile(t, filepath.Join(dir, "sub", "x.xml"), rulesetWithRefs())
	parent := newRefID(filepath.Join(dir, "rs.xml"))
	for _, tc := range []struct{ ref, want string }{
		{"other.xml/Other", filepath.Join(dir, "other.xml") + "/Other"},
		{"other.xml", filepath.Join(dir, "other.xml")},
		{"sub//x.xml/R", filepath.Join(dir, "sub", "x.xml") + "/R"},
		{"./sub/x.xml/R", dir + "/./sub/x.xml/R"},
		{"missing.xml/R", "missing.xml/R"},
		{"sub/R", "sub/R"},
		{"category/apex/design.xml/NcssCount", "category/apex/design.xml/NcssCount"},
		{"Other", "Other"},
	} {
		if got := resolveSibling(parent, newRefID(tc.ref)).String(); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.ref, got, tc.want)
		}
	}
	// A relative ruleset (a class path resource) has a folder relative to
	// the folder Java runs in, where the file is not.
	t.Chdir(dir)
	if got := resolveSibling(newRefID("sub/x.xml"), newRefID("other.xml/Other")).String(); got != "other.xml/Other" {
		t.Errorf("relative parent: %q", got)
	}
}
