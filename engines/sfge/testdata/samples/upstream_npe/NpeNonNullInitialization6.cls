global class NpeNonNullInitialization6 {
	global void foo() {
		Integer i = getTruthyInt();
		Integer i2 = i + 7;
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
