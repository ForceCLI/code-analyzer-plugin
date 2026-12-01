package jest

func init() { register("padding-around-test-blocks", paddingAroundTestBlocks) }

// paddingAroundTestBlocks ports padding-around-test-blocks, which requires blank lines around
// `test` and `it` blocks.
var paddingAroundTestBlocks = createPaddingRule(paddingTestConfigs)
