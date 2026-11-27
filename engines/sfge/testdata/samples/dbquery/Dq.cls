global with sharing class Dq {
	global static void literal() {
		List<Account> a = Database.query('SELECT Name FROM Account');
	}
	global static void concat(String q) {
		List<Account> b = Database.query('SELECT Name FROM Account WHERE Name = \'' + q + '\'');
	}
	global static void param(String q) {
		List<Account> c = Database.query(q);
	}
	global static void userCall() {
		List<Account> d = Database.query(build());
	}
	global static void userCallUnknown(String f) {
		List<Account> d = Database.query(buildWith(f));
	}
	global static void stdCall(String f) {
		List<Account> e = Database.query(String.format('SELECT {0} FROM Account', new List<String>{ f }));
	}
	global static void localLiteral() {
		String q = 'SELECT Name FROM Account';
		List<Account> g = Database.query(q);
	}
	global static void literalChecked() {
		if (Schema.sObjectType.Account.fields.Name.isAccessible()) {
			List<Account> a = Database.query('SELECT Name FROM Account');
		}
	}
	global static void concatChecked(String q) {
		if (Schema.sObjectType.Account.fields.Name.isAccessible()) {
			List<Account> b = Database.query('SELECT Name FROM Account WHERE Name = \'' + q + '\'');
		}
	}
	global static void concatUserMode(String q) {
		List<Account> b = Database.query('SELECT Name FROM Account WHERE Name = \'' + q + '\'', AccessLevel.USER_MODE);
	}
	static String build() {
		return 'SELECT Name FROM Account';
	}
	static String buildWith(String f) {
		return 'SELECT ' + f + ' FROM Account';
	}
}
