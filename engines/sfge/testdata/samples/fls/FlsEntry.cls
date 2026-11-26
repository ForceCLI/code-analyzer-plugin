public with sharing class FlsEntry {
	@AuraEnabled
	public static List<Contact> secure(String name) {
		return [SELECT Id, LastName FROM Contact WHERE LastName = :name WITH USER_MODE];
	}
	@AuraEnabled
	public static List<Contact> enforced() {
		return [SELECT Id, LastName FROM Contact WITH SECURITY_ENFORCED];
	}
	@AuraEnabled
	public static void writes(String n) {
		Account acc = new Account(Name = n);
		acc.Phone = '555';
		insert acc;
		update as user acc;
		Database.update(acc, AccessLevel.USER_MODE);
		delete acc;
		List<Contact> cs = [SELECT Id, Email FROM Contact];
		SObjectAccessDecision d = Security.stripInaccessible(AccessType.READABLE, cs);
	}
	@RemoteAction
	global static void checked() {
		if (Schema.sObjectType.Account.isAccessible()) {
			List<Account> a = [SELECT Name FROM Account];
		}
	}
	public PageReference save() {
		List<Account> a = Database.query('SELECT Name, Industry FROM Account');
		String q = 'SELECT Name FROM Account';
		List<Account> b = Database.query(q);
		return null;
	}
	public static void notEntry() {
		List<Account> a = [SELECT Name FROM Account];
	}
}
