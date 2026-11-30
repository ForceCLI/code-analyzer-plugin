global with sharing class Entry {
	global void testedTwice(Boolean flag) {
		if (flag) {
			System.debug('flag is true');
		}
		if (flag) {
			insert new Account(Name = 'tested twice');
		}
	}

	global void testedOnce(Boolean flag) {
		if (flag) {
			insert new Contact(LastName = 'tested once');
		}
	}

	global void returnedAfterTest() {
		if (!Flag.isEnabled()) {
			throw new IllegalArgumentException('not enabled');
		}
		insert new Lead(Company = 'returned after test');
	}
}
