global with sharing class Jobs {
	global static Id run(Id lookupId) {
		return run((String)lookupId, null);
	}

	global static Id run(String lookupId, String whereClause) {
		insert new Account(Name = lookupId);
		return null;
	}

	private static void run(Integer count) {
		delete [SELECT Id FROM Contact LIMIT :count];
	}
}
