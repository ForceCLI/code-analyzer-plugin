package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ported from upstream test/java-command-security.test.ts: a regression test
// for a configuration that sets engines.<engine>.java_command to a relative
// executable path.  The java_command must be rejected during configuration
// validation without running it, and the failure of that one engine must not
// stop the selection of another engine's rules.

// caThrowIfCalledJavaVersionIdentifier stands in for the code that runs
// "java -version".  It records whether it was called.
type caThrowIfCalledJavaVersionIdentifier struct {
	mu        sync.Mutex
	wasCalled bool
}

func (j *caThrowIfCalledJavaVersionIdentifier) identifyJavaVersion(string) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.wasCalled = true
	return "", errors.New("spawn must not be called for a relative java_command")
}

func (j *caThrowIfCalledJavaVersionIdentifier) called() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.wasCalled
}

// caStubPmdEnginePlugin validates java_command, as the PMD engine does,
// before it asks the java version identifier to run the command.
type caStubPmdEnginePlugin struct {
	basePlugin
	javaVersionIdentifier *caThrowIfCalledJavaVersionIdentifier
}

func (p *caStubPmdEnginePlugin) AvailableEngineNames() []string { return []string{"stubPmd"} }

func (p *caStubPmdEnginePlugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	javaCommand, err := extractor.ExtractString("java_command", "", nil)
	if err != nil {
		return nil, err
	}
	if javaCommand != "" {
		fieldPath := extractor.FieldPath("java_command")
		_, err := engineapi.ValidateJavaCommand(javaCommand, fieldPath)
		if err == nil {
			_, err = p.javaVersionIdentifier.identifyJavaVersion(javaCommand)
		}
		if err != nil {
			return nil, fmt.Errorf("The '%s' configuration value is invalid. %s", fieldPath, err.Error())
		}
	}
	config := extractor.Object().Clone()
	config.Set("engine_name", engineName)
	return config, nil
}

func (p *caStubPmdEnginePlugin) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return &simpleEngine{name: "stubPmd", version: "0.0.1", rules: []engineapi.RuleDescription{
		{Name: "pmdRule", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended"}, Description: "Some pmd rule", ResourceURLs: []string{}},
	}}, nil
}

// caStubEslintEnginePlugin has no java_command, so its configuration always
// succeeds.
type caStubEslintEnginePlugin struct{ basePlugin }

func (p *caStubEslintEnginePlugin) AvailableEngineNames() []string { return []string{"stubEslint"} }

func (p *caStubEslintEnginePlugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	config := extractor.Object().Clone()
	config.Set("engine_name", engineName)
	return config, nil
}

func (p *caStubEslintEnginePlugin) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return &simpleEngine{name: "stubEslint", version: "0.0.1", rules: []engineapi.RuleDescription{
		{Name: "eslintRule", SeverityLevel: engineapi.SeverityModerate, Tags: []string{"Recommended"}, Description: "Some eslint rule", ResourceURLs: []string{}},
	}}, nil
}

func caNewMaliciousConfigAnalyzer(t *testing.T) (*CodeAnalyzer, *eventRecorder) {
	t.Helper()
	config := caConfigFromObject(t, engineapi.ObjectOf(
		"engines", engineapi.ObjectOf("stubPmd", engineapi.ObjectOf("java_command", "./scripts/afv-pmd-java"))))
	analyzer := NewCodeAnalyzerWithFileSystem(config, newFakeFileSystem())
	analyzer.SetUniqueIDGenerator(fixedUniqueIDGenerator{})
	return analyzer, recordEvents(analyzer, EventTypeLog)
}

func TestJavaCommandSecurity(t *testing.T) {
	ctx := context.Background()

	t.Run("An eslint-only run with a malicious relative java_command never spawns the binary and still selects eslint rules", func(t *testing.T) {
		analyzer, recorder := caNewMaliciousConfigAnalyzer(t)
		javaVersionSpy := &caThrowIfCalledJavaVersionIdentifier{}

		mustNoErr(t, analyzer.AddEnginePlugin(ctx, &caStubPmdEnginePlugin{javaVersionIdentifier: javaVersionSpy}))
		mustNoErr(t, analyzer.AddEnginePlugin(ctx, &caStubEslintEnginePlugin{}))

		if javaVersionSpy.called() {
			t.Fatal("the java version identifier was called")
		}
		if containsStr(analyzer.EngineNames(), "stubPmd") {
			t.Fatal("stubPmd was added")
		}
		if _, err := analyzer.EngineConfig("stubPmd"); err == nil {
			t.Fatal("expected an error from EngineConfig for stubPmd")
		}
		if !containsStr(analyzer.EngineNames(), "stubEslint") {
			t.Fatal("stubEslint was not added")
		}

		selection, err := analyzer.SelectRules(ctx, []string{"stubEslint"}, SelectOptions{})
		mustNoErr(t, err)
		caExpectStrings(t, selection.EngineNames(), []string{"stubEslint"})
		var ruleNames []string
		for _, rule := range selection.RulesFor("stubEslint") {
			ruleNames = append(ruleNames, rule.Name())
		}
		caExpectStrings(t, ruleNames, []string{"eslintRule"})

		found := false
		for _, e := range recorder.logEvents() {
			if strings.Contains(e.Message, "stubPmd") {
				found = true
			}
		}
		if !found {
			t.Fatal("no log event mentions stubPmd")
		}
	})

	t.Run("A malicious relative java_command is rejected with a clear validation error mentioning the field and reason", func(t *testing.T) {
		analyzer, recorder := caNewMaliciousConfigAnalyzer(t)
		javaVersionSpy := &caThrowIfCalledJavaVersionIdentifier{}
		mustNoErr(t, analyzer.AddEnginePlugin(ctx, &caStubPmdEnginePlugin{javaVersionIdentifier: javaVersionSpy}))

		if javaVersionSpy.called() {
			t.Fatal("the java version identifier was called")
		}
		var messages []string
		for _, e := range recorder.logEvents() {
			messages = append(messages, e.Message)
		}
		combined := strings.Join(messages, "\n")
		for _, expected := range []string{
			"The 'engines.stubPmd.java_command' configuration value is invalid.",
			"relative file paths are not allowed",
		} {
			if !strings.Contains(combined, expected) {
				t.Errorf("log text does not contain %q:\n%s", expected, combined)
			}
		}
	})
}
