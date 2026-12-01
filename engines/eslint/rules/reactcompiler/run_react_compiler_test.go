package reactcompiler

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree"
)

func TestBabelPluginOptions_turns_on_the_cache_reset_when_node_env_is_development_unless_an_option_turns_it_off(t *testing.T) {
	options, err := ParsePluginOptions(MergeRuleOptions(nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NODE_ENV", "production")
	if got := babelPluginOptions(options); got != options {
		t.Errorf("production: the options changed")
	}
	t.Setenv("NODE_ENV", "development")
	got := babelPluginOptions(options)
	if reset := got.Environment.EnableResetCacheOnSourceFileChanges; reset == nil || !*reset {
		t.Errorf("development: enableResetCacheOnSourceFileChanges %v, want true", reset)
	}
	if options.Environment.EnableResetCacheOnSourceFileChanges != nil {
		t.Errorf("development: the parsed options changed")
	}
	off, err := ParsePluginOptions(MergeRuleOptions(map[string]any{"environment": map[string]any{"enableResetCacheOnSourceFileChanges": false}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := babelPluginOptions(off); got != off {
		t.Errorf("development with the option false: the options changed")
	}
}

func TestBabelPluginOptions_in_development_add_the_memo_slot_of_the_cache_reset(t *testing.T) {
	code := "function Component(props) {\n\treturn <div>{props.a}</div>;\n}"
	slots := func() int {
		c := compileForTest(code, "/project/test.js", nil)
		for _, fn := range c.functions {
			for _, e := range fn.events {
				if s, ok := e.(*CompileSuccessEvent); ok {
					return s.MemoSlots
				}
			}
		}
		t.Fatal("no CompileSuccess event")
		return 0
	}
	t.Setenv("NODE_ENV", "production")
	production := slots()
	t.Setenv("NODE_ENV", "development")
	if development := slots(); development != production+1 {
		t.Errorf("memo slots %d in development, %d otherwise; want one more for the cache reset", development, production)
	}
}

func TestRunReactCompiler_gives_files_linted_concurrently_the_messages_of_a_sequential_run(t *testing.T) {
	const files = 40
	code := func(i int) string {
		return fmt.Sprintf("function Component%d(props) {\n\tprops.x = %d;\n\tconst ref = useRef(null);\n\treturn <div>{ref.current}</div>;\n}", i, i)
	}
	lint := func(i int) ([]string, error) {
		config := &linter.Config{
			ReportUnusedDisableDirectives: "off",
			RuleDefinition:                compilerRuleDefinition,
			LanguageOptions: linter.LanguageOptions{
				EcmaVersion: linter.LatestEcmaVersion,
				SourceType:  "module",
				Parser:      estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"},
				ParserName:  "@babel/eslint-parser",
			},
		}
		for _, id := range pluginRuleOrder {
			config.Rules = append(config.Rules, linter.ConfiguredRule{ID: id, Severity: 2})
		}
		result, err := (&linter.Linter{}).Verify(code(i), config, linter.VerifyOptions{Filename: fmt.Sprintf("/project/file%d.js", i)})
		if err != nil {
			return nil, err
		}
		var messages []string
		for _, m := range result.Messages {
			messages = append(messages, fmt.Sprintf("%s %d:%d %s", m.RuleID, m.Line, m.Column, strings.SplitN(m.Message, "\n", 2)[0]))
		}
		return messages, nil
	}
	want := make([][]string, files)
	for i := range files {
		messages, err := lint(i)
		if err != nil {
			t.Fatal(err)
		}
		if len(messages) == 0 {
			t.Fatalf("file %d: no messages", i)
		}
		want[i] = messages
	}
	got := make([][]string, files)
	var wg sync.WaitGroup
	for i := range files {
		wg.Go(func() {
			got[i], _ = lint(i)
		})
	}
	wg.Wait()
	for i := range files {
		if strings.Join(got[i], "\n") != strings.Join(want[i], "\n") {
			t.Errorf("file %d: concurrent run %q, sequential run %q", i, got[i], want[i])
		}
	}
}
