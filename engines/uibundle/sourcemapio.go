package uibundle

import (
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
)

// validatorFinding is one finding of a validator.  StartLine and
// StartColumn are 1-based and nil when the finding applies to the whole
// file.
type validatorFinding struct {
	RuleName    string
	Message     string
	File        string
	StartLine   *int
	StartColumn *int
}

type validatorResult struct {
	Findings []validatorFinding
	// Skipped holds the reason a validator did not run; empty when it ran.
	Skipped string
}

func skipped(reason string) validatorResult {
	return validatorResult{Findings: []validatorFinding{}, Skipped: reason}
}

func intPtr(n int) *int {
	return &n
}

// sourceIndex maps the paths of the files of a source folder to their
// contents.  Each file is present twice: by its path relative to the
// folder, and by that path prefixed with the folder's name.
type sourceIndex map[string]string

var indexIgnorePrefixes = []string{"node_modules", ".git", "dist"}

func buildSourceIndex(sourcePath string) sourceIndex {
	raw := sourceIndex{}
	_ = walk(sourcePath, func(abs string) error {
		rel, err := filepath.Rel(sourcePath, abs)
		if err != nil {
			return nil
		}
		rel = toPosixPath(rel)
		for _, prefix := range indexIgnorePrefixes {
			if strings.HasPrefix(rel, prefix) {
				return nil
			}
		}
		content, err := jsstr.ReadFile(abs)
		if err != nil {
			return nil
		}
		raw[rel] = content
		return nil
	})
	base := filepath.Base(sourcePath)
	expanded := sourceIndex{}
	for k, v := range raw {
		expanded[k] = v
	}
	for k, v := range raw {
		expanded[base+"/"+k] = v
	}
	return expanded
}

type loadedSourceMap struct {
	path string
	m    *jsjson.Object
}

type sourceMapParseError struct {
	path    string
	message string
}

// collectSourceMaps reads the source maps under root.  Maps that are not
// JSON are returned as parse errors; maps without a string "mappings" or
// an array "sources" are left out.
func collectSourceMaps(root string) ([]loadedSourceMap, []sourceMapParseError) {
	var maps []loadedSourceMap
	var parseErrors []sourceMapParseError
	_ = walk(root, func(file string) error {
		if !isSourcemap(file) {
			return nil
		}
		raw, err := jsstr.ReadFile(file)
		if err != nil {
			return nil
		}
		parsed, err := jsjson.Parse(raw)
		if err != nil {
			parseErrors = append(parseErrors, sourceMapParseError{path: file, message: err.Error()})
			return nil
		}
		object, ok := parsed.(*jsjson.Object)
		if !ok {
			return nil
		}
		mappings, _ := object.Get("mappings")
		sources, _ := object.Get("sources")
		_, mappingsIsString := mappings.(string)
		_, sourcesIsArray := sources.([]any)
		if mappingsIsString && sourcesIsArray {
			maps = append(maps, loadedSourceMap{path: file, m: object})
		}
		return nil
	})
	return maps, parseErrors
}

// walk calls visit for each regular file under root, in the sorted order
// of fs.readdir, without following symbolic links.  A folder that cannot
// be read is skipped.  An error from visit stops the walk.
func walk(root string, visit func(file string) error) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		full := filepath.Join(root, entry.Name())
		switch {
		case entry.IsDir():
			if err := walk(full, visit); err != nil {
				return err
			}
		case entry.Type().IsRegular():
			if err := visit(full); err != nil {
				return err
			}
		}
	}
	return nil
}

// statPath reports whether p is a folder, or the error of stat.
func statPath(p string) (bool, error) {
	info, err := os.Stat(p)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

func isDirectory(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// toFixed formats x as Number.prototype.toFixed(digits) does: from the
// exact binary value, with ties rounded away from zero.
func toFixed(x float64, digits int) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.Abs(x) >= 1e21 || math.IsInf(x, 0) {
		return jsjson.ToString(x)
	}
	sign := ""
	if x < 0 {
		sign = "-"
		x = -x
	}
	exact := new(big.Float).SetFloat64(x).Text('f', 1100)
	intPart, fracPart, _ := strings.Cut(exact, ".")
	fracPart += strings.Repeat("0", digits+1)
	kept := intPart + fracPart[:digits]
	// A remainder of exactly one half rounds up, as does anything above.
	roundUp := fracPart[digits] >= '5'
	n := new(big.Int)
	n.SetString(kept, 10)
	if roundUp {
		n.Add(n, big.NewInt(1))
	}
	s := n.String()
	if digits == 0 {
		return sign + s
	}
	if len(s) <= digits {
		s = strings.Repeat("0", digits-len(s)+1) + s
	}
	return sign + s[:len(s)-digits] + "." + s[len(s)-digits:]
}

// nodeTypeError reproduces the message of the TypeError Node.js throws
// when a path function receives a value that is not a string.
func nodeTypeError(argument string, value any) error {
	received := ""
	switch v := value.(type) {
	case nil:
		received = "null"
	case bool:
		received = fmt.Sprintf("type boolean (%v)", v)
	case float64:
		received = fmt.Sprintf("type number (%s)", jsjson.ToString(v))
	case []any:
		received = "an instance of Array"
	case *jsjson.Object:
		received = "an instance of Object"
	}
	return fmt.Errorf("The %q argument must be of type string. Received %s", argument, received)
}
