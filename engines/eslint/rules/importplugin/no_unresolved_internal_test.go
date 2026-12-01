package importplugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// caseInsensitiveFS makes fileExistsWithCaseSync check names as on a file
// system that ignores case, where upstream's CASE_SENSITIVE_FS is false.
func caseInsensitiveFS(t *testing.T) {
	saved := caseSensitiveFS
	caseSensitiveFS = func() bool { return false }
	t.Cleanup(func() { caseSensitiveFS = saved })
}

func TestFileExistsWithCaseSync_compares_each_name_with_its_folder_listing(t *testing.T) {
	caseInsensitiveFS(t)
	files, err := filepath.Abs(filepath.Join("testdata", "tests", "files"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path   string
		strict bool
		want   bool
	}{
		{filepath.Join(files, "jsx", "MyUnCoolComponent.jsx"), false, true},
		{filepath.Join(files, "jsx", "MyUnCoolComponent.jsx"), true, true},
		{filepath.Join(files, "jsx", "MyUncoolComponent.jsx"), false, false},
		{filepath.Join(files, "jsx", "MyUncoolComponent.jsx"), true, false},
		// A core module resolves to no path.
		{"", true, true},
	} {
		if got := fileExistsWithCaseSync(c.path, c.strict); got != c.want {
			t.Errorf("fileExistsWithCaseSync(%q, %v) = %v, want %v", c.path, c.strict, got, c.want)
		}
	}
}

func TestFileExistsWithCaseSync_stops_at_the_working_directory_unless_strict(t *testing.T) {
	caseInsensitiveFS(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// The working directory in other case is not read without strict.
	if !fileExistsWithCaseSync(strings.ToUpper(cwd), false) {
		t.Errorf("the working directory in upper case does not exist without strict")
	}
	if !fileExistsWithCaseSync(cwd, true) {
		t.Errorf("the working directory does not exist with strict")
	}
}

func TestFileExistsWithCaseSync_does_not_check_on_a_case_sensitive_file_system(t *testing.T) {
	saved := caseSensitiveFS
	caseSensitiveFS = func() bool { return true }
	t.Cleanup(func() { caseSensitiveFS = saved })
	if !fileExistsWithCaseSync(filepath.Join("testdata", "no-such-file"), true) {
		t.Error("a case sensitive file system checks names")
	}
}

func TestParsePath_splits_as_path_parse(t *testing.T) {
	for _, c := range []struct{ path, dir, base string }{
		{"/a/b.js", "/a", "b.js"},
		{"/a", "/", "a"},
		{"/", "/", ""},
		{"a", "", "a"},
		{"/a/b/", "/a", "b"},
	} {
		dir, base := parsePath(c.path)
		if dir != c.dir || base != c.base {
			t.Errorf("parsePath(%q) = %q, %q; want %q, %q", c.path, dir, base, c.dir, c.base)
		}
	}
}
