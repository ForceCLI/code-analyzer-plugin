global class NpeNonNullParam3 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(0);
	}

	public void paramUser(Integer i) {
		Integer ref = i + 2;
	}
}
