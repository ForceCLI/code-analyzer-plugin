global with sharing class MethodValues {
	global static void constantResult() {
		if (isEnabled()) {
			insert new Account(Name = 'enabled');
		}
		insert new Contact(LastName = 'after');
	}
	global static void runningTest() {
		if (Test.isRunningTest()) {
			insert new Lead(Company = 'test only');
		}
		if (!Test.isRunningTest()) {
			insert new Opportunity(Name = 'production');
		}
	}
	global static void builtQuery() {
		List<Account> accounts = Database.query(build());
	}
	global static void concatenatedQuery() {
		String q = 'SELECT Name ' + 'FROM Contact';
		List<Contact> contacts = Database.query(q);
	}
	global static void switchOnResult() {
		switch on mode() {
			when 'read' {
				insert new Case(Subject = 'read');
			}
			when else {
				insert new Task(Subject = 'other');
			}
		}
	}
	static Boolean isEnabled() {
		return false;
	}
	static String build() {
		return 'SELECT Name FROM Account';
	}
	static String mode() {
		return 'read';
	}
}
