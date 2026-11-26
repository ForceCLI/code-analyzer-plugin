package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"syscall"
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
}

func (e *commandError) Error() string {
	return e.message
}

func (e *commandError) label() string {
	if e.name == "" || e.name == "Error" {
		return strconv.Itoa(e.exitCode)
	}
	return e.name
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
			return fmt.Errorf("%s: %s, %s '%s'", "EIO", pathErr.Err.Error(), op, path)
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
	return fmt.Errorf("%s: %s, %s '%s'", code, description, op, path)
}
