global class NullCheckNullInOffset {
	global void foo() {
		Integer i;
		Account[] accs = [SELECT Name FROM Account OFFSET :i];
	}
}
