package cmd

import (
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

// spinnerFrames are the "dots2" frames of cli-spinners, which oclif's
// spinner uses outside Windows.
var spinnerFrames = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

// windowsSpinnerFrames are the "line" frames oclif uses on Windows.
var windowsSpinnerFrames = []string{"-", "\\", "|", "/"}

type spinnerTask struct {
	action string
	status string
	active bool
}

type pendingWrite struct {
	toErr bool
	text  string
}

// actionSpinner is a port of oclif's ux.action.  While it runs, other
// output is held back and written when the spinner prints its next line.
// On a terminal (stderr a TTY, CI unset, TERM neither dumb nor
// emacs-color) it animates a spinner line that it redraws every 100ms;
// otherwise it writes "action... status" for each status change without
// line breaks, ending the line when it stops.
type actionSpinner struct {
	mu        sync.Mutex
	terminal  *terminalOutput
	animated  bool
	task      *spinnerTask
	capturing bool
	pending   []pendingWrite
	// output is the spinner line on screen; empty when there is none.
	output     string
	frames     []string
	frameIndex int
	ticker     *time.Ticker
	tickerDone chan struct{}
}

func newActionSpinner(terminal *terminalOutput) *actionSpinner {
	env := terminal.env
	animated := env.stderrIsTTY && env.get("CI") == "" && env.get("TERM") != "dumb" && env.get("TERM") != "emacs-color"
	frames := spinnerFrames
	if env.windows {
		frames = windowsSpinnerFrames
	}
	return &actionSpinner{terminal: terminal, animated: animated, frames: frames}
}

func (a *actionSpinner) stream(toErr bool) io.Writer {
	if toErr {
		return a.terminal.errOut
	}
	return a.terminal.out
}

// write sends output to stdout or stderr, or holds it back while the
// spinner runs.
func (a *actionSpinner) write(toErr bool, text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.capturing {
		a.pending = append(a.pending, pendingWrite{toErr: toErr, text: text})
		return
	}
	io.WriteString(a.stream(toErr), text)
}

func (a *actionSpinner) writeSpinner(text string) {
	io.WriteString(a.terminal.errOut, text)
}

// flushPending writes the held-back output, ending it with a line break
// when it does not end with one.
func (a *actionSpinner) flushPending() {
	if len(a.pending) == 0 {
		return
	}
	var last pendingWrite
	output := ""
	for _, p := range a.pending {
		io.WriteString(a.stream(p.toErr), p.text)
		output += p.text
		last = p
	}
	a.pending = nil
	if output != "" && !strings.HasSuffix(output, "\n") {
		io.WriteString(a.stream(last.toErr), "\n")
	}
}

func (a *actionSpinner) start(action, status string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	task := &spinnerTask{action: action, status: status, active: a.task != nil && a.task.active}
	a.task = task
	if a.animated {
		a.startAnimation()
	} else {
		if task.active {
			a.simpleFlush()
		}
		if status != "" {
			a.writeSpinner(action + "... " + status)
		} else {
			a.writeSpinner(action + "...")
		}
	}
	task.active = true
	a.capturing = true
}

func (a *actionSpinner) setStatus(status string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.task == nil || a.task.status == status {
		return
	}
	if !a.animated {
		a.simpleUpdateStatus(status, a.task.status, false)
	}
	a.task.status = status
}

func (a *actionSpinner) stop(status string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.task == nil {
		return
	}
	if a.animated {
		a.task.status = status
		a.stopAnimation()
		a.render(false)
		a.output = ""
	} else {
		a.simpleUpdateStatus(status, a.task.status, true)
	}
	a.task.active = false
	a.task = nil
	a.capturing = false
	a.flushPending()
}

func (a *actionSpinner) simpleUpdateStatus(status, previous string, newline bool) {
	if a.task.active && previous == "" {
		a.writeSpinner(" " + status)
	} else {
		a.writeSpinner(a.task.action + "... " + status)
	}
	if newline || previous == "" {
		a.simpleFlush()
	}
}

func (a *actionSpinner) simpleFlush() {
	a.writeSpinner("\n")
	a.flushPending()
}

func (a *actionSpinner) startAnimation() {
	a.reset()
	a.stopAnimation()
	a.render(false)
	a.ticker = time.NewTicker(100 * time.Millisecond)
	done := make(chan struct{})
	a.tickerDone = done
	ticker := a.ticker
	go func() {
		for {
			select {
			case <-ticker.C:
				a.mu.Lock()
				if a.tickerDone == done {
					a.render(true)
				}
				a.mu.Unlock()
			case <-done:
				return
			}
		}
	}()
}

func (a *actionSpinner) stopAnimation() {
	if a.ticker != nil {
		a.ticker.Stop()
		close(a.tickerDone)
		a.ticker = nil
		a.tickerDone = nil
	}
}

// render redraws the spinner line: it erases the previous line, writes the
// held-back output and writes the new line.
func (a *actionSpinner) render(withFrame bool) {
	if a.task == nil {
		return
	}
	a.reset()
	a.flushPending()
	frame := ""
	if withFrame {
		frame = " " + theme.oclif.magenta.apply(a.frames[a.frameIndex])
		a.frameIndex = (a.frameIndex + 1) % len(a.frames)
	}
	status := ""
	if a.task.status != "" {
		status = " " + a.task.status
	}
	a.output = a.task.action + "..." + frame + status + "\n"
	a.writeSpinner(a.output)
}

func (a *actionSpinner) reset() {
	if a.output == "" {
		return
	}
	width := a.terminal.errTermWidth()
	lines := 0
	for _, line := range strings.Split(stripANSIStyles(a.output), "\n") {
		lines += (utf16Length(line) + width - 1) / width
	}
	a.writeSpinner("\x1b[G" + "\x1b[" + strconv.Itoa(lines) + "A" + "\x1b[J")
	a.output = ""
}
