package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/cmd/internal/termtext"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Display shows output to the user.  It is the port of upstream's Display
// interface; viewers arrange data and hand it to a Display.
type Display interface {
	// DisplayError shows a message as a non-fatal error on stderr.
	DisplayError(message string)
	// DisplayWarning shows a message as a warning on stderr.
	DisplayWarning(message string)
	// DisplayInfo shows a message, dimmed, on stdout.
	DisplayInfo(message string)
	// DisplayLog shows a message on stdout.
	DisplayLog(message string)
	// DisplayLogParts shows on stdout, as DisplayLog shows one message, the
	// text that produce passes to write in parts.  It is for a message too
	// long to build as one string, such as the details of millions of
	// violations.
	DisplayLogParts(produce func(write func(text string)))
	// DisplayTable shows a table on stdout.
	DisplayTable(options TableOptions)
	// Confirm asks the user to confirm an action and reports the answer.
	Confirm(message string) bool
	// SpinnerStart starts the spinner with an action and a status, which
	// may be empty.
	SpinnerStart(action, status string)
	SpinnerUpdate(status string)
	SpinnerStop(status string)
}

// TableColumn is a column of a table: the key of the row values it shows
// and its heading.
type TableColumn struct {
	Key  string
	Name string
}

// TableOptions describe a table.  Each row is an object whose values the
// columns select by key.
type TableOptions struct {
	Columns []TableColumn
	Data    []*engineapi.ConfigObject
	// RowCount and Row give the rows one at a time in place of Data, for a
	// table of so many rows that the objects of all of them are not held
	// at once, such as the table of millions of violations.
	RowCount int
	Row      func(i int) *engineapi.ConfigObject
}

// rowCount returns the number of rows.
func (o TableOptions) rowCount() int {
	if o.Row != nil {
		return o.RowCount
	}
	return len(o.Data)
}

// row returns the object of row i.
func (o TableOptions) row(i int) *engineapi.ConfigObject {
	if o.Row != nil {
		return o.Row(i)
	}
	return o.Data[i]
}

// uxDisplay writes to the process's stdout and stderr in the format of sf.
type uxDisplay struct {
	ux     *terminalOutput
	stdin  io.Reader
	prompt time.Duration
}

func newUXDisplay(ux *terminalOutput, stdin io.Reader) *uxDisplay {
	return &uxDisplay{ux: ux, stdin: stdin, prompt: 10 * time.Second}
}

// DisplayError writes the message as oclif's error function does when it
// is told not to exit: wrapped and indented after a red "›".
func (d *uxDisplay) DisplayError(message string) {
	d.ux.writeErr(prettyPrintError("Error: "+message, d.ux.errTermWidth()) + "\n")
}

func (d *uxDisplay) DisplayWarning(message string) {
	d.ux.writeErr(theme.ansis.bold.chain(theme.ansis.yellow).apply("Warning:") + " " + message + "\n")
}

func (d *uxDisplay) DisplayInfo(message string) {
	d.ux.writeOut(theme.ansis.dim.apply(message) + "\n")
}

func (d *uxDisplay) DisplayLog(message string) {
	d.ux.writeOut(message + "\n")
}

// logChunkSize is the number of bytes of a message that DisplayLogParts
// collects before writing them.
const logChunkSize = 64 << 10

// DisplayLogParts writes the parts as they are produced, collected into
// writes of about logChunkSize bytes, and then the line break that
// DisplayLog adds.
func (d *uxDisplay) DisplayLogParts(produce func(write func(text string))) {
	var out strings.Builder
	produce(func(text string) {
		out.WriteString(text)
		if out.Len() >= logChunkSize {
			d.ux.writeOut(out.String())
			out.Reset()
		}
	})
	out.WriteString("\n")
	d.ux.writeOut(out.String())
}

func (d *uxDisplay) DisplayTable(options TableOptions) {
	writeTable(d.ux.writeOut, options, d.ux.env)
}

