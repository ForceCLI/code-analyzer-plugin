global class NullCheckInstanceVar {
	String nullString = 'ACTUALLY THERE IS TEXT!';
	global void foo() {
		String nullString = null;
		Account a = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = :this.nullString
			LIMIT 1
		];
	}
}
