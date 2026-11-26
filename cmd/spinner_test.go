package cmd

// Tests of the port of oclif's ux.action: SimpleAction when stderr is not a
// terminal, SpinnerAction when it is (oclif/core lib/ux/action/simple.js,
// spinner.js and base.js), and of the Display that writes through it.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// cliSyncBuffer is a bytes.Buffer that the animation goroutine can write
// while the test reads it.
type cliSyncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *cliSyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *cliSyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// cliTerminal creates a terminal output for env with the theme of env.
func cliTerminal(t *testing.T, env environment) (*terminalOutput, *cliSyncBuffer, *cliSyncBuffer) {
	t.Helper()
	savedTheme := theme
	theme = detectColors(env)
	out, errOut := &cliSyncBuffer{}, &cliSyncBuffer{}
	terminal := newTerminalOutput(out, errOut, env)
	t.Cleanup(func() {
		terminal.action.mu.Lock()
		terminal.action.stopAnimation()
		terminal.action.mu.Unlock()
		theme = savedTheme
	})
	return terminal, out, errOut
}

func TestSimpleActionStatusUpdates(t *testing.T) {
	terminal, out, errOut := cliTerminal(t, environment{vars: map[string]string{}})
	display := newUXDisplay(terminal, strings.NewReader(""))
	display.SpinnerStart("Selecting rules", "Completion: 0%")
	display.DisplayLog("held back")
	display.SpinnerUpdate("Completion: 50%")
	// A status equal to the current one writes nothing.
	display.SpinnerUpdate("Completion: 50%")
	display.SpinnerUpdate("Completion: 100%")
	if got := out.String(); got != "" {
		t.Fatalf("stdout written while the spinner runs: %q", got)
	}
	display.SpinnerStop("done.")
	wantErr := "Selecting rules... Completion: 0%Selecting rules... Completion: 50%Selecting rules... Completion: 100%Selecting rules... done.\n"
	if got := errOut.String(); got != wantErr {
		t.Errorf("stderr %q\nwant %q", got, wantErr)
	}
	if got := out.String(); got != "held back\n" {
		t.Errorf("stdout %q", got)
	}
	display.DisplayLog("after")
	if got := out.String(); got != "held back\nafter\n" {
		t.Errorf("stdout after the spinner %q", got)
	}
}

func TestSimpleActionWithoutInitialStatus(t *testing.T) {
	// With no previous status, SimpleAction writes " status" after the
	// action, ends the line and flushes the held-back output.
	terminal, out, errOut := cliTerminal(t, environment{vars: map[string]string{}})
	a := terminal.action
	a.start("Executing rules", "")
	terminal.writeOut("partial")
	a.setStatus("first")
	if got := errOut.String(); got != "Executing rules... first\n" {
		t.Errorf("stderr %q", got)
	}
	if got := out.String(); got != "partial\n" {
		t.Errorf("held-back output without a line break is ended with one: %q", got)
	}
	a.setStatus("second\n- engine at 100% completion.")
	a.stop("done.")
	want := "Executing rules... first\nExecuting rules... second\n- engine at 100% completion.Executing rules... done.\n"
	if got := errOut.String(); got != want {
		t.Errorf("stderr %q\nwant %q", got, want)
	}
}

func TestSimpleActionStopWithoutStatusChange(t *testing.T) {
	terminal, _, errOut := cliTerminal(t, environment{vars: map[string]string{}})
	terminal.action.start("Selecting rules", "")
	terminal.action.stop("done.")
	if got := errOut.String(); got != "Selecting rules... done.\n" {
		t.Errorf("stderr %q", got)
	}
	// Stopping again, or updating with no task, writes nothing.
	terminal.action.stop("again")
	terminal.action.setStatus("x")
	if got := errOut.String(); got != "Selecting rules... done.\n" {
		t.Errorf("stderr after a second stop %q", got)
	}
}

