package cmd

// Tests of the message loader against @salesforce/core's Messages class.
// testdata/messages/gen.mjs writes, with the @salesforce/core of the sf
// plugin:
//   - loaded.json: every bundle of messages/ as markdownLoader parses it (a
//     string for a plain message, an array for a markdown list);
//   - formatted.json: getMessage and getMessages results for tokens;
//   - format.json: Node's util.format results for the specifiers.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func cliReadJSON(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "messages", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

func TestMessageBundlesMatchSalesforceCore(t *testing.T) {
	var loaded map[string]map[string]any
	cliReadJSON(t, "loaded.json", &loaded)
	entries, err := messageFiles.ReadDir("messages")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(loaded) {
		t.Errorf("%d embedded bundles, %d in loaded.json", len(entries), len(loaded))
	}
	for name, want := range loaded {
		bundle := loadBundle(name)
		var gotKeys, wantKeys []string
		for key := range bundle {
			gotKeys = append(gotKeys, key)
		}
		for key := range want {
			wantKeys = append(wantKeys, key)
		}
		sort.Strings(gotKeys)
		sort.Strings(wantKeys)
		if !reflect.DeepEqual(gotKeys, wantKeys) {
			t.Errorf("%s keys %v, want %v", name, gotKeys, wantKeys)
			continue
		}
		for key, value := range want {
			var wantValues []string
			switch v := value.(type) {
			case string:
				wantValues = []string{v}
			case []any:
				for _, item := range v {
					wantValues = append(wantValues, item.(string))
				}
			}
			if !reflect.DeepEqual(bundle[key], wantValues) {
				t.Errorf("%s %s = %q\nwant %q", name, key, bundle[key], wantValues)
			}
		}
	}
}

func TestMessageListsAndStrings(t *testing.T) {
	// The examples of a command are a markdown list: one value for each
	// item, with the indentation of continuation lines removed.
	examples := getMessages(bundleRunCommand, "command.examples")
	if len(examples) < 2 {
		t.Fatalf("%d examples", len(examples))
	}
	for _, example := range examples {
		if strings.HasPrefix(example, "- ") || strings.Contains(example, "\n ") || example != strings.TrimSpace(example) {
			t.Errorf("example not trimmed: %q", example)
		}
	}
	// getMessage joins the items of a list with line breaks.
	if got := getMessage(bundleRunCommand, "command.examples"); got != strings.Join(examples, "\n") {
		t.Errorf("getMessage of a list %q", got)
	}
	// A line that starts with one space and a dash is not a list item, so
	// the message is a string, trimmed.
	if got := loadBundle(bundleProgressEventListener)["execution-spinner.engine-progress"]; !reflect.DeepEqual(got, []string{"- %s at %d% completion."}) {
		t.Errorf("engine-progress = %q", got)
	}
}

func TestGetMessageMatchesSalesforceCore(t *testing.T) {
	var calls []struct {
		Bundle   string   `json:"bundle"`
		Key      string   `json:"key"`
		Tokens   []any    `json:"tokens"`
		Message  string   `json:"message"`
		Messages []string `json:"messages"`
	}
	cliReadJSON(t, "formatted.json", &calls)
	for _, call := range calls {
		if got := getMessage(call.Bundle, call.Key, call.Tokens...); got != call.Message {
			t.Errorf("getMessage(%s, %s, %v) = %q, want %q", call.Bundle, call.Key, call.Tokens, got, call.Message)
		}
		if got := getMessages(call.Bundle, call.Key, call.Tokens...); !reflect.DeepEqual(got, call.Messages) {
			t.Errorf("getMessages(%s, %s, %v) = %q, want %q", call.Bundle, call.Key, call.Tokens, got, call.Messages)
		}
	}
}

func TestGetMessageWithGoTokenTypes(t *testing.T) {
	// The plugin passes Go ints and severity levels where upstream passes
	// numbers.
	got := getMessage(bundleProgressEventListener, "selection-spinner.in-progress-status", "regex", 42.0, 3)
	if want := "Eligible engines: regex; Completion: 42%; Elapsed time: 3s"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got = getMessage(bundleRunAction, "error.severity-threshold-exceeded", int64(2), "Info")
	if want := `2 violations met or exceeded the severity threshold of "Info".`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGetMessageMissingKey(t *testing.T) {
	defer func() {
		want := "Missing message run-command:no.such.key for locale en_US."
		if r := recover(); r != want {
			t.Errorf("panic %v, want %q", r, want)
		}
	}()
	getMessage(bundleRunCommand, "no.such.key")
}

func TestUtilFormatMatchesNode(t *testing.T) {
	var cases []struct {
		Format string `json:"format"`
		Args   []any  `json:"args"`
		Result string `json:"result"`
	}
	cliReadJSON(t, "format.json", &cases)
	for _, tc := range cases {
		if got := utilFormat(tc.Format, tc.Args...); got != tc.Result {
			t.Errorf("utilFormat(%q, %#v) = %q, want %q", tc.Format, tc.Args, got, tc.Result)
		}
	}
}

func TestEmbeddedMessagesMatchUpstream(t *testing.T) {
	// The upstream checkout is present on the machine the port was made
	// on; elsewhere the test is skipped.
	home, _ := os.UserHomeDir()
	upstream := filepath.Join(home, "git", "code-analyzer", "messages")
	if _, err := os.Stat(upstream); err != nil {
		t.Skip("no upstream checkout at " + upstream)
	}
	entries, err := messageFiles.ReadDir("messages")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		embedded, _ := messageFiles.ReadFile("messages/" + entry.Name())
		original, err := os.ReadFile(filepath.Join(upstream, entry.Name()))
		if err != nil {
			t.Errorf("%s: %v", entry.Name(), err)
			continue
		}
		if string(embedded) != string(original) {
			t.Errorf("%s differs from upstream", entry.Name())
		}
	}
}
