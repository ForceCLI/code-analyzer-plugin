global with sharing class TryCatch {
	global static void lookupInTryAndCatch() {
		try {
			Schema.describeSObjects(new String[]{ 'Account' });
			insert new Account(Name = 'x');
		} catch (Exception e) {
			Schema.getGlobalDescribe();
		}
	}
	global static void lookupBeforeTry() {
		Schema.describeSObjects(new String[]{ 'Account' });
		try {
			insert new Account(Name = 'x');
		} catch (Exception e) {
			Schema.getGlobalDescribe();
		}
	}
	global static void queryInCatch() {
		try {
			insert new Account(Name = 'x');
		} catch (Exception e) {
			List<Contact> rows = [SELECT LastName FROM Contact];
		}
	}
}
