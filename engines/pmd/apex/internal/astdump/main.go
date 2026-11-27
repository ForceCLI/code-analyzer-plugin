// Command astdump writes PMD-format XML dumps of Apex files, for comparing
// with PMD's own dumps.
//
// Usage: astdump OUTDIR LISTFILE
//
// Each line of LISTFILE is a source path and an output name separated by a
// tab. For each file, astdump writes OUTDIR/NAME.xml (PMD's default dump),
// OUTDIR/NAME.pos.xml (with coordinates), or OUTDIR/NAME.err if parsing
// fails. If ASTDUMP_JSON is set, it also writes OUTDIR/NAME.json in the
// format of "sf code-analyzer ast-dump --format json".
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: astdump OUTDIR LISTFILE")
		os.Exit(2)
	}
	outDir := os.Args[1]
	f, err := os.Open(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		path, name, ok := strings.Cut(sc.Text(), "\t")
		if !ok {
			continue
		}
		if err := dump(outDir, path, name); err != nil {
			os.WriteFile(filepath.Join(outDir, name+".err"), []byte(err.Error()), 0o644)
		}
	}
}

func dump(outDir, path, name string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	root, err := apex.Parse(string(src), path)
	if err != nil {
		return err
	}
	for _, v := range []struct {
		suffix string
		common bool
	}{{".xml", false}, {".pos.xml", true}} {
		var buf bytes.Buffer
		if err := apex.DumpXML(&buf, root, apex.DumpOptions{CommonAttributes: v.common}); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, name+v.suffix), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	if os.Getenv("ASTDUMP_JSON") != "" {
		var buf bytes.Buffer
		abs, _ := filepath.Abs(path)
		if err := apex.DumpJSON(&buf, root, abs); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(outDir, name+".json"), buf.Bytes(), 0o644)
	}
	return nil
}
