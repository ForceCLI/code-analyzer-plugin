package cmd

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

// Port of upstream test/lib/utils/WorkspaceUtil.test.ts.  Each case runs in
// the workspace-with-dotted-items folder, as upstream's do.

func libWorkspaceWithDottedItems(t *testing.T) string {
	workspace := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-dotted-items")
	t.Chdir(workspace)
	return workspace
}

func libCreateWorkspaceRawPaths(t *testing.T, input []string) []string {
	t.Helper()
	analyzer := libNewAnalyzer(t, core.ConfigWithDefaults())
	workspace, err := createWorkspace(context.Background(), analyzer, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	return workspace.RawFilesAndFolders()
}

func libAssertSameSet(t *testing.T, actual, expected []string) {
	t.Helper()
	set := map[string]bool{}
	for _, path := range expected {
		set[path] = true
	}
	if len(actual) != len(set) {
		t.Fatalf("got %d paths %v, want %d paths %v", len(actual), actual, len(set), expected)
	}
	for path := range set {
		found := false
		for _, a := range actual {
			if a == path {
				found = true
			}
		}
		if !found {
			t.Errorf("paths %v do not contain %s", actual, path)
		}
	}
}

func TestWorkspaceUtilFileAndFolderMatching(t *testing.T) {
	workspace := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-dotted-items")
	cases := []struct {
		scenario    string
		expectation string
		input       []string
	}{
		{"a single relative file", "just that file", []string{"undotted-file-1.txt"}},
		{"a list of relative files", "just those files", []string{filepath.Join(".", "undotted-directory-a", "undotted-file-2a.txt"), ".dotted-file-2.txt"}},
		{"a single relative folder", "just that folder", []string{"undotted-directory-a"}},
		{"a list of folders", "just those folders", []string{"undotted-directory-a", ".dotted-directory-b"}},
		{"mixed relative folders and files", "just those files/folders", []string{".dotted-file-1.txt", filepath.Join(".", "undotted-directory-b")}},
		{"a single absolute file", "just that file", []string{filepath.Join(workspace, "undotted-file-1.txt")}},
		{"a list of absolute files", "just those files", []string{
			filepath.Join(workspace, "undotted-directory-a", "undotted-file-2a.txt"),
			filepath.Join(workspace, ".dotted-file-2.txt"),
		}},
		// Upstream's case of this name gives a relative folder.
		{"a single absolute folder", "just that folder", []string{"undotted-directory-a"}},
		{"a list of absolute folders", "just those folders", []string{
			filepath.Join(workspace, "undotted-directory-a"),
			filepath.Join(workspace, ".dotted-directory-b"),
		}},
		{"mixed absolute folders and files", "just those files/folders", []string{
			filepath.Join(workspace, ".dotted-file-1.txt"),
			filepath.Join(workspace, "undotted-directory-b"),
		}},
	}
	for _, c := range cases {
		t.Run("Given "+c.scenario+", requests a workspace with "+c.expectation, func(t *testing.T) {
			libWorkspaceWithDottedItems(t)

			actual := libCreateWorkspaceRawPaths(t, c.input)

			var expected []string
			for _, input := range c.input {
				abs, err := filepath.Abs(input)
				if err != nil {
					t.Fatal(err)
				}
				expected = append(expected, abs)
			}
			libAssertSameSet(t, actual, expected)
		})
	}
}

func TestWorkspaceUtilGlobMatching(t *testing.T) {
	workspace := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-dotted-items")
	cases := []struct {
		scenario    string
		expectation string
		input       string
		output      []string
	}{
		{"a single relative file", "just that file", filepath.Join(".", "undotted*1.txt"),
			[]string{filepath.Join(workspace, "undotted-file-1.txt")}},
		{"a list of relative files", "just those files", filepath.Join(".", "undotted*"),
			[]string{filepath.Join(workspace, "undotted-file-1.txt"), filepath.Join(workspace, "undotted-file-2.txt")}},
		{"a single absolute file", "just that file", filepath.Join(workspace, "undotted*1.txt"),
			[]string{filepath.Join(workspace, "undotted-file-1.txt")}},
		{"a list of absolute files", "just those files", filepath.Join(workspace, "undotted*"),
			[]string{filepath.Join(workspace, "undotted-file-1.txt"), filepath.Join(workspace, "undotted-file-2.txt")}},
	}
	for _, c := range cases {
		t.Run("Given a glob that matches "+c.scenario+", requests a workspace with "+c.expectation, func(t *testing.T) {
			libWorkspaceWithDottedItems(t)

			actual := libCreateWorkspaceRawPaths(t, []string{c.input})

			libAssertSameSet(t, actual, c.output)
		})
	}
}

func TestWorkspaceUtilDottedFileAndFolderHandling(t *testing.T) {
	workspace := libTestdata(t, "fixtures", "example-workspaces", "workspace-with-dotted-items")
	seeking := []struct {
		scenario    string
		glob        string
		expectation []string
	}{
		{"the current directory", filepath.Join(".", ".*"), []string{
			filepath.Join(workspace, ".dotted-file-1.txt"),
			filepath.Join(workspace, ".dotted-file-2.txt"),
		}},
		{"dotted subfolders of the current directory", filepath.Join(".", ".*", ".*"), []string{
			filepath.Join(workspace, ".dotted-directory-a", ".dotted-file-1a.txt"),
			filepath.Join(workspace, ".dotted-directory-b", ".dotted-file-1b.txt"),
		}},
		{"undotted subfolders of the current directory", filepath.Join(".", "*", ".*"), []string{
			filepath.Join(workspace, "undotted-directory-a", ".dotted-file-2a.txt"),
			filepath.Join(workspace, "undotted-directory-b", ".dotted-file-2b.txt"),
		}},
	}
	for _, c := range seeking {
		t.Run("A glob explicitly seeking dotted files in "+c.scenario+" will find them", func(t *testing.T) {
			libWorkspaceWithDottedItems(t)

			actual := libCreateWorkspaceRawPaths(t, []string{c.glob})

			libAssertSameSet(t, actual, c.expectation)
		})
	}

	notSeeking := []struct {
		scenario    string
		glob        string
		expectation []string
	}{
		{"the current directory", filepath.Join(".", "*"), []string{
			filepath.Join(workspace, "undotted-file-1.txt"),
			filepath.Join(workspace, "undotted-file-2.txt"),
		}},
		{"dotted subfolders of the current directory", filepath.Join(".", ".**", "*"), []string{
			filepath.Join(workspace, ".dotted-directory-a", "undotted-file-1a.txt"),
			filepath.Join(workspace, ".dotted-directory-b", "undotted-file-1b.txt"),
		}},
		{"undotted subfolders of the current directory", filepath.Join(".", "*", "*"), []string{
			filepath.Join(workspace, "undotted-directory-a", "undotted-file-2a.txt"),
			filepath.Join(workspace, "undotted-directory-b", "undotted-file-2b.txt"),
		}},
	}
	for _, c := range notSeeking {
		t.Run("A glob NOT explicitly seeking dotted items in "+c.scenario+" will find only undotted items", func(t *testing.T) {
			libWorkspaceWithDottedItems(t)

			actual := libCreateWorkspaceRawPaths(t, []string{c.glob})

			libAssertSameSet(t, actual, c.expectation)
		})
	}
}

func TestWorkspaceUtilNegativeGlobsAreUnsupported(t *testing.T) {
	libWorkspaceWithDottedItems(t)
	analyzer := libNewAnalyzer(t, core.ConfigWithDefaults())
	input := filepath.Join("!", ".", "undotted-file-1.txt")

	_, err := createWorkspace(context.Background(), analyzer, []string{input}, nil)

	if err == nil {
		t.Fatal("expected an error")
	}
	// The message mentions globs.
	if !strings.Contains(err.Error(), "glob") {
		t.Errorf("error %q does not mention globs", err.Error())
	}
}
