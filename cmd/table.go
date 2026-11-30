package cmd

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/cmd/internal/termtext"
)

// tableSkeleton holds the border characters of one kind of table row.
type tableSkeleton struct {
	cross, left, line, right string
}

// tableBorders are the skeletons of @oclif/table 0.5.8 for the border
// styles the plugin can produce: headers-only-with-underline, which the
// plugin always asks for, and none, which SF_NO_TABLE_STYLE selects.
type tableBorders struct {
	data, footer, header, heading, separator tableSkeleton
	headerFooter                             *tableSkeleton
}

var (
	bordersHeadersOnlyWithUnderline = tableBorders{
		data:         tableSkeleton{" ", " ", " ", " "},
		heading:      tableSkeleton{" ", " ", " ", " "},
		headerFooter: &tableSkeleton{"─", " ", "─", " "},
	}
	bordersNone = tableBorders{
		data:    tableSkeleton{" ", " ", " ", " "},
		footer:  tableSkeleton{" ", " ", " ", " "},
		header:  tableSkeleton{" ", " ", " ", " "},
		heading: tableSkeleton{" ", " ", " ", " "},
	}
)

type tableColumnLayout struct {
	key     string
	heading string
	width   int
}

const tablePadding = 1

// renderTable renders a table the way sf's table function renders it for
// the plugin: @oclif/table with SF_TABLE_BORDER_STYLE set to
// headers-only-with-underline, no maximum width and wrapped overflow.  The
// result ends with a blank line.
func renderTable(options TableOptions, env environment) string {
	var b strings.Builder
	writeTable(func(text string) { b.WriteString(text) }, options, env)
	return b.String()
}

// tableChunkSize is the number of bytes of a plain table that writeTable
// passes to write at a time.
const tableChunkSize = 64 << 10

// writeTable writes the text of renderTable with write. A plain table is
// written in parts as its rows are rendered, and the cells of its rows are
// computed once to find the column widths and again to write them, so
// that neither the text nor the cells of all rows are held at once.
func writeTable(write func(string), options TableOptions, env environment) {
	// sf-plugins-core reads SF_NO_TABLE_STYLE with the toBoolean of
	// @salesforce/kit, which accepts "true" in any case and "1".
	noStyle := strings.EqualFold(env.get("SF_NO_TABLE_STYLE"), "true") || env.get("SF_NO_TABLE_STYLE") == "1"
	rowCount := options.rowCount()
	cells := func(i int) map[string]string {
		row := options.row(i)
		cells := map[string]string{}
		for _, key := range row.Keys() {
			value, _ := row.Get(key)
			if value == nil {
				continue
			}
			text := jsString(value)
			if noStyle {
				text = termtext.StripANSI(text)
			}
			cells[key] = text
		}
		return cells
	}
	columns := make([]tableColumnLayout, len(options.Columns))
	for i, column := range options.Columns {
		columns[i] = tableColumnLayout{key: column.Key, heading: column.Name, width: termtext.StringWidth(column.Name)}
	}
	for i := range rowCount {
		row := cells(i)
		for c := range columns {
			if value, ok := row[columns[c].key]; ok {
				columns[c].width = max(columns[c].width, widestLine(termtext.StripANSI(strings.ReplaceAll(value, "​", " "))))
			}
		}
	}
	for c := range columns {
		columns[c].width += 2 * tablePadding
	}
	if rowCount >= tableLimit(env) || shouldUsePlainTable(env) {
		writePlainTable(write, columns, rowCount, cells)
		return
	}
	rows := make([]map[string]string, rowCount)
	for i := range rows {
		rows[i] = cells(i)
	}
	borders := bordersHeadersOnlyWithUnderline
	headerStyle := theme.tableHeader
	if noStyle {
		borders = bordersNone
		headerStyle = &style{}
	}
	var lines []string
	add := func(rowLines []string) {
		for _, line := range rowLines {
			lines = append(lines, trimTrailingSpaces(line))
		}
	}
	add(skeletonRow(columns, borders.header))
	headings := map[string]string{}
	for _, column := range columns {
		headings[column.key] = column.heading
	}
	add(textRow(columns, headings, borders.heading, headerStyle))
	if borders.headerFooter != nil {
		add(skeletonRow(columns, *borders.headerFooter))
	}
	for _, row := range rows {
		add(skeletonRow(columns, borders.separator))
		add(textRow(columns, row, borders.data, nil))
	}
	add(skeletonRow(columns, borders.footer))
	write(strings.Join(lines, "\n") + "\n\n")
}

