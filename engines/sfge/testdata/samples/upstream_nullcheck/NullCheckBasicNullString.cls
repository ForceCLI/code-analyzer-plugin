global class NullCheckBasicNullString {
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
