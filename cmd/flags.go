package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type flagKind int

const (
	optionFlag flagKind = iota
	booleanFlag
)

// flagDef describes a flag the way an oclif flag definition does.
type flagDef struct {
	name string
	// char is the short name; 0 when there is none.
	char         byte
	kind         flagKind
	multiple     bool
	delimiter    string
	defaultValue []string
	options      []string
	// fileExists makes the value name an existing file, as Flags.file
	// with exists: true does.
	fileExists bool
	// required makes the flag mandatory, as required: true does.
	required    bool
	summary     string
	description string
	helpGroup   string
}

type flagToken struct {
	flag  string
	input string
	isArg bool
}

// parsedFlags holds the values of the flags of a command line.
type parsedFlags struct {
	values   map[string][]string
	booleans map[string]bool
	given    map[string]bool
	raw      []flagToken
}

func (p *parsedFlags) str(name string) string {
	if values := p.values[name]; len(values) > 0 {
		return values[len(values)-1]
	}
	return ""
}

func (p *parsedFlags) list(name string) []string {
	return p.values[name]
}

func (p *parsedFlags) has(name string) bool {
	_, ok := p.values[name]
	return ok
}

func isNegativeNumber(input string) bool {
	return len(input) > 1 && input[0] == '-' && input[1] >= '0' && input[1] <= '9'
}

func findFlag(flags []*flagDef, arg string) (*flagDef, bool) {
	isLong := strings.HasPrefix(arg, "--")
	if isLong {
		name := arg[2:]
		for _, f := range flags {
			if f.name == name {
				return f, true
			}
		}
		return nil, true
	}
	if strings.HasPrefix(arg, "-") && len(arg) > 1 {
		for _, f := range flags {
			if f.char != 0 && f.char == arg[1] {
				return f, false
			}
		}
	}
	return nil, false
}

