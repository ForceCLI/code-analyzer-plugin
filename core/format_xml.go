package core

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// xmlNode is an element as xmlbuilder builds it: either text or child
// elements.
type xmlNode struct {
	name     string
	text     *string
	children []*xmlNode
}

func (n *xmlNode) node(name string) *xmlNode {
	child := &xmlNode{name: name}
	n.children = append(n.children, child)
	return child
}

func (n *xmlNode) setText(text string) {
	n.text = &text
}

// xmlInvalidChars matches the characters XML 1.0 does not allow.
var xmlInvalidChars = regexp.MustCompile("[\x00-\x08\x0B\x0C\x0E-\x1F￾￿]")

// xmlTextEscape escapes text as xmlbuilder 15 does and fails, as xmlbuilder
// throws, on characters XML 1.0 does not allow.
func xmlTextEscape(text string) (string, error) {
	escaped := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;").Replace(text)
	if xmlInvalidChars.MatchString(escaped) {
		return "", fmt.Errorf("Invalid character in string: %s at index undefined", escaped)
	}
	return escaped, nil
}

// write writes the element as xmlbuilder's pretty printer does with two
// space indentation and allowEmpty: an element whose only content is text
// stays on one line, and an empty element is written as <name></name>.
func (n *xmlNode) write(b *strings.Builder, level int) error {
	indent := strings.Repeat("  ", level)
	b.WriteString(indent)
	b.WriteString("<" + n.name + ">")
	if n.text != nil {
		escaped, err := xmlTextEscape(*n.text)
		if err != nil {
			return err
		}
		b.WriteString(escaped)
		b.WriteString("</" + n.name + ">")
		return nil
	}
	if len(n.children) == 0 {
		b.WriteString("</" + n.name + ">")
		return nil
	}
	for _, child := range n.children {
		b.WriteString("\n")
		if err := child.write(b, level+1); err != nil {
			return err
		}
	}
	b.WriteString("\n" + indent + "</" + n.name + ">")
	return nil
}

func formatResultsXML(results *RunResults) (string, error) {
	output := toJSONResultsOutput(results, identity)
	root := &xmlNode{name: "results"}
	root.node("runDir").setText(results.RunDirectory())
	counts := root.node("violationCounts")
	countsObject := getObject(output, "violationCounts")
	for _, key := range []string{"total", "sev1", "sev2", "sev3", "sev4", "sev5"} {
		value, _ := countsObject.Get(key)
		counts.node(key).setText(engineapi.JSString(value))
	}

	versions := root.node("versions")
	versions.node(codeAnalyzerCoreName).setText(results.CoreVersion())
	for _, engineName := range results.EngineNames() {
		engineResults, _ := results.EngineRunResults(engineName)
		versions.node(engineName).setText(engineResults.EngineVersion())
	}

	violationsNode := root.node("violations")
	violations, _ := output.Get("violations")
	violationArray := violations.(jsonArray)
	for i := range violationArray.length {
		violation := violationArray.element(i).(*engineapi.ConfigObject)
		violationNode := violationsNode.node("violation")
		violationNode.node("rule").setText(getString(violation, "rule"))
		violationNode.node("engine").setText(getString(violation, "engine"))
		severity, _ := violation.Get("severity")
		violationNode.node("severity").setText(engineapi.JSString(severity))
		tagsNode := violationNode.node("tags")
		tags, _ := violation.Get("tags")
		for _, tag := range tags.([]any) {
			tagsNode.node("tag").setText(tag.(string))
		}
		primaryLocationIndex, _ := violation.Get("primaryLocationIndex")
		violationNode.node("primaryLocationIndex").setText(engineapi.JSString(primaryLocationIndex))

		locationsNode := violationNode.node("locations")
		locations, _ := violation.Get("locations")
		for _, location := range locations.([]any) {
			addXMLCodeLocation(locationsNode.node("location"), location.(*engineapi.ConfigObject), true)
		}

		violationNode.node("message").setText(getString(violation, "message"))

		resourcesNode := violationNode.node("resources")
		resources, _ := violation.Get("resources")
		for _, resource := range resources.([]any) {
			resourcesNode.node("resource").setText(resource.(string))
		}

		if fixes, ok := violation.Get("fixes"); ok && len(fixes.([]any)) > 0 {
			fixesNode := violationNode.node("fixes")
			for _, element := range fixes.([]any) {
				fix := element.(*engineapi.ConfigObject)
				fixNode := fixesNode.node("fix")
				addXMLCodeLocation(fixNode.node("location"), getObject(fix, "location"), false)
				fixNode.node("fixedCode").setText(getString(fix, "fixedCode"))
			}
		}

		if suggestions, ok := violation.Get("suggestions"); ok && len(suggestions.([]any)) > 0 {
			suggestionsNode := violationNode.node("suggestions")
			for _, element := range suggestions.([]any) {
				suggestion := element.(*engineapi.ConfigObject)
				suggestionNode := suggestionsNode.node("suggestion")
				addXMLCodeLocation(suggestionNode.node("location"), getObject(suggestion, "location"), false)
				suggestionNode.node("message").setText(getString(suggestion, "message"))
			}
		}
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if err := root.write(&b, 0); err != nil {
		return "", err
	}
	return b.String(), nil
}

// addXMLCodeLocation adds the defined fields of a location.  The comment is
// included only for the locations of violations, as upstream does.
func addXMLCodeLocation(locationNode *xmlNode, location *engineapi.ConfigObject, includeComment bool) {
	if file, ok := location.Get("file"); ok {
		locationNode.node("file").setText(file.(string))
	}
	for _, key := range []string{"startLine", "startColumn", "endLine", "endColumn"} {
		if value, ok := location.Get(key); ok {
			locationNode.node(key).setText(engineapi.JSString(value))
		}
	}
	if includeComment {
		if comment, ok := location.Get("comment"); ok {
			locationNode.node("comment").setText(comment.(string))
		}
	}
}

func getObject(object *engineapi.ConfigObject, key string) *engineapi.ConfigObject {
	value, _ := object.Get(key)
	result, _ := value.(*engineapi.ConfigObject)
	return result
}

func getString(object *engineapi.ConfigObject, key string) string {
	value, _ := object.Get(key)
	result, _ := value.(string)
	return result
}
