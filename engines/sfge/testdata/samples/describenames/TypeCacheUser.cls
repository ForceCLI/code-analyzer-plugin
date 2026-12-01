global with sharing class TypeCacheUser {
	global static void deleteChecked(List<Account> accounts) {
		if (!TypeCache.canDelete(Account.SObjectType)) {
			return;
		}
		delete accounts;
	}
	global static void deleteCheckedOtherObject(List<Contact> contacts) {
		if (!TypeCache.canDelete(Account.SObjectType)) {
			return;
		}
		delete contacts;
	}
}
