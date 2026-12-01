package tseslint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
)

func TestDecoratorMetadataOptions_read_the_project_tsconfig_with_the_project_service(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base.json", `{
		// comments and trailing commas are allowed
		"compilerOptions": {"experimentalDecorators": true, "emitDecoratorMetadata": false,},
	}`)
	write("app/tsconfig.json", `{"extends": "../base", "compilerOptions": {"emitDecoratorMetadata": true}}`)
	write("lib/tsconfig.json", `{"extends": ["../base.json"]}`)

	cases := []struct {
		name                   string
		ctx                    *linter.RuleContext
		emit, experimentalDecs bool
	}{
		{"own options over extended ones", &linter.RuleContext{PhysicalFilename: filepath.Join(dir, "app/src/a.ts"), ParserOptions: map[string]any{"projectService": true}}, true, true},
		{"extended options only", &linter.RuleContext{PhysicalFilename: filepath.Join(dir, "lib/a.ts"), ParserOptions: map[string]any{"projectService": true}}, false, true},
		{"no tsconfig", &linter.RuleContext{PhysicalFilename: filepath.Join(dir, "a.ts"), ParserOptions: map[string]any{"projectService": true}}, false, false},
		{"the configuration of the file's project", &linter.RuleContext{PhysicalFilename: filepath.Join(dir, "app/src/a.ts"), ParserOptions: map[string]any{"projectService": true}, SourceCode: &linter.SourceCode{ParserServices: map[string]any{typeinfo.ConfigKey: filepath.Join(dir, "lib/tsconfig.json")}}}, false, true},
		{"parser options without the project service", &linter.RuleContext{PhysicalFilename: filepath.Join(dir, "app/a.ts"), ParserOptions: map[string]any{"emitDecoratorMetadata": true}}, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			emit, experimental := decoratorMetadataOptions(c.ctx)
			if emit != c.emit || experimental != c.experimentalDecs {
				t.Errorf("got emitDecoratorMetadata %v, experimentalDecorators %v; want %v, %v", emit, experimental, c.emit, c.experimentalDecs)
			}
		})
	}
}
