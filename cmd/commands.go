// Package cmd is the command line of the code-analyzer plugin: the flags,
// messages, output and exit codes of the "code-analyzer run", "rules",
// "config" and "ast-dump" commands.  It is a port of the command layer of the
// code-analyzer sf plugin 5.17.0.
package cmd

import (
	"context"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

// Version is the version of the plugin.  It follows the version of the sf
// plugin whose behavior it reproduces.
var Version = "5.17.0"

const topicDescription = "Analyze your code to ensure it adheres to best practices."

// command is one command of the plugin.
type command struct {
	id     string
	bundle string
	org    sfplugin.OrgRequirement
	flags  func() []*flagDef
	run    func(ctx context.Context, r *runContext, flags *parsedFlags) error
	// enableJSON gives the command the --json flag, as enableJsonFlag
	// does; className is the class name sf reports in the --json error
	// envelope.
	enableJSON bool
	className  string
}

// runContext is one execution of a command.
type runContext struct {
	terminal *terminalOutput
	display  *uxDisplay
	stdin    io.Reader
	// json is set when the command's output is the --json envelope; the
	// command then prints nothing else on stdout.
	json bool
}

var commands = []*command{runCommand, rulesCommand, configCommand, astDumpCommand}

// The actions the commands execute.  Tests replace them to check the input
// and dependencies a command line produces.
var (
	runAction     = executeRun
	rulesAction   = executeRules
	configAction  = executeConfig
	astDumpAction = executeAstDump
)

// Manifest returns the plugin manifest.
func Manifest() sfplugin.Manifest {
	manifest := sfplugin.Manifest{
		Name:     "code-analyzer",
		Version:  Version,
		Protocol: sfplugin.ProtocolVersion,
		Topics:   []sfplugin.Topic{{ID: "code-analyzer", Summary: topicDescription}},
	}
	sorted := append([]*command{}, commands...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].id < sorted[j].id })
	for _, c := range sorted {
		manifest.Commands = append(manifest.Commands, sfplugin.Command{ID: c.id, Summary: getMessage(c.bundle, "command.summary"), Org: c.org})
	}
	return manifest
}

// stdin is where prompts read answers from.  Tests replace it.
var stdin io.Reader = os.Stdin

// currentEnvironment returns the environment of a run.  Tests replace it.
var currentEnvironment = processEnvironment

// spinnerTick is how often the progress spinners refresh their status.
var spinnerTick = time.Second

// Run executes the command the arguments name and returns the exit status.
func Run(args []string, out, errOut io.Writer) int {
	env := currentEnvironment()
	theme = detectColors(env)
	// colonWords is the number of words of a command id given in the
	// colon form ("code-analyzer:run"); 0 when the id is given as words.
	colonWords := 0
	if len(args) > 0 && strings.Contains(args[0], ":") && !strings.HasPrefix(args[0], "-") {
		words := strings.Split(args[0], ":")
		colonWords = len(words)
		args = append(words, args[1:]...)
	}
	c, rest := findCommand(args)
	if c == nil {
		return unknownCommand(errOut, leadingWords(args))
	}
	// When the colon form names the command exactly, sf parses the
	// arguments after it as the command's arguments; otherwise a word after
	// the command id makes the whole line an unknown command.
	idNamedByColonForm := colonWords == len(strings.Fields(c.id))
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") && !idNamedByColonForm {
		return unknownCommand(errOut, append(strings.Fields(c.id), leadingWords(rest)...))
	}
	flags := c.flags()
	if helpRequested(rest) {
		short := containsString(rest, "-h")
		io.WriteString(out, commandHelp(c, flags, termWidth(env, env.stdoutIsTTY, env.stdoutColumns), short)+"\n")
		return 0
	}
	terminal := newTerminalOutput(out, errOut, env)
	r := &runContext{terminal: terminal, display: newUXDisplay(terminal, stdin), stdin: stdin}
	var warnings []string
	if needsCommaWarning(flags, rest) {
		warnings = append(warnings, commaWarning)
	}
	exitCode := 0
	expanded := expandFlagsDir(flags, rest)
	r.json = c.enableJSON && jsonEnabled(env, expanded)
	parsed, err := parseFlags(flags, expanded)
	if err == nil {
		err = c.run(context.Background(), r, parsed)
	}
	if err != nil {
		if terminal.action.task != nil {
			terminal.action.stop(theme.ansis.bold.chain(theme.ansis.red).apply("Error"))
		}
		if r.json {
			exitCode = writeJSONError(out, asCommandError(err), c.className)
		} else {
			exitCode = writeError(errOut, asCommandError(err))
		}
	}
	for _, warning := range warnings {
		r.display.DisplayWarning(warning)
	}
	return exitCode
}

