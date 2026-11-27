global with sharing class ArgKinds {
	global void sobjectFieldOfParameter(Account a) {
		ArgSink.byId(a.Id);
	}
	global void keySetOfLocalMap() {
		Map<Id, Account> m = new Map<Id, Account>([SELECT Id FROM Account]);
		ArgSink.bySet(m.keySet());
	}
	global void chainOfSystemMethods() {
		ArgSink.byString(ApexPages.currentPage()
			.getParameters()
			.get('x'));
	}
	global void resultOfDatabaseQuery(String q) {
		ArgSink.byList(Database.query(q));
	}
	global void methodOfLoopVariable(List<Holder> holders) {
		for (Holder h : holders) {
			ArgSink.byString(h.label());
		}
	}
	global void catchVariable() {
		try {
			Integer i = 1;
		} catch (Exception e) {
			ArgSink.byException(e);
		}
	}
	global void localOfStaticMethodResult(String n) {
		Id i = ArgSink.lookup(n);
		ArgSink.byId(i);
	}
	global void classLiteral() {
		ArgSink.byType(ArgKinds.class);
	}
	public class Holder {
		public String name;
		public String label() {
			return name;
		}
	}
}
