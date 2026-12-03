package cmd

// Tests transcribed from test/commands/code-analyzer/ast-dump.test.ts and
// test/lib/actions/AstDumpAction.test.ts of the code-analyzer sf plugin
// 5.16.0 (unchanged in 5.17.0), golden tests against captures of the real
// sf 2.138.6 with code-analyzer 5.16.0 (testdata/astdump), and tests of
// what the port does differently: Apex parse errors.  The dumps of Apex
// files in the captures were made again with code-analyzer 5.17.0, whose
// PMD 7.29.0 adds the MultilineString and ReferenceExpression Name
// attributes; flags-dir.out is the dump of json.out, which it equals.
//
// Differences in the transcription:
//   - AstDumpAction.test.ts mocks PmdEngine.generateAst with an XML string
//     and checks the JSON nodes parsed from it.  The port's generateAst
//     returns a tree, so the JSON tests dump a real Apex class.
//   - "Uses explicitly provided language over auto-detection" expects the
//     mock to dump an Apex class as Visualforce; the port's stub records
//     the language and returns an Apex tree.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

type cliAstDumpCapture struct {
	called bool
	input  AstDumpInput
}

// cliCaptureAstDump replaces the ast-dump action with one that records its
// input and returns output.
func cliCaptureAstDump(t *testing.T, output *AstDumpOutput, err error) *cliAstDumpCapture {
	t.Helper()
	c := &cliAstDumpCapture{}
	saved := astDumpAction
	astDumpAction = func(_ context.Context, input AstDumpInput) (*AstDumpOutput, error) {
		c.called, c.input = true, input
		return output, err
	}
	t.Cleanup(func() { astDumpAction = saved })
	return c
}

func cliAstDumpXMLOutput() *AstDumpOutput {
	return &AstDumpOutput{File: "package.json", Language: "apex", Content: "<xml/>"}
}

func TestAstDumpFile(t *testing.T) {
	t.Run("Accepts a real file", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json"))
		if !c.called || c.input.File != "package.json" {
			t.Errorf("called %v, File %q", c.called, c.input.File)
		}
	})
	t.Run("Rejects non-existent file", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "definitelyFakeFile.cls")
		cliMustFail(t, r, c.called, "Parsing --file \n\tNo file found at definitelyFakeFile.cls\n")
	})
	t.Run("Is required", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		r := cliRun(t, "code-analyzer", "ast-dump")
		cliMustFail(t, r, c.called, "The following error occurred:\n  Missing required flag file\nSee more help with --help")
		if r.code != 2 {
			t.Errorf("exit code %d, want 2", r.code)
		}
	})
}

func TestAstDumpLanguage(t *testing.T) {
	t.Run("Accepts valid language value", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--language", "apex"))
		if !c.called || c.input.Language != "apex" {
			t.Errorf("called %v, Language %q", c.called, c.input.Language)
		}
	})
	t.Run("Accepts all supported languages", func(t *testing.T) {
		cliChdirToProject(t)
		for _, language := range []string{"apex", "visualforce", "html", "xml", "javascript"} {
			c := cliCaptureAstDump(t, &AstDumpOutput{File: "package.json", Language: language, Content: "<xml/>"}, nil)
			cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--language", language))
			if c.input.Language != language {
				t.Errorf("Language %q, want %q", c.input.Language, language)
			}
		}
	})
	t.Run("Rejects invalid language value", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--language", "python")
		cliMustFail(t, r, c.called, "Expected --language=python to be one of: apex, visualforce, html, xml, javascript\nSee more help with --help")
	})
	t.Run("Defaults to apex", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json"))
		if c.input.Language != "apex" {
			t.Errorf("Language %q, want apex", c.input.Language)
		}
	})
	t.Run("Can be referenced by shortname -l", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "-l", "html"))
		if c.input.Language != "html" {
			t.Errorf("Language %q, want html", c.input.Language)
		}
	})
}

