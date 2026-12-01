global with sharing class StringTests {
	global static void containsOfKnownString() {
		String name = 'Pkg_Dispatcher_BATCH';
		name = name.contains('__') ? name.split('__')[1] : name;
		List<AsyncApexJob> jobs = [SELECT Id FROM AsyncApexJob WHERE ApexClass.Name = :name];
	}
	global static void containsOfUnknownString(String name) {
		name = name.contains('__') ? name.split('__')[1] : name;
		List<AsyncApexJob> jobs = [SELECT Id FROM AsyncApexJob WHERE ApexClass.Name = :name];
	}
	global static void startsWithDecidesBranch() {
		String prefix = 'abc';
		if (prefix.startsWith('x')) {
			List<Account> rows = [SELECT Name FROM Account];
		}
		if (prefix.endsWithIgnoreCase('BC')) {
			List<Contact> rows = [SELECT Name FROM Contact];
		}
		if (prefix.equals('ABC')) {
			List<Lead> rows = [SELECT Company FROM Lead];
		}
	}
}
