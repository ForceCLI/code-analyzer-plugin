global with sharing class Rollups {
	private List<SObject> records;

	public Rollups(List<SObject> records) {
		this.records = records;
	}

	public void validate() {
		insert new Account(Name = 'validated');
	}

	global static void fromMetadata() {
		List<Rollup__mdt> rollups = [SELECT Id FROM Rollup__mdt];
		Rollups r = new Rollups(rollups);
		r.validate();
		check(rollups[0]);
	}

	global static void fromRecords(List<Account> accounts) {
		Rollups r = new Rollups(accounts);
		r.validate();
	}

	static void check(SObject record) {
		insert new Contact(LastName = 'checked');
	}
}