func TestAstDumpFormat(t *testing.T) {
	t.Run("Accepts xml format", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--format", "xml"))
		if !c.called || c.input.Format != "xml" {
			t.Errorf("called %v, Format %q", c.called, c.input.Format)
		}
	})
	t.Run("Accepts json format", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, &AstDumpOutput{File: "package.json", Language: "apex", Content: `{"status": "success", "totalNodes": 0, "nodes": []}`}, nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--format", "json"))
		if !c.called || c.input.Format != "json" {
			t.Errorf("called %v, Format %q", c.called, c.input.Format)
		}
	})
	t.Run("Rejects invalid format", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--format", "csv")
		cliMustFail(t, r, c.called, "Expected --format=csv to be one of: json, xml\nSee more help with --help")
	})
	t.Run("Defaults to xml", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json"))
		if c.input.Format != "xml" {
			t.Errorf("Format %q, want xml", c.input.Format)
		}
	})
}

func TestAstDumpOutputFile(t *testing.T) {
	t.Run("Can be supplied with a value", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--output-file", "./out.xml"))
		if !c.called || c.input.OutputFile != "./out.xml" {
			t.Errorf("called %v, OutputFile %q", c.called, c.input.OutputFile)
		}
	})
	t.Run("Is unused if not specified", func(t *testing.T) {
		cliChdirToProject(t)
		c := cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json"))
		if c.input.OutputFile != "" {
			t.Errorf("OutputFile %q", c.input.OutputFile)
		}
	})
}

