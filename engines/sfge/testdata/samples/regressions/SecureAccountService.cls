public with sharing class SecureAccountService {
	@AuraEnabled
	public static List<Account> getAccounts() {
		if (!Schema.sObjectType.Account.isAccessible()) {
			throw new AuraHandledException('No access');
		}
		return [SELECT Id, Name FROM Account WITH USER_MODE LIMIT 50];
	}

	@AuraEnabled
	public static void insertAccount(String name) {
		Account acct = new Account(Name = name);
		Database.insert(acct, AccessLevel.USER_MODE);
	}

	@AuraEnabled
	public static List<Account> queryAccounts(String q) {
		return Database.query(q, AccessLevel.USER_MODE);
	}
}
