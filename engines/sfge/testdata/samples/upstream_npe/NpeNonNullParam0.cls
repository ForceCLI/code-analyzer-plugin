global class NpeNonNullParam0 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser('beep');
	}

	public void paramUser(String s) {
		Integer ref = s.length();
	}
}
