package jest

import (
	"errors"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-large-snapshots", noLargeSnapshots) }

// noLargeSnapshotsMatchesName ports the test of a snapshot's name against
// an entry of allowedSnapshots: a string equals it, a regular expression
// matches it, and for other values upstream calls name.test, which throws.
func noLargeSnapshotsMatchesName(entry any, snapshotName string) bool {
	var re *jsvalue.RegExp
	switch e := entry.(type) {
	case string:
		return e == snapshotName
	case jsvalue.RegExp:
		re = &e
	case *jsvalue.RegExp:
		re = e
	case nil:
		panic(linter.TypeError("Cannot read properties of null (reading 'test')"))
	default:
		panic(linter.TypeError("name.test is not a function"))
	}
	options := regexp2.RegexOptions(regexp2.ECMAScript)
	if strings.Contains(re.Flags, "i") {
		options |= regexp2.IgnoreCase
	}
	if strings.Contains(re.Flags, "m") {
		options |= regexp2.Multiline
	}
	if strings.Contains(re.Flags, "s") {
		options |= regexp2.Singleline
	}
	compiled, err := regexp2.Compile(re.Pattern, options)
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + re.Pattern + "/" + re.Flags))
	}
	matched, _ := compiled.MatchString(snapshotName)
	return matched
}

// noLargeSnapshotsReport ports reportOnViolation.
func noLargeSnapshotsReport(ctx *linter.RuleContext, node ast.Node, lineLimit float64, allowedSnapshots map[string]any) {
	loc := node.GetLoc()
	lineCount := float64(loc.End.Line - loc.Start.Line)
	for key := range allowedSnapshots {
		if !strings.HasPrefix(key, "/") {
			panic(errors.New("All paths for allowedSnapshots must be absolute. You can use JS config and `path.resolve`"))
		}
	}
	isAllowed := false
	if statement, ok := node.(*ast.ExpressionStatement); ok {
		var left ast.Node
		switch e := statement.Expression.(type) {
		case *ast.AssignmentExpression:
			left = e.Left
		case *ast.BinaryExpression:
			left = e.Left
		case *ast.LogicalExpression:
			left = e.Left
		}
		if member, ok := left.(*ast.MemberExpression); ok && isSupportedAccessor(member.Property, nil) {
			if allowed, ok := allowedSnapshots[ctx.Filename].([]any); ok {
				snapshotName := getAccessorValue(member.Property)
				for _, entry := range allowed {
					if noLargeSnapshotsMatchesName(entry, snapshotName) {
						isAllowed = true
						break
					}
				}
			}
		}
	}
	if !isAllowed && lineCount > lineLimit {
		messageID := "tooLongSnapshots"
		if lineLimit == 0 {
			messageID = "noSnapshot"
		}
		ctx.Report(linter.ReportDescriptor{
			MessageID: messageID,
			Data:      map[string]any{"lineLimit": lineLimit, "lineCount": lineCount},
			Node:      node,
		})
	}
}

// noLargeSnapshots ports no-large-snapshots.
func noLargeSnapshots(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowedSnapshots, _ := options["allowedSnapshots"].(map[string]any)
	number := func(key string) (float64, bool) {
		v, ok := options[key].(float64)
		return v, ok
	}
	if strings.HasSuffix(ctx.Filename, ".snap") {
		lineLimit, ok := number("maxSize")
		if !ok {
			lineLimit = 50
		}
		return linter.Listeners{
			"ExpressionStatement": func(n ast.Node) {
				noLargeSnapshotsReport(ctx, n, lineLimit, allowedSnapshots)
			},
		}
	}
	p := newParser(ctx)
	lineLimit, ok := number("inlineMaxSize")
	if !ok {
		lineLimit, ok = number("maxSize")
	}
	if !ok {
		lineLimit = 50
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			name := getAccessorValue(call.matcher)
			if (name == "toMatchInlineSnapshot" || name == "toThrowErrorMatchingInlineSnapshot") && len(call.args) > 0 {
				noLargeSnapshotsReport(ctx, call.args[0], lineLimit, allowedSnapshots)
			}
		},
	}
}
