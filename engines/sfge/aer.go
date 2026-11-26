package sfge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CommandRunner runs an external command.  The engine runs aer through it;
// tests replace it with a runner that returns recorded output.
type CommandRunner interface {
	// Run runs command with args, writing stdin to its standard input, and
	// returns its standard output and standard error.  The error is an
	// *exec.ExitError when the command exits with a non-zero code, and
	// wraps exec.ErrNotFound or fs.ErrNotExist when the command does not
	// exist.
	Run(ctx context.Context, command string, args []string, stdin []byte) (stdout, stderr []byte, err error)
}

// ExecRunner runs commands with os/exec.
type ExecRunner struct{}

// Run implements CommandRunner.
func (ExecRunner) Run(ctx context.Context, command string, args []string, stdin []byte) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// commandError converts an error from running the aer command to the error
// the engine reports.
func commandError(ctx context.Context, command string, args []string, stderr []byte, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return errors.New(getMessage("CouldNotRunAer", command, err.Error(), aerCommandFieldPath, disableEngineFieldPath))
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return errors.New(getMessage("AerCommandError", formatCommand(command, args), exitErr.ExitCode(), strings.TrimRight(string(stderr), "\n")))
	}
	return errors.New(getMessage("CouldNotRunAer", command, err.Error(), aerCommandFieldPath, disableEngineFieldPath))
}

func formatCommand(command string, args []string) string {
	parts := []string{command}
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"") {
			a = strconv.Quote(a)
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// queryResult is the facts aer deduce printed for one query.
type queryResult struct {
	query string
	facts [][]string
}

// parseMangleOutput reads the output of aer deduce in its default (mangle)
// format: for each query a header "# query: N facts" followed by one fact
// per line.  Strings are returned unquoted and numbers as written.
func parseMangleOutput(output string) ([]queryResult, error) {
	var results []queryResult
	for lineNo, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			header := strings.TrimPrefix(line, "# ")
			if i := strings.LastIndex(header, ": "); i >= 0 {
				header = header[:i]
			}
			results = append(results, queryResult{query: header})
			continue
		}
		if len(results) == 0 {
			return nil, fmt.Errorf("line %d: fact before a query header: %s", lineNo+1, line)
		}
		args, err := parseMangleFact(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo+1, err)
		}
		results[len(results)-1].facts = append(results[len(results)-1].facts, args)
	}
	return results, nil
}

// parseMangleFact returns the arguments of a fact such as p("a",1).
func parseMangleFact(line string) ([]string, error) {
	open := strings.IndexByte(line, '(')
	if open < 0 || !strings.HasSuffix(line, ")") {
		return nil, fmt.Errorf("not a fact: %s", line)
	}
	s := line[open+1 : len(line)-1]
	var args []string
	for i := 0; i < len(s); {
		switch {
		case s[i] == ',' || s[i] == ' ':
			i++
		case s[i] == '"':
			value, n, err := unquoteMangle(s[i:])
			if err != nil {
				return nil, fmt.Errorf("%w in %s", err, line)
			}
			args = append(args, value)
			i += n
		default:
			j := i
			for j < len(s) && s[j] != ',' {
				j++
			}
			args = append(args, strings.TrimSpace(s[i:j]))
			i = j
		}
	}
	return args, nil
}

// unquoteMangle reads the string constant at the start of s and returns its
// value and length.  Mangle writes a non-ASCII character as \u{XXXXXX}.
func unquoteMangle(s string) (string, int, error) {
	var b strings.Builder
	for i := 1; i < len(s); {
		c := s[i]
		switch c {
		case '"':
			return b.String(), i + 1, nil
		case '\\':
			if i+1 >= len(s) {
				return "", 0, errors.New("unterminated escape")
			}
			e := s[i+1]
			switch e {
			case 'n':
				b.WriteByte('\n')
				i += 2
			case 't':
				b.WriteByte('\t')
				i += 2
			case 'r':
				b.WriteByte('\r')
				i += 2
			case '"', '\\', '\'':
				b.WriteByte(e)
				i += 2
			case 'u', 'x':
				if e == 'u' && i+2 < len(s) && s[i+2] == '{' {
					end := strings.IndexByte(s[i:], '}')
					if end < 0 {
						return "", 0, errors.New("unterminated \\u{ escape")
					}
					code, err := strconv.ParseUint(s[i+3:i+end], 16, 32)
					if err != nil {
						return "", 0, err
					}
					b.WriteRune(rune(code))
					i += end + 1
					continue
				}
				width := 4
				if e == 'x' {
					width = 2
				}
				if i+2+width > len(s) {
					return "", 0, errors.New("short escape")
				}
				code, err := strconv.ParseUint(s[i+2:i+2+width], 16, 32)
				if err != nil {
					return "", 0, err
				}
				b.WriteRune(rune(code))
				i += 2 + width
			default:
				return "", 0, fmt.Errorf("unknown escape \\%c", e)
			}
		default:
			r, size := utf8.DecodeRuneInString(s[i:])
			b.WriteRune(r)
			i += size
		}
	}
	return "", 0, errors.New("unterminated string")
}
