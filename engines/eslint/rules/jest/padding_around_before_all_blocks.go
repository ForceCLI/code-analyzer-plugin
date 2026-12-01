package jest

func init() { register("padding-around-before-all-blocks", paddingAroundBeforeAllBlocks) }

// paddingAroundBeforeAllBlocks ports padding-around-before-all-blocks, which requires blank lines around
// `beforeAll` blocks.
var paddingAroundBeforeAllBlocks = createPaddingRule(paddingBeforeAllConfigs)
