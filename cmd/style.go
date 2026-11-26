package cmd

import (
	"os"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// environment is what the color, terminal and table decisions read: the
// environment variables and whether stdout and stderr are terminals.
type environment struct {
	vars        map[string]string
	stdoutIsTTY bool
	stderrIsTTY bool
	// stdoutColumns and stderrColumns are the terminal widths; 0 when the
	// stream is not a terminal.
	stdoutColumns int
	stderrColumns int
	windows       bool
}

func (e environment) lookup(name string) (string, bool) {
	value, ok := e.vars[name]
	return value, ok
}

func (e environment) get(name string) string {
	return e.vars[name]
}

func (e environment) has(name string) bool {
	_, ok := e.vars[name]
	return ok
}

func (e environment) names() []string {
	names := make([]string, 0, len(e.vars))
	for name := range e.vars {
		names = append(names, name)
	}
	return names
}

func processEnvironment() environment {
	env := environment{vars: map[string]string{}, windows: os.PathSeparator == '\\'}
	for _, entry := range os.Environ() {
		if name, value, ok := strings.Cut(entry, "="); ok {
			env.vars[name] = value
		}
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		env.stdoutIsTTY = true
		env.stdoutColumns, _, _ = term.GetSize(int(os.Stdout.Fd()))
	}
	if term.IsTerminal(int(os.Stderr.Fd())) {
		env.stderrIsTTY = true
		env.stderrColumns, _, _ = term.GetSize(int(os.Stderr.Fd()))
	}
	return env
}

// ansisLevel is the color level the default instance of ansis 4 detects:
// 0 for no color, 1 for 16 colors, 2 for 256 colors and 3 for true color.
func ansisLevel(env environment) int {
	level := 0
	switch env.get("COLORTERM") {
	case "24bit", "truecolor":
		level = 3
	case "ansi256":
		level = 2
	case "ansi":
		level = 1
	}
	if level == 0 {
		switch {
		case env.get("CI") != "":
			level = 1
			for _, name := range env.names() {
				if strings.HasPrefix(name, "GITHUB") {
					level = 3
				}
			}
		case (env.get("PM2_HOME") != "" || strings.Contains(env.get("NEXT_RUNTIME"), "edge") || env.stdoutIsTTY) && env.get("TERM") != "dumb":
			switch {
			case env.windows:
				level = 3
			case strings.Contains(env.get("TERM"), "-256"):
				level = 2
			default:
				level = 1
			}
		}
	}
	fallback := level
	if fallback == 0 {
		fallback = 1
	}
	if force, ok := env.lookup("FORCE_COLOR"); ok {
		switch force {
		case "false", "0":
			return 0
		case "1":
			return 1
		case "2":
			return 2
		case "3":
			return 3
		}
		return fallback
	}
	if env.get("NO_COLOR") != "" {
		return 0
	}
	return level
}

// supportsColorLevel is the level the supports-color module (used by chalk
// and by oclif) detects for a stream.
func supportsColorLevel(env environment, streamIsTTY bool) int {
	forced := -1
	if force, ok := env.lookup("FORCE_COLOR"); ok {
		switch {
		case force == "true" || force == "":
			forced = 1
		case force == "false":
			forced = 0
		default:
			if n, err := strconv.Atoi(force); err == nil {
				forced = min(n, 3)
			}
		}
	}
	if forced == 0 {
		return 0
	}
	if env.has("TF_BUILD") && env.has("AGENT_NAME") {
		return 1
	}
	if !streamIsTTY && forced == -1 {
		return 0
	}
	minimum := max(forced, 0)
	termName := env.get("TERM")
	if termName == "dumb" {
		return minimum
	}
	if env.windows {
		return 1
	}
	if env.has("CI") {
		for _, name := range []string{"GITHUB_ACTIONS", "GITEA_ACTIONS", "CIRCLECI"} {
			if env.has(name) {
				return 3
			}
		}
		for _, name := range []string{"TRAVIS", "APPVEYOR", "GITLAB_CI", "BUILDKITE", "DRONE"} {
			if env.has(name) {
				return 1
			}
		}
		if env.get("CI_NAME") == "codeship" {
			return 1
		}
		return minimum
	}
	if env.has("TEAMCITY_VERSION") {
		if teamCityVersion.MatchString(env.get("TEAMCITY_VERSION")) {
			return 1
		}
		return 0
	}
	if env.get("COLORTERM") == "truecolor" {
		return 3
	}
	switch termName {
	case "xterm-kitty", "xterm-ghostty", "wezterm":
		return 3
	}
	if env.has("TERM_PROGRAM") {
		version, _ := strconv.Atoi(strings.Split(env.get("TERM_PROGRAM_VERSION"), ".")[0])
		switch env.get("TERM_PROGRAM") {
		case "iTerm.app":
			if version >= 3 {
				return 3
			}
			return 2
		case "Apple_Terminal":
			return 2
		}
	}
	if term256.MatchString(termName) {
		return 2
	}
	if termBasic.MatchString(termName) {
		return 1
	}
	if env.has("COLORTERM") {
		return 1
	}
	return minimum
}

var (
	teamCityVersion = regexp.MustCompile(`^(9\.(0*[1-9]\d*)\.|\d{2,}\.)`)
	term256         = regexp.MustCompile(`(?i)-256(color)?$`)
	termBasic       = regexp.MustCompile(`(?i)^screen|^xterm|^vt100|^vt220|^rxvt|color|ansi|cygwin|linux`)
)

// style is an ansis style: the codes that open and close it, and the style
// it was chained from.
type style struct {
	open, close string
	parent      *style
	enabled     bool
}

// chain returns a style that applies s and then next, as ansis.bold.red does.
func (s *style) chain(next *style) *style {
	return &style{open: next.open, close: next.close, parent: s, enabled: s.enabled}
}

func (s *style) fullOpen() string {
	if s.parent == nil {
		return s.open
	}
	return s.parent.fullOpen() + s.open
}

func (s *style) fullClose() string {
	if s.parent == nil {
		return s.close
	}
	return s.close + s.parent.fullClose()
}

// apply styles text as ansis does: an empty string stays empty, a close
// code of the style inside the text is replaced with its open code, and
// the style is closed before and reopened after each line break.
func (s *style) apply(text string) string {
	if !s.enabled || text == "" {
		return text
	}
	if strings.Contains(text, "\x1b") {
		for f := s; f != nil; f = f.parent {
			text = strings.ReplaceAll(text, f.close, f.open)
		}
	}
	open, close := s.fullOpen(), s.fullClose()
	if strings.Contains(text, "\n") {
		text = lineBreak.ReplaceAllString(text, close+"$1"+open)
	}
	return open + text + close
}

var lineBreak = regexp.MustCompile(`(\r?\n)`)

// palette holds the styles of one ansis instance.
type palette struct {
	bold, dim, red, yellow, blue, cyan, magenta, green *style
}

func newPalette(enabled bool) palette {
	code := func(open, close int) *style {
		return &style{open: "\x1b[" + strconv.Itoa(open) + "m", close: "\x1b[" + strconv.Itoa(close) + "m", enabled: enabled}
	}
	return palette{
		bold:    code(1, 22),
		dim:     code(2, 22),
		red:     code(31, 39),
		green:   code(32, 39),
		yellow:  code(33, 39),
		blue:    code(34, 39),
		magenta: code(35, 39),
		cyan:    code(36, 39),
	}
}

// colors holds the styling decisions of one run: the styles of the ansis
// instance the plugin and sf-plugins-core use, oclif's colorize, and the
// chalk instance of ink, which styles table headers.
type colors struct {
	ansis palette
	// oclif is the palette of oclif's colorize, which colors only when
	// both stdout and stderr support color.
	oclif palette
	// tableHeader styles the header of tables: bold blue from chalk.
	tableHeader *style
}

func detectColors(env environment) colors {
	ansisOn := ansisLevel(env) > 0
	oclifOn := ansisOn && supportsColorLevel(env, env.stdoutIsTTY) > 0 && supportsColorLevel(env, env.stderrIsTTY) > 0
	chalkOn := supportsColorLevel(env, env.stdoutIsTTY) > 0
	chalk := newPalette(chalkOn)
	return colors{
		ansis:       newPalette(ansisOn),
		oclif:       newPalette(oclifOn),
		tableHeader: chalk.bold.chain(chalk.blue),
	}
}

// ansiPattern is the pattern of ansi-regex, used by ansis.strip.
var ansiPattern = regexp.MustCompile(`[\x1b\x9b][\[\]()#;?]*(?:\d{1,4}(?:;\d{0,4})*)?[\dA-ORZcf-nqry=><]`)

func stripANSIStyles(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}
