package jest

func init() { register("padding-around-all", paddingAroundAll) }

// paddingAroundAll ports padding-around-all, which combines the
// configurations of the other padding-around rules, in upstream's order.
var paddingAroundAll = createPaddingRule(
	paddingAfterAllConfigs,
	paddingAfterEachConfigs,
	paddingBeforeAllConfigs,
	paddingBeforeEachConfigs,
	paddingDescribeConfigs,
	paddingExpectConfigs,
	paddingTestConfigs,
)
