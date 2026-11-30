package sfge

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The messages below follow SFGE's FlsViolationMessageUtil.

const (
	unknownName               = "Unknown"
	missingCrudFlsTemplate    = "%s validation is missing for [%s] operation on [%s]%s."
	unresolvedCrudFlsTemplate = "Salesforce Graph Engine couldn't resolve the parameter passed to [%[2]s] operation%[4]s. Confirm that this operation has the necessary %[1]s checks."
	stripReadWarningTemplate  = "For stripInaccessible checks on READ operation, Salesforce Graph Engine can't verify that only sanitized data is used after the check. Discard unsanitized data for [%[2]s]."
)

var (
	specialCharPattern = regexp.MustCompile(`[^a-zA-Z0-9._]`)
	relationalPattern  = regexp.MustCompile(`(?i)__r\b`)
)

// validationType is an SFGE FlsValidationType: the operation named in the
// message and whether SFGE checks it field by field (FLS) or on the object
// only (CRUD).
type validationType struct {
	name       string
	fieldLevel bool
}

var validationTypes = map[string]validationType{
	"query":    {"READ", true},
	"insert":   {"INSERT", true},
	"update":   {"UPDATE", true},
	"delete":   {"DELETE", false},
	"undelete": {"UNDELETE", false},
	"merge":    {"MERGE", false},
}

// dmlValidations lists the validations SFGE makes for a DML kind: an upsert
// is checked as an insert and as an update (FlsValidationRepresentation), and
// every other kind as itself.
func dmlValidations(kind string) []string {
	if kind == "upsert" {
		return []string{"insert", "update"}
	}
	return []string{kind}
}

// queryLevel is a query or subquery, with the fields it reads.
type queryLevel struct {
	object    string
	fields    []string
	allFields bool
}

// readMessages returns a message for each object a query reads without WITH
// USER_MODE or WITH SECURITY_ENFORCED and with a field other than Id, other
// than the objects SFGE requires no check to read (needsReadCheck).  WITH
// USER_MODE and WITH SECURITY_ENFORCED on a query also protect its
// subqueries.  The message names the fields the describe checks of some
// context do not cover; an object they cover in every context has none.
func readMessages(d *deduced, query string, contexts [][]describeCheck) []string {
	var levels []queryLevel
	var visit func(id string, protected bool)
	visit = func(id string, protected bool) {
		mode := d.attr(id, "accessMode")
		protected = protected || mode == "user" || mode == "security_enforced"
		if !protected {
			object, fields := recordTypeObject(d.attr(id, "fromObject"), d.attrValues(id, "selectsField"), d.attr(id, "sObjectTypeFilter"))
			levels = mergeLevel(levels, queryLevel{
				object:    object,
				fields:    fields,
				allFields: len(d.attrValues(id, "selectsAllFields")) > 0,
			})
		}
		for _, sub := range d.subqueries(id) {
			visit(sub, protected)
		}
	}
	visit(query, false)
	var messages []string
	for _, level := range levels {
		if level.object != "" && !d.needsReadCheck(level.object) {
			continue
		}
		fields := withoutAlwaysAccessible(level.fields)
		if len(fields) == 0 && !level.allFields {
			continue
		}
		if !level.allFields {
			var ok bool
			if fields, ok = uncheckedFields(contexts, "isaccessible", level.object, fields); !ok {
				continue
			}
		}
		object := level.object
		if object == "" {
			object = unknownName
		}
		messages = append(messages, fmt.Sprintf(missingCrudFlsTemplate, "FLS", "READ", object, flsFieldInformation(fields, level.allFields, object)))
	}
	return messages
}

// recordTypeObject returns the object and fields SFGE checks for a query:
// for a query of RecordType that compares SObjectType to a string, as in
// WHERE SObjectType = 'Account', SFGE checks the object the string names, with
// the other fields of the query (SoqlParserUtil.getObjectName).
func recordTypeObject(object string, fields []string, filter string) (string, []string) {
	if !strings.EqualFold(object, "RecordType") || filter == "" {
		return object, fields
	}
	var rest []string
	found := false
	for _, f := range fields {
		if strings.EqualFold(f, "SObjectType") {
			found = true
			continue
		}
		rest = append(rest, f)
	}
	if !found {
		return object, fields
	}
	return filter, rest
}

