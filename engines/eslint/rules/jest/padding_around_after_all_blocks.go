package jest

func init() { register("padding-around-after-all-blocks", paddingAroundAfterAllBlocks) }

// paddingAroundAfterAllBlocks ports padding-around-after-all-blocks, which requires blank lines around
// `afterAll` blocks.
var paddingAroundAfterAllBlocks = createPaddingRule(paddingAfterAllConfigs)