func TestSimpleActionStartWhileActive(t *testing.T) {
	// A start while a task is active ends the line of the previous task
	// and flushes the held-back output, as SimpleAction._render does.
	terminal, out, errOut := cliTerminal(t, environment{vars: map[string]string{}})
	terminal.action.start("First", "a")
	terminal.writeOut("one\n")
	terminal.action.start("Second", "b")
	if got := out.String(); got != "one\n" {
		t.Errorf("stdout %q", got)
	}
	terminal.writeErr("warning\n")
	terminal.action.stop("done")
	want := "First... a\nSecond... bSecond... done\nwarning\n"
	if got := errOut.String(); got != want {
		t.Errorf("stderr %q\nwant %q", got, want)
	}
}

func TestSimpleActionHeldBackStreams(t *testing.T) {
	// Held-back writes keep their stream and order; the line break added
	// after output without one goes to the stream of the last write.
	terminal, out, errOut := cliTerminal(t, environment{vars: map[string]string{}})
	terminal.action.start("Working", "x")
	terminal.writeOut("to stdout\n")
	terminal.writeErr("to stderr")
	terminal.action.stop("done")
	if got := out.String(); got != "to stdout\n" {
		t.Errorf("stdout %q", got)
	}
	if got := errOut.String(); got != "Working... xWorking... done\nto stderr\n" {
		t.Errorf("stderr %q", got)
	}
}

func TestSpinnerStoppedWithErrorWhenCommandFails(t *testing.T) {
	// sf-plugins-core stops a running spinner with a bold red "Error"
	// before it prints the error.
	saved := rulesAction
	rulesAction = func(_ context.Context, deps RulesDependencies, _ RulesInput) error {
		display := deps.LogListeners[0].(*logEventDisplayer).display
		display.SpinnerStart("Selecting rules", "Completion: 10%")
		display.DisplayLog("pending")
		return errors.New("boom")
	}
	t.Cleanup(func() { rulesAction = saved })
	r := cliRun(t, "code-analyzer", "rules")
	wantErr := "Selecting rules... Completion: 10%Selecting rules... \x1b[1m\x1b[31mError\x1b[39m\x1b[22m\n" +
		"\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m boom\n\n\n"
	if r.code != 1 || r.stderr != wantErr || r.stdout != "pending\n" {
		t.Errorf("exit code %d, stdout %q, stderr %q\nwant %q", r.code, r.stdout, r.stderr, wantErr)
	}
}

func TestActionTypeSelection(t *testing.T) {
	cases := []struct {
		name     string
		env      environment
		animated bool
	}{
		{"stderr not a terminal", environment{vars: map[string]string{}, stdoutIsTTY: true}, false},
		{"stderr a terminal", environment{vars: map[string]string{}, stderrIsTTY: true}, true},
		{"CI set", environment{vars: map[string]string{"CI": "true"}, stderrIsTTY: true}, false},
		{"CI empty", environment{vars: map[string]string{"CI": ""}, stderrIsTTY: true}, true},
		{"TERM dumb", environment{vars: map[string]string{"TERM": "dumb"}, stderrIsTTY: true}, false},
		{"TERM emacs-color", environment{vars: map[string]string{"TERM": "emacs-color"}, stderrIsTTY: true}, false},
		{"TERM xterm", environment{vars: map[string]string{"TERM": "xterm"}, stderrIsTTY: true}, true},
	}
	for _, tc := range cases {
		terminal := newTerminalOutput(&bytes.Buffer{}, &bytes.Buffer{}, tc.env)
		if terminal.action.animated != tc.animated {
			t.Errorf("%s: animated %v, want %v", tc.name, terminal.action.animated, tc.animated)
		}
	}
	unix := newTerminalOutput(&bytes.Buffer{}, &bytes.Buffer{}, environment{vars: map[string]string{}})
	if strings.Join(unix.action.frames, "") != "⣾⣽⣻⢿⡿⣟⣯⣷" {
		t.Errorf("frames %q, want the dots2 frames", unix.action.frames)
	}
	windows := newTerminalOutput(&bytes.Buffer{}, &bytes.Buffer{}, environment{vars: map[string]string{}, windows: true})
	if strings.Join(windows.action.frames, "") != `-\|/` {
		t.Errorf("Windows frames %q, want the line frames", windows.action.frames)
	}
}

