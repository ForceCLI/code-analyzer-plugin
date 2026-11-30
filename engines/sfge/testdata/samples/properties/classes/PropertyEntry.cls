global class PropertyEntry {
	global Boolean canCopy {
		get {
			if (canCopy == null) {
				canCopy = check();
			}
			return canCopy;
		}
		private set;
	}
	global String label {
		get;
		set {
			label = value;
			insert new Account(Name = value);
		}
	}
	global PageReference copy() {
		if (!canCopy) {
			return null;
		}
		return null;
	}
	global void rename(String name) {
		label = name;
	}
	global String readLabel() {
		String current = label;
		return current;
	}
	private Boolean check() {
		List<Account> accounts = [SELECT Name FROM Account LIMIT 1];
		return accounts.isEmpty();
	}
}
