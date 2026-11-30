global with sharing class StaticFlags {
	private static Boolean enabled = false;
	private static Account settings = loadSettings();
	private static List<Account> cache;
	global static void staticConstant() {
		if (enabled) {
			insert new Account(Name = 'disabled');
		}
		insert new Contact(LastName = 'always');
	}
	global static void staticFromMethod() {
		if (settings == null) {
			insert new Lead(Company = 'no settings');
			return;
		}
		insert new Opportunity(Name = 'settings');
	}
	global static void cachedTwice() {
		List<Account> first = cached();
		List<Account> second = cached();
	}
	global static void setByCall() {
		enable();
		if (enabled) {
			insert new Case(Subject = 'enabled');
		}
	}
	static List<Account> cached() {
		if (cache == null) {
			cache = [SELECT Name FROM Account];
		} else {
			insert new Task(Subject = 'cache hit');
		}
		return cache;
	}
	static void enable() {
		enabled = true;
	}
	static Account loadSettings() {
		return new Account();
	}
}