// parseFlags parses arguments the way oclif 4's parser does for a command
// that takes no arguments: values of a multiple flag continue until the
// next flag, a single-valued flag may be given once, delimited values are
// split, options and file existence are checked, and nonexistent flags,
// unexpected arguments and missing required flags are reported after the
// values are checked, in that order.
func parseFlags(flags []*flagDef, args []string) (*parsedFlags, error) {
	result := &parsedFlags{values: map[string][]string{}, booleans: map[string]bool{}, given: map[string]bool{}}
	argv := append([]string{}, args...)
	var current *flagDef
	var nonExistent []string
	var unexpected []string
	parsingFlags := true

	var parseFlag func(arg string) (bool, error)
	parseFlag = func(arg string) (bool, error) {
		flag, isLong := findFlag(flags, arg)
		if flag == nil {
			if i := strings.Index(arg, "="); i != -1 {
				argv = append([]string{arg[i+1:]}, argv...)
				parsed, err := parseFlag(arg[:i])
				if err != nil {
					return false, err
				}
				if !parsed {
					argv = argv[1:]
				}
				return parsed, nil
			}
			return false, nil
		}
		if flag.kind == optionFlag {
			if !flag.multiple {
				for _, token := range result.raw {
					if !token.isArg && token.flag == flag.name {
						return false, newParseError(fmt.Sprintf("Flag --%s can only be specified once", flag.name), 1)
					}
				}
			}
			current = flag
			var input string
			hasInput := false
			if isLong || len(arg) < 3 {
				if len(argv) > 0 {
					input, argv, hasInput = argv[0], argv[1:], true
				}
			} else if len(arg) > 2 && arg[2] == '=' {
				input, hasInput = arg[3:], true
			} else {
				input, hasInput = arg[2:], true
			}
			if hasInput {
				if other, _ := findFlag(flags, input); other != nil {
					hasInput = false
				}
			}
			if !hasInput {
				if flag.options != nil {
					return false, newParseError(fmt.Sprintf("Flag --%s expects one of these values: %s", flag.name, strings.Join(flag.options, ", ")), 1)
				}
				return false, newParseError(fmt.Sprintf("Flag --%s expects a value", flag.name), 1)
			}
			result.raw = append(result.raw, flagToken{flag: flag.name, input: input})
			return true, nil
		}
		result.raw = append(result.raw, flagToken{flag: flag.name, input: arg})
		if !isLong && len(arg) > 2 {
			argv = append([]string{"-" + arg[2:]}, argv...)
		}
		return true, nil
	}

	for len(argv) > 0 {
		input := argv[0]
		argv = argv[1:]
		if parsingFlags && strings.HasPrefix(input, "-") && input != "-" {
			if input == "--" {
				parsingFlags = false
				continue
			}
			parsed, err := parseFlag(input)
			if err != nil {
				return nil, err
			}
			if parsed {
				continue
			}
			if !isNegativeNumber(input) {
				nonExistent = append(nonExistent, input)
				continue
			}
		}
		if parsingFlags && current != nil && current.multiple {
			result.raw = append(result.raw, flagToken{flag: current.name, input: input})
			continue
		}
		result.raw = append(result.raw, flagToken{input: input, isArg: true})
		unexpected = append(unexpected, input)
	}

	for _, flag := range flags {
		var inputs []string
		for _, token := range result.raw {
			if !token.isArg && token.flag == flag.name {
				inputs = append(inputs, token.input)
			}
		}
		if flag.kind == booleanFlag {
			result.booleans[flag.name] = len(inputs) > 0
			if len(inputs) > 0 {
				result.given[flag.name] = true
			}
			continue
		}
		if len(inputs) == 0 {
			if flag.defaultValue != nil {
				result.values[flag.name] = append([]string{}, flag.defaultValue...)
			}
			continue
		}
		result.given[flag.name] = true
		var values []string
		switch {
		case flag.multiple && flag.delimiter != "":
			for _, input := range inputs {
				values = append(values, splitDelimited(input, flag.delimiter)...)
			}
		case flag.multiple:
			values = inputs
		default:
			values = inputs[len(inputs)-1:]
		}
		for _, value := range values {
			if flag.options != nil && !containsString(flag.options, value) {
				return nil, newParseError(fmt.Sprintf("Expected --%s=%s to be one of: %s\nSee more help with --help", flag.name, value, strings.Join(flag.options, ", ")), 1)
			}
			if flag.fileExists {
				if err := checkFileExists(value); err != nil {
					return nil, newParseError(fmt.Sprintf("Parsing --%s \n\t%s\nSee more help with --help", flag.name, err.Error()), 2)
				}
			}
		}
		result.values[flag.name] = values
	}

	if len(nonExistent) > 0 {
		plural := ""
		if len(nonExistent) > 1 {
			plural = "s"
		}
		return nil, newParseError(fmt.Sprintf("Nonexistent flag%s: %s\nSee more help with --help", plural, strings.Join(nonExistent, ", ")), 2)
	}
	if len(unexpected) > 0 {
		plural := ""
		if len(unexpected) > 1 {
			plural = "s"
		}
		err := newParseError(fmt.Sprintf("Unexpected argument%s: %s\nSee more help with --help", plural, strings.Join(unexpected, ", ")), 2)
		err.actions = argumentSuggestions(result.raw)
		return nil, err
	}
	var missing []string
	for _, flag := range flags {
		if flag.required && !result.given[flag.name] {
			missing = append(missing, "Missing required flag "+flag.name)
		}
	}
	if len(missing) > 0 {
		noun := "error"
		if len(missing) > 1 {
			noun = "errors"
		}
		return nil, newParseError(fmt.Sprintf("The following %s occurred:\n  %s\nSee more help with --help", noun, strings.Join(missing, "\n  ")), 2)
	}
	return result, nil
}

// splitDelimited splits a value at each delimiter not preceded by a
// backslash, trims the parts, unescapes escaped delimiters and removes
// surrounding quotes.
func splitDelimited(input, delimiter string) []string {
	var parts []string
	start := 0
	for i := 0; i+len(delimiter) <= len(input); i++ {
		if input[i:i+len(delimiter)] == delimiter && (i == 0 || input[i-1] != '\\') {
			parts = append(parts, input[start:i])
			start = i + len(delimiter)
			i += len(delimiter) - 1
		}
	}
	parts = append(parts, input[start:])
	for i, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.ReplaceAll(part, "\\"+delimiter, delimiter)
		part = doubleQuoted.ReplaceAllString(part, "$1")
		part = singleQuoted.ReplaceAllString(part, "$1")
		parts[i] = part
	}
	return parts
}

