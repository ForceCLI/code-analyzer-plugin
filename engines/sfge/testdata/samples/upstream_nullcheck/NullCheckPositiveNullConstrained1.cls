global class NullCheckPositiveNullConstrained1 {
	Account classScopeAccount = [
		SELECT
			Name
		FROM
			Account
		WHERE
			Name = ''
		LIMIT 1
	];
	global void foo(String methodParameterVariable) {
		Account methodScopeAccount = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = 'Jane'
			LIMIT 1
		];
		if (methodScopeAccount.Name == null) {
			Account a = [
				SELECT
					Name
				FROM
					Account
				WHERE
					Name = :methodScopeAccount.Name
				LIMIT 1
			];
		}
	}
}
