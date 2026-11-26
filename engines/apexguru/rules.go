package apexguru

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

// Tag is carried by every ApexGuru rule.  ApexGuru rules are opt-in: core
// leaves them out of the default ("Recommended"), "all" and severity-based
// rule selections, and runs them only when they are selected by the engine
// name "apexguru", by this tag, or by rule name.
const Tag = "apex-guru"

// FallbackRuleName is the rule that violations of rules missing from
// Rules are reported under.
const FallbackRuleName = "apexguru-other"

var ruleTable = []struct {
	name        string
	severity    engineapi.SeverityLevel
	description string
	url         string
}{
	// Performance rules with high severity.
	{"SoqlInALoop", engineapi.SeverityHigh, "SOQL query inside a loop causes performance issues and can hit governor limits", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_in_loop.htm&type=5"},
	{"DmlInALoop", engineapi.SeverityHigh, "DML statement inside a loop causes performance issues and can hit governor limits", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_dml_in_loop.htm&type=5"},
	{"ExpensiveMethods", engineapi.SeverityHigh, "Method accounts for a large share of observed Apex CPU time and is a hotspot for performance work", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_expensive_methods.htm&type=5"},
	{"SchemaGetGlobalDescribeNotEfficient", engineapi.SeverityHigh, "Using Schema.getGlobalDescribe() causes unnecessary overhead and decreases performance", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_schema_getglobaldescribe_not_efficient.htm&type=5"},
	{"SoqlWithoutPlatformCache", engineapi.SeverityHigh, "Frequently executed SOQL query whose results could be served from Platform Cache to reduce database load", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_without_platform_cache.htm&type=5"},

	// Performance rules with moderate severity.
	{"SoqlInALoopOneHop", engineapi.SeverityModerate, "SOQL query reached one method-hop away inside a loop causes performance issues and can hit governor limits", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_in_loop_one_hop.htm&type=5"},
	{"Soql Aggregation", engineapi.SeverityModerate, "Manual aggregation in Apex instead of using SOQL aggregate functions causes performance issues", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_aggregating_in_apex.htm&type=5"},
	{"SoqlWithApexFilter", engineapi.SeverityModerate, "Filtering records in Apex instead of using SOQL WHERE clause causes performance issues", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_with_apex_filter.htm&type=5"},
	{"CopyingListOrSetElementsUsingAForLoop", engineapi.SeverityModerate, "Copying list or set elements using a for loop is inefficient - use addAll() instead", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_copying_elements_with_for_loop.htm&type=5"},
	{"Redundant Soql", engineapi.SeverityModerate, "Multiple identical SOQL queries cause unnecessary database round trips", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_redundant_soql.htm&type=5"},
	{"SObjectMapInAForLoop", engineapi.SeverityModerate, "Building Map<Id, SObject> using .put() in a for loop is inefficient - use map constructor or putAll()", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_sobject_map_in_for_loop.htm&type=5"},

	// Performance rules with low severity.
	{"SoqlWithoutAWhereClauseOrLimitStatement", engineapi.SeverityLow, "SOQL query without WHERE clause or LIMIT statement can cause performance issues and heap size exceptions", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_without_where_clause_or_limit_statement.htm&type=5"},
	{"SoqlWithWildcardFilter", engineapi.SeverityLow, "SOQL query using LIKE with leading wildcard is inefficient and cannot use indexes", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_with_wildcard_filter.htm&type=5"},
	{"SoqlWithNegativeExpressions", engineapi.SeverityLow, "SOQL queries using negative expressions (NOT IN, !=) don't use indexes and cause full table scans", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_with_negative_expressions.htm&type=5"},
	{"LimitsGetHeapsizeMethods", engineapi.SeverityLow, "Frequent Limits.getHeapSize() calls add runtime overhead", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_limits_getheapsize_methods.htm&type=5"},
	{"ExpensiveStringComparison", engineapi.SeverityLow, "Inefficient string comparison wastes CPU time", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_expensive_string_comparison.htm&type=5"},
	{"ExpensiveDebugStatements", engineapi.SeverityLow, "Expensive System.debug() statements add runtime overhead", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_expensive_debug_statements.htm&type=5"},
	{"UsingTheTestMethodKeyword", engineapi.SeverityLow, "The testMethod keyword is deprecated - use @isTest annotation instead", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_test_case_antipattern_using_testmethod.htm&type=5"},
	{"SortingInApex", engineapi.SeverityLow, "Sorting records in Apex wastes CPU time and can exceed governor limits - use ORDER BY in SOQL", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_sorting_in_apex.htm&type=5"},
	{"BusyLoopDelay", engineapi.SeverityLow, "Using empty loops to delay execution wastes CPU time - use System.enqueueJob with delay parameter", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_busy_loop_delay.htm&type=5"},
	{"SoqlWithUnusedFields", engineapi.SeverityLow, "SOQL query selecting unused fields increases resource consumption unnecessarily", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_antipattern_soql_with_unused_fields.htm&type=5"},
	{"WritingFillerStatements", engineapi.SeverityLow, "Filler statements written to inflate code coverage instead of testing real behavior", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru_test_case_antipattern_filler_statements.htm&type=5"},

	// The rule that violations of undeclared rules are reported under.
	{FallbackRuleName, engineapi.SeverityModerate, "Other ApexGuru rules - covers new rules added by Salesforce that are not yet explicitly declared", "https://help.salesforce.com/s/articleView?id=xcloud.apexguru.htm"},
}

// Rules returns the descriptions of the known ApexGuru rules followed by
// the fallback rule.  The ApexGuru service can report rules that are not
// in this list; their violations are reported under FallbackRuleName.
func Rules() []engineapi.RuleDescription {
	rules := make([]engineapi.RuleDescription, len(ruleTable))
	for i, r := range ruleTable {
		rules[i] = engineapi.RuleDescription{
			Name:          r.name,
			SeverityLevel: r.severity,
			Tags:          []string{Tag},
			Description:   r.description,
			ResourceURLs:  []string{r.url},
		}
	}
	return rules
}

// IsKnownRule reports whether ruleName is one of Rules.
func IsKnownRule(ruleName string) bool {
	for _, r := range ruleTable {
		if r.name == ruleName {
			return true
		}
	}
	return false
}
