global with sharing class PropertyKinds {
	global void staticOfOtherClass() {
		if (PropertyStore.records.isEmpty()) {
			return;
		}
	}
	global void staticSameClass() {
		Integer n = counts.size();
	}
	global void instanceOfLocal() {
		PropertyStore store = new PropertyStore();
		Account a = store.account;
	}
	global void instanceUnqualified() {
		upsert settings;
	}
	global void instanceThis() {
		Account a = this.settings;
	}
	global void receiverOfCall() {
		String s = config.get('a');
	}
	global void staticSameClassValue() {
		List<Contact> c = counts;
	}
	global void staticOfOtherClassValue() {
		List<Opportunity> o = PropertyStore.records;
	}
	global void receiverOfLocalProperty() {
		PropertyStore store = new PropertyStore();
		String d = store.account.Description;
	}
	global void argumentOfCall() {
		System.debug(config);
	}
	private static List<Contact> counts {
		get {
			if (counts == null) {
				counts = [SELECT
					LastName
				FROM
					Contact];
			}
			return counts;
		}
		set;
	}
	private Account settings {
		get {
			if (settings == null) {
				settings = [SELECT
					Name
				FROM
					Account
				LIMIT 1];
			}
			return settings;
		}
		set;
	}
	private Map<String, String> config {
		get {
			if (config == null) {
				config = new Map<String, String>();
				for (Lead l : [SELECT
					Company
				FROM
					Lead]) {
					config.put(l.Company, l.Company);
				}
			}
			return config;
		}
		set;
	}
}
