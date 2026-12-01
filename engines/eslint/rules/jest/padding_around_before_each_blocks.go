package jest

func init() { register("padding-around-before-each-blocks", paddingAroundBeforeEachBlocks) }

// paddingAroundBeforeEachBlocks ports padding-around-before-each-blocks, which requires blank lines around
// `beforeEach` blocks.
var paddingAroundBeforeEachBlocks = createPaddingRule(paddingBeforeEachConfigs)
