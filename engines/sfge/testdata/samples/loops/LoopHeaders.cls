global with sharing class LoopHeaders {
	global void inlineQuery() {
		for (Account a : [SELECT Name FROM Account]) {
			System.debug(a);
		}
	}
	global void methodCall() {
		for (Contact c : contacts()) {
			System.debug(c);
		}
	}
	global void property() {
		for (Lead l : leads) {
			System.debug(l);
		}
	}
	private List<Contact> contacts() {
		return [SELECT LastName FROM Contact];
	}
	private List<Lead> leads {
		get {
			return [SELECT Company FROM Lead];
		}
	}
}
