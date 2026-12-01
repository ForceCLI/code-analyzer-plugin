package retirejs

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

func TestScanFileContent_gives_the_same_components_for_a_large_file_as_for_a_small_one(t *testing.T) {
	library, err := os.ReadFile("testdata/scenarios/1_hasJsLibraryWithVulnerability/jquery-3.1.0.js")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := BundledRepository()
	if err != nil {
		t.Fatal(err)
	}
	small, err := repo.ScanFileContent(jsregex.DecodeUTF8(library))
	if err != nil {
		t.Fatal(err)
	}
	if len(small) == 0 {
		t.Fatal("jquery 3.1.0 was not detected")
	}
	// Padding after the library makes the text long enough for the
	// patterns to be matched on several goroutines.
	padding := strings.Repeat("// padding line of a large file\n", parallelScanMinLength/32+1)
	large := append(append([]byte{}, library...), padding...)
	if len(large) < parallelScanMinLength {
		t.Fatalf("large file of %d bytes", len(large))
	}
	got, err := repo.ScanFileContent(jsregex.DecodeUTF8(large))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, small) {
		t.Errorf("large file gives %+v, small file %+v", got, small)
	}
}