// Confirm asks on stdout and reads the answer from stdin.  It returns false
// for any answer but y or yes, at the end of the input, and when no answer
// arrives within ten seconds, as sf's confirm prompt does.
func (d *uxDisplay) Confirm(message string) bool {
	d.ux.writeOut(theme.ansis.green.apply("?") + " " + theme.ansis.bold.apply(message) + " " + theme.ansis.dim.apply("(y/N)") + " ")
	answers := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(d.stdin).ReadString('\n')
		answers <- line
	}()
	select {
	case line := <-answers:
		if !strings.HasSuffix(line, "\n") {
			d.ux.writeOut("\n")
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		return answer == "y" || answer == "yes"
	case <-time.After(d.prompt):
		d.ux.writeOut("\n")
		return false
	}
}

func (d *uxDisplay) SpinnerStart(action, status string) {
	d.ux.action.start(action, status)
}

func (d *uxDisplay) SpinnerUpdate(status string) {
	d.ux.action.setStatus(status)
}

func (d *uxDisplay) SpinnerStop(status string) {
	d.ux.action.stop(status)
}

// prettyPrintError formats a message as oclif's prettyPrint: wrapped to
// the terminal width less 6 columns, indented by 3 spaces, prefixed with a
// red "›" and indented by 1 space.
func prettyPrintError(formatted string, width int) string {
	output := termtext.WrapANSI(formatted, width-6, termtext.WrapOptions{Hard: true, Trim: false, WordWrap: true})
	output = termtext.IndentString(output, 3, " ", false)
	bang := "›"
	if os.PathSeparator == '\\' {
		bang = "»"
	}
	output = termtext.IndentString(output, 1, theme.oclif.red.apply(bang), true)
	return termtext.IndentString(output, 1, " ", false)
}

// terminalOutput writes to stdout and stderr and owns the action spinner,
// which holds back other output while it runs, as oclif's ux.action does.
type terminalOutput struct {
	out, errOut io.Writer
	env         environment
	action      *actionSpinner
}

func newTerminalOutput(out, errOut io.Writer, env environment) *terminalOutput {
	t := &terminalOutput{out: out, errOut: errOut, env: env}
	t.action = newActionSpinner(t)
	return t
}

func (t *terminalOutput) writeOut(s string) {
	t.action.write(false, s)
}

func (t *terminalOutput) writeErr(s string) {
	t.action.write(true, s)
}

// errTermWidth is oclif's errtermwidth: OCLIF_COLUMNS, else the width of
// the stderr terminal (at least 40), else 80.
func (t *terminalOutput) errTermWidth() int {
	return termWidth(t.env, t.env.stderrIsTTY, t.env.stderrColumns)
}

func (t *terminalOutput) stdTermWidth() int {
	return termWidth(t.env, t.env.stdoutIsTTY, t.env.stdoutColumns)
}

func termWidth(env environment, isTTY bool, columns int) int {
	if n, err := strconv.Atoi(env.get("OCLIF_COLUMNS")); err == nil && n != 0 {
		return n
	}
	if !isTTY || columns < 1 {
		return 80
	}
	if columns < 40 {
		return 40
	}
	return columns
}

// writeError prints an error the way sf prints the error a command throws
// and returns the exit status.
func writeError(errOut io.Writer, e *commandError) int {
	message := theme.ansis.bold.chain(theme.ansis.red).apply(fmt.Sprintf("Error (%s):", e.label())) + " " + e.message
	parts := []string{message, ""}
	if len(e.actions) > 0 {
		parts = append(parts, "\n"+theme.ansis.dim.apply("Try this:")+"\n")
		for _, action := range e.actions {
			parts = append(parts, theme.ansis.dim.apply(action))
		}
	}
	fmt.Fprint(errOut, strings.Join(parts, "\n")+"\n\n")
	return e.exitCode
}
