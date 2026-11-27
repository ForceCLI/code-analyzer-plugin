global class NpeNonNullParam2 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser('');
	}

	public void paramUser(String s) {
		Integer ref = s.length();
	}
}
