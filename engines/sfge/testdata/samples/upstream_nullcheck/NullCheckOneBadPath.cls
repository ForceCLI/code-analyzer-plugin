global class NullCheckOneBadPath {
	public void doOperation(Integer i) {
		Account b = [SELECT Name FROM Account LIMIT :i];
	}
	global void foo(Integer i, Boolean maybe) {
		if (i == null) {
			doOperation(i);
		} else {
			doOperation(i);
		}
	}
}
