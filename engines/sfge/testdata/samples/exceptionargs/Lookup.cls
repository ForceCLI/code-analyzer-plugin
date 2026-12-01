public with sharing class Lookup {
	public static void run(String name) {
		List<Contact> rows = [SELECT LastName FROM Contact];
	}
}
