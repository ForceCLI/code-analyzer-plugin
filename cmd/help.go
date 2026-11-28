package cmd

import (
	"sort"
	"strings"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/cmd/internal/termtext"
)

// helpFormatter renders help the way oclif 4's CommandHelp does with sf's
// SfCommandHelp sections, without colors.
type helpFormatter struct {
	command  *command
	maxWidth int
	bin      string
}

func (h *helpFormatter) render(text string) string {
	text = strings.ReplaceAll(text, "<%= config.bin %>", h.bin)
	return strings.ReplaceAll(text, "<%= command.id %>", h.command.id)
}

func (h *helpFormatter) wrap(body string, spacing int) string {
	return termtext.WrapANSI(h.render(body), h.maxWidth-spacing, termtext.WrapOptions{Hard: true, Trim: true, WordWrap: true})
}

func indentBy(body string, spacing int) string {
	return termtext.IndentString(body, spacing, " ", false)
}

func (h *helpFormatter) section(header, body string) string {
	return header + "\n" + indentBy(body, 2)
}

// commandHelp returns the help of a command: the full help, or with short
// set (for -h) only the usage and flags.
func commandHelp(c *command, flags []*flagDef, maxWidth int, short bool) string {
	h := &helpFormatter{command: c, maxWidth: maxWidth, bin: sfplugin.BinName()}
	var visible []*flagDef
	visible = append(visible, flags...)
	sorted := append([]*flagDef{}, visible...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if (a.char == 0) != (b.char == 0) {
			return a.char != 0
		}
		if a.char != b.char {
			return a.char < b.char
		}
		return a.name < b.name
	})
	var sections []string
	sections = append(sections, h.section("USAGE", h.usage(requiredFirst(orderForUsage(flags)))))
	var mainFlags []*flagDef
	groups := map[string][]*flagDef{}
	var groupNames []string
	for _, flag := range sorted {
		if flag.helpGroup == "" {
			mainFlags = append(mainFlags, flag)
			continue
		}
		if _, ok := groups[flag.helpGroup]; !ok {
			groupNames = append(groupNames, flag.helpGroup)
		}
		groups[flag.helpGroup] = append(groups[flag.helpGroup], flag)
	}
	var flagSections []string
	if len(mainFlags) > 0 {
		flagSections = append(flagSections, h.section("FLAGS", h.renderList(h.flagRows(mainFlags), 2)))
	}
	for _, name := range groupNames {
		flagSections = append(flagSections, h.section(strings.ToUpper(name)+" FLAGS", h.renderList(h.flagRows(groups[name]), 2)))
	}
	sections = append(sections, strings.Join(flagSections, "\n\n"))
	if !short {
		summary := getMessage(c.bundle, "command.summary")
		description := getMessage(c.bundle, "command.description")
		sections = append(sections, h.section("DESCRIPTION", h.wrap(summary+"\n\n"+description, 2)))
		sections = append(sections, h.section("EXAMPLES", h.examples(getMessages(c.bundle, "command.examples"))))
		if descriptions := h.flagDescriptions(sorted); descriptions != "" {
			sections = append(sections, h.section("FLAG DESCRIPTIONS", descriptions))
		}
	}
	summary := h.render(strings.Split(getMessage(c.bundle, "command.summary"), "\n")[0])
	return summary + "\n\n" + h.render(strings.Join(sections, "\n\n")) + "\n"
}

// orderForUsage puts the global flags first, as oclif lists a command's
// base flags before its own.
func orderForUsage(flags []*flagDef) []*flagDef {
	var ordered []*flagDef
	for _, flag := range flags {
		if flag.helpGroup != "" {
			ordered = append(ordered, flag)
		}
	}
	for _, flag := range flags {
		if flag.helpGroup == "" {
			ordered = append(ordered, flag)
		}
	}
	return ordered
}

// requiredFirst moves the required flags to the front, as oclif's DocOpts
// does for the usage line.
func requiredFirst(flags []*flagDef) []*flagDef {
	var ordered []*flagDef
	for _, flag := range flags {
		if flag.required {
			ordered = append(ordered, flag)
		}
	}
	for _, flag := range flags {
		if !flag.required {
			ordered = append(ordered, flag)
		}
	}
	return ordered
}

func formatUsageType(flag *flagDef, showOptions bool) string {
	if flag.kind != optionFlag {
		return ""
	}
	value := "<value>"
	if flag.options != nil {
		if showOptions {
			value = strings.Join(flag.options, "|")
		} else {
			value = "<option>"
		}
	}
	if flag.multiple {
		value += "..."
	}
	return value
}

func (h *helpFormatter) usage(flags []*flagDef) string {
	elements := []string{"<%= command.id %>"}
	for _, flag := range flags {
		name := "--" + flag.name
		if flag.char != 0 {
			name = "-" + string(flag.char)
		}
		if flag.kind == optionFlag {
			name += " " + formatUsageType(flag, true)
		}
		if flag.required {
			elements = append(elements, name)
		} else {
			elements = append(elements, "["+name+"]")
		}
	}
	description := strings.TrimSpace(strings.Replace(strings.Join(elements, " "), "<%= command.id %>", "", 1))
	line := strings.TrimSpace("$ " + h.bin + " <%= command.id %> " + description)
	allowed := h.maxWidth - 2
	if len(line) > allowed {
		split := strings.LastIndex(line[:max(0, allowed)], " ")
		if split < 0 {
			split = 0
		}
		return line[:split] + "\n" + indentBy(h.wrap(line[split:], 4), 2)
	}
	return h.wrap(line, 2)
}