// mergeLevel adds a level to levels, merging it with a level of the same
// object, compared without regard to case.
func mergeLevel(levels []queryLevel, level queryLevel) []queryLevel {
	for i := range levels {
		if strings.EqualFold(levels[i].object, level.object) {
			levels[i].fields = sortedFoldSet(append(levels[i].fields, level.fields...))
			levels[i].allFields = levels[i].allFields || level.allFields
			return levels
		}
	}
	level.fields = sortedFoldSet(level.fields)
	return append(levels, level)
}

// writeMessage returns the message of a DML statement or Database DML call
// on records of recordType with the fields set on them, and false when the
// describe checks of every context sanitize it: for a delete, undelete or
// merge an object check of the kind, and for an insert or update field
// checks of the kind that cover the fields set (any one when the code sets
// none).  The message names the fields left unchecked.
func writeMessage(vt validationType, recordType string, fields []string, contexts [][]describeCheck) (string, bool) {
	if recordType == "" {
		return unresolvedMessage(vt), true
	}
	method := checkMethods[vt.name]
	level, fieldInfo := "CRUD", ""
	if vt.fieldLevel {
		level = "FLS"
		fields = withoutAlwaysAccessible(sortedFoldSet(fields))
		var ok bool
		if fields, ok = uncheckedFields(contexts, method, recordType, fields); !ok {
			return "", false
		}
		if len(fields) == 0 {
			fields = []string{unknownName}
		}
		fieldInfo = flsFieldInformation(fields, false, recordType)
	} else {
		if objectChecked(contexts, method, recordType) {
			return "", false
		}
		if hasUnhandledSegment(recordType) {
			fieldInfo = flsFieldInformation(nil, false, recordType)
		}
	}
	return fmt.Sprintf(missingCrudFlsTemplate, level, vt.name, recordType, fieldInfo), true
}

// checkMethods gives the describe method that checks each operation
// (FlsConstants.FlsValidationType).
var checkMethods = map[string]string{
	"READ":     "isaccessible",
	"INSERT":   "iscreateable",
	"UPDATE":   "isupdateable",
	"DELETE":   "isdeletable",
	"UNDELETE": "isundeletable",
	"MERGE":    "ismergeable",
}

// describeCheck is a describe check that holds where an operation runs:
// its method, in lowercase, and the object and field it checks (field is ""
// for an object check).
type describeCheck struct {
	method, object, field string
}

// flsCheckSet holds, for each entry point and operation, the checks that
// hold in each context the entry point runs the operation in.
type flsCheckSet map[[2]string]map[string][]describeCheck

func flsChecks(d *deduced) flsCheckSet {
	set := flsCheckSet{}
	add := func(entry, op, context string) map[string][]describeCheck {
		key := [2]string{entry, op}
		if set[key] == nil {
			set[key] = map[string][]describeCheck{}
		}
		return set[key]
	}
	for _, f := range d.results["out_fls_context"] {
		contexts := add(f[0], f[1], f[2])
		if _, ok := contexts[f[2]]; !ok {
			contexts[f[2]] = nil
		}
	}
	for _, f := range d.results["out_fls_check"] {
		contexts := add(f[0], f[1], f[2])
		contexts[f[2]] = append(contexts[f[2]], describeCheck{
			method: strings.ToLower(d.attr(f[3], "checkMethod")),
			object: d.attr(f[3], "checkObject"),
			field:  d.attr(f[3], "checkField"),
		})
	}
	return set
}

// of returns the checks of each context in which the entry point runs the
// operation.
func (s flsCheckSet) of(entry, op string) [][]describeCheck {
	var result [][]describeCheck
	contexts := s[[2]string{entry, op}]
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		result = append(result, contexts[name])
	}
	return result
}

