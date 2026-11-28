package rules

// NcssTypeCountRule (category design, deprecated): a class whose count of
// AbstractNcssCountRule reaches "minimum".
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.NcssTypeCountRule",
		Properties: []PropertyDescriptor{minimumProperty("500")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"UserClass"},
				minimum: p.Int("minimum"),
				metric:  ncssCountMetric,
			}, nil
		},
	})
}
