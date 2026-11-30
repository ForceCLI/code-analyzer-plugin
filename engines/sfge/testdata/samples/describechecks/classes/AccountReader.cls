public with sharing class AccountReader {
	public static List<Account> names() {
		return [SELECT Name FROM Account];
	}
}
