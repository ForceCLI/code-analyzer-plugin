// Command jsdump writes the port's JavaScript trees in the format of
// internal/refdump/JsRefDump.java, for comparing them with PMD's.
//
// Usage: jsdump [-quirks] [-xml] FILE...
//
// For each FILE it prints "== FILE" and the tree (js.Dump), or an ERROR
// line. With -quirks the tree reproduces the regions and scopes of Rhino
// that PORT_NOTES.md lists as upstream bugs. With -xml the tree is written
// as PMD's XML tree renderer writes it, the format of "sf code-analyzer
// ast-dump".
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/treedump"
)

func main() {
	quirks := flag.Bool("quirks", false, "reproduce Rhino's regions and scopes")
	asXML := flag.Bool("xml", false, "write the tree as PMD's XML tree renderer")
	flag.Parse()
	for _, f := range flag.Args() {
		fmt.Printf("== %s\n", f)
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Printf("ERROR %v\n", err)
			continue
		}
		dump(string(data), *quirks, *asXML)
	}
}

func dump(text string, quirks, asXML bool) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("ERROR panic: %v\n", r)
		}
	}()
	tree, err := js.Parse(text, js.Options{RhinoQuirks: quirks})
	if err != nil {
		fmt.Printf("ERROR %s\n", strings.ReplaceAll(err.Error(), "\n", " "))
		return
	}
	if asXML {
		treedump.WriteXML(os.Stdout, js.TreeDump(tree.Root), treedump.XMLOptions{})
		return
	}
	js.Dump(os.Stdout, tree.Root)
}