func TestAstDumpOutputDisplay(t *testing.T) {
	t.Run("Logs XML output directly when format is xml", func(t *testing.T) {
		cliChdirToProject(t)
		cliCaptureAstDump(t, &AstDumpOutput{File: "package.json", Language: "apex", Content: "<CompilationUnit/>"}, nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--format", "xml")
		cliMustSucceed(t, r)
		if r.stdout != "<CompilationUnit/>\n" {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("Logs JSON output when format is json", func(t *testing.T) {
		cliChdirToProject(t)
		content := "{\n  \"nodes\": [\n    {\n      \"nodeName\": \"Root\"\n    }\n  ]\n}"
		cliCaptureAstDump(t, &AstDumpOutput{File: "package.json", Language: "apex", Content: content}, nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--format", "json")
		cliMustSucceed(t, r)
		if !strings.Contains(r.stdout, `"nodeName"`) || !strings.Contains(r.stdout, `"Root"`) {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("Logs file path message when output-file is specified", func(t *testing.T) {
		cliChdirToProject(t)
		cliCaptureAstDump(t, cliAstDumpXMLOutput(), nil)
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json", "--output-file", "./my-output.xml")
		cliMustSucceed(t, r)
		if r.stdout != "AST written to: ./my-output.xml\n" {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("Throws error when action returns error status", func(t *testing.T) {
		cliChdirToProject(t)
		cliCaptureAstDump(t, nil, newPlainError("Something went wrong"))
		r := cliRun(t, "code-analyzer", "ast-dump", "--file", "package.json")
		if r.code != 1 || r.stderr != "\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m Something went wrong\n\n\n" {
			t.Errorf("exit code %d, stderr %q", r.code, r.stderr)
		}
	})
}

// cliStubGenerateAst replaces the PMD engine's generateAst.
func cliStubGenerateAst(t *testing.T, stub func(language, file string) (*apex.Node, error)) {
	t.Helper()
	saved := generateAst
	generateAst = func(language, file string) (pmd.AST, error) {
		root, err := stub(language, file)
		if root == nil {
			return nil, err
		}
		return pmd.NewApexAST(root), err
	}
	t.Cleanup(func() { generateAst = saved })
}

// cliSampleTree is the tree of the class the action tests dump.
func cliSampleTree(t *testing.T) *apex.Node {
	t.Helper()
	root, err := apex.Parse("public class MyClass {\n    void myMethod() {}\n}\n", "MyClass.cls")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// cliSampleCode writes test/sample-code/fileA.cls of upstream's tests and
// returns its folder and path.
func cliSampleCode(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sample-code")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "fileA.cls")
	cliWriteFiles(t, dir, "fileA.cls", "public class fileA {\n}\n")
	return dir, file
}

func cliMustFailWith(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Errorf("error %v, want one containing %q", err, message)
	}
}

func TestAstDumpActionFileValidation(t *testing.T) {
	t.Run("Returns error when file does not exist", func(t *testing.T) {
		_, err := executeAstDump(context.Background(), AstDumpInput{File: "/nonexistent/path/file.cls", Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "File not found")
		cliMustFailWith(t, err, "File not found: /nonexistent/path/file.cls")
	})
	t.Run("Returns error when path is a directory", func(t *testing.T) {
		dir, _ := cliSampleCode(t)
		_, err := executeAstDump(context.Background(), AstDumpInput{File: dir, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "not a regular file")
		cliMustFailWith(t, err, "Path is not a regular file: "+dir)
	})
	t.Run("Returns error when file exceeds max size", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "ast-dump-test-large-file.cls")
		cliWriteFiles(t, filepath.Dir(file), filepath.Base(file), strings.Repeat("x", 1_000_001))
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "exceeds maximum size")
		cliMustFailWith(t, err, "File exceeds maximum size of 1000000 bytes (1000001 bytes). Provide a smaller snippet.")
	})
	t.Run("Accepts a file of exactly the maximum size", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "max.cls")
		cliWriteFiles(t, filepath.Dir(file), filepath.Base(file), strings.Repeat("x", 1_000_000))
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "Failed to parse AST: Parse exception: ")
	})
}

func TestAstDumpActionLanguageDetection(t *testing.T) {
	t.Run("Detects apex from .cls extension", func(t *testing.T) {
		_, file := cliSampleCode(t)
		var language string
		cliStubGenerateAst(t, func(l, _ string) (*apex.Node, error) { language = l; return cliSampleTree(t), nil })
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Format: "xml"})
		if err != nil || output.Language != "apex" || language != "apex" {
			t.Errorf("output %+v, error %v, generateAst language %q", output, err, language)
		}
	})
	t.Run("Uses explicitly provided language over auto-detection", func(t *testing.T) {
		_, file := cliSampleCode(t)
		var language string
		cliStubGenerateAst(t, func(l, _ string) (*apex.Node, error) { language = l; return cliSampleTree(t), nil })
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "visualforce", Format: "xml"})
		if err != nil || output.Language != "visualforce" || language != "visualforce" {
			t.Errorf("output %+v, error %v, generateAst language %q", output, err, language)
		}
	})
	t.Run("Returns error for unsupported file extension when no language specified", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "ast-dump-test-file.py")
		cliWriteFiles(t, filepath.Dir(file), filepath.Base(file), `print("hello")`)
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Format: "xml"})
		cliMustFailWith(t, err, "Unable to determine language")
		cliMustFailWith(t, err, "Unable to determine language for file: "+file+". Use the --language flag to specify one of: apex, visualforce, html, xml, javascript.")
	})
	t.Run("Detects each extension upstream maps", func(t *testing.T) {
		dir := t.TempDir()
		var language string
		cliStubGenerateAst(t, func(l, _ string) (*apex.Node, error) { language = l; return cliSampleTree(t), nil })
		for name, want := range map[string]string{
			"a.cls": "apex", "a.trigger": "apex", "a.page": "visualforce", "a.component": "visualforce",
			"a.html": "html", "a.htm": "html", "a.xml": "xml", "a.js": "javascript", "A.CLS": "apex",
		} {
			cliWriteFiles(t, dir, name, "x")
			if _, err := executeAstDump(context.Background(), AstDumpInput{File: filepath.Join(dir, name), Format: "xml"}); err != nil || language != want {
				t.Errorf("%s: language %q, error %v, want %q", name, language, err, want)
			}
		}
	})
}

