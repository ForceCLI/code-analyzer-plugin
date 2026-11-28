package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"syscall"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// commandError is an error printed in the format of sf.  name is the error
// name ("Error" for errors without a name of their own); the label sf
// prints in "Error (label):" is the name, or the exit code for an error
// named "Error".
type commandError struct {
	name     string
	message  string
	exitCode int
	actions  []string
	// code is the code of a Node.js system error, such as "ENOENT"; sf
	// prints it as the label.
	code string
}

func (e *commandError) Error() string {
	return e.message
}

func (e *commandError) label() string {
	if e.code != "" {
		return e.code
	}
	if e.name == "" || e.name == "Error" {
		return strconv.Itoa(e.exitCode)
	}
	return e.name
}

// writeJSONError writes the envelope sf prints on stdout for a failed
// command with --json, without the "stack" and "cause" fields, which hold
// JavaScript stack traces.  commandName is the class name of the command.
func writeJSONError(out io.Writer, e *commandError, commandName string) int {
	name := e.name
	if name == "" {
		name = "Error"
	}
	var b []byte
	field := func(key string) {
		b = append(b, "  "...)
		b = engineapi.AppendJSONString(b, key)
		b = append(b, ": "...)
	}
	b = append(b, "{\n"...)
	field("name")
	b = append(engineapi.AppendJSONString(b, name), ",\n"...)
	field("message")
	b = append(engineapi.AppendJSONString(b, e.message), ",\n"...)
	field("exitCode")
	b = append(strconv.AppendInt(b, int64(e.exitCode), 10), ",\n"...)
	if len(e.actions) > 0 {
		field("actions")
		b = append(b, "[\n"...)
		for i, action := range e.actions {
			b = engineapi.AppendJSONString(append(b, "    "...), action)
			if i < len(e.actions)-1 {
				b = append(b, ',')
			}
			b = append(b, '\n')
		}
		b = append(b, "  ],\n"...)
	}
	field("context")
	b = append(engineapi.AppendJSONString(b, commandName), ",\n"...)
	field("warnings")
	b = append(b, "[],\n"...)
	field("code")
	b = append(engineapi.AppendJSONString(b, e.label()), ",\n"...)
	field("status")
	b = append(strconv.AppendInt(b, int64(e.exitCode), 10), ",\n"...)
	field("commandName")
	b = append(engineapi.AppendJSONString(b, commandName), "\n}\n"...)
	out.Write(b)
	return e.exitCode
}

// newPlainError is a JavaScript Error thrown by the plugin or the core: sf
// reports it with exit code 1.
func newPlainError(message string) *commandError {
	return &commandError{name: "Error", message: message, exitCode: 1}
}

// newParseError is an oclif flag parsing error.
func newParseError(message string, exitCode int) *commandError {
	return &commandError{name: "Error", message: message, exitCode: exitCode}
}

func asCommandError(err error) *commandError {
	var e *commandError
	if errors.As(err, &e) {
		return e
	}
	return newPlainError(err.Error())
}

// nodeFSError formats a file system error as Node.js does, such as
// "ENOENT: no such file or directory, open '/x/y'".
func nodeFSError(op, path string, err error) error {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			return &nodeError{code: "EIO", message: fmt.Sprintf("%s: %s, %s '%s'", "EIO", pathErr.Err.Error(), op, path)}
		}
		return err
	}
	code, description := "EIO", errno.Error()
	switch errno {
	case syscall.ENOENT:
		code, description = "ENOENT", "no such file or directory"
	case syscall.EACCES:
		code, description = "EACCES", "permission denied"
	case syscall.EISDIR:
		code, description = "EISDIR", "illegal operation on a directory"
	case syscall.ENOTDIR:
		code, description = "ENOTDIR", "not a directory"
	case syscall.EROFS:
		code, description = "EROFS", "read-only file system"
	case syscall.EEXIST:
		code, description = "EEXIST", "file already exists"
	}
	return &nodeError{code: code, message: fmt.Sprintf("%s: %s, %s '%s'", code, description, op, path)}
}

// nodeError is a Node.js system error: code is its code, such as "ENOENT".
type nodeError struct {
	code    string
	message string
}

func (e *nodeError) Error() string {
	return e.message
}