func findCommand(args []string) (*command, []string) {
	var best *command
	bestWords := 0
	for _, c := range commands {
		words := strings.Fields(c.id)
		if len(words) > len(args) || len(words) <= bestWords {
			continue
		}
		if strings.Join(args[:len(words)], " ") == c.id {
			best, bestWords = c, len(words)
		}
	}
	if best == nil {
		return nil, args
	}
	return best, args[bestWords:]
}

func leadingWords(args []string) []string {
	var words []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			break
		}
		words = append(words, arg)
	}
	return words
}

// unknownCommand prints what sf prints for a command line that names no
// command, and returns its exit status.
func unknownCommand(errOut io.Writer, words []string) int {
	bang := "›"
	if os.PathSeparator == '\\' {
		bang = "»"
	}
	help := sfplugin.BinName() + " help"
	if len(words) > 0 {
		help += " " + words[0]
	}
	io.WriteString(errOut, " "+bang+"   Warning: "+theme.ansis.yellow.apply(strings.Join(words, " "))+" is not a sf command.\n")
	io.WriteString(errOut, " "+bang+"   Error: Run "+theme.ansis.cyan.chain(theme.ansis.bold).apply(help)+" for a list of available commands.\n")
	return 127
}

func helpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

// flagsDirFlag is the global flag every sf command has.
func flagsDirFlag() *flagDef {
	return &flagDef{name: "flags-dir", summary: "Import flag values from a directory.", helpGroup: "GLOBAL"}
}

// jsonFlag is the global flag of a command with enableJsonFlag.
func jsonFlag() *flagDef {
	return &flagDef{name: "json", kind: booleanFlag, summary: "Format output as json.", helpGroup: "GLOBAL"}
}

// jsonEnabled reports whether a command with the --json flag prints its
// result as JSON, as SfCommand.jsonEnabled decides: SF_CONTENT_TYPE (or
// SFDX_CONTENT_TYPE) is "json" in any case, or --json comes before any "--".
func jsonEnabled(env environment, args []string) bool {
	contentType := env.get("SF_CONTENT_TYPE")
	if contentType == "" {
		contentType = env.get("SFDX_CONTENT_TYPE")
	}
	if strings.EqualFold(contentType, "json") {
		return true
	}
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--json" {
			return true
		}
	}
	return false
}

// commandFlags builds the flags of a command from its message bundle.
func commandFlags(bundle string, defs ...*flagDef) []*flagDef {
	for _, def := range defs {
		def.summary = getMessage(bundle, "flags."+def.name+".summary")
		def.description = getMessage(bundle, "flags."+def.name+".description")
	}
	return append(defs, flagsDirFlag())
}

var viewOptions = []string{"detail", "table"}

// splitRuleSelectors splits each --rule-selector value at runs of
// whitespace, as upstream does.
func splitRuleSelectors(values []string) []string {
	var selectors []string
	for _, value := range values {
		value = strings.Join(strings.FieldsFunc(value, isJSWhitespace), " ")
		selectors = append(selectors, strings.Split(value, " ")...)
	}
	return selectors
}

func isJSWhitespace(r rune) bool {
	return strings.ContainsRune(jsWhitespace, r)
}

func newProgressListeners(display Display, run bool) []ProgressEventListener {
	listeners := []ProgressEventListener{}
	if run {
		listeners = append(listeners, newEngineRunProgressSpinner(display, spinnerTick))
	}
	return append(listeners, newRuleSelectionProgressSpinner(display, spinnerTick))
}

