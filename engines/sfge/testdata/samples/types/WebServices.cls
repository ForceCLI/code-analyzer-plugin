global with sharing class WebServices {
	webService static void verify(String name) {
		insert new Account(Name = name);
	}
	static void helper() {
		insert new Contact(LastName = 'helper');
	}
}
