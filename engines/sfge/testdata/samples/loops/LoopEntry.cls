global with sharing class LoopEntry {
	global static void directLoops(List<Account> accounts) {
		for (Account a : accounts) {
			update a;
		}
		for (Account a : [SELECT Id FROM Account]) {
			System.debug(a);
		}
		Integer i = 0;
		while (i < 3) {
			List<Contact> cs = [SELECT Id FROM Contact];
			i++;
		}
		do {
			Database.insert(new Account(Name = 'x'));
		} while (i < 5);
		for (Integer j = 0; j < 2; j++) insert new Account(Name = 'y');
	}

	global static void viaHelper(List<Account> accounts) {
		for (Account a : accounts) {
			LoopHelper.save(a);
		}
		LoopHelper.save(accounts[0]);
	}

	global static void schemaLookups() {
		for (Integer i = 0; i < 2; i++) {
			Map<String, Schema.SObjectType> gd = Schema.getGlobalDescribe();
		}
		Schema.describeSObjects(new List<String>{'Account'});
		Map<String, Schema.SObjectType> again = Schema.getGlobalDescribe();
		LoopHelper.describe();
		LoopHelper.describe();
	}
}
