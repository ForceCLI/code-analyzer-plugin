public with sharing class StripTypes {
	@AuraEnabled
	public static void insertReadable(List<Account> accounts) {
		insert Security.stripInaccessible(AccessType.READABLE, accounts).getRecords();
	}
	@AuraEnabled
	public static void insertCreatable(List<Account> accounts) {
		insert Security.stripInaccessible(AccessType.CREATABLE, accounts).getRecords();
	}
	@AuraEnabled
	public static void deleteStripped(List<Account> accounts) {
		List<Account> clean = Security.stripInaccessible(AccessType.UPDATABLE, accounts).getRecords();
		delete clean;
	}
}