func TestAstDumpActionXMLFormat(t *testing.T) {
	t.Run("Returns raw AST XML on success", func(t *testing.T) {
		_, file := cliSampleCode(t)
		root := cliSampleTree(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return root, nil })
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		if err != nil {
			t.Fatal(err)
		}
		var want strings.Builder
		apex.DumpXML(&want, root, apex.DumpOptions{})
		if output.Content != want.String() || output.File != file || output.Language != "apex" {
			t.Errorf("output %+v", output)
		}
	})
}

func TestAstDumpActionJSONFormat(t *testing.T) {
	t.Run("Parses AST XML into nodes with ancestry", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return cliSampleTree(t), nil })
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "json"})
		if err != nil {
			t.Fatal(err)
		}
		parsed := cliParseAstJSON(t, output.Content)
		if parsed.Status != "success" || parsed.TotalNodes <= 0 || len(parsed.Nodes) != parsed.TotalNodes {
			t.Fatalf("output %s", output.Content)
		}
		find := func(name string) *cliAstNode {
			for i := range parsed.Nodes {
				if parsed.Nodes[i].NodeName == name {
					return &parsed.Nodes[i]
				}
			}
			t.Fatalf("no %s node", name)
			return nil
		}
		root := find("ApexFile")
		if root.Parent != nil || len(root.Ancestors) != 0 {
			t.Errorf("ApexFile %+v", root)
		}
		class := find("UserClass")
		if class.Attributes["SimpleName"] != "MyClass" || !containsString(class.Ancestors, "ApexFile") {
			t.Errorf("UserClass %+v", class)
		}
		method := find("Method")
		if method.Parent == nil || *method.Parent != "UserClass" || method.Attributes["Image"] != "myMethod" {
			t.Errorf("Method %+v", method)
		}
	})
}

type cliAstNode struct {
	NodeName   string            `json:"nodeName"`
	Attributes map[string]string `json:"attributes"`
	Parent     *string           `json:"parent"`
	Ancestors  []string          `json:"ancestors"`
}

type cliAstJSON struct {
	Status     string       `json:"status"`
	File       string       `json:"file"`
	Language   string       `json:"language"`
	TotalNodes int          `json:"totalNodes"`
	Nodes      []cliAstNode `json:"nodes"`
}

func cliParseAstJSON(t *testing.T, content string) cliAstJSON {
	t.Helper()
	var parsed cliAstJSON
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		t.Fatalf("%v:\n%s", err, content)
	}
	return parsed
}

func TestAstDumpActionOutputFile(t *testing.T) {
	t.Run("Writes XML output to file", func(t *testing.T) {
		_, file := cliSampleCode(t)
		root := cliSampleTree(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return root, nil })
		outputFile := filepath.Join(t.TempDir(), "ast-dump-test-output.xml")
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml", OutputFile: outputFile})
		if err != nil {
			t.Fatal(err)
		}
		written, err := os.ReadFile(outputFile)
		if err != nil || string(written) != output.Content {
			t.Errorf("written %q, %v, want %q", written, err, output.Content)
		}
	})
	t.Run("Writes JSON output to file", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return cliSampleTree(t), nil })
		outputFile := filepath.Join(t.TempDir(), "ast-dump-test-output.json")
		output, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "json", OutputFile: outputFile})
		if err != nil {
			t.Fatal(err)
		}
		written, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatal(err)
		}
		parsed := cliParseAstJSON(t, string(written))
		if len(parsed.Nodes) == 0 || parsed.TotalNodes != cliParseAstJSON(t, output.Content).TotalNodes {
			t.Errorf("written %s", written)
		}
		if strings.HasSuffix(string(written), "\n") {
			t.Error("the JSON file ends with a newline; JSON.stringify adds none")
		}
	})
	t.Run("Reports a file that cannot be written as Node.js does", func(t *testing.T) {
		_, file := cliSampleCode(t)
		outputFile := filepath.Join(t.TempDir(), "nodir", "out.xml")
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml", OutputFile: outputFile})
		e := asCommandError(err)
		if e.message != "ENOENT: no such file or directory, open '"+outputFile+"'" || e.label() != "ENOENT" || e.exitCode != 1 {
			t.Errorf("error %+v", e)
		}
	})
	t.Run("Does not write the file when parsing fails", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return nil, errors.New("Parse error at line 5") })
		outputFile := filepath.Join(t.TempDir(), "out.xml")
		executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml", OutputFile: outputFile})
		if _, err := os.Stat(outputFile); err == nil {
			t.Error("the output file was written")
		}
	})
}

