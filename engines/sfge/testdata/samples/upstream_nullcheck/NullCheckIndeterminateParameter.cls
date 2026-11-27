global class NullCheckIndeterminateParameter {
	global void foo(String parameterName) {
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
