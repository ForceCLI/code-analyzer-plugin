package retirejs

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// testdata/messages.json is the message catalog of the upstream package.
func TestMessageCatalogMatchesUpstream(t *testing.T) {
	data, err := os.ReadFile("testdata/messages.json")
	if err != nil {
		t.Fatal(err)
	}
	var upstream engineapi.MessageCatalog
	if err := json.Unmarshal(data, &upstream); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(messageCatalog, upstream) {
		t.Errorf("message catalog differs from upstream")
	}
}
