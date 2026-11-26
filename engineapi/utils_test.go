package engineapi

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	fixedClock := FixedClock{Time: time.Date(2025, time.March, 21, 12, 30, 25, 20*int(time.Millisecond), time.Local)}
	t.Run("Properly formats string", func(t *testing.T) {
		assertEqual(t, FormatDateTime(fixedClock), "2025_03_21_12_30_25_020")
	})
	t.Run("Returns accurate DateTime", func(t *testing.T) {
		floor := time.Now()
		now := RealClock{}.Now()
		ceiling := time.Now()
		if now.Before(floor) || now.After(ceiling) {
			t.Fatalf("%v is not between %v and %v", now, floor, ceiling)
		}
	})
}

func TestJavaCommandExecutor(t *testing.T) {
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java is not on the PATH")
	}
	ctx := context.Background()
	t.Run("When a java command fails due to invalid command, then a helpful error should be thrown", func(t *testing.T) {
		err := NewJavaCommandExecutor("", nil).Exec(ctx, []string{"doesNotExist"}, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "The following call to 'java' exited with non-zero exit code.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("When a java command is valid, then no error is thrown", func(t *testing.T) {
		var logMessages []string
		var lines []string
		executor := NewJavaCommandExecutor("java", func(_ LogLevel, message string) { logMessages = append(logMessages, message) })
		assertNoError(t, executor.Exec(ctx, []string{"--version"}, nil, func(line string) { lines = append(lines, line) }))
		assertEqual(t, logMessages, []string{"Calling command: java --version"})
		if len(lines) == 0 {
			t.Fatal("expected output from java --version")
		}
	})
	t.Run("When class paths are given, then they are passed with -cp and arguments that do not start with a dash are quoted in the log", func(t *testing.T) {
		var logMessages []string
		executor := NewJavaCommandExecutor("java", func(_ LogLevel, message string) { logMessages = append(logMessages, message) })
		err := executor.Exec(ctx, []string{"some.Main"}, []string{"/a.jar", "/b.jar"}, nil)
		assertEqual(t, logMessages, []string{`Calling command: java -cp "/a.jar:/b.jar" "some.Main"`})
		if err == nil || !strings.Contains(err.Error(), "  Command: java -cp /a.jar:/b.jar some.Main\n  Exit code: 1\n  StdErr:\n    | ") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestIndent(t *testing.T) {
	t.Run("When using standard indentation then four spaces should be used", func(t *testing.T) {
		assertEqual(t, Indent("This is a test\nof a multiline\nmessage", "    "),
			"    This is a test\n    of a multiline\n    message")
	})
	t.Run("When using non-standard indentation then provided indentation should be used", func(t *testing.T) {
		assertEqual(t, Indent("item 1\nitem 2\nitem 3\nitem 4", "--> "),
			"--> item 1\n--> item 2\n--> item 3\n--> item 4")
	})
}
