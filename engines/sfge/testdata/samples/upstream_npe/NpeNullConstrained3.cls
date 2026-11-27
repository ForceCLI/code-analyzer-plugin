global class NpeNullConstrained3 {
	global void foo(Integer i, String s) {
		if (i != null) {
			Integer i2 = i + 2;
		} else {
			Integer i2 = i + 2;
		}
	}
}
