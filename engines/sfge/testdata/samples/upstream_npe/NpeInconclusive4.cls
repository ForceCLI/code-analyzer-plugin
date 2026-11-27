global class NpeInconclusive4 {
	global void foo(Integer i, String s) {
		if (s != 'beep') {
			Integer i2 = s.length();
		} else {
			Integer i2 = s.length();
		}
	}
}
