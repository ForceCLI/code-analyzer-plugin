package sfge

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed rules.mg
var rulesProgram string

// infoQueries are the queries whose facts describe the entities of the
// results: their locations, attributes and classes, and the custom settings
// of the workspace.
var infoQueries = []string{"out_location(X, File, Line, Column)", "out_attr(X, Name, Value)", "out_class(X, Class)", "out_custom_setting(Name)"}

//go:embed system_read_only_objects.txt
var systemReadOnlyObjectList string

// systemReadOnlyObjects holds, in lowercase, the standard objects that SFGE
// requires no FLS check to read.
var systemReadOnlyObjects = func() map[string]bool {
	objects := map[string]bool{}
	for _, line := range strings.Split(systemReadOnlyObjectList, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			objects[strings.ToLower(line)] = true
		}
	}
	return objects
}()

// builtinPredicates are the predicates the program reads that aer deduce
// provides without listing them, and the facts the engine appends itself.
var builtinPredicates = map[string]bool{"isa": true, "sf_target_file": true}

var (
	manglePattern   = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|#[^\n]*`)
	headPattern     = regexp.MustCompile(`(?m)^([a-z_][A-Za-z0-9_]*)\(`)
	premisePattern  = regexp.MustCompile(`(?:^|[^A-Za-z0-9_:])([a-zA-Z_][A-Za-z0-9_]*)\(`)
	predicateLister = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)/[0-9]+`)
)

// requiredPredicates returns, sorted, the predicates the rules read from
// aer deduce: those the program uses that none of its rules defines.
func requiredPredicates() []string {
	text := manglePattern.ReplaceAllString(rulesProgram, "")
	defined := map[string]bool{}
	for _, m := range headPattern.FindAllStringSubmatch(text, -1) {
		defined[m[1]] = true
	}
	seen := map[string]bool{}
	var required []string
	for _, m := range premisePattern.FindAllStringSubmatch(text, -1) {
		name := m[1]
		if defined[name] || builtinPredicates[name] || seen[name] {
			continue
		}
		seen[name] = true
		required = append(required, name)
	}
	sort.Strings(required)
	return required
}

// missingPredicates returns the predicates the rules read that are not in
// the output of aer deduce --predicates, which lists one predicate per line
// as name/arity.
func missingPredicates(listing string) []string {
	given := map[string]bool{}
	for _, m := range predicateLister.FindAllStringSubmatch(listing, -1) {
		given[m[1]] = true
	}
	var missing []string
	for _, name := range requiredPredicates() {
		if !given[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// program returns the rules followed by a fact for each targeted file.
func program(targetFiles []string) string {
	var b strings.Builder
	b.WriteString(rulesProgram)
	b.WriteString("\n# Targeted files.\n")
	for _, f := range targetFiles {
		fmt.Fprintf(&b, "sf_target_file(%s).\n", mangleString(f))
	}
	return b.String()
}

// canonicalPath returns the absolute path with symbolic links resolved, the
// form aer deduce gives in sourceFile facts.
func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// mangleString writes s as a Mangle string constant.
func mangleString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

type sourceLocation struct {
	file   string
	line   int
	column int
}

// deduced holds the facts aer deduce printed for the program's queries.
type deduced struct {
	results   map[string][][]string
	locations map[string][]sourceLocation
	attrs     map[string]map[string][]string
	classes   map[string]string
	// customSettings holds the lowercase names of the custom settings.
	customSettings map[string]bool
	// files maps the canonical path of each workspace file to the path the
	// workspace gives it.
	files map[string]string
}

func newDeduced(results []queryResult, files map[string]string) (*deduced, error) {
	d := &deduced{
		results:   map[string][][]string{},
		locations: map[string][]sourceLocation{},
		attrs:     map[string]map[string][]string{},
		classes:   map[string]string{},
		files:     files,

		customSettings: map[string]bool{},
	}
	for _, r := range results {
		name, arity := r.query, 0
		if i := strings.IndexByte(name, '('); i >= 0 {
			arity = strings.Count(name[i:], ",") + 1
			name = name[:i]
		}
		for _, f := range r.facts {
			if arity > 0 {
				if err := factArgs(f, arity); err != nil {
					return nil, err
				}
			}
		}
		d.results[name] = append(d.results[name], r.facts...)
	}
	for _, f := range d.results["out_location"] {
		if err := factArgs(f, 4); err != nil {
			return nil, err
		}
		line, err1 := strconv.Atoi(f[2])
		column, err2 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("line and column of %s are not numbers: %q, %q", f[0], f[2], f[3])
		}
		d.locations[f[0]] = append(d.locations[f[0]], sourceLocation{file: d.workspacePath(f[1]), line: line, column: column})
	}
	for _, f := range d.results["out_attr"] {
		if err := factArgs(f, 3); err != nil {
			return nil, err
		}
		if d.attrs[f[0]] == nil {
			d.attrs[f[0]] = map[string][]string{}
		}
		d.attrs[f[0]][f[1]] = append(d.attrs[f[0]][f[1]], f[2])
	}
	for _, f := range d.results["out_custom_setting"] {
		if err := factArgs(f, 1); err != nil {
			return nil, err
		}
		d.customSettings[strings.ToLower(f[0])] = true
	}
	for _, f := range d.results["out_class"] {
		if err := factArgs(f, 2); err != nil {
			return nil, err
		}
		d.classes[f[0]] = definingType(f[1])
	}
	return d, nil
}

// isCustomSetting reports whether an object is a custom setting, which
// SFGE requires no CRUD or FLS check for.
func (d *deduced) isCustomSetting(object string) bool {
	return d.customSettings[strings.ToLower(object)]
}

// needsReadCheck reports whether SFGE requires an FLS check to read an
// object: not for a custom setting, a custom metadata type, or a standard
// object it treats as system read-only.
func (d *deduced) needsReadCheck(object string) bool {
	lower := strings.ToLower(object)
	return !d.isCustomSetting(object) && !strings.HasSuffix(lower, "__mdt") && !systemReadOnlyObjects[lower]
}

func (d *deduced) workspacePath(file string) string {
	if original, ok := d.files[file]; ok {
		return original
	}
	return file
}

// location returns the location of an entity.  An overloaded method has a
// location for each declaration; the first in the file is used.
func (d *deduced) location(id string) (sourceLocation, bool) {
	locs := d.locations[id]
	if len(locs) == 0 {
		return sourceLocation{}, false
	}
	sort.Slice(locs, func(i, j int) bool {
		if locs[i].line != locs[j].line {
			return locs[i].line < locs[j].line
		}
		return locs[i].column < locs[j].column
	})
	return locs[0], true
}

func (d *deduced) attr(id, name string) string {
	if values := d.attrs[id][name]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func (d *deduced) attrValues(id, name string) []string {
	return d.attrs[id][name]
}

// subqueries returns the subqueries of a query.
func (d *deduced) subqueries(id string) []string {
	var subs []string
	for entity, attrs := range d.attrs {
		for _, parent := range attrs["subqueryOf"] {
			if parent == id {
				subs = append(subs, entity)
			}
		}
	}
	sort.Strings(subs)
	return subs
}

// definingType returns the type name of a component id, such as
// "Outer.Inner" for "ApexClass:Outer.Inner".
func definingType(id string) string {
	if i := strings.IndexByte(id, ':'); i >= 0 {
		return id[i+1:]
	}
	return id
}

func factArgs(fact []string, n int) error {
	if len(fact) != n {
		return fmt.Errorf("expected %d values in %q", n, strings.Join(fact, ", "))
	}
	return nil
}
