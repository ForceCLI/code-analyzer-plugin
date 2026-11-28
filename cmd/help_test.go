package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/force/sfplugin"
)

// The help goldens in testdata/cli/help-<command>-<full|short>-<width>.txt
// are produced by testdata/cli/helpgen.mjs, which renders the help with the
// help classes of the sf CLI (SfHelp, SfCommandHelp and @oclif/core's
// CommandHelp) from the 5.16.0 message files and flag definitions.  The
// generator reproduces the captures of the real "sf code-analyzer rules -h",
// "sf code-analyzer config --help" and the four "sf code-analyzer ast-dump"
// help outputs byte for byte.
//
// The goldens have no colors.  sf prints help without colors when stdout is
// not a terminal; on a terminal it colors the help with its theme, which
// the port does not do, so the 120-column terminal cases compare only the
// text and layout.

// cliHelpEnvironment is a run with stdout and stderr as terminals of the
// given width, or not terminals when width is 0.
func cliHelpEnvironment(width int) environment {
	return environment{
		vars:          map[string]string{"COLORTERM": "truecolor"},
		stdoutIsTTY:   width > 0,
		stderrIsTTY:   width > 0,
		stdoutColumns: width,
		stderrColumns: width,
	}
}

func cliHelpRun(t *testing.T, env environment, args ...string) (string, string, int) {
	t.Helper()
	savedEnvironment, savedTheme := currentEnvironment, theme
	currentEnvironment = func() environment { return env }
	t.Cleanup(func() {
		currentEnvironment, theme = savedEnvironment, savedTheme
	})
	t.Setenv(sfplugin.EnvBinName, "")
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func cliHelpGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cli", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cliHelpDiff describes the first line where two texts differ.
func cliHelpDiff(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	for i := 0; i < max(len(wantLines), len(gotLines)); i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g || i >= len(wantLines) || i >= len(gotLines) {
			return fmt.Sprintf("line %d:\nwant: %q\n got: %q", i+1, w, g)
		}
	}
	return ""
}

func TestHelpMatchesOclif(t *testing.T) {
	for _, command := range []string{"run", "rules", "config", "ast-dump"} {
		for _, mode := range []struct {
			name string
			flag string
		}{{"full", "--help"}, {"short", "-h"}} {
			for _, width := range []int{80, 120} {
				name := command + "-" + mode.name + "-" + strconv.Itoa(width)
				t.Run(name, func(t *testing.T) {
					env := cliHelpEnvironment(0)
					if width != 80 {
						env = cliHelpEnvironment(width)
					}
					out, errOut, code := cliHelpRun(t, env, "code-analyzer", command, mode.flag)
					if code != 0 || errOut != "" {
						t.Fatalf("exit code %d, stderr %q", code, errOut)
					}
					want := cliHelpGolden(t, "help-"+name+".txt")
					if out != want {
						t.Errorf("help differs from oclif at %s", cliHelpDiff(want, out))
					}
				})
			}
		}
	}
}

// TestHelpOclifColumns checks that OCLIF_COLUMNS sets the help width as it
// does for oclif, whether or not stdout is a terminal.
func TestHelpOclifColumns(t *testing.T) {
	env := cliHelpEnvironment(0)
	env.vars["OCLIF_COLUMNS"] = "120"
	out, _, _ := cliHelpRun(t, env, "code-analyzer", "rules", "--help")
	if want := cliHelpGolden(t, "help-rules-full-120.txt"); out != want {
		t.Errorf("help differs at %s", cliHelpDiff(want, out))
	}
}

// TestHelpFlagAnywhere checks that -h and --help show the help wherever
// they appear among the flags, and that the topic:command form works.
func TestHelpFlagAnywhere(t *testing.T) {
	want := cliHelpGolden(t, "help-rules-short-80.txt")
	for _, args := range [][]string{
		{"code-analyzer", "rules", "-r", "regex", "-h"},
		{"code-analyzer:rules", "-h"},
		{"code-analyzer", "rules", "--bogus", "-h"},
	} {
		out, _, code := cliHelpRun(t, cliHelpEnvironment(0), args...)
		if code != 0 || out != want {
			t.Errorf("%v: exit code %d, help differs at %s", args, code, cliHelpDiff(want, out))
		}
	}
	// After "--" the arguments are not flags, so -h is not a help request.
	out, _, code := cliHelpRun(t, cliHelpEnvironment(0), "code-analyzer", "rules", "--", "-h")
	if code == 0 || out == want {
		t.Errorf("-h after --: exit code %d, stdout %q", code, out)
	}
}