// skeletonRow renders a row of border characters.  A row of empty
// characters takes no lines, as an empty text takes no height in ink.
func skeletonRow(columns []tableColumnLayout, skeleton tableSkeleton) []string {
	cells := make([]string, len(columns))
	empty := skeleton.left == "" && skeleton.right == "" && skeleton.cross == ""
	for i, column := range columns {
		cells[i] = strings.Repeat(skeleton.line, column.width)
		if cells[i] != "" {
			empty = false
		}
	}
	if empty {
		return nil
	}
	return []string{skeleton.left + strings.Join(cells, skeleton.cross) + skeleton.right}
}

// textRow renders a row of cells, each line padded to its column's width;
// a cell with fewer lines than the row is filled with spaces.  Each line
// of a cell has its styles closed at its end, as ink writes each line of a
// text separately.
func textRow(columns []tableColumnLayout, values map[string]string, skeleton tableSkeleton, cellStyle *style) []string {
	cells := make([][]string, len(columns))
	height := 1
	for i, column := range columns {
		value, ok := values[column.key]
		var text string
		if !ok {
			text = strings.Repeat(skeleton.line, column.width)
		} else {
			marginLeft, marginRight, formatted := formatTextWithMargins(value, column.width, tablePadding)
			text = strings.Repeat(skeleton.line, marginLeft) + formatted + strings.Repeat(skeleton.line, marginRight)
		}
		if cellStyle != nil {
			text = cellStyle.apply(text)
		}
		cells[i] = strings.Split(text, "\n")
		for j, line := range cells[i] {
			if strings.Contains(line, "\x1b") {
				line = balanceLineStyles(line)
			}
			cells[i][j] = line + strings.Repeat(" ", max(0, column.width-termtext.StringWidth(termtext.StripANSI(line))))
		}
		height = max(height, len(cells[i]))
	}
	lines := make([]string, height)
	for lineIndex := 0; lineIndex < height; lineIndex++ {
		var b strings.Builder
		b.WriteString(skeleton.left)
		for i, column := range columns {
			if i > 0 {
				b.WriteString(skeleton.cross)
			}
			if lineIndex < len(cells[i]) {
				b.WriteString(cells[i][lineIndex])
			} else {
				b.WriteString(strings.Repeat(" ", column.width))
			}
		}
		b.WriteString(skeleton.right)
		lines[lineIndex] = b.String()
	}
	return lines
}

// sgrCode matches an SGR escape sequence, such as "\x1b[1m".
var sgrCode = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// sgrCloseCode returns the code that closes the style an SGR code opens,
// or "" when the code is itself a close code or a reset.
func sgrCloseCode(params string) string {
	first, _, _ := strings.Cut(params, ";")
	n, err := strconv.Atoi(first)
	if err != nil {
		return ""
	}
	switch {
	case n == 1 || n == 2:
		return "22"
	case n >= 3 && n <= 9:
		return strconv.Itoa(20 + n)
	case n >= 30 && n <= 38, n >= 90 && n <= 97:
		return "39"
	case n >= 40 && n <= 48, n >= 100 && n <= 107:
		return "49"
	}
	return ""
}

// balanceLineStyles makes the styles of one line independent of the
// lines around it, as ink does when it writes each line of a text: a close
// code with no open style on the line is dropped, and styles still open at
// the end of the line are closed there, the last opened first.
func balanceLineStyles(line string) string {
	type openStyle struct{ open, close string }
	var open []openStyle
	var b strings.Builder
	last := 0
	for _, m := range sgrCode.FindAllStringSubmatchIndex(line, -1) {
		b.WriteString(line[last:m[0]])
		last = m[1]
		code := line[m[0]:m[1]]
		params := line[m[2]:m[3]]
		if params == "" || params == "0" {
			if len(open) > 0 {
				b.WriteString(code)
				open = nil
			}
			continue
		}
		if closeCode := sgrCloseCode(params); closeCode != "" {
			b.WriteString(code)
			open = append(open, openStyle{open: params, close: closeCode})
			continue
		}
		kept := open[:0]
		closed := false
		for _, style := range open {
			if style.close == params {
				closed = true
				continue
			}
			kept = append(kept, style)
		}
		open = kept
		if closed {
			b.WriteString(code)
		}
	}
	b.WriteString(line[last:])
	written := map[string]bool{}
	for i := len(open) - 1; i >= 0; i-- {
		if !written[open[i].close] {
			b.WriteString("\x1b[" + open[i].close + "m")
			written[open[i].close] = true
		}
	}
	return b.String()
}