// cliTTYEnvironment is a terminal 80 columns wide with colors off.
func cliTTYEnvironment() environment {
	return environment{vars: map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "0"}, stdoutIsTTY: true, stderrIsTTY: true, stdoutColumns: 80, stderrColumns: 80}
}

func TestSpinnerActionAnimation(t *testing.T) {
	terminal, out, errOut := cliTerminal(t, cliTTYEnvironment())
	a := terminal.action
	a.start("Selecting rules", "Completion: 0%")
	if got := errOut.String(); got != "Selecting rules... Completion: 0%\n" {
		t.Fatalf("first render %q", got)
	}
	terminal.writeOut("held")
	a.setStatus("Completion: 50%")
	// The spinner redraws every 100ms; wait for at least three frames.
	deadline := time.Now().Add(5 * time.Second)
	for strings.Count(errOut.String(), "\x1b[G") < 3 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := out.String(); got != "held\n" {
		t.Errorf("held-back stdout is written at the next frame, ended with a line break: %q", got)
	}
	a.stop("done.")
	got := errOut.String()
	// Each redraw moves to the first column, up the lines of the previous
	// spinner line and erases down, then writes the line with the next
	// frame.
	redraws := strings.Split(strings.TrimPrefix(got, "Selecting rules... Completion: 0%\n"), "\x1b[G\x1b[1A\x1b[J")
	if redraws[0] != "" || len(redraws) < 4 {
		t.Fatalf("stderr %q", got)
	}
	redraws = redraws[1:]
	if last := redraws[len(redraws)-1]; last != "Selecting rules... done.\n" {
		t.Errorf("last line %q, want the line without a frame", last)
	}
	frame := regexp.MustCompile(`^Selecting rules\.\.\. (.) Completion: (0|50)%\n$`)
	for i, line := range redraws[:len(redraws)-1] {
		m := frame.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("redraw %d is %q", i, line)
		}
		if want := spinnerFrames[i%len(spinnerFrames)]; m[1] != want {
			t.Errorf("redraw %d has frame %q, want %q", i, m[1], want)
		}
	}
	// No redraw after the stop.
	before := errOut.String()
	time.Sleep(250 * time.Millisecond)
	if after := errOut.String(); after != before {
		t.Errorf("the spinner wrote after it stopped: %q", strings.TrimPrefix(after, before))
	}
}

func TestSpinnerActionErasesWrappedLines(t *testing.T) {
	// A line longer than the terminal takes more than one row; the reset
	// moves up one row for each, counting UTF-16 code units after removing
	// ANSI codes, as oclif's _lines does.
	terminal, _, errOut := cliTerminal(t, cliTTYEnvironment())
	a := terminal.action
	status := strings.Repeat("x", 70) + "\nsecond line"
	a.start("Selecting rules", status)
	a.stop("done.")
	got := errOut.String()
	want := "\x1b[G\x1b[3A\x1b[JSelecting rules... done.\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("stderr %q\ndoes not end with %q", got, want)
	}
}

func TestSpinnerActionWidthFromOclifColumns(t *testing.T) {
	env := cliTTYEnvironment()
	env.vars["OCLIF_COLUMNS"] = "20"
	terminal, _, errOut := cliTerminal(t, env)
	terminal.action.start("Selecting rules", strings.Repeat("y", 30))
	terminal.action.stop("done.")
	// "Selecting rules... " and 30 characters are 49 columns: 3 rows of 20.
	if got := errOut.String(); !strings.HasSuffix(got, "\x1b[G\x1b[3A\x1b[JSelecting rules... done.\n") {
		t.Errorf("stderr %q", got)
	}
}

