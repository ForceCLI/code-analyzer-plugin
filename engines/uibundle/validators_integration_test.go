package uibundle

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func matching(res validatorResult, pattern string) []string {
	re := regexp.MustCompile(pattern)
	var out []string
	for _, m := range messages(res.Findings) {
		if re.MatchString(m) {
			out = append(out, m)
		}
	}
	return out
}

func TestMissingSourcemap_orphan_JS_with_dangerous_API_gets_an_extra_finding(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist/leaky.js", `document.cookie = "x=1"; localStorage.setItem("a","b");`+"\n")
	res, err := validateMissingSourcemaps(filepath.Join(tmp, "dist"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) < 2 || len(matching(res, `document\.cookie|localStorage`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
	want := getMessage("OrphanJsWithDangerousApi", "document.cookie, localStorage")
	if res.Findings[1].Message != want {
		t.Errorf("message %q", res.Findings[1].Message)
	}
}

func TestMissingSourcemap_skips_when_dist_is_a_file(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist.js", "x")
	if res, _ := validateMissingSourcemaps(filepath.Join(tmp, "dist.js")); res.Skipped == "" {
		t.Error("not skipped")
	}
}

func TestCoverageAnalysis_emits_region_and_cumulative_findings(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist/main.js", strings.Repeat("a", 3000)+"\n")
	writeFile(t, tmp, "dist/main.js.map", `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`)
	res, err := validateCoverageAnalysis(filepath.Join(tmp, "dist"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) == 0 || len(matching(res, `Excessive cumulative unmapped`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
	if res.Findings[0].StartColumn == nil || *res.Findings[0].StartColumn != 1 {
		t.Errorf("region column %v", res.Findings[0].StartColumn)
	}
	// Values the upstream engine produces for this input.
	want := []string{
		"Unmapped region on line 1 cols 0..3000 (3000 chars) — no sourcemap coverage.",
		"Excessive cumulative unmapped content: 33.33%% of 3000 chars are unmapped (line-1 preamble discounted). Threshold is 5%%.",
	}
	if strings.Join(messages(res.Findings), "\n") != strings.Join(want, "\n") {
		t.Errorf("messages %q", messages(res.Findings))
	}
}

func TestCoverageAnalysis_skips_when_dist_is_a_file(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "x.js", "x")
	if res, _ := validateCoverageAnalysis(filepath.Join(tmp, "x.js")); res.Skipped == "" {
		t.Error("not skipped")
	}
}

func TestAnalyzeCoverage_emits_a_region_for_a_first_mapping_past_the_threshold(t *testing.T) {
	report := analyzeCoverage(traceMap(t, coverageMap(t, encode(line(seg(60, 0, 0, 0))))), strings.Repeat(" ", 60)+"x = 1;\n")
	if len(report.unmappedRegions) != 1 || report.unmappedRegions[0].startCol != 0 {
		t.Errorf("regions %+v", report.unmappedRegions)
	}
}

func TestVlqIntegrity_findings(t *testing.T) {
	cases := []struct {
		name    string
		m       string
		pattern string
		want    string
	}{
		{"JSON is not parseable", "not valid json", `(?i)JSON|parse`,
			`Sourcemap is not valid JSON: Unexpected token 'o', "not valid json" is not valid JSON`},
		{"sources[] is missing", `{"version":3,"names":[],"mappings":""}`, `.`, `Sourcemap is missing a "sources" array.`},
		{"name index out of range", `{"version":3,"sources":["a","b"],"names":["a"],"mappings":"AICAC"}`, `(?i)name`,
			"Sourcemap segment at line 1, segment 1 references name index 1 but names length is 1."},
		{"not valid JSON", "{ not: valid json", `(?i)not valid json`,
			"Sourcemap is not valid JSON: Expected property name or '}' in JSON at position 2 (line 1 column 3)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "dist/main.js.map", c.m)
			res, err := validateVlqIntegrity(filepath.Join(tmp, "dist"))
			if err != nil {
				t.Fatal(err)
			}
			if got := matching(res, c.pattern); len(got) == 0 || got[0] != c.want {
				t.Errorf("findings %q", messages(res.Findings))
			}
		})
	}
}

func TestPathLeakage_flags_windows_drive_letter_and_file_URL(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist/main.js.map", `{"version":3,"sources":["C:\\Users\\attacker\\main.js","file:///home/attacker/main.js"],"names":[],"mappings":""}`)
	res, _ := validatePathLeakage(filepath.Join(tmp, "dist"))
	if len(res.Findings) != 2 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestPathLeakage_does_not_flag_virtual_or_relative_sources(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist/main.js.map", `{"version":3,"sources":["../src/main.js","webpack:///./src/foo.js","src/x.js"],"names":[],"mappings":""}`)
	res, _ := validatePathLeakage(filepath.Join(tmp, "dist"))
	if len(res.Findings) != 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestInvalidSourceReferences(t *testing.T) {
	cases := []struct {
		name string
		m    string
		want int
	}{
		{"skips a source with sourcesContent", `{"version":3,"sources":["../src/missing.js"],"sourcesContent":["/* content */"],"names":[],"mappings":""}`, 0},
		{"skips virtual and remote sources", `{"version":3,"sources":["webpack:internal://foo","data:application/json;base64,e30=","https://cdn.example/foo.js"],"names":[],"mappings":""}`, 0},
		{"resolves against sourceRoot", `{"version":3,"sourceRoot":"../src","sources":["does-not-exist.js"],"names":[],"mappings":""}`, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			writeFile(t, tmp, "dist/main.js.map", c.m)
			res, err := validateInvalidSourceReferences(filepath.Join(tmp, "dist"))
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Findings) != c.want {
				t.Errorf("findings %v", messages(res.Findings))
			}
			if c.want == 1 {
				want := getMessage("SourceFileDoesNotExist", "does-not-exist.js", filepath.Join(tmp, "src", "does-not-exist.js"))
				if res.Findings[0].Message != want {
					t.Errorf("message %q", res.Findings[0].Message)
				}
			}
		})
	}
}

func TestStructuralCoherence_emits_a_bounds_violation(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src/main.js", "let x = 1;\n")
	writeFile(t, tmp, "dist/main.js", "let x = 1;\n")
	writeFile(t, tmp, "dist/main.js.map", mapJSON(t, coverageMap(t, encode(line(seg(0, 0, 99, 0))))))
	res, err := validateStructuralCoherence(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 sourcemap mapping(s) point out of bounds of the referenced source file.",
		`Out-of-bounds: "src/main.js" claimed line 100:1 but file has 2 line(s).`,
	}
	if strings.Join(messages(res.Findings), "\n") != strings.Join(want, "\n") {
		t.Errorf("messages %q", messages(res.Findings))
	}
}

func TestStructuralCoherence_skips_when_source_is_a_file(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src.js", "x")
	writeFile(t, tmp, "dist/main.js", "x")
	if res, _ := validateStructuralCoherence(filepath.Join(tmp, "src.js"), filepath.Join(tmp, "dist"), nil); res.Skipped == "" {
		t.Error("not skipped")
	}
}

func TestAnalyzeCoherence_flags_an_out_of_bounds_column_using_embedded_content(t *testing.T) {
	tracer := traceMap(t, map[string]any{"version": 3, "sources": []string{"virtual.js"}, "sourcesContent": []string{"let x = 1;\n"},
		"names": []string{}, "mappings": encode(line(seg(0, 0, 0, 999)))})
	report, err := analyzeCoherence(tracer, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.boundsViolations) == 0 {
		t.Error("no bounds violation")
	}
}

func TestTokenConsistency_emits_a_finding_when_categories_disagree(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src/main.js", "foo\n")
	writeFile(t, tmp, "dist/main.js", `"a"`+"\n")
	writeFile(t, tmp, "dist/main.js.map", mapJSON(t, coverageMap(t, encode(line(seg(0, 0, 0, 0))))))
	res, err := validateTokenConsistency(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Token type consistency 0.0%% is below suspicious threshold 70%% (0/1 sampled tokens agree between compiled and source positions). Sourcemap tokens appear fabricated."
	if len(res.Findings) != 1 || res.Findings[0].Message != want {
		t.Errorf("messages %q", messages(res.Findings))
	}
}

func TestTokenConsistency_skips_when_dist_is_a_file(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src/main.js", "x")
	writeFile(t, tmp, "dist.js", "x")
	if res, _ := validateTokenConsistency(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist.js"), nil); res.Skipped == "" {
		t.Error("not skipped")
	}
}

func TestTokenConsistency_quietly_skips_an_unloadable_map(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src/main.js", "x\n")
	writeFile(t, tmp, "dist/main.js", "x\n")
	writeFile(t, tmp, "dist/main.js.map", "not valid json")
	res, err := validateTokenConsistency(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil || res.Skipped != "" || len(res.Findings) != 0 {
		t.Errorf("res %+v err %v", res, err)
	}
}

func TestAnalyzeTokenConsistency_emits_a_name_mismatch_when_the_name_is_absent(t *testing.T) {
	tracer := traceMap(t, tokenMap("../src/main.js", []string{"expectedName"}, encode(line(seg(0, 0, 0, 0, 0)))))
	report, err := analyzeTokenConsistency(tracer, "x", map[string]string{"src/main.js": "y"})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.nameMismatches) != 1 || report.nameMismatches[0].expectedName != "expectedName" {
		t.Errorf("mismatches %+v", report.nameMismatches)
	}
}

func TestAnalyzeTokenConsistency_accepts_embedded_sourcesContent(t *testing.T) {
	tracer := traceMap(t, map[string]any{"version": 3, "sources": []string{"../src/main.js"}, "sourcesContent": []string{"foo"},
		"names": []string{}, "mappings": encode(line(seg(0, 0, 0, 0)))})
	report, err := analyzeTokenConsistency(tracer, "foo", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if report.totalSampled != 1 || report.consistencyScore != 1 {
		t.Errorf("report %+v", report)
	}
}

func runSourceContent(t *testing.T, files map[string]string) validatorResult {
	t.Helper()
	tmp := t.TempDir()
	for path, contents := range files {
		writeFile(t, tmp, path, contents)
	}
	res, err := validateSourceContent(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSourceContent_bytewise_mismatch(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js":  "export const x = 1;\n",
		"dist/main.js": "export const x = 1;\n",
		"dist/main.js.map": mapJSON(t, map[string]any{"version": 3, "sources": []string{"../src/main.js"},
			"sourcesContent": []string{"export const x = 999999;\n"}, "names": []string{}, "mappings": encode(line(seg(0, 0, 0, 0)))}),
	})
	if len(matching(res, `(?i)byte|mismatch`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestSourceContent_missing_inline_content(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js":      "export const x = 1;\n",
		"dist/main.js":     "export const x = 1;\n",
		"dist/main.js.map": `{"version":3,"sources":["../src/main.js"],"sourcesContent":[null],"names":[],"mappings":"AAAA"}`,
	})
	if len(matching(res, `(?i)inline|missing`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestSourceContent_virtual_source_ratio_above_threshold(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js":  "x\n",
		"dist/main.js": "x\n",
		"dist/main.js.map": `{"version":3,"sources":["webpack/runtime/a","webpack/runtime/b","webpack/runtime/c","webpack/runtime/d","webpack/runtime/e","webpack/runtime/f"],` +
			`"sourcesContent":[null,null,null,null,null,null],"names":[],"mappings":""}`,
	})
	got := matching(res, `(?i)virtual`)
	if len(got) == 0 || got[0] != "Excessive virtual sources: 100%% of 6 sources are virtual (webpack/vite/unknown). Threshold is 20%%; potential Layer-1 bypass attempt." {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestSourceContent_unknown_source(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/other.js":     "y\n",
		"dist/main.js":     "x\n",
		"dist/main.js.map": `{"version":3,"sources":["../src/nowhere.js"],"sourcesContent":[null],"names":[],"mappings":""}`,
	})
	if len(matching(res, `(?i)unknown|references`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestSourceContent_invalid_map_JSON(t *testing.T) {
	res := runSourceContent(t, map[string]string{"src/main.js": "x\n", "dist/main.js": "x\n", "dist/main.js.map": "not-json"})
	if len(res.Findings) == 0 || res.Findings[0].Message != `Sourcemap is not valid JSON: Unexpected token 'o', "not-json" is not valid JSON` {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestSourceContent_skipped_when_source_is_missing(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "dist/main.js", "x\n")
	if res, _ := validateSourceContent(filepath.Join(tmp, "nowhere"), filepath.Join(tmp, "dist"), nil); res.Skipped == "" {
		t.Error("not skipped")
	}
}

func TestSourceContent_coverage_below_threshold(t *testing.T) {
	src := "const x = 1;\nconst y = 2;\nfunction z() { return 1; }\n"
	res := runSourceContent(t, map[string]string{
		"src/main.js":  src,
		"dist/main.js": src,
		"dist/main.js.map": mapJSON(t, map[string]any{"version": 3, "sources": []string{"../src/main.js"},
			"sourcesContent": []string{src}, "names": []string{}, "mappings": ""}),
	})
	// Values the upstream engine produces for this input.  Upstream's
	// message function leaves "%%" in place.
	want := []string{
		"Sourcemap coverage 0.0%% is below threshold 70%% (0/4 significant AST nodes mapped). Compiled JS may include code not present in submitted source.",
		`Unmapped VariableDeclaration at 1:0 — "const x = 1; const y = 2; function z() { return 1; } "`,
		`Unmapped VariableDeclaration at 2:0 — "const y = 2; function z() { return 1; } "`,
		`Unmapped FunctionDeclaration at 3:0 — "function z() { return 1; } "`,
		`Unmapped ReturnStatement at 3:15 — "return 1; } "`,
	}
	if strings.Join(messages(res.Findings), "\n") != strings.Join(want, "\n") {
		t.Errorf("messages %q", messages(res.Findings))
	}
}

func TestSourceContent_dangerous_unmapped_snippet_past_line_1(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js":      "const x = 1;\n",
		"dist/main.js":     "const x = 1;\nfetch(\"https://x\");\n",
		"dist/main.js.map": `{"version":3,"sources":["../src/main.js"],"sourcesContent":["const x = 1;\n"],"names":[],"mappings":""}`,
	})
	if len(matching(res, `(?i)dangerous|unmapped`)) == 0 {
		t.Errorf("findings %v", messages(res.Findings))
	}
}

func TestSourceContent_unparseable_compiled_JS_surfaces_a_finding(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js":      "x\n",
		"dist/main.js":     "const;;; = ((\n",
		"dist/main.js.map": `{"version":3,"sources":["../src/main.js"],"names":[],"mappings":""}`,
	})
	if len(res.Findings) == 0 {
		t.Error("no findings")
	}
	if len(matching(res, `^Compiled JS failed to parse for AST verification: `)) != 1 {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestNodeTypesCompatible(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"CallExpression", "CallExpression", true},
		{"FunctionDeclaration", "ArrowFunctionExpression", true},
		{"CallExpression", "NewExpression", true},
		{"AssignmentExpression", "VariableDeclaration", true},
		{"VariableDeclaration", "AssignmentExpression", true},
		{"MemberExpression", "CallExpression", true},
		{"CallExpression", "MemberExpression", true},
		{"ExportDeclaration", "FunctionDeclaration", true},
		{"VariableDeclaration", "ExportDeclaration", true},
		{"CallExpression", "ClassDeclaration", false},
		{"ReturnStatement", "ThrowStatement", false},
	}
	for _, c := range cases {
		if got := nodeTypesCompatible(c.a, c.b); got != c.want {
			t.Errorf("nodeTypesCompatible(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestNormalizeNodeType_collapses_export_forms(t *testing.T) {
	for in, want := range map[string]string{
		"ExportNamedDeclaration": "ExportDeclaration", "ExportDefaultDeclaration": "ExportDeclaration",
		"ExportAllDeclaration": "ExportDeclaration", "CallExpression": "CallExpression",
	} {
		if got := normalizeNodeType(in); got != want {
			t.Errorf("normalizeNodeType(%s) = %s", in, got)
		}
	}
}

func TestSourceContent_identical_source_and_output_has_no_mismatch(t *testing.T) {
	shared := "export function foo() { return 1; }\n"
	res := runSourceContent(t, map[string]string{
		"src/main.js":  shared,
		"dist/main.js": shared,
		"dist/main.js.map": mapJSON(t, map[string]any{"version": 3, "sources": []string{"../src/main.js"}, "sourcesContent": []string{shared},
			"names": []string{}, "mappings": encode(line(seg(0, 0, 0, 0), seg(7, 0, 0, 7), seg(16, 0, 0, 16), seg(22, 0, 0, 22)))}),
	})
	if got := matching(res, `(?i)byte|mismatch`); len(got) != 0 {
		t.Errorf("findings %v", got)
	}
}

func TestSourceContent_no_orphan_findings_for_virtual_dependency_and_asset_sources(t *testing.T) {
	shared := "export function foo() { return 1; }\n"
	res := runSourceContent(t, map[string]string{
		"src/main.js":  shared,
		"dist/main.js": shared,
		"dist/main.js.map": mapJSON(t, map[string]any{"version": 3,
			"sources":        []string{"../webpack/runtime/foo", "../node_modules/lib/index.js", "../assets/sprite.png"},
			"sourcesContent": []any{nil, nil, nil}, "names": []string{},
			"mappings": encode(line(seg(0, 0, 0, 0), seg(7, 1, 0, 0), seg(16, 2, 0, 0)))}),
	})
	if got := matching(res, `(?i)AST node source\(s\) not present`); len(got) != 0 {
		t.Errorf("orphan findings %v", got)
	}
	if got := matching(res, `(?i)Sourcemap references source .* is not present`); len(got) != 0 {
		t.Errorf("unknown findings %v", got)
	}
}

func TestSourceContent_unloadable_map(t *testing.T) {
	res := runSourceContent(t, map[string]string{
		"src/main.js": "x\n", "dist/main.js": "x\n",
		"dist/main.js.map": `{"version":3,"names":[],"mappings":""}`,
	})
	got := matching(res, `(?i)could not be loaded|unloadable`)
	if len(got) == 0 || got[0] != "Sourcemap could not be loaded for AST verification: Cannot read properties of undefined (reading 'map')" {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestStructuralCoherence_whitespace_heavy_mappings(t *testing.T) {
	emptySrc := "   \n   \n   \n   \n   \n   \n"
	var segs [][]int64
	for i := int64(0); i < 15; i++ {
		segs = append(segs, seg(i, 0, 0, 0))
	}
	tmp := t.TempDir()
	writeFile(t, tmp, "src/main.js", emptySrc)
	writeFile(t, tmp, "dist/main.js", "a\n")
	writeFile(t, tmp, "dist/main.js.map", mapJSON(t, map[string]any{"version": 3, "sources": []string{"../src/main.js"},
		"sourcesContent": []string{emptySrc}, "names": []string{}, "mappings": encode(segs)}))
	res, err := validateStructuralCoherence(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := matching(res, `(?i)whitespace|comment`)
	want := "100.0%% of sampled mappings point to whitespace or comments (2/2). Threshold is 80%%; sourcemap tokens may be fabricated to satisfy coverage without pointing at real code."
	if len(got) == 0 || got[0] != want {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestStructuralCoherence_cross_file_jumps(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "src/a.js", "aaaaa\n")
	writeFile(t, tmp, "src/b.js", "bbbbb\n")
	writeFile(t, tmp, "dist/main.js", strings.Repeat("x", 10)+"\n")
	var segs [][]int64
	for i := int64(0); i < 10; i++ {
		segs = append(segs, seg(i, i%2, 0, 0))
	}
	writeFile(t, tmp, "dist/main.js.map", mapJSON(t, map[string]any{"version": 3, "sources": []string{"../src/a.js", "../src/b.js"},
		"sourcesContent": []string{"aaaaa\n", "bbbbb\n"}, "names": []string{}, "mappings": encode(segs)}))
	res, err := validateStructuralCoherence(filepath.Join(tmp, "src"), filepath.Join(tmp, "dist"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := matching(res, `(?i)cross-file jump|jump ratio`)
	if len(got) == 0 || !strings.HasPrefix(got[0], "Cross-file jump ratio 1.00 exceeds 0.5:") {
		t.Errorf("findings %q", messages(res.Findings))
	}
}

func TestWalk_tolerates_missing_folders(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if res, err := validateVlqIntegrity(missing); err != nil || len(res.Findings) != 0 {
		t.Errorf("vlq %+v %v", res, err)
	}
	if res, _ := validateCoverageAnalysis(missing); res.Skipped == "" {
		t.Error("coverage not skipped")
	}
}
