global with sharing class TernaryCondition {
	public Boolean enabled {
		get {
			return [SELECT Id FROM Contact WHERE LastName = 'enabled'].isEmpty();
		}
		private set;
	}

	static Boolean noAccounts() {
		return [SELECT Id FROM Account WHERE Name = 'none'].isEmpty();
	}

	global static String methodCallInCondition() {
		return noAccounts() ? 'a' : 'b';
	}

	global static String methodCallInConditionAssigned() {
		String s = noAccounts() ? 'a' : 'b';
		return s;
	}

	global String propertyInCondition() {
		return enabled ? 'a' : 'b';
	}

	global String propertyComparedInCondition() {
		return enabled == true ? 'a' : 'b';
	}

	global static Boolean methodCallInBranch(Boolean b) {
		return b ? noAccounts() : false;
	}

	global String propertyInIfCondition() {
		if (enabled) {
			return 'a';
		}
		return 'b';
	}
}
