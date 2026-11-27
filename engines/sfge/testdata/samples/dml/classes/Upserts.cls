global with sharing class Upserts {
	global void param(List<Account> records) {
		upsert records;
	}
	global void dbCall(List<Contact> records) {
		Database.upsert(records);
	}
	global void known() {
		Account a = new Account(Name = 'x', Description = 'y');
		upsert a;
	}
	global void customSetting(Settings__c s) {
		upsert s;
	}
}
