package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

var astDumpLanguages = []string{"apex", "visualforce", "html", "xml", "javascript"}

var astDumpCommand = &command{
	id:         "code-analyzer ast-dump",
	bundle:     bundleAstDumpCommand,
	org:        sfplugin.OrgNone,
	enableJSON: true,
	className:  "AstDumpCommand",
	flags: func() []*flagDef {
		flags := commandFlags(bundleAstDumpCommand,
			&flagDef{name: "file", required: true, fileExists: true},
			&flagDef{name: "language", char: 'l', options: astDumpLanguages, defaultValue: []string{"apex"}},
			&flagDef{name: "format", options: []string{"json", "xml"}, defaultValue: []string{"xml"}},
			&flagDef{name: "output-file"},
		)
		// SfCommand lists --json before --flags-dir.
		last := len(flags) - 1
		return append(flags[:last:last], jsonFlag(), flags[last])
	},
	run: func(ctx context.Context, r *runContext, flags *parsedFlags) error {
		input := AstDumpInput{
			File:       flags.str("file"),
			Language:   flags.str("language"),
			Format:     flags.str("format"),
			OutputFile: flags.str("output-file"),
		}
		output, err := astDumpAction(ctx, input)
		if err != nil {
			return err
		}
		if r.json {
			// The command returns no result, so sf prints no envelope.
			return nil
		}
		if input.OutputFile != "" {
			r.display.DisplayLog("AST written to: " + input.OutputFile)
			return nil
		}
		r.display.DisplayLog(output.Content)
		return nil
	},
}

// AstDumpInput is the input of the ast-dump action.  An empty Language is
// detected from the file extension.
type AstDumpInput struct {
	File       string
	Language   string
	Format     string
	OutputFile string
}

// AstDumpOutput is a successful result of the ast-dump action.  Content is
// what the action writes to the output file: PMD's XML for the xml format,
// JSON.stringify of the JSON output with two-space indentation for json.
type AstDumpOutput struct {
	File     string
	Language string
	Content  string
}

// generateAst is the PMD engine's generateAst.  Tests replace it.
var generateAst = pmd.GenerateAST

var astDumpLanguageByExtension = map[string]string{
	".cls":       "apex",
	".trigger":   "apex",
	".page":      "visualforce",
	".component": "visualforce",
	".html":      "html",
	".htm":       "html",
	".xml":       "xml",
	".js":        "javascript",
}

const astDumpMaxFileSize = 1_000_000

// executeAstDump is AstDumpAction.execute: it checks the file, generates
// the AST with the PMD engine, formats it and writes it to the output file
// when one is given.
func executeAstDump(_ context.Context, input AstDumpInput) (*AstDumpOutput, error) {
	filePath, err := filepath.Abs(input.File)
	if err != nil {
		return nil, newPlainError(err.Error())
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, newPlainError(getMessage(bundleAstDumpCommand, "error.fileNotFound", filePath))
	}
	if !info.Mode().IsRegular() {
		return nil, newPlainError(getMessage(bundleAstDumpCommand, "error.notRegularFile", filePath))
	}
	if size := info.Size(); size > astDumpMaxFileSize {
		return nil, newPlainError(fmt.Sprintf("File exceeds maximum size of %d bytes (%d bytes). Provide a smaller snippet.", astDumpMaxFileSize, size))
	}
	language := input.Language
	if language == "" {
		language = astDumpLanguageByExtension[strings.ToLower(filepath.Ext(filePath))]
	}
	if !containsString(astDumpLanguages, language) {
		return nil, newPlainError(getMessage(bundleAstDumpCommand, "error.unsupportedLanguage", filePath))
	}
	root, err := generateAst(language, filePath)
	if err != nil {
		var unsupported *pmd.UnsupportedLanguageError
		if errors.As(err, &unsupported) {
			return nil, newPlainError(unsupported.Error())
		}
		return nil, newPlainError(getMessage(bundleAstDumpCommand, "error.parseFailed", err.Error()))
	}
	if root == nil {
		return nil, newPlainError(getMessage(bundleAstDumpCommand, "error.parseFailed", "No AST generated"))
	}
	var content strings.Builder
	if input.Format == "xml" {
		err = apex.DumpXML(&content, root, apex.DumpOptions{})
	} else {
		err = apex.DumpJSON(&content, root, filePath)
	}
	if err != nil {
		return nil, newPlainError(err.Error())
	}
	output := &AstDumpOutput{File: filePath, Language: language, Content: content.String()}
	// apex.DumpJSON ends the JSON with the newline that this.log adds.
	if input.Format != "xml" {
		output.Content = strings.TrimSuffix(output.Content, "\n")
	}
	if input.OutputFile != "" {
		outputPath, err := filepath.Abs(input.OutputFile)
		if err != nil {
			return nil, newPlainError(err.Error())
		}
		if err := writeFileAsNode(outputPath, output.Content); err != nil {
			return nil, err
		}
	}
	return output, nil
}

// writeFileAsNode writes a file as fs.writeFileSync does and reports a
// failure as the Node.js system error sf prints.
func writeFileAsNode(path, content string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err == nil {
		_, err = io.WriteString(file, content)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err == nil {
		return nil
	}
	fsErr := nodeFSError("open", path, err)
	e := newPlainError(fsErr.Error())
	var system *nodeError
	if errors.As(fsErr, &system) {
		e.code = system.code
	}
	return e
}
