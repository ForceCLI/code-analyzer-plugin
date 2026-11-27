global class NpeNullParam0 {
	global void foo(Integer indeterminantInt, String indeterminantStr) {
		paramUser(null);
	}

	public void paramUser(String s) {
		Integer ref = s.length();
	}
}
