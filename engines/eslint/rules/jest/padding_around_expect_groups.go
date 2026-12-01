package jest

func init() { register("padding-around-expect-groups", paddingAroundExpectGroups) }

// paddingAroundExpectGroups ports padding-around-expect-groups, which requires blank lines around
// groups of `expect` statements.
var paddingAroundExpectGroups = createPaddingRule(paddingExpectConfigs)
