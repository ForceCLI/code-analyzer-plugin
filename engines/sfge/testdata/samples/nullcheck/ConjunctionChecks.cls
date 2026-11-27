global with sharing class ConjunctionChecks {
	global void conjunction(Boolean flag, String s) {
		if (flag && s != null) {
			List<Account> a = [SELECT Id FROM Account WHERE Name = :s];
		}
	}
	global void simple(String s) {
		if (s != null) {
			List<Account> a = [SELECT Id FROM Account WHERE Name = :s];
		}
	}
	global void fieldValue(Account acc) {
		String s = acc.Name;
		if (acc.Site != null && s != null) {
			List<Account> a = [SELECT Id FROM Account WHERE Name = :s];
		}
	}
	global void nested(Account acc) {
		String s = acc.Name;
		if (acc.Site != null && s != null) {
			if (s != 'x') {
				if (s.startsWith('a')) {
					List<Account> a = [SELECT Id FROM Account WHERE Name = :s];
				}
			}
		}
	}
}
