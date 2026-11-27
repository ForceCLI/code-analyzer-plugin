public class Selectors {
	public Selectors() {
		this(false);
	}

	public Selectors(Boolean forEdit) {
		List<Account> all = [SELECT Name FROM Account];
	}

	@AuraEnabled
	public static List<Account> selectAll() {
		new Selectors();
		return null;
	}
}
