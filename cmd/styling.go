package cmd

import (
	"regexp"
	"strings"
)

// theme holds the styles of the current run.  Run sets it from the
// environment; tests set it directly.
var theme = detectColors(environment{vars: map[string]string{}})

// styledProperty is a value of a property list: a single string or a list
// of strings shown one per line.
type styledProperty struct {
	value  string
	values []string
	isList bool
}

func textProperty(value string) styledProperty {
	return styledProperty{value: value}
}

func listProperty(values []string) styledProperty {
	return styledProperty{values: values, isList: true}
}

// propertyList is an ordered set of properties, like the plain objects the
// upstream styling functions take.
type propertyList struct {
	keys   []string
	values map[string]styledProperty
}

func newPropertyList() *propertyList {
	return &propertyList{values: map[string]styledProperty{}}
}

func (p *propertyList) set(key string, value styledProperty) {
	if _, ok := p.values[key]; !ok {
		p.keys = append(p.keys, key)
	}
	p.values[key] = value
}

func toStyledHeaderAndBody(header string, body *propertyList, keys []string) string {
	return toStyledHeader(header) + "\n" + indent(toStyledPropertyList(body, keys), 4)
}

func toStyledHeader(header string) string {
	return theme.ansis.dim.apply("===") + " " + theme.ansis.bold.apply(header)
}

func makeGrey(text string) string {
	return theme.ansis.dim.apply(text)
}

// toStyledPropertyList formats the selected keys of body, all keys when
// selectedKeys is nil.  A key that body lacks is shown with an empty value.
func toStyledPropertyList(body *propertyList, selectedKeys []string) string {
	if body == nil || (selectedKeys != nil && len(selectedKeys) == 0) {
		return ""
	}
	keys := selectedKeys
	if keys == nil {
		keys = body.keys
	}
	longest := 0
	for _, key := range keys {
		longest = max(longest, utf16Length(key))
	}
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		value := body.values[key]
		keyPortion := theme.ansis.blue.apply(key) + ":"
		if value.isList {
			parts := make([]string, len(value.values))
			for i, v := range value.values {
				parts[i] = indent(v, 4)
			}
			lines = append(lines, keyPortion+"\n"+strings.Join(parts, "\n"))
			continue
		}
		gap := strings.Repeat(" ", longest-utf16Length(key)+1)
		// Only the first line break is followed by the alignment, as
		// String.prototype.replace with a string pattern does.
		valuePortion := strings.Replace(value.value, "\n", "\n"+strings.Repeat(" ", longest+2), 1)
		lines = append(lines, keyPortion+gap+valuePortion)
	}
	return strings.Join(lines, "\n")
}

var nonEmptyLineStart = regexp.MustCompile(`(?m)^.+`)

// indent adds spaces before every non-empty line.
func indent(text string, length int) string {
	prefix := strings.Repeat(" ", length)
	return nonEmptyLineStart.ReplaceAllStringFunc(text, func(line string) string {
		return prefix + line
	})
}

// utf16Length is the length of a string in JavaScript.
func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}
