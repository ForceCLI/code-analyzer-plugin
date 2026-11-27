public class GrammarSoslFieldFunctions {
	void search(String q) {
		List<List<SObject>> r = [FIND :q RETURNING Account(Id, toLabel(Name), convertCurrency(AnnualRevenue), Phone, FORMAT(Phone))];
		r = [FIND 'x' RETURNING Opportunity(FORMAT(MIN(CloseDate)))];
		r = [FIND 'x' RETURNING Lead(toLabel(Status))];
	}
}
