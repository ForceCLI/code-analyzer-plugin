global class NpeNullParam1 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(null);
	}

	public void paramUser(Integer i) {
		Integer ref = i + 2;
	}
}
