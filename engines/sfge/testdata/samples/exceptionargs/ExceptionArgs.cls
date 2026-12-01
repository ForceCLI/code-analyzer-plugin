global with sharing class ExceptionArgs {
	public class Problem extends Exception {}
	public static void handle(Exception e) {
		List<Account> rows = [SELECT Name FROM Account];
	}
	public static void handleProblem(Problem e) {
		List<Account> rows = [SELECT Phone FROM Account];
	}
	public static void handleTop(TopProblem e) {
		List<Account> rows = [SELECT Fax FROM Account];
	}
	global static void noArguments() {
		handle(new Problem());
	}
	global static void messageAsOwnType() {
		handleProblem(new Problem('x'));
	}
	global static void topLevelAsOwnType() {
		handleTop(new TopProblem('x'));
	}
	global static void topLevelAsException() {
		handle(new TopProblem('x'));
	}
	global static void standardException() {
		handle(new DmlException('x'));
	}
	global static void heldInLocal() {
		Exception e = new Problem('x');
		handle(e);
	}
	global static void loopRecordField(List<Account> accounts) {
		for (Account a : accounts) {
			Lookup.run(a.Name);
		}
	}
}