var (
	doubleQuoted = regexp.MustCompile(`^"(.*)"$`)
	singleQuoted = regexp.MustCompile(`^'(.*)'$`)
)

func checkFileExists(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("No file found at %s", path)
	}
	if info.IsDir() {
		return fmt.Errorf("%s exists but is not a file", path)
	}
	return nil
}

// argumentSuggestions are the "Try this:" actions sf adds to an unexpected
// argument error: each flag followed by arguments, with the flag value and
// the arguments joined in quotes.
func argumentSuggestions(raw []flagToken) []string {
	var actions []string
	for i, token := range raw {
		if token.isArg || i+1 >= len(raw) || !raw[i+1].isArg {
			continue
		}
		values := []string{token.input}
		for j := i + 1; j < len(raw) && raw[j].isArg; j++ {
			values = append(values, raw[j].input)
		}
		actions = append(actions, fmt.Sprintf(`--%s "%s"`, token.flag, strings.Join(values, " ")))
	}
	return actions
}

// commaWarning is the warning sf's preparse hook emits when an argument
// has an unescaped comma and the command has a comma-delimited flag.
const commaWarning = "The input format for array arguments has changed. Use this format: --array-flag value1 --array-flag value2 --array-flag value3"

var unescapedComma = regexp.MustCompile(`(^|[^\\]),`)

func needsCommaWarning(flags []*flagDef, args []string) bool {
	if !unescapedComma.MatchString(strings.Join(args, " ")) {
		return false
	}
	for _, flag := range flags {
		if flag.kind == optionFlag && flag.multiple && flag.delimiter == "," {
			return true
		}
	}
	return false
}

// expandFlagsDir adds the flags read from the --flags-dir folder, as sf's
// preparse hook does: each file names a flag, and each line of the file
// that is not a comment is a value.  Flags given on the command line take
// precedence over files for flags that take one value.
func expandFlagsDir(flags []*flagDef, args []string) []string {
	index := -1
	for i, arg := range args {
		if arg == "--flags-dir" {
			index = i
			break
		}
	}
	if index == -1 || index+1 >= len(args) || strings.HasPrefix(args[index+1], "-") {
		return args
	}
	dir := args[index+1]
	ignore := map[string]bool{}
	for _, flag := range flags {
		if flag.kind == optionFlag && flag.multiple {
			continue
		}
		if (flag.char != 0 && containsString(args, "-"+string(flag.char))) || containsString(args, "--"+flag.name) {
			ignore[flag.name] = true
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return args
	}
	result := append([]string{}, args...)
	for _, entry := range entries {
		file := entry.Name()
		if ignore[file] {
			continue
		}
		ext := filepath.Ext(file)
		name := strings.TrimSuffix(file, ext)
		contents, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			continue
		}
		var values []string
		text := string(contents)
		if ext == ".json" {
			values = []string{compactJSON(text)}
		} else {
			separator := "\n"
			if strings.Contains(text, "\r\n") {
				separator = "\r\n"
			}
			for _, line := range strings.Split(strings.TrimSpace(text), separator) {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
					continue
				}
				values = append(values, line)
			}
		}
		for _, value := range values {
			if len(name) == 1 {
				result = append(result, "-"+name)
			} else {
				result = append(result, "--"+name)
			}
			if value != "" {
				result = append(result, value)
			}
		}
	}
	return result
}

// compactJSON is JSON.stringify(JSON.parse(text)); the text is returned as
// it is when it is not JSON.
func compactJSON(text string) string {
	parsed, err := engineapi.ParseJSON([]byte(text))
	if err != nil {
		return text
	}
	encoded, err := engineapi.MarshalJSONNoEscape(parsed)
	if err != nil {
		return text
	}
	return string(encoded)
}
