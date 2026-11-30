global with sharing class DescribeChecks {
	global static List<Account> fieldCheckInCondition() {
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> objectCheckForRead() {
		if (Schema.SObjectType.Account.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> checkAfterQuery() {
		List<Account> accounts = [SELECT Name FROM Account];
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return accounts;
		}
		return null;
	}
	global static List<Account> checkOfOtherObject() {
		if (Schema.SObjectType.Contact.fields.Name.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> negatedCheckThatThrows() {
		if (!Schema.SObjectType.Account.fields.Name.isAccessible()) {
			throw new DescribeException('no access');
		}
		return [SELECT Name FROM Account];
	}
	global static List<Account> checkInCaller() {
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return AccountReader.names();
		}
		return null;
	}
	global static List<Account> helperThatThrows() {
		Permissions.requireReadable(Account.SObjectType, Account.Name);
		return [SELECT Name FROM Account];
	}
	global static List<Account> helperThatReturnsTheCheck() {
		if (Permissions.readable(Account.Name)) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> helperThatReturnsTrueAfterTheCheck() {
		if (!Permissions.canRead(Account.SObjectType, 'Name')) {
			return null;
		}
		return [SELECT Name FROM Account];
	}
	global static List<Account> helperResultIgnored() {
		Permissions.canRead(Account.SObjectType, 'Name');
		return [SELECT Name FROM Account];
	}
	global static List<Account> someFieldsChecked() {
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return [SELECT Name, Phone FROM Account];
		}
		return null;
	}
	global static void deleteWithObjectCheck(List<Account> accounts) {
		if (Schema.SObjectType.Account.isDeletable()) {
			delete accounts;
		}
	}
	global static void deleteWithFieldCheck(List<Account> accounts) {
		if (Schema.SObjectType.Account.fields.Name.isDeletable()) {
			delete accounts;
		}
	}
	global static void insertWithFieldCheck() {
		if (Schema.SObjectType.Account.fields.Name.isCreateable()) {
			insert new Account(Name = 'a');
		}
	}
	global static void upsertWithUpdateCheck() {
		if (Schema.SObjectType.Account.fields.Name.isUpdateable()) {
			upsert new Account(Name = 'a');
		}
	}
	global static List<Account> checkInElseBranch() {
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return null;
		} else {
			return [SELECT Name FROM Account];
		}
	}
	global static List<Account> checkInBooleanVariable() {
		Boolean canRead = Schema.SObjectType.Account.fields.Name.isAccessible();
		if (canRead) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> checkInDisjunction(Boolean flag) {
		if (flag || Schema.SObjectType.Account.fields.Name.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> globalDescribeMap() {
		Map<String, Schema.SObjectField> fields = Schema.getGlobalDescribe().get('Account').getDescribe().fields.getMap();
		if (fields.get('Name').getDescribe().isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> checkBeforeIfWithoutElse() {
		if (Schema.SObjectType.Account.fields.Name.isAccessible()) {
			System.debug('readable');
		}
		return [SELECT Name FROM Account];
	}
	global static List<Account> fieldOfDescribeVariable() {
		Schema.DescribeSObjectResult describe = Account.SObjectType.getDescribe();
		if (describe.fields.Name.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> fieldWithoutSchemaPrefix() {
		if (SObjectType.Account.fields.Name.isAccessible()) {
			return [SELECT Name FROM Account];
		}
		return null;
	}
	global static List<Account> loopOverFieldNames() {
		Map<String, Schema.SObjectField> fields = Schema.SObjectType.Account.fields.getMap();
		for (String name : new List<String>{ 'Name', 'Phone' }) {
			if (!fields.get(name).getDescribe().isAccessible()) {
				throw new DescribeException('no access');
			}
		}
		return [SELECT Name, Phone FROM Account];
	}
	global static void cachedObjectCheck(List<Account> accounts) {
		if (!DescribeCache.canDelete('Account')) {
			throw new DescribeException('no access');
		}
		delete accounts;
	}
	global static void cachedCheckOfOtherObject(List<Account> accounts) {
		if (DescribeCache.canDelete('Contact')) {
			delete accounts;
		}
	}
	public class DescribeException extends Exception {}
}
