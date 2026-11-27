public with sharing class RecordTypes {
	@AuraEnabled
	public static List<RecordType> opportunityTypes() {
		return [
			SELECT
				Id
			FROM
				RecordType
			WHERE
				SObjectType = 'Opportunity' AND
				IsActive = true
		];
	}
	@AuraEnabled
	public static List<RecordType> allTypes() {
		return [
			SELECT
				Id,
				Name
			FROM
				RecordType
			WHERE
				IsActive = true
		];
	}
	@AuraEnabled
	public static Integer countOpen() {
		return [SELECT COUNT() FROM Case WHERE IsClosed = false];
	}
}
