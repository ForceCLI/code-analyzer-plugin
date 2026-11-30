package eslint

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The workers hold at most sourceBudget bytes of source at a time, and a
// file larger than the budget alone, so that the minified bundles of
// salesforcedx-vscode, which are next to each other in path order, are
// not all linted at once.
func TestLintInParallel_lints_at_most_the_source_budget_at_a_time(t *testing.T) {
	saved := sourceBudget
	sourceBudget = 1000
	defer func() { sourceBudget = saved }()
	dir := t.TempDir()
	var files []string
	var sizes []int64
	for i, size := range []int{300, 300, 300, 300, 2500, 300, 300, 999, 1, 2000, 300, 300, 300} {
		file := filepath.Join(dir, "f"+strconv.Itoa(i)+".js")
		if err := os.WriteFile(file, []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		sizes = append(sizes, int64(size))
	}
	var mu sync.Mutex
	held, maxHeld := int64(0), int64(0)
	linted := make([]int, len(files))
	lintInParallel(files, func(i int) {
		mu.Lock()
		held += sizes[i]
		if sizes[i] > sourceBudget && held != sizes[i] {
			t.Errorf("%s was linted with %d other bytes", filepath.Base(files[i]), held-sizes[i])
		} else if sizes[i] <= sourceBudget {
			maxHeld = max(maxHeld, held)
		}
		linted[i]++
		mu.Unlock()
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		held -= sizes[i]
		mu.Unlock()
	})
	for i, n := range linted {
		if n != 1 {
			t.Errorf("%s linted %d times", filepath.Base(files[i]), n)
		}
	}
	if maxHeld > sourceBudget {
		t.Errorf("%d bytes linted at once, budget %d", maxHeld, sourceBudget)
	}
}

// The files are started largest first, so that the bundles of a dist
// folder, which the budget keeps from running together, do not hold back
// the small files after them in path order.
func TestLintInParallel_starts_the_largest_files_first(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	dir := t.TempDir()
	var files []string
	for i, size := range []int{10, 300, 20, 300, 5000, 1} {
		file := filepath.Join(dir, "f"+strconv.Itoa(i)+".js")
		if err := os.WriteFile(file, []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	var started []int
	lintInParallel(files, func(i int) { started = append(started, i) })
	if want := []int{4, 1, 3, 2, 0, 5}; !slices.Equal(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}
}
