global with sharing class SoqlWhere {
	global static List<Account> parenthesizedCondition() {
		List<Account> rows = [SELECT Id FROM Account WHERE (Name = null)];
		return rows;
	}

	global static List<Account> parenthesizedOrThenAnd() {
		List<Account> rows = [SELECT Id FROM Account WHERE (Name = null OR Phone = null) AND Fax = null];
		return rows;
	}

	global static List<Account> andThenParenthesized() {
		List<Account> rows = [SELECT Id FROM Account WHERE Fax = 'x' AND (Phone = null)];
		return rows;
	}

	global static List<Account> parenthesizedWithSelectedField() {
		List<Account> rows = [SELECT Id, Website FROM Account WHERE (Name = null OR Phone = null)];
		return rows;
	}

	global static Boolean parenthesizedInChain() {
		Boolean none = [SELECT Id FROM Account WHERE (Name = null OR Phone = null) LIMIT 1].isEmpty();
		return none;
	}

	global static List<Account> parenthesizedInQueryString() {
		List<Account> rows = Database.query('SELECT Id FROM Account WHERE (Name = null OR Phone = null)');
		return rows;
	}

	global static List<Account> withoutParentheses() {
		List<Account> rows = [SELECT Id FROM Account WHERE Name = null OR Phone = null];
		return rows;
	}
}