// formatTextWithMargins is the function of @oclif/table that fits a value
// into a left-aligned cell: it returns the left and right margins and the
// text, wrapped with wrap-ansi when it is too wide or has line breaks.
func formatTextWithMargins(value string, width, padding int) (int, int, string) {
	margins := func(spaces int) (int, int) {
		if spaces <= 0 {
			return 0, 0
		}
		return max(0, padding), max(0, spaces-padding)
	}
	text := strings.ReplaceAll(value, "​", " ")
	spaceForText := width - padding*2
	textWidth := termtext.StringWidth(termtext.StripANSI(text))
	if textWidth <= spaceForText && !strings.Contains(text, "\n") {
		left, right := margins(width - textWidth)
		return left, right, text
	}
	wrapped := termtext.WrapANSI(text, spaceForText, termtext.WrapOptions{Hard: true, Trim: true, WordWrap: true})
	wrapped = strings.TrimPrefix(wrapped, "\n")
	marginLeft, marginRight := margins(width - widestLine(termtext.StripANSI(wrapped)))
	lines := strings.Split(wrapped, "\n")
	for i, line := range lines {
		_, lineRight := margins(width - termtext.StringWidth(termtext.StripANSI(line)))
		fill := strings.Repeat(" ", max(0, lineRight-marginRight))
		if i == 0 {
			lines[i] = line + fill
		} else {
			lines[i] = strings.Repeat(" ", marginLeft) + line + fill
		}
	}
	return marginLeft, marginRight, strings.Join(lines, "\n")
}

// writePlainTable is @oclif/table's renderPlainTable, used in CI and for
// large tables: no borders, a line of dashes under the headings, and lines
// that keep their trailing spaces. The cells of row i are cells(i); the
// text is passed to write in parts of about tableChunkSize bytes.
func writePlainTable(write func(string), columns []tableColumnLayout, rowCount int, cells func(i int) map[string]string) {
	var out strings.Builder
	flush := func() {
		if out.Len() > 0 {
			write(out.String())
			out.Reset()
		}
	}
	cellLines := func(column tableColumnLayout, value string) []string {
		marginLeft, marginRight, text := formatTextWithMargins(value, column.width, tablePadding)
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			lines[i] = strings.Repeat(" ", marginLeft) + strings.TrimLeft(line, jsWhitespace) + strings.Repeat(" ", marginRight)
		}
		return lines
	}
	writeRow := func(columnTexts [][]string) {
		height := 0
		for _, texts := range columnTexts {
			height = max(height, len(texts))
		}
		for lineIndex := 0; lineIndex < height; lineIndex++ {
			for i, texts := range columnTexts {
				if lineIndex < len(texts) {
					out.WriteString(texts[lineIndex])
				} else {
					out.WriteString(strings.Repeat(" ", columns[i].width))
				}
			}
			out.WriteString("\n")
		}
		if out.Len() >= tableChunkSize {
			flush()
		}
	}
	headings := make([][]string, len(columns))
	total := 0
	for i, column := range columns {
		headings[i] = cellLines(column, column.heading)
		total += column.width
	}
	writeRow(headings)
	out.WriteString(strings.Repeat("-", total) + "\n")
	for r := range rowCount {
		row := cells(r)
		texts := make([][]string, len(columns))
		for i, column := range columns {
			if value, ok := row[column.key]; ok {
				texts[i] = cellLines(column, value)
			} else {
				texts[i] = []string{strings.Repeat(" ", column.width)}
			}
		}
		writeRow(texts)
	}
	out.WriteString("\n")
	flush()
}

// jsWhitespace is the whitespace String.prototype.trim removes, for the
// characters that occur in table cells.
const jsWhitespace = " \t\n\v\f\r\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// trimTrailingSpaces removes the spaces at the end of a line, as ink does
// for each line it renders.
func trimTrailingSpaces(line string) string {
	return strings.TrimRight(line, jsWhitespace)
}

func widestLine(text string) int {
	widest := 0
	for _, line := range strings.Split(text, "\n") {
		widest = max(widest, termtext.StringWidth(line))
	}
	return widest
}

// tableLimit is the number of rows from which @oclif/table renders a plain
// table: OCLIF_TABLE_LIMIT, else SF_TABLE_LIMIT, else 10000.
func tableLimit(env environment) int {
	value, ok := env.lookup("OCLIF_TABLE_LIMIT")
	if !ok {
		value, ok = env.lookup("SF_TABLE_LIMIT")
	}
	if !ok {
		return 10000
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 10000
	}
	return n
}

// shouldUsePlainTable is @oclif/table's check for a CI environment.
func shouldUsePlainTable(env environment) bool {
	truthy := func(name string) bool {
		value, ok := env.lookup(name)
		return !ok || (value != "0" && value != "false")
	}
	if skip, ok := env.lookup("OCLIF_TABLE_SKIP_CI_CHECK"); ok && skip != "" && truthy("OCLIF_TABLE_SKIP_CI_CHECK") {
		return false
	}
	if !truthy("CI") {
		return false
	}
	if env.has("CI") || env.has("CONTINUOUS_INTEGRATION") {
		return true
	}
	for _, name := range env.names() {
		if strings.HasPrefix(name, "CI_") {
			return true
		}
	}
	return false
}
