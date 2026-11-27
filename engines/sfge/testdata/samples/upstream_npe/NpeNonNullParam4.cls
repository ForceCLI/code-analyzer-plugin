global class NpeNonNullParam4 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(indeterminantStr);
	}

	public void paramUser(String s) {
		Integer ref = s.length();
	}
}
