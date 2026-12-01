public with sharing class PackageSettings {
	public Pkg__Setting__c newSetting {
		get {
			if (newSetting == null) {
				newSetting = new Pkg__Setting__c();
			}
			return newSetting;
		}
		private set;
	}
	public Account acct {
		get {
			if (acct == null) {
				acct = new Account();
			}
			return acct;
		}
		private set;
	}
	private static Pkg__Other__c other;
	public PageReference saveSetting() {
		insert newSetting;
		return null;
	}
	public PageReference saveAccount() {
		insert acct;
		return null;
	}
	public PageReference saveOther() {
		other = Pkg__Other__c.getOrgDefaults();
		upsert other;
		return null;
	}
	public PageReference saveRecord() {
		insert newRecord;
		return null;
	}
	private Pkg__Record__c newRecord = new Pkg__Record__c();
	public PageReference loadSettings() {
		Map<String, Pkg__Setting__c> all = Pkg__Setting__c.getAll();
		return null;
	}
}
