// Salesforce rejects SET OPTIONS after ALL ROWS ("unexpected token: 'SET'");
// apex-parser 5.3.0 reads ALL ROWS before SET OPTIONS.
public class AllRowsBeforeSetOptions {
	void m(Object opts) {
		List<Account> a = [SELECT Id FROM Account ALL ROWS SET OPTIONS :opts];
	}
}
