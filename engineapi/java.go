package engineapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// JavaCommandExecutor runs java commands for engines that are written in
// Java.
type JavaCommandExecutor struct {
	javaCommand  string
	emitLogEvent func(level LogLevel, message string)
}

// NewJavaCommandExecutor returns an executor that runs javaCommand, "java"
// when empty.  emitLogEvent receives a Fine log event naming each command;
// it may be nil.
func NewJavaCommandExecutor(javaCommand string, emitLogEvent func(level LogLevel, message string)) *JavaCommandExecutor {
	if javaCommand == "" {
		javaCommand = "java"
	}
	if emitLogEvent == nil {
		emitLogEvent = func(LogLevel, string) {}
	}
	return &JavaCommandExecutor{javaCommand: javaCommand, emitLogEvent: emitLogEvent}
}

// Exec runs java with javaCmdArgs, prefixed with -cp and javaClassPaths
// when javaClassPaths is not empty.  processStdOut, when not nil, receives
// each line of standard output; lines that contain only white space are
// skipped.  A non-zero exit code returns an error with the JavaCommandError
// message, which includes standard error.
//
// The command runs in the folder of the running executable, as upstream
// runs it in the folder of its module, so that a java executable in the
// analyzed project's folder is not run instead of the one on the PATH.
func (j *JavaCommandExecutor) Exec(ctx context.Context, javaCmdArgs, javaClassPaths []string, processStdOut func(line string)) error {
	allJavaArgs := javaCmdArgs
	if len(javaClassPaths) > 0 {
		allJavaArgs = append([]string{"-cp", strings.Join(javaClassPaths, string(os.PathListSeparator))}, javaCmdArgs...)
	}

	quoted := make([]string, len(allJavaArgs))
	for i, arg := range allJavaArgs {
		if strings.HasPrefix(arg, "-") {
			quoted[i] = arg
		} else {
			quoted[i] = `"` + arg + `"`
		}
	}
	j.emitLogEvent(LogLevelFine, "Calling command: "+j.javaCommand+" "+strings.Join(quoted, " "))

	cmd := exec.CommandContext(ctx, j.javaCommand, allJavaArgs...)
	if dir, err := executableDir(); err == nil {
		cmd.Dir = dir
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	exitCode := 0
	if err := cmd.Start(); err != nil {
		// Node reports a command that cannot be started with a negative
		// exit code, such as -2 for ENOENT.
		exitCode = -2
		stderr.WriteString(err.Error())
	} else {
		var processErr error
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
		for scanner.Scan() {
			line := strings.TrimSuffix(scanner.Text(), "\r")
			if strings.TrimSpace(line) == "" || processStdOut == nil || processErr != nil {
				continue
			}
			processErr = callProcessStdOut(processStdOut, line)
		}
		waitErr := cmd.Wait()
		if processErr != nil {
			return processErr
		}
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else if waitErr != nil {
			return waitErr
		}
	}
	if exitCode == 0 {
		return nil
	}
	commandWithArgs := strings.Join(append([]string{j.javaCommand}, allJavaArgs...), " ")
	indentedStdErr := Indent(strings.TrimSpace(stderr.String()), "    | ")
	return errors.New(sharedMessage("JavaCommandError", commandWithArgs, exitCode, indentedStdErr))
}

// callProcessStdOut turns a panic in processStdOut into an error, as
// upstream rejects the promise when its callback throws.
func callProcessStdOut(processStdOut func(string), line string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = errors.New(JSString(r))
			}
		}
	}()
	processStdOut(line)
	return nil
}

func executableDir() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(executable), nil
}
