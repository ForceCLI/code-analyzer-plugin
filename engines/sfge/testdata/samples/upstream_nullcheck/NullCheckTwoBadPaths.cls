global class NullCheckTwoBadPaths {
	public void doOperation(Integer i) {
		Account b = [SELECT Name FROM Account LIMIT :i];
	}
	global void foo(Integer i, Boolean maybe) {
		if (maybe) {
			doOperation(i);
		} else {
			doOperation(i);
		}
	}
}
