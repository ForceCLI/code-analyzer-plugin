global with sharing class BranchConst {
	global static List<Account> branchConstant(Id donorId) {
		Schema.SObjectType token = donorId.getSobjectType();
		String field;
		if (token == Account.SObjectType) {
			field = 'Name';
		} else if (token == Contact.SObjectType) {
			field = 'Phone';
		} else {
			throw new AuraHandledException('unsupported');
		}
		String q = 'SELECT Id FROM Account WHERE ' + field + ' = :donorId';
		return Database.query(q);
	}
	global static List<Account> branchConstantEnforced(Id donorId) {
		Schema.SObjectType token = donorId.getSobjectType();
		String field;
		if (token == Account.SObjectType) {
			field = 'Name';
		} else {
			field = 'Phone';
		}
		String q = 'SELECT Id FROM Account WHERE ' + field + ' = :donorId WITH SECURITY_ENFORCED';
		return Database.query(q);
	}
	global static List<Account> maybeNull(String kind) {
		String field;
		if (kind == 'a') {
			field = 'Name';
		}
		String q = 'SELECT Id FROM Account WHERE ' + field + ' = :kind';
		return Database.query(q);
	}
}
