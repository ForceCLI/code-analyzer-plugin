global with sharing class NullValues {
	global static void fieldOfParam(Account acc) {
		String n = acc.Name;
		List<Account> a = [SELECT Id FROM Account WHERE Name = :n];
	}
	global static void bindFieldOfParam(Account acc) {
		List<Account> a = [SELECT Id FROM Account WHERE Name = :acc.Name];
	}
	global static void fromQuery() {
		Account x = [
			SELECT
				Id,
				Name
			FROM
				Account
			LIMIT 1
		];
		String n = x.Name;
		List<Account> a = [SELECT Id FROM Account WHERE Name = :n];
	}
	global static void fromStandardCall() {
		Id u = UserInfo.getUserId();
		List<Account> a = [SELECT Id FROM Account WHERE OwnerId = :u];
	}
	global static void fromLoop(List<Account> accs) {
		Set<Id> ids = new Set<Id>();
		for (Account acc : accs) {
			ids.add(acc.Id);
		}
		List<Account> a = [SELECT Id FROM Account WHERE Id IN :ids];
	}
	global static void nullLiteralArg() {
		find(null);
	}
	global static void literalArg() {
		find('x');
	}
	global static void twoLevels(String name) {
		middle(name);
	}
	global static void twoLevelsChecked(String name) {
		if (name == null) {
			return;
		}
		middle(name);
	}
	static void middle(String m) {
		find(m);
	}
	static void find(String n) {
		List<Account> a = [SELECT Id FROM Account WHERE Name = :n];
	}
}
