global class NullCheckReassign {
	global void foo(String parameterName) {
		parameterName = null;
		Account a = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = :parameterName
			LIMIT 1
		];
	}
}
