global with sharing class Sizes {
	global static void emptyList() {
		List<Account> accounts = new List<Account>();
		if (accounts.isEmpty()) {
			insert new Contact(LastName = 'empty');
			return;
		}
		insert accounts;
	}
	global static void addedList() {
		List<Account> accounts = new List<Account>();
		accounts.add(new Account(Name = 'x'));
		if (accounts.size() == 0) {
			insert new Lead(Company = 'never');
		}
		insert accounts;
	}
	global static void literalList() {
		List<String> names = new List<String>{ 'a', 'b' };
		if (names.size() > 1) {
			insert new Opportunity(Name = 'two');
		} else {
			insert new Case(Subject = 'fewer');
		}
	}
	global static void loopOverEmpty() {
		Set<Id> ids = new Set<Id>();
		for (Id i : ids) {
			insert new Task(Subject = 'never');
		}
	}
	global static void filledInLoop(List<Account> source) {
		List<Account> kept = new List<Account>();
		for (Account a : source) {
			kept.add(a);
		}
		if (kept.size() == 0) {
			insert new Event(Subject = 'none kept');
		}
	}
	global void fieldList() {
		Logger log = new Logger();
		log.flush();
	}
}
