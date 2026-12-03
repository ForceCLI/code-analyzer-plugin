public class GrammarWhenQualified {
	void m(System.LoggingLevel level, Integer i) {
		switch on level {
			when System.LoggingLevel.DEBUG, System.LoggingLevel.FINE {}
			when ERROR, (WARN) {}
			when ((INFO)) {}
			when else {}
		}
		switch on i {
			when 1, -2, (3) {}
			when ((-4)) {}
			when else {}
		}
	}
}
