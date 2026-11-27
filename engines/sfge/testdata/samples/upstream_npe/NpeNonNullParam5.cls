global class NpeNonNullParam5 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(indeterminantInt);
	}

	public void paramUser(Integer i) {
		Integer ref = i + 2;
	}
}
