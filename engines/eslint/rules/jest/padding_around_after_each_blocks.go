package jest

func init() { register("padding-around-after-each-blocks", paddingAroundAfterEachBlocks) }

// paddingAroundAfterEachBlocks ports padding-around-after-each-blocks, which requires blank lines around
// `afterEach` blocks.
var paddingAroundAfterEachBlocks = createPaddingRule(paddingAfterEachConfigs)