func (h *helpFormatter) flagLabel(flag *flagDef, showOptions bool) string {
	var label string
	if flag.char != 0 {
		label = "-" + string(flag.char) + ", --" + flag.name
	} else {
		label = "    --" + flag.name
	}
	if flag.kind == optionFlag {
		label += "=" + formatUsageType(flag, showOptions)
	}
	return label
}

func (h *helpFormatter) flagRows(flags []*flagDef) [][2]string {
	noChar := true
	for _, flag := range flags {
		if flag.char != 0 {
			noChar = false
		}
	}
	rows := make([][2]string, len(flags))
	for i, flag := range flags {
		left := h.flagLabel(flag, false)
		if noChar {
			left = strings.Replace(left, "    ", "", 1)
		}
		right := flag.summary
		if right == "" {
			right = flag.description
		}
		if flag.kind == optionFlag && flag.defaultValue != nil {
			right = "[default: " + strings.Join(flag.defaultValue, ",") + "] " + right
		}
		if flag.required {
			right = "(required) " + right
		}
		if flag.kind == optionFlag && flag.options != nil {
			right += "\n<options: " + strings.Join(flag.options, "|") + ">"
		}
		rows[i] = [2]string{h.render(left), h.render(strings.TrimSpace(right))}
	}
	return rows
}

// renderList lays out flag labels and their summaries in two columns, as
// oclif's renderList does; when a summary wraps to more than five lines
// every entry is written on its own lines instead.
func (h *helpFormatter) renderList(input [][2]string, indentation int) string {
	if len(input) == 0 {
		return ""
	}
	multiline := func() string {
		output := ""
		for _, row := range input {
			left, right := row[0], row[1]
			if left == "" && right == "" {
				continue
			}
			if left != "" {
				output += h.wrap(strings.TrimSpace(left), indentation)
			}
			if right != "" {
				output += "\n" + indentBy(h.wrap(strings.TrimSpace(right), indentation+2), 4)
			}
			output += "\n\n"
		}
		return strings.TrimSpace(output)
	}
	maxLength := 0
	for _, row := range input {
		maxLength = max(maxLength, termtext.StringWidth(row[0]))
	}
	output := ""
	current := ""
	for _, row := range input {
		left, right := row[0], row[1]
		if current != "" {
			output += "\n" + current
		}
		current = left
		if right == "" {
			current = strings.TrimSpace(current)
			continue
		}
		wrapped := strings.Split(h.wrap(strings.TrimSpace(right), indentation+maxLength+2), "\n")
		for i := range wrapped {
			wrapped[i] = strings.TrimSpace(wrapped[i])
		}
		current += strings.Repeat(" ", maxLength-termtext.StringWidth(current)+2) + wrapped[0]
		lines := wrapped[1:]
		if len(lines) == 0 {
			continue
		}
		if len(lines) > 4 {
			return multiline()
		}
		current += "\n" + indentBy(strings.Join(lines, "\n"), maxLength+2)
	}
	if current != "" {
		output += "\n" + current
	}
	return strings.TrimSpace(output)
}

func (h *helpFormatter) formatIfCommand(example string) string {
	example = h.render(example)
	if strings.HasPrefix(example, h.bin) {
		return "$ " + example
	}
	if strings.HasPrefix(example, "$ "+h.bin) {
		return example
	}
	return example
}

func (h *helpFormatter) isCommand(example string) bool {
	return strings.HasPrefix(h.formatIfCommand(example), "$ "+h.bin)
}

func (h *helpFormatter) examples(examples []string) string {
	bodies := make([]string, len(examples))
	for i, example := range examples {
		var lines []string
		for _, line := range strings.Split(example, "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		allCommands := len(lines) >= 2
		for _, line := range lines[1:] {
			if !h.isCommand(line) {
				allCommands = false
			}
		}
		if !allCommands || h.isCommand(lines[0]) {
			formatted := make([]string, len(lines))
			for j, line := range lines {
				formatted[j] = h.formatIfCommand(line)
			}
			bodies[i] = strings.Join(formatted, "\n")
			continue
		}
		commandBodies := make([]string, len(lines)-1)
		for j, commandLine := range lines[1:] {
			wrapped := indentBy(h.wrap(h.formatIfCommand(commandLine), 8), 2)
			commandBodies[j] = strings.Join(strings.Split(wrapped, "\n"), " \\\n  ")
		}
		bodies[i] = h.wrap(lines[0], 4) + "\n\n" + strings.Join(commandBodies, "\n")
	}
	return strings.Join(bodies, "\n\n")
}

func (h *helpFormatter) flagDescriptions(flags []*flagDef) string {
	var bodies []string
	for _, flag := range flags {
		if flag.summary == "" || flag.description == "" {
			continue
		}
		label := h.flagLabel(flag, true)
		if flag.char == 0 {
			label = strings.Replace(label, "    ", "", 1)
		}
		if len(label)+len(flag.summary)+2 < h.maxWidth {
			label += "  " + flag.summary
		} else {
			label += "\n\n" + indentBy(h.wrap(flag.summary, 4), 2)
		}
		bodies = append(bodies, label+"\n\n"+indentBy(h.wrap(flag.description, 4), 2))
	}
	return strings.Join(bodies, "\n\n")
}
