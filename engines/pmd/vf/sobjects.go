package vf

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

// sobjectsData lists the data types of the standard fields of
// Salesforce's objects, as ObjectFieldTypes finds them in the classes of
// sobject-types 68.0.0 that code-analyzer 5.17.0 puts on PMD's class path:
// written by internal/sobjects/SObjectFields.java, one line per object
// with its lower case name, a tab and comma separated pairs of a lower
// case field name and a DataType name. Fields whose type is Unknown are
// left out.
//
//go:embed sobjects.txt.gz
var sobjectsData []byte

var (
	sobjectsOnce sync.Once
	sobjects     map[string]map[string]*DataType
)

var dataTypesByName = func() map[string]*DataType {
	m := map[string]*DataType{}
	for _, d := range dataTypes {
		m[d.Name] = d
	}
	return m
}()

func loadSObjects() {
	sobjects = map[string]map[string]*DataType{}
	r, err := gzip.NewReader(bytes.NewReader(sobjectsData))
	if err != nil {
		panic(err)
	}
	s := bufio.NewScanner(r)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		object, fields, _ := strings.Cut(s.Text(), "\t")
		m := map[string]*DataType{}
		for _, f := range strings.Split(fields, ",") {
			name, typ, _ := strings.Cut(f, ":")
			m[name] = dataTypesByName[typ]
		}
		sobjects[object] = m
	}
	if err := s.Err(); err != nil {
		panic(err)
	}
}

// standardFieldType is the type ObjectFieldTypes gives a field of a field
// file without a type: the type of the field of that name, ignoring case,
// in Salesforce's definition of the object, or Unknown.
func standardFieldType(objectName, fieldName string) *DataType {
	sobjectsOnce.Do(loadSObjects)
	if t, ok := sobjects[javaLowerCase(objectName)][javaLowerCase(fieldName)]; ok {
		return t
	}
	return Unknown
}
