// Command vfdump prints the port's Visualforce trees and tokens in the
// format of internal/refdump/VfRefDump.java, which prints PMD's, so that
// the two can be compared with diff:
//
//	vfdump MODE FILE...
//
// MODE is tree, ptokens, tokens or cpdtokens, optionally followed by
// -lines (see VfRefDump.java).
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/vf"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: vfdump MODE FILE...")
		os.Exit(2)
	}
	mode, lines := strings.CutSuffix(os.Args[1], "-lines")
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for _, arg := range os.Args[2:] {
		data, err := os.ReadFile(arg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if !lines {
			abs, _ := filepath.Abs(arg)
			fmt.Fprintf(w, "== %s\n", arg)
			w.WriteString(dump(mode, vf.NormalizeText(decode(data)), abs))
			continue
		}
		for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			fmt.Fprintf(w, "== %d\n", i+1)
			w.WriteString(dump(mode, vf.NormalizeText(unescape(line)), "/nonexistent/pages/Line.page"))
		}
	}
}

func decode(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

func dump(mode, text, path string) string {
	var b strings.Builder
	switch mode {
	case "tokens":
		vf.DumpTokens(&b, text, path, false)
	case "cpdtokens":
		vf.DumpTokens(&b, text, path, true)
	case "tree", "ptokens":
		root, err := vf.Parse(text)
		if err == nil {
			err = vf.ResolveTypes(root, path, typeOptions())
		}
		if err != nil {
			fmt.Fprintf(&b, "ERROR %s\n", escaper.Replace(processingError(err, path)))
			break
		}
		if mode == "tree" {
			vf.DumpTree(&b, root)
		} else {
			vf.DumpParseTokens(&b, root)
		}
	default:
		fmt.Fprintf(&b, "unknown mode %s\n", mode)
	}
	return b.String()
}

// unescape reads the escapes of VfRefDump's -lines modes: \n, \r, \t,
// \\ and a backslash, u and four hexadecimal digits.
func unescape(s string) string {
	var u []uint16
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 == len(s) {
			r, size := utf8.DecodeRuneInString(s[i:])
			u = append(u, utf16Of(r)...)
			i += size - 1
			continue
		}
		i++
		switch s[i] {
		case 'n':
			u = append(u, '\n')
		case 'r':
			u = append(u, '\r')
		case 't':
			u = append(u, '\t')
		case 'u':
			v, _ := strconv.ParseUint(s[i+1:i+5], 16, 16)
			u = append(u, uint16(v))
			i += 4
		default:
			r, size := utf8.DecodeRuneInString(s[i:])
			u = append(u, utf16Of(r)...)
			i += size - 1
		}
	}
	return decodeUTF16(u)
}

func utf16Of(r rune) []uint16 { return utf16.Encode([]rune{r}) }

func decodeUTF16(u []uint16) string { return string(utf16.Decode(u)) }

var escaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`)

// processingError is the class and message VfRefDump prints for a source
// that does not parse.
func processingError(err error, path string) string {
	switch e := err.(type) {
	case interface{ ProcessingError(string) string }:
		return e.ProcessingError(path)
	}
	return err.Error()
}

// typeOptions reads the environment variables of the language properties
// apexDirectories and objectsDirectories, split at commas.
func typeOptions() vf.TypeOptions {
	opts := vf.TypeOptions{Classes: classes}
	if v, ok := os.LookupEnv("PMD_VISUALFORCE_APEX_DIRECTORIES"); ok {
		opts.ApexDirectories = splitList(v)
	}
	if v, ok := os.LookupEnv("PMD_VISUALFORCE_OBJECTS_DIRECTORIES"); ok {
		opts.ObjectsDirectories = splitList(v)
	}
	return opts
}

// classes keeps the Apex classes parsed for all files, as a run of the
// engine keeps them.
var classes = vf.NewClassCache()

func splitList(v string) []string {
	out := []string{}
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