func newActionBase(display Display, orgs enginePluginsFactory) actionBase {
	return actionBase{
		ConfigFactory:    configFactory{},
		PluginsFactory:   orgs,
		LogListeners:     []LogEventListener{newLogEventDisplayer(display)},
		TelemetryEmitter: noTelemetry{},
	}
}

var runCommand = &command{
	id:     "code-analyzer run",
	bundle: bundleRunCommand,
	org:    sfplugin.OrgOptional,
	flags: func() []*flagDef {
		return commandFlags(bundleRunCommand,
			&flagDef{name: "workspace", char: 'w', multiple: true, delimiter: ",", defaultValue: []string{"."}},
			&flagDef{name: "target", char: 't', multiple: true, delimiter: ","},
			&flagDef{name: "target-org", char: 'o'},
			&flagDef{name: "rule-selector", char: 'r', multiple: true, defaultValue: []string{"Recommended"}},
			&flagDef{name: "severity-threshold", char: 's'},
			&flagDef{name: "view", char: 'v', options: viewOptions},
			&flagDef{name: "output-file", char: 'f', multiple: true, delimiter: ","},
			&flagDef{name: "config-file", char: 'c', fileExists: true},
			&flagDef{name: "include-fixes", kind: booleanFlag},
			&flagDef{name: "include-suggestions", kind: booleanFlag},
			&flagDef{name: "no-suppressions", kind: booleanFlag},
		)
	},
	run: func(ctx context.Context, r *runContext, flags *parsedFlags) error {
		outputFiles := flags.list("output-file")
		writer, err := resultsWriterFromFiles(outputFiles, realFileSystem{})
		if err != nil {
			return err
		}
		var viewer ResultsViewer
		switch flags.str("view") {
		case "detail":
			viewer = resultsDetailDisplayer{display: r.display}
		case "table":
			viewer = resultsTableDisplayer{display: r.display}
		default:
			if len(outputFiles) == 0 {
				viewer = resultsTableDisplayer{display: r.display}
			} else {
				viewer = resultsNoOpDisplayer{}
			}
		}
		input := RunInput{
			ConfigFile:         flags.str("config-file"),
			OutputFile:         outputFiles,
			RuleSelector:       splitRuleSelectors(flags.list("rule-selector")),
			Workspace:          flags.list("workspace"),
			Target:             flags.list("target"),
			IncludeFixes:       flags.booleans["include-fixes"],
			IncludeSuggestions: flags.booleans["include-suggestions"],
		}
		if input.OutputFile == nil {
			input.OutputFile = []string{}
		}
		noSuppressions := flags.booleans["no-suppressions"]
		input.NoSuppressions = &noSuppressions
		flagTargetOrg := ""
		if flags.has("target-org") {
			flagTargetOrg = flags.str("target-org")
			input.TargetOrg = &flagTargetOrg
		}
		if flags.has("severity-threshold") {
			if input.SeverityThreshold, err = convertThreshold(strings.ToLower(flags.str("severity-threshold"))); err != nil {
				return err
			}
		}
		deps := RunDependencies{
			actionBase:          newActionBase(r.display, enginePluginsFactory{orgs: newOrgProvider(flagTargetOrg)}),
			ProgressListeners:   newProgressListeners(r.display, true),
			Writer:              writer,
			ResultsViewer:       viewer,
			ActionSummaryViewer: runActionSummaryViewer{actionSummaryViewer{display: r.display}},
		}
		return runAction(ctx, deps, input)
	},
}

func convertThreshold(threshold string) (core.SeverityLevel, error) {
	switch threshold {
	case "1", "critical":
		return core.SeverityCritical, nil
	case "2", "high":
		return core.SeverityHigh, nil
	case "3", "moderate":
		return core.SeverityModerate, nil
	case "4", "low":
		return core.SeverityLow, nil
	case "5", "info":
		return core.SeverityInfo, nil
	}
	return 0, newPlainError(getMessage(bundleRunCommand, "error.invalid-severity-threshold", threshold,
		`["Critical","High","Moderate","Low","Info",1,2,3,4,5]`))
}

