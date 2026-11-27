global class NpeNonNullInitialization4 {
	global void foo() {
		String s = getTruthyStr();
		Integer len = s.length();
	}

	private String getNullStr() {
		return null;
	}

	private Integer getNullInt() {
		return null;
	}

	private String getTruthyStr() {
		return 'beep';
	}

	private Integer getTruthyInt() {
		return 532;
	}

	private String getFalseyStr() {
		return '';
	}

	private Integer getFalseyInt() {
		return 0;
	}
}
