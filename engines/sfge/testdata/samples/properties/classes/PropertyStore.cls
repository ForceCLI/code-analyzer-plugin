public with sharing class PropertyStore {
	public static List<Opportunity> records {
		get {
			if (records == null) {
				records = [SELECT
					Name
				FROM
					Opportunity];
			}
			return records;
		}
		set;
	}
	public Account account {
		get {
			if (account == null) {
				account = [SELECT
					Description
				FROM
					Account
				LIMIT 1];
			}
			return account;
		}
		set;
	}
}
