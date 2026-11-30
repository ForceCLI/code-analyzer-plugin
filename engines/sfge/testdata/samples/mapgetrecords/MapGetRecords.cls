global with sharing class MapGetRecords {
	public Map<String, Naming_Settings__c> settingsByName {
		get {
			if (settingsByName == null) {
				settingsByName = Naming_Settings__c.getAll();
			}
			return settingsByName;
		}
		set;
	}

	public Map<String, Naming_Settings__c> settingsField;
	public Map<String, Account> accountsField;
	public String currentName;

	global void deleteFromPropertyMap() {
		delete settingsByName.get(currentName);
	}

	global void deleteFromFieldMap() {
		delete settingsField.get(currentName);
	}

	global void deleteAccountFromFieldMap() {
		delete accountsField.get(currentName);
	}

	global void deleteFromLocalMap() {
		Map<String, Naming_Settings__c> m = Naming_Settings__c.getAll();
		delete m.get(currentName);
	}
}
