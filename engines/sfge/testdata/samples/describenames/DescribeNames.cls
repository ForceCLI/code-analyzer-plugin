global with sharing class DescribeNames {
	global static List<Opportunity> relationshipField(String donorType, Id donorId) {
		String relationshipField;
		if (donorType == SObjectType.Account.Name) {
			relationshipField = SObjectType.Opportunity.fields.AccountId.Name;
		} else if (donorType == SObjectType.Contact.Name) {
			relationshipField = SObjectType.Opportunity.fields.ContactId.Name;
		}
		String soql = 'SELECT Id, Name FROM Opportunity WHERE ' + relationshipField + ' = :donorId WITH SECURITY_ENFORCED';
		return Database.query(soql);
	}
	global static List<Account> fieldTokenName() {
		String field = String.valueOf(Account.Phone);
		return Database.query('SELECT ' + field + ' FROM Account');
	}
	global static List<Account> describeGetName() {
		String field = Account.Fax.getDescribe().getName();
		return Database.query('SELECT ' + field + ' FROM Account');
	}
}
