public class GrammarSignedWhenAndMergeAccess {
	void longs(Long x) {
		switch on x {
			when -5L, +6L, 7L {
			}
			when else {
			}
		}
	}

	void integers(Integer x) {
		switch on x {
			when - -5, +-6, +7, -8 {
			}
			when else {
			}
		}
	}

	void merges(Account a, Account b) {
		merge as user a b;
		merge as system a.clone() b;
		merge a b;
	}
}
