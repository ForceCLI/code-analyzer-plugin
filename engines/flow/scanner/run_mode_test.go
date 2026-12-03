package scanner

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// parseFlowWithRunInMode writes a minimal flow with the given runInMode
// (none when empty) and returns its parser, as upstream's
// tests/test_run_mode.py does.
func parseFlowWithRunInMode(t *testing.T, runInMode string, present bool) *Parser {
	t.Helper()
	element := ""
	if present {
		element = "<runInMode>" + runInMode + "</runInMode>"
	}
	flow := `<?xml version="1.0" encoding="UTF-8"?>
<Flow xmlns="http://soap.sforce.com/2006/04/metadata"><apiVersion>68.0</apiVersion><label>RunModeTest</label><processType>AutoLaunchedFlow</processType>` + element + `<status>Active</status><start><locationX>0</locationX><locationY>0</locationY></start></Flow>`
	path := filepath.Join(t.TempDir(), "RunModeTest.flow-meta.xml")
	if err := os.WriteFile(path, []byte(flow), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ParserFromFile(path, nil, NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunInModeUserModeIsRecognized(t *testing.T) {
	if got := parseFlowWithRunInMode(t, "UserMode", true).declaredRunMode; got != RunModeUserMode {
		t.Errorf("declared run mode = %s, want UserMode", got.Name())
	}
}

func TestRunInModeExistingModesAreUnchanged(t *testing.T) {
	for name, want := range map[string]RunMode{
		"SystemModeWithoutSharing": RunModeSystemModeWithoutSharing,
		"SystemModeWithSharing":    RunModeSystemModeWithSharing,
		"DefaultMode":              RunModeDefaultMode,
		" UserMode\n":              RunModeUserMode,
	} {
		if got := parseFlowWithRunInMode(t, name, true).declaredRunMode; got != want {
			t.Errorf("%q: declared run mode = %s, want %s", name, got.Name(), want.Name())
		}
	}
}

func TestRunInModeMissingIsDefaultMode(t *testing.T) {
	if got := parseFlowWithRunInMode(t, "", false).declaredRunMode; got != RunModeDefaultMode {
		t.Errorf("declared run mode = %s, want DefaultMode", got.Name())
	}
}

func TestRunInModeUnknownFallsBackToDefaultModeWithAWarning(t *testing.T) {
	var log bytes.Buffer
	setLogOutput(&log, LevelWarning)
	defer setLogOutput(nil, LevelWarning)
	p := parseFlowWithRunInMode(t, "SomeFutureMode", true)
	if p.declaredRunMode != RunModeDefaultMode {
		t.Errorf("declared run mode = %s, want DefaultMode", p.declaredRunMode.Name())
	}
	want := "| flow_parser.parse | WARNING | Unrecognized runInMode 'SomeFutureMode' in " + p.flowPath + ", treating it as DefaultMode\n"
	if !strings.HasSuffix(log.String(), want) {
		t.Errorf("log = %q, want a line ending with %q", log.String(), want)
	}
}

func TestUserModeSubflowInheritsTheParentMode(t *testing.T) {
	if got := getEffectiveRunMode(RunModeSystemModeWithoutSharing, true, RunModeUserMode); got != RunModeSystemModeWithoutSharing {
		t.Errorf("effective run mode = %s, want SystemModeWithoutSharing", got.Name())
	}
	if got := getEffectiveRunMode(0, false, RunModeUserMode); got != RunModeUserMode {
		t.Errorf("effective run mode = %s, want UserMode", got.Name())
	}
}

func TestEndsIsAControlFlowElementWithAVariableType(t *testing.T) {
	if !slices.Contains(ctrlFlowElem, "ends") {
		t.Error("ends is not a control flow element")
	}
	root, err := ParseBytes([]byte(`<ends xmlns="http://soap.sforce.com/2006/04/metadata"><name>End1</name></ends>`))
	if err != nil {
		t.Fatal(err)
	}
	vt, ok := BuildVartypeFromElem(root)
	if !ok {
		t.Fatal("no variable type for ends")
	}
	if vt.Tag != "ends" || vt.Reference != ReferenceNodeReference {
		t.Errorf("variable type = %+v, want a node reference tagged ends", vt)
	}
}
