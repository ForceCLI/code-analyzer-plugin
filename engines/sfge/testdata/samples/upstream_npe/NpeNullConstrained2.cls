global class NpeNullConstrained2 {
	global void foo(Integer i, String s) {
		if (s != null) {
			Integer i2 = s.length();
		} else {
			Integer i2 = s.length();
		}
	}
}