func TestAstDumpActionErrorHandling(t *testing.T) {
	t.Run("Returns error when PmdEngine throws", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return nil, errors.New("Java not found") })
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "Failed to parse AST")
		cliMustFailWith(t, err, "Java not found")
	})
	t.Run("Returns error when results contain an error", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return nil, errors.New("Parse error at line 5") })
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "Failed to parse AST: Parse error at line 5")
	})
	t.Run("Returns error when AST is null without error", func(t *testing.T) {
		_, file := cliSampleCode(t)
		cliStubGenerateAst(t, func(string, string) (*apex.Node, error) { return nil, nil })
		_, err := executeAstDump(context.Background(), AstDumpInput{File: file, Language: "apex", Format: "xml"})
		cliMustFailWith(t, err, "Failed to parse AST: No AST generated")
	})
}

// TestAstDumpApexParseError checks the parts of a parse error that match
// PMD's: the wrapping, the file, and the position and offending token of
// each syntax error.  The lists of expected tokens come from apexfmt's
// grammar and differ from apex-parser's.
func TestAstDumpApexParseError(t *testing.T) {
	dir := t.TempDir()
	cliWriteFiles(t, dir, "Bad.cls", "public class B {\n  void m( {\n}\n")
	t.Chdir(dir)
	r := cliRun(t, "code-analyzer", "ast-dump", "--file", "Bad.cls")
	prefix := "\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m Failed to parse AST: Parse exception: com.google.summit.SummitAST$ParseException: Failed to parse " +
		filepath.Join(dir, "Bad.cls") + ":\nSyntax error at 2:10: mismatched input '{' expecting {"
	if r.code != 1 || r.stdout != "" || !strings.HasPrefix(r.stderr, prefix) || !strings.Contains(r.stderr, "}\nSyntax error at 4:0: extraneous input '<EOF>' expecting {") ||
		!strings.HasSuffix(r.stderr, "}\n\n\n") {
		t.Errorf("exit code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// cliAstDumpCaptureFolder stands for the folder the sf captures in
// testdata/astdump ran in.
const cliAstDumpCaptureFolder = "/capture/astdump"

// cliAstDumpCaptureFiles are the files of the capture folder.  Big.cls is
// written by the test.
var cliAstDumpCaptureFiles = []string{
	"A.cls", "public class A {\n  void m() { Integer i = 1; }\n}\n",
	"T.trigger", "trigger T on Account (before insert) {\n    for (Account a : Trigger.new) { a.Name = a.Name + '<&>'; }\n}\n",
	"Bad.cls", "public class B {\n  void m( {\n}\n",
	"P.page", "<apex:page>\n<p>hi</p>\n</apex:page>\n",
	"Bad.page", "<apex:page>\n  <c:comp a=\"x\" b />\n</apex:page>\n",
	"Lex.page", "hello <apex:page/>\n",
	"V.page", "<?xml version=\"1.0\"?>\n<!DOCTYPE html>\n<apex:page controller=\"C\" action=\"{!init}\">\n  <!-- c -->\n" +
		"  <script>var x = {!a.b} < 1; </script>\n" +
		"  <div style='color:red' onclick=\"{!JSENCODE(x) & '<&>'}\">hi {!$Api.Session_ID} &amp;<![CDATA[ x ]]></div>\n" +
		"  <c:comp a=b />\n</apex:page>\n",
	"h.html", "<html><body><p class=\"x\">hi</p></body></html>\n",
	"x.xml", "<?xml version=\"1.0\"?>\n<a b=\"c\"><d>text</d></a>\n",
	"bad.xml", "<a><b></a>\n",
	"j.js", "var x = 1;\nfunction f(a) { return a + 1; }\n",
	"BadJs.js", "var x = ;\n",
	"names.html", "<!DOCTYPE html>\n<template>\n  <!-- c -->\n  <p class=\"x\" (click)=\"go()\" [value]=\"v\" xml:lang=\"en\">hi &amp; bye</p>\n" +
		"  <svg xmlns=\"http://www.w3.org/2000/svg\"><text>t</text></svg>\n</template>\n",
	"package.xml", "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<Package xmlns=\"http://soap.sforce.com/2006/04/metadata\">\n" +
		"    <types><members>*</members><name>ApexClass</name></types>\n    <!-- c -->\n    <empty/>\n    <version>62.0</version>\n</Package>\n",
}

// TestAstDumpMatchesSf runs the command lines of testdata/astdump/cases.txt
// and compares stdout, stderr, exit status and the output files with the
// captures of sf.  The captures were made with stdout and stderr
// redirected to files and COLORTERM=truecolor; the capture folder was
// replaced by /capture/astdump, and the "stack" and "cause" fields, which
// hold JavaScript stack traces, were removed from the --json envelopes.
// Each line of cases.txt is name|environment|arguments.
//
// For a case where sf shows an upstream bug that the port does not
// reproduce, <case>.port.out, .port.err and .port.code (and
// <case>.port.out.xml or .port.out.json for a written file) hold the port's expected
// output, and the sf capture is kept as the record of upstream's behavior
// (see "Upstream bugs" in engines/pmd/PORT_NOTES.md). The port's expected
// dumps of JavaScript files are those of PMD's renderer called through the
// wrapper's PmdAstDumper with the language id "ecmascript"; those of HTML
// and XML files are those of a copy of PMD's renderer with the port's
// naming of the names PMD rejects, converted to JSON by code-analyzer's
// conversion with the port's listing of nodes without attributes.
func TestAstDumpMatchesSf(t *testing.T) {
	golden := filepath.Join(cliTestdataDir, "..", "astdump")
	data, err := os.ReadFile(filepath.Join(golden, "cases.txt"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) (string, bool) {
		data, err := os.ReadFile(filepath.Join(golden, name))
		return string(data), err == nil
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.SplitN(line, "|", 3)
		name, envs, args := fields[0], strings.Fields(fields[1]), strings.Fields(fields[2])
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "astdump")
			for _, sub := range []string{dir, filepath.Join(dir, "dir"), filepath.Join(dir, "fd")} {
				if err := os.Mkdir(sub, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cliWriteFiles(t, dir, cliAstDumpCaptureFiles...)
			cliWriteFiles(t, dir, "Big.cls", strings.Repeat("x", 1_000_001), "fd/file", "A.cls\n", "fd/format", "json\n")
			t.Chdir(dir)
			var vars []string
			for _, env := range envs {
				name, value, _ := strings.Cut(env, "=")
				vars = append(vars, name, value)
			}
			r := cliRunWith(t, cliEnvironment(vars...), append([]string{"code-analyzer", "ast-dump"}, args...)...)
			normalize := func(s string) string { return strings.ReplaceAll(s, dir, cliAstDumpCaptureFolder) }
			expected := func(ext string) string {
				if port, ok := read(name + ".port." + ext); ok {
					return port
				}
				captured, _ := read(name + "." + ext)
				return captured
			}
			wantOut, wantErr, wantCode := expected("out"), expected("err"), expected("code")
			if code, _ := strconv.Atoi(strings.TrimSpace(wantCode)); r.code != code {
				t.Errorf("exit code %d, want %d", r.code, code)
			}
			if got := normalize(r.stdout); got != wantOut {
				t.Errorf("stdout differs at %s", cliHelpDiff(wantOut, got))
			}
			if got := normalize(r.stderr); got != wantErr {
				t.Errorf("stderr differs at %s", cliHelpDiff(wantErr, got))
			}
			for _, file := range []string{"out.xml", "out.json", "out2.xml"} {
				want, captured := read(name + ".port." + file)
				if !captured {
					want, captured = read(name + "." + file)
				}
				got, err := os.ReadFile(filepath.Join(dir, file))
				switch {
				case captured && err != nil:
					t.Errorf("%s was not written", file)
				case !captured && err == nil:
					t.Errorf("%s was written", file)
				case captured && normalize(string(got)) != want:
					t.Errorf("%s differs at %s", file, cliHelpDiff(want, normalize(string(got))))
				}
			}
		})
	}
}

func TestAstDumpJSONEnabled(t *testing.T) {
	cases := []struct {
		vars []string
		args []string
		want bool
	}{
		{nil, cliStrings("--file", "A.cls"), false},
		{nil, cliStrings("--file", "A.cls", "--json"), true},
		{nil, cliStrings("--json", "--", "x"), true},
		{nil, cliStrings("--", "--json"), false},
		{cliStrings("SF_CONTENT_TYPE", "JSON"), nil, true},
		{cliStrings("SF_CONTENT_TYPE", "json"), nil, true},
		{cliStrings("SFDX_CONTENT_TYPE", "Json"), nil, true},
		{cliStrings("SF_CONTENT_TYPE", "yaml"), nil, false},
	}
	for _, tc := range cases {
		if got := jsonEnabled(cliEnvironment(tc.vars...), tc.args); got != tc.want {
			t.Errorf("vars %v args %v: %v, want %v", tc.vars, tc.args, got, tc.want)
		}
	}
}

// TestAstDumpMatchesApexTestdata dumps the Apex sources whose JSON dumps,
// captured from "sf code-analyzer ast-dump --format json" with the path
// replaced by FILE, are in engines/pmd/apex/testdata/ast.
func TestAstDumpMatchesApexTestdata(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "engines", "pmd", "apex", "testdata", "ast"))
	if err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(matches) == 0 {
		t.Fatal("no JSON dumps")
	}
	for _, golden := range matches {
		base := strings.TrimSuffix(golden, ".json")
		source := base + ".cls"
		if _, err := os.Stat(source); err != nil {
			source = base + ".trigger"
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		output, err := executeAstDump(context.Background(), AstDumpInput{File: source, Language: "apex", Format: "json"})
		if err != nil {
			t.Errorf("%s: %v", source, err)
			continue
		}
		if got := strings.ReplaceAll(output.Content, source, "FILE") + "\n"; got != string(want) {
			t.Errorf("%s: JSON differs at %s", filepath.Base(source), cliHelpDiff(string(want), got))
		}
	}
}

// TestAstDumpJSONAnyDepth checks that the json format works for deeply
// nested trees.  Upstream fails from 96 nested blocks on with "Maximum
// nested tags exceeded", a limit of fast-xml-parser that the port does not
// reproduce (see engines/pmd/PORT_NOTES.md).
func TestAstDumpJSONAnyDepth(t *testing.T) {
	dir := t.TempDir()
	nested := func(n int) string {
		return "public class D { void m() " + strings.Repeat("{", n) + " i = 1; " + strings.Repeat("}", n) + " }\n"
	}
	for _, n := range []int{95, 96, 300} {
		name := "D" + strconv.Itoa(n) + ".cls"
		cliWriteFiles(t, dir, name, nested(n))
		output, err := executeAstDump(context.Background(), AstDumpInput{File: filepath.Join(dir, name), Language: "apex", Format: "json"})
		if err != nil {
			t.Errorf("%d blocks: %v", n, err)
			continue
		}
		parsed := cliParseAstJSON(t, output.Content)
		if parsed.Status != "success" || len(parsed.Nodes) != parsed.TotalNodes {
			t.Errorf("%d blocks: %d nodes, totalNodes %d", n, len(parsed.Nodes), parsed.TotalNodes)
		}
	}
}
