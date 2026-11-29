package cpd

import (
	"os"
	"testing"
)

// TestMain runs the tests without quirks, which the tests that need them
// set, also in a build with the cpdquirks tag.
func TestMain(m *testing.M) {
	quirks = false
	os.Exit(m.Run())
}
