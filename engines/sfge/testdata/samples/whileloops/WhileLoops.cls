global with sharing class WhileLoops {
	global static Integer falseCondition() {
		List<Account> rows = [SELECT Name FROM Account];
		Boolean again = false;
		Integer counter = 1;
		while (again) {
			counter++;
		}
		return counter;
	}

	global static Integer emptyListContains(String name) {
		List<Contact> rows = [SELECT LastName FROM Contact];
		List<String> names = new List<String>();
		Integer counter = 1;
		while (names.contains(name)) {
			counter++;
		}
		return counter;
	}

	global static Integer unknownCondition(Boolean again) {
		List<Lead> rows = [SELECT Company FROM Lead];
		Integer counter = 1;
		while (again) {
			counter++;
			again = false;
		}
		return counter;
	}
}
