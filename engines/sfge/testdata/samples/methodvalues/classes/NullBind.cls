global with sharing class NullBind {
	global static void classNameNoParen() {
		String n = NullBind.class.getName();
		List<Account> a = [SELECT Id FROM Account WHERE Name != :n];
	}
	global static void classNameParen() {
		String n = NullBind.class.getName();
		List<Account> a = [SELECT Id FROM Account WHERE Phone = null AND (Name != :n OR Name = 'x')];
	}
	global static void classNameTernary() {
		String n = NullBind.class.getName();
		n = n.contains('__') ? n.split('__')[1] : n;
		List<Account> a = [SELECT Id FROM Account WHERE Name != :n];
	}
	global static void paramParen(String p) {
		List<Account> a = [SELECT Id FROM Account WHERE Phone = null AND (Name != :p OR Name = 'x')];
	}
	global static void paramNoParen(String p) {
		List<Account> a = [SELECT Id FROM Account WHERE Name != :p];
	}
}
