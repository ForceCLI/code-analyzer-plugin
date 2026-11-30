package eslint

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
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
	lintInParallel(files, nil, 1, func(i int) {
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
	}, nil)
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
	lintInParallel(files, nil, 1, func(i int) { started = append(started, i) }, nil)
	if want := []int{4, 1, 3, 2, 0, 5}; !slices.Equal(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}
}

// writeSizedFiles writes a file of each size into dir and returns their
// paths.
func writeSizedFiles(t *testing.T, dir string, names []string, sizes []int) []string {
	t.Helper()
	var files []string
	for i, name := range names {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.Repeat("x", sizes[i])), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return files
}

// The files of the groups are interleaved in order of decreasing size, as
// the files of the TypeScript projects of salesforcedx-vscode are: the
// largest file of each group, then the second largest of each group. A
// group is open from the start of its first file to the call of closed,
// which comes after its last file has been linted.
func TestLintInParallel_keeps_at_most_maxOpen_groups_open(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(8))
	const groupCount, filesPerGroup, maxOpen = 10, 5, 3
	var names, groups []string
	var sizes []int
	for g := range groupCount {
		for f := range filesPerGroup {
			names = append(names, "g"+strconv.Itoa(g)+"/f"+strconv.Itoa(f)+".ts")
			groups = append(groups, "g"+strconv.Itoa(g))
			sizes = append(sizes, 1000-100*f-g)
		}
	}
	for f := range 6 {
		names = append(names, "plain"+strconv.Itoa(f)+".js")
		groups = append(groups, "")
		sizes = append(sizes, 50*f+1)
	}
	files := writeSizedFiles(t, t.TempDir(), names, sizes)
	var mu sync.Mutex
	open := map[string]bool{}
	linted := make([]int, len(files))
	lintedOfGroup := map[string]int{}
	closedCount := map[string]int{}
	maxSeen := 0
	lintInParallel(files, groups, maxOpen, func(i int) {
		mu.Lock()
		if g := groups[i]; g != "" {
			if closedCount[g] > 0 {
				t.Errorf("%s linted after its group was closed", names[i])
			}
			open[g] = true
			maxSeen = max(maxSeen, len(open))
		}
		linted[i]++
		mu.Unlock()
		time.Sleep(time.Millisecond)
		mu.Lock()
		if g := groups[i]; g != "" {
			lintedOfGroup[g]++
		}
		mu.Unlock()
	}, func(group string) {
		mu.Lock()
		defer mu.Unlock()
		if lintedOfGroup[group] != filesPerGroup {
			t.Errorf("%s closed after %d of its %d files", group, lintedOfGroup[group], filesPerGroup)
		}
		closedCount[group]++
		delete(open, group)
	})
	for i, n := range linted {
		if n != 1 {
			t.Errorf("%s linted %d times", names[i], n)
		}
	}
	for g := range groupCount {
		if n := closedCount["g"+strconv.Itoa(g)]; n != 1 {
			t.Errorf("g%d closed %d times", g, n)
		}
	}
	if maxSeen > maxOpen {
		t.Errorf("%d groups open at once, want at most %d", maxSeen, maxOpen)
	}
}

// A worker that waits for a group to close is never needed to finish an
// open group: with more workers than files, groups of one file, and one
// or two open groups at a time, every file is linted.
func TestLintInParallel_finishes_with_groups_of_one_file_and_many_workers(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(32))
	for _, maxOpen := range []int{0, 1, 2} {
		var names, groups []string
		var sizes []int
		for g := range 20 {
			names = append(names, "g"+strconv.Itoa(g)+"/a.ts")
			groups = append(groups, "g"+strconv.Itoa(g))
			sizes = append(sizes, g+1)
		}
		names = append(names, "plain.js")
		groups = append(groups, "")
		sizes = append(sizes, 5)
		files := writeSizedFiles(t, t.TempDir(), names, sizes)
		var linted, closed atomic.Int32
		finished := make(chan struct{})
		go func() {
			lintInParallel(files, groups, maxOpen, func(int) {
				linted.Add(1)
			}, func(string) {
				time.Sleep(time.Millisecond)
				closed.Add(1)
			})
			close(finished)
		}()
		select {
		case <-finished:
		case <-time.After(10 * time.Second):
			t.Fatalf("maxOpen %d: lintInParallel did not return; %d files linted", maxOpen, linted.Load())
		}
		if linted.Load() != 21 || closed.Load() != 20 {
			t.Errorf("maxOpen %d: %d files linted, %d groups closed", maxOpen, linted.Load(), closed.Load())
		}
	}
}

// The TypeScript files of many projects, interleaved in order of
// decreasing size, are linted with at most maxPrograms programs at a
// time, and the results are those of a run with a program for each
// project at once.
func TestRunRules_keeps_at_most_maxPrograms_programs_at_a_time(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(8))
	files := map[string]string{}
	for p := range 6 {
		project := "p" + strconv.Itoa(p) + "/"
		files[project+"tsconfig.json"] = `{"compilerOptions": {"strict": true, "lib": ["es2022"]}}`
		for f := range 4 {
			// The padding makes file f of every project larger than file
			// f+1 of any project.
			files[project+"f"+strconv.Itoa(f)+".ts"] = "Promise.resolve(" + strconv.Itoa(p) + ");\n// " + strings.Repeat("x", 1000-100*f-p) + "\n"
		}
		files[project+"plain.js"] = "var a = 1;\n"
	}
	dir := writeTypedWorkspace(t, files)
	run := func(limit int) ([]string, int) {
		saved, savedNew := maxPrograms, newProjects
		defer func() { maxPrograms, newProjects = saved, savedNew }()
		maxPrograms = limit
		var projects *typeinfo.Projects
		newProjects = func() *typeinfo.Projects {
			projects = savedNew()
			return projects
		}
		engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
		results, err := engine.RunRules(context.Background(), []string{"@typescript-eslint/no-floating-promises"}, runOptions(t, newWorkspace(dir)))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range results.Violations {
			l := v.CodeLocations[0]
			got = append(got, v.RuleName+" "+l.File+":"+strconv.Itoa(l.StartLine)+":"+strconv.Itoa(l.StartColumn))
		}
		return got, projects.MaxKept()
	}
	all, kept := run(100)
	if len(all) != 24 || kept != 6 {
		t.Fatalf("%d violations with %d programs at once, want 24 with 6: %v", len(all), kept, all)
	}
	got, kept := run(2)
	if kept > 2 {
		t.Errorf("%d programs at once, want at most 2", kept)
	}
	if !slices.Equal(got, all) {
		t.Errorf("violations %v\nwant %v", got, all)
	}
}