// uncheckedFields returns the fields of an operation on object that field
// checks with the method do not cover in some context, and false when they
// are covered in every context.  As in SFGE (ValidationVerifier), a context
// with no field check of the method on the object, compared without regard
// to case, leaves every field unchecked; one with such checks leaves the
// fields none of them names, and none when the operation has no fields.
// No contexts stand for one context without checks.
func uncheckedFields(contexts [][]describeCheck, method, object string, fields []string) ([]string, bool) {
	if len(contexts) == 0 {
		contexts = [][]describeCheck{nil}
	}
	var unchecked []string
	for _, checks := range contexts {
		checked := map[string]bool{}
		matched := false
		for _, c := range checks {
			if c.method == method && c.field != "" && object != "" && strings.EqualFold(c.object, object) {
				matched = true
				checked[strings.ToLower(c.field)] = true
			}
		}
		if !matched {
			if len(fields) == 0 {
				return fields, true
			}
			unchecked = append(unchecked, fields...)
			continue
		}
		for _, f := range fields {
			if !checked[strings.ToLower(f)] {
				unchecked = append(unchecked, f)
			}
		}
	}
	unchecked = sortedFoldSet(unchecked)
	return unchecked, len(unchecked) > 0
}

// objectChecked reports whether an object check with the method on the
// object holds in every context.
func objectChecked(contexts [][]describeCheck, method, object string) bool {
	if len(contexts) == 0 {
		return false
	}
	for _, checks := range contexts {
		found := false
		for _, c := range checks {
			if c.method == method && c.field == "" && strings.EqualFold(c.object, object) {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// unresolvedMessage is the message for an operation whose object the facts
// do not give, such as Database.query with a query built at run time.
func unresolvedMessage(vt validationType) string {
	level, fieldInfo := "CRUD", ""
	if vt.fieldLevel {
		level, fieldInfo = "FLS", " with field(s) ["+unknownName+"]"
	}
	return fmt.Sprintf(unresolvedCrudFlsTemplate, level, vt.name, unknownName, fieldInfo)
}

func stripWarningMessage() string {
	return fmt.Sprintf(stripReadWarningTemplate, "FLS", "READ")
}

// flsFieldInformation builds the part of an FLS message that names the
// fields.
func flsFieldInformation(fields []string, allFields bool, object string) string {
	var complex []string
	if hasUnhandledSegment(object) {
		complex = append(complex, object)
	}
	fieldString := ""
	if allFields {
		fieldString = "ALL_FIELDS"
	}
	var plain []string
	for _, f := range fields {
		if hasUnhandledSegment(f) {
			complex = append(complex, f)
		} else {
			plain = append(plain, f)
		}
	}
	complex = sortedFoldSet(complex)
	plain = sortedFoldSet(plain)
	if len(plain) > 0 && !allFields {
		fieldString = strings.Join(plain, ",")
	}
	info := ""
	if fieldString != "" {
		info = " with field(s) [" + fieldString + "]"
	}
	if len(complex) > 0 {
		info += ". Confirm that the objects and fields involved in these segments have FLS checks: [" + strings.Join(complex, ",") + "]"
	}
	return info
}

func hasUnhandledSegment(s string) bool {
	return relationalPattern.MatchString(s) || specialCharPattern.MatchString(s)
}

// sortedFoldSet removes values that differ only in case and sorts the rest
// without regard to case, as a Java TreeSet with CASE_INSENSITIVE_ORDER does.
func sortedFoldSet(values []string) []string {
	var result []string
	for _, v := range values {
		if !containsFold(result, v) {
			result = append(result, v)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return strings.ToLower(result[i]) < strings.ToLower(result[j]) })
	return result
}

func containsFold(values []string, v string) bool {
	for _, x := range values {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// withoutAlwaysAccessible removes Id, which every user can read.
func withoutAlwaysAccessible(fields []string) []string {
	var result []string
	for _, f := range fields {
		if !strings.EqualFold(f, "Id") {
			result = append(result, f)
		}
	}
	return result
}
