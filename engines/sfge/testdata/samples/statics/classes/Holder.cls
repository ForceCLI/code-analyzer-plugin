public with sharing class Holder {
	private static List<Contact> contacts = [SELECT LastName FROM Contact];
	static {
		insert new Lead(Company = 'static block');
	}
}
