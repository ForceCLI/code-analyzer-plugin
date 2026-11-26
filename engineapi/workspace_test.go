package engineapi

import (
	"path/filepath"
	"slices"
	"testing"
)

func sorted(values ...string) []string {
	result := append([]string{}, values...)
	SortStrings(result)
	return result
}

func TestWorkspace(t *testing.T) {
	dir := testDir(t)
	sample := filepath.Join(dir, "testdata", "sampleWorkspace")
	p := func(elements ...string) string {
		return filepath.Join(append([]string{sample}, elements...)...)
	}
	sep := string(filepath.Separator)

	t.Run("getWorkspaceId", func(t *testing.T) {
		t.Run("If a workspace identifier is supplied to the constructor, then the getWorkspaceId method returns it", func(t *testing.T) {
			assertEqual(t, NewWorkspace("someWorkspaceId", []string{sample}, nil, nil).ID(), "someWorkspaceId")
		})
	})

	t.Run("getWorkspaceRoot", func(t *testing.T) {
		rootCases := []struct {
			name     string
			paths    []string
			expected string
			exists   bool
		}{
			{"When workspace is empty, then getWorkspaceRoot returns null", []string{}, "", false},
			{"When workspace contains just a file, then getWorkspaceRoot returns its parent folder",
				[]string{p("sub1", "someFileInSub1.cls")}, p("sub1"), true},
			{"When workspace contains just a folder, then getWorkspaceRoot returns the folder",
				[]string{p("sub1")}, p("sub1"), true},
			{"When workspace contains two files from the same folder (with no common file name overlap), then getWorkspaceRoot their parent folder",
				[]string{p("sub1", "sub2", "someFile1InSub2.cls"), p("sub1", "sub2", "anotherFile.cls")}, p("sub1", "sub2"), true},
			{"When workspace contains two files from the same folder with no common file name overlap (where common name is actually a folder that exists), then getWorkspaceRoot their parent folder (folder not in workspace)",
				[]string{p("sub1", "sub2", "someFile1InSub2.cls"), p("sub1", "sub2", "someFile2InSub2.cls")}, p("sub1", "sub2"), true},
			{"When workspace contains two files from the same folder with no common file name overlap (where common name is actually a folder that exists), then getWorkspaceRoot their parent folder (folder in workspace)",
				[]string{p("sub1", "sub2", "someFile"), p("sub1", "sub2", "someFile1InSub2.cls"), p("sub1", "sub2", "someFile2InSub2.cls")}, p("sub1", "sub2"), true},
			{"When root folder of workspace is also partially the name of another file that is not in the workspace, then getWorkspaceRoot returns the folder",
				[]string{p("sub1", "sub2", "someFile")}, p("sub1", "sub2", "someFile"), true},
			{"When workspace contains a folder and a file from that folder, then getWorkspaceRoot the folder",
				[]string{p("sub1"), p("sub1", "someFileInSub1.cls")}, p("sub1"), true},
			{"When workspace contains various files and folders, then getWorkspaceRoot returns the longest common parent folder",
				[]string{p("sub1", "sub2", "someFile1InSub2.cls"), p("sub1", "sub3"), p("sub1", "someFileInSub1.cls"), p("someFile.cls")}, sample, true},
			{"When workspace contains files from different drives, then getWorkspaceRoot returns null",
				[]string{filepath.Join("C:", "someFolder", "someFile1.cls"), filepath.Join("D:", "someFile2.cls")}, "", false},
			{"When workspace contains files that only have the absolute root folder in common, then getWorkspaceRoot returns it",
				[]string{filepath.Join(sep, "someFolder", "someFile1.cls"), filepath.Join(sep, "someFile2")}, sep, true},
			{"When workspace folder ends in path.sep, then getWorkspaceRoot removes the path.sep",
				[]string{dir + sep}, dir, true},
		}
		for _, tc := range rootCases {
			t.Run(tc.name, func(t *testing.T) {
				root, exists := NewWorkspace("id", tc.paths, nil, nil).Root()
				assertEqual(t, exists, tc.exists)
				assertEqual(t, root, tc.expected)
			})
		}
	})

	explicitlyIncluded := sorted(
		p("sub1", "sub3", "node_modules", "placeholder.txt"),
		p("sub1", "sub3", "someFileInSub3.cls"),
		p("sub1", "sub3", ".gitignore"))
	dotFolder := p("sub1", "sub3", ".someDotFolder")
	nodeModules := p("sub1", "sub3", "node_modules")
	mixedPaths := []string{
		p("someFile.cls"),
		p("sub1", "sub3"),
		p("sub1", "sub3", ".someDotFolder", "subFolder"),
		p("sub1", "sub3", "node_modules", "subFolder", "someFile.cls"),
		p("sub1", "sub3", "someFileInSub3.cls"),
	}
	mixedExpected := sorted(
		p("someFile.cls"),
		p("sub1", "sub3"),
		p("sub1", "sub3", ".someDotFolder", "subFolder"),
		p("sub1", "sub3", "node_modules", "subFolder", "someFile.cls"))

	t.Run("getRawFilesAndFolders", func(t *testing.T) {
		cases := []struct {
			name     string
			paths    []string
			expected []string
		}{
			{"When including a parent folder and child paths under that folder, then the redundant children are removed",
				[]string{filepath.Join(dir, "tEst-data"), filepath.Join(dir, "test-dAta"), dir, filepath.Join(dir, "run.teSt.tS")}, []string{dir}},
			{"When workspace folder ends in path.sep, then getRawFilesAndFolders removes the path.sep",
				[]string{dir + sep}, []string{dir}},
			{"When explicitly including files we normally don't care to process like .gitignore file or a node_modules folder, then getRawFilesAndFolders still includes them",
				explicitlyIncluded, explicitlyIncluded},
			{"When a workspace root happens to live under a dot folder, then the files are not excluded from getRawFilesAndFolders",
				[]string{filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls")},
				sorted(filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls"))},
			{"When a workspace root happens to live under a node_modules folder, then the files are not excluded from getRawFilesAndFolders",
				[]string{filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder")},
				sorted(filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder"))},
			{"When explicitly including paths that lives in a .dotFolder or a node_modules folder then it should still be included with getRawFilesAndFolders even if the .dotFolder is underneath the workspace root",
				mixedPaths, mixedExpected},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				assertEqual(t, NewWorkspace("id", tc.paths, nil, nil).RawFilesAndFolders(), tc.expected)
			})
		}
	})

	t.Run("getRawTargets", func(t *testing.T) {
		t.Run("When no targets are provided, then return undefined", func(t *testing.T) {
			targets, ok := NewWorkspace("id", []string{dir}, nil, nil).RawTargets()
			assertEqual(t, ok, false)
			assertEqual(t, len(targets), 0)
		})
		cases := []struct {
			name     string
			files    []string
			targets  []string
			expected []string
		}{
			{"Although this should never happen in production, if empty targets are provided, then return empty",
				[]string{dir}, []string{}, []string{}},
			{"When duplicates are provided, then we de-dup them", []string{dir},
				[]string{filepath.Join(dir, "tEst-data"), filepath.Join(dir, "test-dAta"), filepath.Join(dir, "someFile.cls"), filepath.Join(dir, "someFile.cls")},
				[]string{filepath.Join(dir, "someFile.cls"), filepath.Join(dir, "tEst-data")}},
			{"When including a parent folder and child paths under that folder, then the redundant children are removed", []string{dir},
				[]string{filepath.Join(dir, "tEst-data"), filepath.Join(dir, "test-dAta"), dir, filepath.Join(dir, "someFile.cls")},
				[]string{dir}},
			{"When including a parent folder and child files from that folder, then the redundant files methods are removed", []string{dir},
				[]string{dir, filepath.Join(dir, "someFile1.cls"), filepath.Join(dir, "someFile2.cls")},
				[]string{dir}},
			{"When workspace folder ends in path.sep, then getRawTargets removes the path.sep", []string{dir},
				[]string{dir + sep}, []string{dir}},
			{"When explicitly including files we normally don't care to process like .gitignore file or a node_modules folder, then getRawTargets still includes them",
				[]string{dir}, explicitlyIncluded, explicitlyIncluded},
			{"When a workspace root happens to live under a dot folder, then the files are not excluded from getRawTargets",
				[]string{filepath.Join(dotFolder, "subFolder")},
				[]string{filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls")},
				sorted(filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls"))},
			{"When a workspace root happens to live under a node_modules folder, then the files are not excluded from getRawTargets",
				[]string{filepath.Join(nodeModules, "subFolder")},
				[]string{filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder")},
				sorted(filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder"))},
			{"When explicitly including paths that lives in a .dotFolder or a node_modules folder then it should still be included with getRawTargets even if the .dotFolder is underneath the workspace root",
				[]string{sample}, mixedPaths, mixedExpected},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				targets, ok := NewWorkspace("id", tc.files, tc.targets, nil).RawTargets()
				assertEqual(t, ok, true)
				assertEqual(t, targets, tc.expected)
			})
		}
	})

	allSampleFiles := sorted(
		p("someFile.cls"),
		p("sub1", "someFileInSub1.cls"),
		p("sub1", "sub2", "anotherFile.cls"),
		p("sub1", "sub2", "someFile", "dummy.cls"),
		p("sub1", "sub2", "someFile1InSub2.cls"),
		p("sub1", "sub2", "someFile2InSub2.cls"),
		p("sub1", "sub3", "someFileInSub3.cls"),
		p("sub1", "sub3", "someOtherFileInSub3.cls"))
	sub3 := p("sub1", "sub3")

	t.Run("getWorkspaceFiles", func(t *testing.T) {
		cases := []struct {
			name     string
			paths    []string
			expected []string
		}{
			{"When explicitly including files we normally don't care to process like .gitignore file or a node_modules folder, then getWorkspaceFiles still includes them",
				explicitlyIncluded, explicitlyIncluded},
			{"When calling getWorkspaceFiles, then all files underneath all subfolders are found while excluding dot files/folders and node_modules",
				[]string{sample}, allSampleFiles},
			{"When workspace is empty, then getWorkspaceFiles is empty", []string{}, []string{}},
			{"When a workspace root happens to live under a dot folder, then the files are not excluded from getWorkspaceFiles",
				[]string{filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls")},
				sorted(filepath.Join(dotFolder, "subFolder", "someOtherFile.cls"), filepath.Join(dotFolder, "someFile.cls"))},
			{"When a workspace root happens to live under a node_modules folder, then the files are not excluded from getWorkspaceFiles",
				[]string{filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder")},
				sorted(filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder", "someFile.cls"))},
			{"When explicitly including paths that lives in a .dotFolder or a node_modules folder then it should still be included with getWorkspaceFiles even if the .dotFolder is underneath the workspace root",
				mixedPaths, sorted(
					p("someFile.cls"),
					p("sub1", "sub3", ".someDotFolder", "subFolder", "someOtherFile.cls"),
					p("sub1", "sub3", "node_modules", "subFolder", "someFile.cls"),
					p("sub1", "sub3", "someFileInSub3.cls"),
					p("sub1", "sub3", "someOtherFileInSub3.cls"))},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				files, err := NewWorkspace("id", tc.paths, nil, nil).WorkspaceFiles()
				assertNoError(t, err)
				assertEqual(t, files, tc.expected)
			})
		}
		t.Run("When a workspace consists a dot file/folder as a direct child underneath the workspace root (as opposed to indirectly) in it, then it should be excluded", func(t *testing.T) {
			w := NewWorkspace("id", []string{sub3}, nil, nil)
			root, _ := w.Root()
			assertEqual(t, root, sub3)
			assertEqual(t, w.RawFilesAndFolders(), []string{sub3})
			files, err := w.WorkspaceFiles()
			assertNoError(t, err)
			assertEqual(t, files, []string{filepath.Join(sub3, "someFileInSub3.cls"), filepath.Join(sub3, "someOtherFileInSub3.cls")})
		})
	})

	t.Run("getTargetedFiles", func(t *testing.T) {
		t.Run("When no targets are provided, then it it should return the same as getWorkspaceFiles", func(t *testing.T) {
			w := NewWorkspace("id", []string{p("someFile.cls"), p("sub1", "someFileInSub1.cls"), p("sub1", "sub2", "anotherFile.cls")}, nil, nil)
			targeted, err := w.TargetedFiles()
			assertNoError(t, err)
			files, err := w.WorkspaceFiles()
			assertNoError(t, err)
			assertEqual(t, targeted, files)
		})
		cases := []struct {
			name     string
			files    []string
			targets  []string
			expected []string
		}{
			{"Although this should never happen in production, if empty targets are provided, then return empty",
				[]string{dir}, []string{}, []string{}},
			{"When redundant targets are provided, then they are filtered out", []string{sample},
				[]string{p("sub1", "sub2", "anotherFile.cls"), p("sub1", "sub2", "anotherFile.cls"), sub3,
					p("sub1", "sub3", "someFileInSub3.cls"), p("sub1", "sub3", "someFileInSub3.cls")},
				[]string{p("sub1", "sub2", "anotherFile.cls"), p("sub1", "sub3", "someFileInSub3.cls"), p("sub1", "sub3", "someOtherFileInSub3.cls")}},
			{"When explicitly including files we normally don't care to process like .gitignore file or a node_modules folder, then getTargetedFiles still includes them",
				[]string{sample}, explicitlyIncluded, explicitlyIncluded},
			{"When calling getTargetedFiles, then all files underneath all subfolders are found while excluding dot files/folders and node_modules",
				[]string{dir}, []string{sample}, allSampleFiles},
			{"When a workspace consists a dot file/folder as a direct child underneath the workspace root (as opposed to indirectly) in it, then it should be excluded",
				[]string{sample}, []string{sub3},
				[]string{filepath.Join(sub3, "someFileInSub3.cls"), filepath.Join(sub3, "someOtherFileInSub3.cls")}},
			{"When targeted files happen to live under a dot folder, then the files are not excluded from getTargetedFiles",
				[]string{sample}, []string{filepath.Join(dotFolder, "subFolder"), filepath.Join(dotFolder, "someFile.cls")},
				sorted(filepath.Join(dotFolder, "subFolder", "someOtherFile.cls"), filepath.Join(dotFolder, "someFile.cls"))},
			{"When targeted files happen to live under a node_modules folder, then the files are not excluded from getWorkspaceFiles",
				[]string{sample}, []string{filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder")},
				sorted(filepath.Join(nodeModules, "placeholder.txt"), filepath.Join(nodeModules, "subFolder", "someFile.cls"))},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				files, err := NewWorkspace("id", tc.files, tc.targets, nil).TargetedFiles()
				assertNoError(t, err)
				assertEqual(t, files, tc.expected)
			})
		}
	})

	t.Run("ignorePatterns", func(t *testing.T) {
		ignoreSomeFile := []string{"**/someFile.cls"}
		t.Run("When ignorePatterns are provided, workspace files are NOT filtered by them", func(t *testing.T) {
			files, err := NewWorkspace("id", []string{sample}, nil, ignoreSomeFile).WorkspaceFiles()
			assertNoError(t, err)
			assertEqual(t, slices.Contains(files, p("someFile.cls")), true)
			assertEqual(t, slices.Contains(files, p("sub1", "sub3", "someFileInSub3.cls")), true)
		})
		t.Run("When ignorePatterns are provided with explicit targets, targeted files ARE filtered by them", func(t *testing.T) {
			files, err := NewWorkspace("id", []string{sample}, []string{sample}, ignoreSomeFile).TargetedFiles()
			assertNoError(t, err)
			assertEqual(t, slices.Contains(files, p("someFile.cls")), false)
			assertEqual(t, slices.Contains(files, p("sub1", "sub3", "someFileInSub3.cls")), true)
			assertEqual(t, slices.Contains(files, p("sub1", "someFileInSub1.cls")), true)
		})
		t.Run("When ignorePatterns are provided without explicit targets, targeted files ARE filtered by them", func(t *testing.T) {
			files, err := NewWorkspace("id", []string{sample}, nil, ignoreSomeFile).TargetedFiles()
			assertNoError(t, err)
			assertEqual(t, slices.Contains(files, p("someFile.cls")), false)
			assertEqual(t, slices.Contains(files, p("sub1", "sub3", "someFileInSub3.cls")), true)
			assertEqual(t, slices.Contains(files, p("sub1", "someFileInSub1.cls")), true)
		})
		t.Run("When ignorePatterns match all files, targeted files is empty but workspace files is not", func(t *testing.T) {
			w := NewWorkspace("id", []string{sample}, nil, []string{"**/*"})
			files, err := w.WorkspaceFiles()
			assertNoError(t, err)
			if len(files) == 0 {
				t.Fatal("expected workspace files")
			}
			targeted, err := w.TargetedFiles()
			assertNoError(t, err)
			assertEqual(t, targeted, []string{})
		})
		t.Run("When a pattern has no slash, then it is matched against the base name", func(t *testing.T) {
			files, err := NewWorkspace("id", []string{sample}, nil, []string{"someFile*.cls"}).TargetedFiles()
			assertNoError(t, err)
			assertEqual(t, files, []string{
				p("sub1", "sub2", "anotherFile.cls"),
				p("sub1", "sub2", "someFile", "dummy.cls"),
				p("sub1", "sub3", "someOtherFileInSub3.cls"),
			})
		})
	})
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/someFile.cls", "someFile.cls", true},
		{"**/someFile.cls", "a/b/someFile.cls", true},
		{"*.cls", "a/b/x.cls", true},
		{"a/*.cls", "a/b/x.cls", false},
		{"**/*", ".hidden/x", true},
		{"./a/*.cls", "a/x.cls", true},
		{"!*.cls", "a/x.cls", false},
		{"!*.cls", "a/x.js", true},
		{"!!*.cls", "a/x.cls", true},
		{"#*.cls", "a/x.cls", false},
		{"{a,b}/*.cls", "b/x.cls", true},
	}
	for _, tc := range cases {
		t.Run(tc.pattern+" "+tc.path, func(t *testing.T) {
			assertEqual(t, MatchGlob(tc.pattern, tc.path, true), tc.want)
		})
	}
}
