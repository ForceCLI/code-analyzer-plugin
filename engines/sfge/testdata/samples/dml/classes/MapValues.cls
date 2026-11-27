global with sharing class MapValues {
	global void deleteSetting(Map<String, Settings__c> settings, String name) {
		delete settings.get(name);
	}
	global void deleteAccount(Map<String, Account> accounts, String name) {
		delete accounts.get(name);
	}
	global void deleteLocal(Map<String, Settings__c> settings, String name) {
		Settings__c s = settings.get(name);
		delete s;
	}
}
