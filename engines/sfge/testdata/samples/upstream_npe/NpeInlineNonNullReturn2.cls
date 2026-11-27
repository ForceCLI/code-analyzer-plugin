global class NpeInlineNonNullReturn2 {
	global void foo() {
		Integer i = getFalseyStr().length();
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
