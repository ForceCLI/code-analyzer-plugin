package sfge

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

//go:embed rules.mg
var rulesProgram string

// infoQueries are the queries whose facts describe the entities of the
// results: their locations, attributes and classes.
var infoQueries = []string{"out_location(X, File, Line, Column)", "out_attr(X, Name, Value)", "out_class(X, Class)"}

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
	for _, f := range d.results["out_class"] {
		if err := factArgs(f, 2); err != nil {
			return nil, err
		}
		d.classes[f[0]] = definingType(f[1])
	}
	return d, nil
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
