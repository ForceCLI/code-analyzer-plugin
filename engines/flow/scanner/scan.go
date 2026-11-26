package scanner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrNoResultsFile reports that upstream would exit without writing its
// JSON results file: no targeted flow passed validation, or no flow could
// be scanned.
var ErrNoResultsFile = errors.New("flow scanner wrote no results file")

// ErrEmptyResultsFile reports that upstream would create its JSON results
// file and fail before writing to it, leaving it empty.  This happens when
// gen_result_dict's asserts fail, for example for a single element result
// whose element has no name.
var ErrEmptyResultsFile = errors.New("flow scanner wrote an empty results file")

// Options configures a scan.
type Options struct {
	// WorkspaceFiles and TargetFiles are the contents of the --workspace and
	// --target files: flow paths that upstream splits on commas and
	// newlines.
	WorkspaceFiles []string
	TargetFiles    []string
	// Queries are the --queries names; nil runs the default preset.
	Queries []string
	// LogFile is the --log_file path; empty writes no log.
	LogFile string
	// Debug sets the log level to DEBUG instead of WARNING.
	Debug bool
	// Progress receives the percentage of flows scanned before each flow,
	// the number the scanner prints after "**STATUS:".
	Progress func(percent float64)
	// Now returns the time for the report timestamps; nil uses time.Now.
	Now func() time.Time
}

var scanMu sync.Mutex

var pathSplitRE = regexp.MustCompile(`[,\n]`)

// flowPathsFromList reads a list of flow paths as get_flow_paths_from_file:
// split on commas and newlines, strip whitespace, keep the files that pass
// QuickValidate and make them absolute.
func flowPathsFromList(paths []string) []string {
	var out []string
	for _, x := range pathSplitRE.Split(strings.Join(paths, "\n"), -1) {
		x = strings.TrimSpace(x)
		if x == "" {
			continue
		}
		valid, ok := QuickValidate(x)
		if !ok || !valid {
			continue
		}
		abs, err := filepath.Abs(x)
		if err != nil {
			abs = x
		}
		out = append(out, abs)
	}
	return out
}

// pyRound1 rounds to one decimal place as Python's round(x, 1) does: to
// the nearest representable result, ties to even on the exact decimal
// value of the float.
func pyRound1(x float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 1, 64), 64)
	return f
}

func makeID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Scan runs the queries on the targeted flows, following subflows found in
// the workspace, as `python -m flow_scanner --workspace ... --target ...
// --queries ... --json ...` does.  It returns the report that the JSON file
// would hold.
func Scan(ctx context.Context, opts Options) (*JobResult, error) {
	scanMu.Lock()
	defer scanMu.Unlock()
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	if opts.LogFile != "" {
		if _, err := os.Stat(opts.LogFile); err == nil {
			return nil, fmt.Errorf("argument --log_file: %s already exists!", opts.LogFile)
		}
		f, err := os.Create(opts.LogFile)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		level := LevelWarning
		if opts.Debug {
			level = LevelDebug
		}
		setLogOutput(f, level)
		defer setLogOutput(nil, LevelWarning)
	}
	var queries []string
	hasQueries := opts.Queries != nil
	if hasQueries {
		var err error
		if queries, err = ValidateQueries(opts.Queries); err != nil {
			return nil, err
		}
	}
	flowPaths := flowPathsFromList(opts.TargetFiles)
	workspace := flowPathsFromList(opts.WorkspaceFiles)
	resolver := NewResolver(workspace)
	if len(flowPaths) == 0 {
		return nil, ErrNoResultsFile
	}
	label := "scan of FlowScanner"
	if len(flowPaths) == 1 {
		label = "scan of " + flowPaths[0]
	}
	in := NewInterner()
	req := &scanRequest{
		queries:     queries,
		hasQueries:  hasQueries,
		resultID:    makeID(),
		reportLabel: label,
		scanStartNow: func() string {
			return now().Format("2006-01-02 15:04:05")
		},
	}
	var qm *QueryManager
	total := len(flowPaths)
	for index, path := range flowPaths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if opts.Progress != nil {
			opts.Progress(pyRound1(100 * float64(index) / float64(total)))
		}
		next, err := parseFlow(path, req, qm, resolver, in)
		if err != nil {
			logCritical("flow_scanner.__main__", "error processing flow %s%v...continuing to next flow..", path, err)
			continue
		}
		qm = next
	}
	if qm == nil {
		return nil, ErrNoResultsFile
	}
	job, err := qm.results.jobResult()
	if err != nil {
		logCritical("flow_scanner.__main__", "error generating reports %v", err)
		return nil, ErrEmptyResultsFile
	}
	return job, nil
}
