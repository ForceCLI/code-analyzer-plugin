global with sharing class RecordFields {
	global static void setInOtherMethod() {
		Account acc = new Account();
		fill(acc);
		insert acc;
	}
	static void fill(Account a) {
		a.Name = 'x';
		a.Phone = '1';
	}
	global static void returnedFromQuery() {
		Contact c = load();
		update c;
	}
	static Contact load() {
		return [
			SELECT
				LastName,
				Email
			FROM
				Contact
			LIMIT 1
		];
	}
	global static void savedInOtherMethod() {
		Opportunity o = new Opportunity(Name = 'x', StageName = 'Prospecting');
		persist(o);
	}
	static void persist(Opportunity newOpportunity) {
		insert newOpportunity;
	}
	global static void fieldOfQueriedRecord() {
		Account x = [SELECT Name FROM Account LIMIT 1];
		String n = x.Name;
		List<Contact> rows = [SELECT Id FROM Contact WHERE LastName = :n];
	}
	global static void fieldOfNewRecord() {
		Account x = new Account(Name = 'a');
		String n = x.Name;
		List<Contact> rows = [SELECT Id FROM Contact WHERE LastName = :n];
	}
}
