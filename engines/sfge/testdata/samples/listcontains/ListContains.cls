global with sharing class ListContains {
	global static void literalListUnknownValue(String name) {
		List<String> names = new List<String>{ 'a' };
		if (names.contains(name)) {
			List<Account> rows = [SELECT Name FROM Account];
		}
	}

	global static void unknownElementLiteralValue(String name) {
		List<String> names = new List<String>();
		names.add(name);
		if (names.contains('a')) {
			List<Contact> rows = [SELECT LastName FROM Contact];
		}
	}

	global static void literalListSameLiteral() {
		List<String> names = new List<String>{ 'a' };
		if (names.contains('a')) {
			List<Case> rows = [SELECT Subject FROM Case];
		}
	}

	global static void emptyList(String name) {
		List<String> names = new List<String>();
		if (names.contains(name)) {
			List<Lead> rows = [SELECT Company FROM Lead];
		}
	}

	global static void twoUnknownValues(String a, String b) {
		List<String> names = new List<String>();
		names.add(a);
		if (names.contains(b)) {
			List<Opportunity> rows = [SELECT StageName FROM Opportunity];
		} else {
			List<Task> rows = [SELECT Subject FROM Task];
		}
	}
}