var rulesCommand = &command{
	id:     "code-analyzer rules",
	bundle: bundleRulesCommand,
	org:    sfplugin.OrgNone,
	flags: func() []*flagDef {
		return commandFlags(bundleRulesCommand,
			&flagDef{name: "workspace", char: 'w', multiple: true, delimiter: ","},
			&flagDef{name: "target", char: 't', multiple: true, delimiter: ","},
			&flagDef{name: "rule-selector", char: 'r', multiple: true, defaultValue: []string{"Recommended"}},
			&flagDef{name: "config-file", char: 'c', fileExists: true},
			&flagDef{name: "output-file", char: 'f', multiple: true, delimiter: ","},
			&flagDef{name: "view", char: 'v', options: viewOptions},
		)
	},
	run: func(ctx context.Context, r *runContext, flags *parsedFlags) error {
		outputFiles := flags.list("output-file")
		if outputFiles == nil {
			outputFiles = []string{}
		}
		writer, err := rulesWriterFromFiles(outputFiles, realFileSystem{})
		if err != nil {
			return err
		}
		var viewer RuleViewer
		switch {
		case flags.str("view") == "detail":
			viewer = ruleDetailDisplayer{display: r.display}
		case flags.str("view") == "table":
			viewer = ruleTableDisplayer{display: r.display}
		case len(outputFiles) > 0:
			viewer = rulesNoOpDisplayer{}
		default:
			viewer = ruleTableDisplayer{display: r.display}
		}
		deps := RulesDependencies{
			actionBase:          newActionBase(r.display, enginePluginsFactory{orgs: newOrgProvider("")}),
			ProgressListeners:   newProgressListeners(r.display, false),
			ActionSummaryViewer: rulesActionSummaryViewer{actionSummaryViewer{display: r.display}},
			Viewer:              viewer,
			Writer:              writer,
		}
		return rulesAction(ctx, deps, RulesInput{
			ConfigFile:   flags.str("config-file"),
			RuleSelector: splitRuleSelectors(flags.list("rule-selector")),
			OutputFile:   outputFiles,
			Workspace:    flags.list("workspace"),
			Target:       flags.list("target"),
		})
	},
}

var configCommand = &command{
	id:     "code-analyzer config",
	bundle: bundleConfigCommand,
	org:    sfplugin.OrgNone,
	flags: func() []*flagDef {
		return commandFlags(bundleConfigCommand,
			&flagDef{name: "workspace", char: 'w', multiple: true, delimiter: ","},
			&flagDef{name: "target", char: 't', multiple: true, delimiter: ","},
			&flagDef{name: "rule-selector", char: 'r', multiple: true, defaultValue: []string{"all"}},
			&flagDef{name: "config-file", char: 'c', fileExists: true},
			&flagDef{name: "output-file", char: 'f'},
			&flagDef{name: "include-unmodified-rules", kind: booleanFlag},
			&flagDef{name: "no-suppressions", kind: booleanFlag},
		)
	},
	run: func(ctx context.Context, r *runContext, flags *parsedFlags) error {
		deps := ConfigDependencies{
			actionBase:          newActionBase(r.display, enginePluginsFactory{orgs: newOrgProvider("")}),
			ProgressListeners:   newProgressListeners(r.display, false),
			ActionSummaryViewer: configActionSummaryViewer{actionSummaryViewer{display: r.display}},
			Viewer:              configStyledYAMLViewer{display: r.display},
		}
		outputFile := flags.str("output-file")
		if outputFile != "" {
			writer, err := configWriterFromFile(outputFile, r.display, realFileSystem{})
			if err != nil {
				return err
			}
			deps.Writer = writer
		}
		return configAction(ctx, deps, ConfigInput{
			ConfigFile:             flags.str("config-file"),
			OutputFile:             outputFile,
			RuleSelector:           splitRuleSelectors(flags.list("rule-selector")),
			Workspace:              flags.list("workspace"),
			Target:                 flags.list("target"),
			IncludeUnmodifiedRules: flags.booleans["include-unmodified-rules"],
			NoSuppressions:         flags.booleans["no-suppressions"],
		})
	},
}
