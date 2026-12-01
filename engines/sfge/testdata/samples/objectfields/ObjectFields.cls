global with sharing class ObjectFields {
	public class View {
		public Boolean ok;
	}
	static Boolean check(Boolean b) {
		Boolean result = true;
		if (b) {
			result = false;
		}
		return result;
	}
	static Boolean alwaysTrue() {
		return true;
	}
	global static void fromMethodWithTwoResults(Boolean b) {
		View v = new View();
		v.ok = check(b);
		if (!v.ok) {
			return;
		}
		List<Account> rows = [SELECT Name FROM Account];
	}
	global static void fromMethodTrue() {
		View v = new View();
		v.ok = alwaysTrue();
		if (!v.ok) {
			return;
		}
		List<Account> rows = [SELECT Phone FROM Account];
	}
	global static void fromLiteral() {
		View v = new View();
		v.ok = true;
		if (!v.ok) {
			return;
		}
		List<Account> rows = [SELECT Fax FROM Account];
	}
	global static void fromLocal(Boolean b) {
		View v = new View();
		Boolean c = check(b);
		v.ok = c;
		if (!v.ok) {
			return;
		}
		List<Account> rows = [SELECT Website FROM Account];
	}
}
