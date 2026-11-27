global class NpeNonNullParam1 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(52);
	}

	public void paramUser(Integer i) {
		Integer ref = i + 2;
	}
}
