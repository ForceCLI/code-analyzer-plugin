global with sharing class AcrossCalls {
	global static void unchecked(String name) {
		find(name);
	}
	global static void checked(String name) {
		if (name != null) {
			find(name);
		}
	}
	global static void literal() {
		String name = 'x';
		List<Account> a = [SELECT Id FROM Account WHERE Name = :name];
	}
	global static void fromDeclaredMethod() {
		String name = compute();
		List<Account> a = [SELECT Id FROM Account WHERE Name = :name];
	}
	static void find(String n) {
		List<Account> a = [SELECT Id FROM Account WHERE Name = :n];
	}
	static String compute() {
		return 'y';
	}
}
