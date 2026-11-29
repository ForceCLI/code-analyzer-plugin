package cpd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestTokenDump prints the tokens of the files listed in CPD_TOKDUMP_LIST
// (one path per line) for the CPD language CPD_TOKDUMP_LANG (apex,
// ecmascript, typescript, xml, html or visualforce) in the format of
// internal/tokdump/CpdTokDump.java, which prints PMD's tokens, so that the
// two can be compared with diff.  It is skipped when CPD_TOKDUMP_LIST is
// not set.  With -tags cpdquirks it prints the tokens with quirks.
func TestTokenDump(t *testing.T) {
	lang, list := os.Getenv("CPD_TOKDUMP_LANG"), os.Getenv("CPD_TOKDUMP_LIST")
	if list == "" {
		t.Skip()
	}
	quirks = quirksBuild
	defer func() { quirks = false }()
	l := lexers[toLanguage(lang)]
	data, _ := os.ReadFile(list)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	esc := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	for _, file := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fmt.Fprintf(w, "== %s\n", file)
		f := &tokenFactory{}
		if err := tokenizeFile(file, l, f); err != nil {
			fmt.Fprintf(w, "ERROR %s\n", esc.Replace(processingErrorMessage(file, err)))
			continue
		}
		for _, tk := range f.tokens {
			fmt.Fprintf(w, "%s\t%d:%d-%d:%d\n", esc.Replace(f.images[tk.image]), tk.beginLine, tk.beginColumn, tk.endLine, tk.endColumn)
		}
	}
}
