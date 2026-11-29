package vf

import "strings"

// DataType is PMD's DataType: a data type a Visualforce page can refer to,
// named as the custom field types are.
type DataType struct {
	// Name is the name of the enum constant, the value of the XPath
	// attribute DataType.
	Name string
	// FieldTypeName is the field type of the metadata.
	FieldTypeName string
	// RequiresEscaping is true for types whose values can carry markup.
	RequiresEscaping bool
	// basicTypeNames are the Apex types that map to the type.
	basicTypeNames []string
}

// The constants of DataType that fromString and fromTypeName return (the
// deprecated constants of the same names in camel case are never
// returned), in the order of the enum.
var (
	AutoNumber           = &DataType{"AUTO_NUMBER", "AutoNumber", false, nil}
	Checkbox             = &DataType{"CHECKBOX", "Checkbox", false, []string{"Boolean"}}
	Currency             = &DataType{"CURRENCY", "Currency", false, []string{"Currency"}}
	Date                 = &DataType{"DATE", "Date", false, []string{"Date"}}
	DateTime             = &DataType{"DATE_TIME", "DateTime", false, []string{"Datetime"}}
	Email                = &DataType{"EMAIL", "Email", false, nil}
	EncryptedText        = &DataType{"ENCRYPTED_TEXT", "EncryptedText", true, nil}
	ExternalLookup       = &DataType{"EXTERNAL_LOOKUP", "ExternalLookup", true, nil}
	File                 = &DataType{"FILE", "File", false, nil}
	Hierarchy            = &DataType{"HIERARCHY", "Hierarchy", false, nil}
	HTML                 = &DataType{"HTML", "Html", false, nil}
	IndirectLookup       = &DataType{"INDIRECT_LOOKUP", "IndirectLookup", false, nil}
	Location             = &DataType{"LOCATION", "Location", false, nil}
	LongTextArea         = &DataType{"LONG_TEXT_AREA", "LongTextArea", true, nil}
	Lookup               = &DataType{"LOOKUP", "Lookup", false, []string{"Id"}}
	MasterDetail         = &DataType{"MASTER_DETAIL", "MasterDetail", false, nil}
	MetadataRelationship = &DataType{"METADATA_RELATIONSHIP", "MetadataRelationship", false, nil}
	MultiselectPicklist  = &DataType{"MULTISELECT_PICKLIST", "MultiselectPicklist", true, nil}
	Note                 = &DataType{"NOTE", "Note", true, nil}
	Number               = &DataType{"NUMBER", "Number", false, []string{"Decimal", "Double", "Integer", "Long"}}
	Percent              = &DataType{"PERCENT", "Percent", false, nil}
	Phone                = &DataType{"PHONE", "Phone", false, nil}
	Picklist             = &DataType{"PICKLIST", "Picklist", true, nil}
	Summary              = &DataType{"SUMMARY", "Summary", false, nil}
	TextType             = &DataType{"TEXT", "Text", true, []string{"String"}}
	TextArea             = &DataType{"TEXT_AREA", "TextArea", true, nil}
	Time                 = &DataType{"TIME", "Time", false, []string{"Time"}}
	URL                  = &DataType{"URL", "Url", false, nil}
	Unknown              = &DataType{"UNKNOWN", "Unknown", true, nil}
)

var dataTypes = []*DataType{AutoNumber, Checkbox, Currency, Date, DateTime, Email, EncryptedText, ExternalLookup, File, Hierarchy,
	HTML, IndirectLookup, Location, LongTextArea, Lookup, MasterDetail, MetadataRelationship, MultiselectPicklist, Note, Number,
	Percent, Phone, Picklist, Summary, TextType, TextArea, Time, URL, Unknown}

var fieldTypeNames, basicTypeNames = func() (map[string]*DataType, map[string]*DataType) {
	fields, basics := map[string]*DataType{}, map[string]*DataType{}
	for _, d := range dataTypes {
		fields[strings.ToLower(d.FieldTypeName)] = d
		for _, b := range d.basicTypeNames {
			basics[strings.ToLower(b)] = d
		}
	}
	return fields, basics
}()

// DataTypeFromString is DataType.fromString: the type of a custom field
// type name, ignoring case, or Unknown.
func DataTypeFromString(value string) *DataType {
	if d, ok := fieldTypeNames[javaLowerCase(value)]; ok {
		return d
	}
	return Unknown
}

// DataTypeFromTypeName is DataType.fromTypeName: the type of an Apex type
// name, ignoring case, or Unknown.
func DataTypeFromTypeName(value string) *DataType {
	if d, ok := basicTypeNames[javaLowerCase(value)]; ok {
		return d
	}
	return Unknown
}

// javaLowerCase is String.toLowerCase(Locale.ROOT) as far as the names
// the type resolution lowers need it; Go lowers the dotted capital I and
// the final sigma differently, which identifiers cannot contain.
func javaLowerCase(s string) string { return strings.ToLower(s) }
