global class NullCheckScopeVar {
	String nullString = 'ACTUALLY THERE IS TEXT!';
	global void foo() {
		String nullString = null;
		Account a = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = :nullString
			LIMIT 1
		];
	}
}
