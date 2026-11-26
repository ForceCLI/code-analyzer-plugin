package scanner

import "fmt"

// ScanError is an error that upstream raises as an exception which the
// scan loop catches for the whole flow ("error processing flow").
type ScanError struct {
	Msg string
}

func (e *ScanError) Error() string { return e.Msg }

// InvalidFlowError is InvalidFlowException: something is wrong with a flow
// file.
type InvalidFlowError struct {
	Msg      string
	FlowPath string
}

func (e *InvalidFlowError) Error() string {
	return fmt.Sprintf("%s flow path: %s", e.Msg, e.FlowPath)
}

// assertf panics with a ScanError when cond is false, as a Python assert
// raises AssertionError.
func assertf(cond bool, format string, args ...any) {
	if !cond {
		panic(&ScanError{Msg: "AssertionError: " + fmt.Sprintf(format, args...)})
	}
}

// recoverScanError turns a panic into an error stored in err.  Panics that
// are not scan errors are converted too, as Python's bare "except:" in the
// scan loop catches every exception.
func recoverScanError(err *error) {
	if r := recover(); r != nil {
		switch v := r.(type) {
		case *ScanError:
			*err = v
		case *InvalidFlowError:
			*err = v
		case error:
			*err = &ScanError{Msg: v.Error()}
		default:
			*err = &ScanError{Msg: fmt.Sprint(v)}
		}
	}
}
