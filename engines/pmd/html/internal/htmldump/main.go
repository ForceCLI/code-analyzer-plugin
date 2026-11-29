// Command htmldump writes the port's HTML tree of each file in the format
// of internal/refdump/HtmlRefDump.java, for comparing trees with PMD's:
//
//	go run ./engines/pmd/html/internal/htmldump [-quirks] FILE...
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/html"
)

func main() {
	quirks := flag.Bool("quirks", false, "reproduce PMD's results (html.Options.Quirks)")
	flag.Parse()
	for _, f := range flag.Args() {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Printf("== %s\nERROR %v\n", f, err)
			continue
		}
		fmt.Printf("== %s\n%s", f, html.Dump(html.ParseWithOptions(string(data), html.Options{Quirks: *quirks})))
	}
}
