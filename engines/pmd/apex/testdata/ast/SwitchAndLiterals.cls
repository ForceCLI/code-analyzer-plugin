public class Sw {
	void m(Integer x, Object o) {
		switch on x {
			when 1, -2 { }
			when 3L { }
			when else { }
		}
		switch on o {
			when Account a { }
			when null { }
		}
		Map<String, Integer> mm = new Map<String, Integer>{'a' => 1};
		Integer[] arr = new Integer[]{1, 2};
		Integer[] arr2 = new Integer[5];
		Decimal d = 0.0000001;
		Double dd = 1.5d;
		Double de = 12345678.5d;
		Long l = 10L;
		Boolean b = TRUE;
		Account acc = new Account(Name = 'x', Phone = '1');
	}
}
