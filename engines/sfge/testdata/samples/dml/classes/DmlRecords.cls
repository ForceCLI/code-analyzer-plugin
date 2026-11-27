global with sharing class DmlRecords {
	global static void fieldSObject(Holder h) {
		update h.Record;
	}
	global static void fieldAccount(Holder h) {
		update h.Acct;
	}
	global static void genericSObject(SObject s) {
		update s;
	}
	global static void loopVariable(List<List<Account>> groups) {
		for (List<Account> g : groups) {
			update g;
		}
		for (Account a : [SELECT Id, Name FROM Account]) {
			update a;
		}
	}
	global static void customSetting() {
		upsert new Settings__c(Enabled__c = true);
		List<Settings__c> s = [SELECT Enabled__c FROM Settings__c];
	}
	global static void readOnlyObjects() {
		List<AsyncApexJob> jobs = [SELECT Id, Status FROM AsyncApexJob];
		List<CronTrigger> triggers = [SELECT Id, State FROM CronTrigger];
	}
	global static void extraArguments(List<Account> accounts) {
		Database.insert(accounts, false, AccessLevel.USER_MODE);
		Database.upsert(accounts, Account.Name, false);
		Database.update(accounts, false);
	}
	global static void userModeDatabaseDml(List<Account> accounts) {
		Database.update(accounts, AccessLevel.USER_MODE);
		Database.delete(accounts, AccessLevel.USER_MODE);
	}
	global static void longFieldPath(Holder h) {
		update h.Parent.Acct;
	}
	global static void inCatch() {
		try {
			Integer x = 1;
		} catch (Exception e) {
			insert new Account(Name = 'a');
		}
	}
	global static void throwsAfter() {
		insert new Account(Name = 'e');
		throw new IllegalArgumentException('x');
	}
}
