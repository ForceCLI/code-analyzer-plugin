global with sharing class SettingsByUse {
	global static void orgDefaults() {
		Org_Settings__c settings = Org_Settings__c.getOrgDefaults();
		settings.Enabled__c = true;
		upsert settings;
	}
	global static void instanceForUser() {
		User_Settings__c settings = User_Settings__c.getInstance(UserInfo.getUserId());
		settings.Enabled__c = true;
		update settings;
	}
	global static void valuesByName() {
		Named_Settings__c settings = Named_Settings__c.getValues('main');
		settings.Enabled__c = true;
		update settings;
	}
	global static void allSettings() {
		Map<String, Listed_Settings__c> all = Listed_Settings__c.getAll();
		Listed_Settings__c settings = new Listed_Settings__c(Name = 'main');
		insert settings;
	}
	global static void twoArguments() {
		Two_Args__c settings = Two_Args__c.getInstance('main', 'other');
		settings.Enabled__c = true;
		update settings;
	}
	global static void qualifiedName() {
		Qualified__c settings = Schema.Qualified__c.getInstance();
		settings.Enabled__c = true;
		update settings;
	}
	global static void plainObject() {
		Plain__c record = new Plain__c(Name = 'main');
		insert record;
	}
}
