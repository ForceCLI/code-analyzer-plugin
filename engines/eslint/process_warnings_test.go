package eslint

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRunRules_writes_ESLints_eslint_env_warnings_to_standard_error_in_file_order(t *testing.T) {
	dir := writeTypedWorkspace(t, map[string]string{
		"a.js": "/* eslint-env node */\nconst a = 1;\nexport { a };\n",
		"b.js": "export const b = 1;\n/* eslint-env browser */\n",
	})
	var out strings.Builder
	processWarnings, traceWarningsHint = &out, sync.Once{}
	t.Cleanup(func() { processWarnings = os.Stderr })
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	runEngine(t, engine, []string{"no-unused-vars"}, runOptions(t, newWorkspace(dir)))
	warning := func(file string, line int) string {
		return fmt.Sprintf("(node:%d) ESLintEnvWarning: /* eslint-env */ comments are no longer recognized when linting with flat config and will be reported as errors as of v10.0.0. Replace them with /* global */ comments or define globals in your config file. See https://eslint.org/docs/latest/use/configure/migration-guide#eslint-env-configuration-comments for details. Found in %s at line %d.\n", os.Getpid(), filepath.Join(dir, file), line)
	}
	want := warning("a.js", 1) + "(Use `node --trace-warnings ...` to show where the warning was created)\n" + warning("b.js", 2)
	if out.String() != want {
		t.Errorf("standard error\n%s\nwant\n%s", out.String(), want)
	}
}