func TestSpinnerActionColoredFrame(t *testing.T) {
	// The frame is magenta when oclif colors, which needs color support on
	// both stdout and stderr.
	env := environment{vars: map[string]string{"TERM": "xterm-256color"}, stdoutIsTTY: true, stderrIsTTY: true, stdoutColumns: 80, stderrColumns: 80}
	terminal, _, errOut := cliTerminal(t, env)
	a := terminal.action
	a.start("Working", "")
	a.mu.Lock()
	a.render(true)
	a.mu.Unlock()
	a.stop("done")
	if !regexp.MustCompile("Working\\.\\.\\. \x1b\\[35m.\x1b\\[39m\n").MatchString(errOut.String()) {
		t.Errorf("no magenta frame in %q", errOut.String())
	}
}

func TestTermWidth(t *testing.T) {
	cases := []struct {
		vars    map[string]string
		isTTY   bool
		columns int
		want    int
	}{
		{nil, false, 0, 80},
		{nil, true, 120, 120},
		{nil, true, 0, 80},
		{nil, true, 30, 40},
		{map[string]string{"OCLIF_COLUMNS": "50"}, false, 0, 50},
		{map[string]string{"OCLIF_COLUMNS": "0"}, true, 100, 100},
		{map[string]string{"OCLIF_COLUMNS": "x"}, true, 100, 100},
	}
	for _, tc := range cases {
		if got := termWidth(environment{vars: tc.vars}, tc.isTTY, tc.columns); got != tc.want {
			t.Errorf("termWidth(%v, %v, %d) = %d, want %d", tc.vars, tc.isTTY, tc.columns, got, tc.want)
		}
	}
}

func TestUXDisplayFormats(t *testing.T) {
	terminal, out, errOut := cliTerminal(t, cliEnvironment())
	display := newUXDisplay(terminal, strings.NewReader(""))
	display.DisplayLog("log")
	display.DisplayInfo("info")
	display.DisplayWarning("careful")
	display.DisplayError("broken")
	if got, want := out.String(), "log\n\x1b[2minfo\x1b[22m\n"; got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
	// oclif colors the "›" only when stdout and stderr support color.
	if got, want := errOut.String(), "\x1b[1m\x1b[33mWarning:\x1b[39m\x1b[22m careful\n ›   Error: broken\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestUXDisplayErrorWraps(t *testing.T) {
	terminal, _, errOut := cliTerminal(t, environment{vars: map[string]string{"OCLIF_COLUMNS": "30"}})
	newUXDisplay(terminal, nil).DisplayError("one two three four five six seven")
	// oclif's prettyPrint wraps with trim off, so the line keeps the space
	// at which it was broken (checked with @oclif/core's pretty-print.js).
	want := " ›   Error: one two three \n ›   four five six seven\n"
	if got := errOut.String(); got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestUXDisplayConfirm(t *testing.T) {
	cases := []struct {
		input string
		want  bool
		tail  string
	}{
		{"y\n", true, ""},
		{"YES\n", true, ""},
		{"n\n", false, ""},
		{"\n", false, ""},
		{"", false, "\n"},
	}
	for _, tc := range cases {
		terminal, out, _ := cliTerminal(t, environment{vars: map[string]string{}})
		display := newUXDisplay(terminal, strings.NewReader(tc.input))
		if got := display.Confirm("Overwrite?"); got != tc.want {
			t.Errorf("answer %q: %v, want %v", tc.input, got, tc.want)
		}
		if got := out.String(); got != "? Overwrite? (y/N) "+tc.tail {
			t.Errorf("answer %q: stdout %q", tc.input, got)
		}
	}
}

func TestUXDisplayConfirmTimesOut(t *testing.T) {
	terminal, out, _ := cliTerminal(t, environment{vars: map[string]string{}})
	reader, writer := io.Pipe()
	defer writer.Close()
	display := newUXDisplay(terminal, reader)
	display.prompt = 50 * time.Millisecond
	if display.Confirm("Overwrite?") {
		t.Error("confirmed without an answer")
	}
	if got := out.String(); got != "? Overwrite? (y/N) \n" {
		t.Errorf("stdout %q", got)
	}
}
