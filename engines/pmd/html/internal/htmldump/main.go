// Command htmldump writes the port's HTML tree of each file in the format
// of internal/refdump/HtmlRefDump.java, for comparing trees with PMD's:
//
//	go run ./engines/pmd/html/internal/htmldump [-quirks] [-xml] FILE...
//
// With -xml the tree is written as "sf code-analyzer ast-dump" writes it.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/html"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

func main() {
	quirks := flag.Bool("quirks", false, "reproduce PMD's results (html.Options.Quirks)")
	asXML := flag.Bool("xml", false, "write the tree as PMD's XML tree renderer")
	flag.Parse()
	for _, f := range flag.Args() {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Printf("== %s\nERROR %v\n", f, err)
			continue
		}
		root := html.ParseWithOptions(string(data), html.Options{Quirks: *quirks})
		if *asXML {
			fmt.Printf("== %s\n", f)
			treedump.WriteXML(os.Stdout, html.TreeDump(root), treedump.XMLOptions{})
			continue
		}
		fmt.Printf("== %s\n%s", f, html.Dump(root))
	}
}
