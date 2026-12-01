package jest

func init() { register("padding-around-describe-blocks", paddingAroundDescribeBlocks) }

// paddingAroundDescribeBlocks ports padding-around-describe-blocks, which requires blank lines around
// `describe` blocks.
var paddingAroundDescribeBlocks = createPaddingRule(paddingDescribeConfigs)
