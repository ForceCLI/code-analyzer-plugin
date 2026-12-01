package lwc

import "testing"

// The recorded cases need file names that ESLint's configuration matches,
// which leaves out names without an extension; these follow Node.js's
// path.basename(p, path.extname(p)) and JavaScript's
// s.charAt(0).toUpperCase() + s.slice(1).
func TestConsistentComponentName_expected_name_follows_node_path_and_javascript_upper_case(t *testing.T) {
	for filename, want := range map[string]string{
		"foo.js":              "Foo",
		"/a/b/myCmp/myCmp.js": "MyCmp",
		".hidden":             ".hidden",
		".hidden.js":          ".hidden",
		"noext":               "Noext",
		"trailing.":           "Trailing",
		"some.dir/foo":        "Foo",
		"a.b.c.js":            "A.b.c",
		"..":                  "..",
		"dir/":                "Dir",
		"ßtraße.js":           "SStraße",
		"ŉx.js":               "ʼNx",
		"\U00010428x.js":      "\U00010428x",
		"":                    "",
	} {
		if got := upperCaseFirstCodeUnit(nodeBasenameWithoutExtname(filename)); got != want {
			t.Errorf("%q: got %q, want %q", filename, got, want)
		}
	}
}
