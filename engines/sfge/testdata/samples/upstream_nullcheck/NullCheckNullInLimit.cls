global class NullCheckNullInLimit {
	global void foo() {
		Integer i;
		Account[] accs = [SELECT Name FROM Account LIMIT :i];
	}
}
