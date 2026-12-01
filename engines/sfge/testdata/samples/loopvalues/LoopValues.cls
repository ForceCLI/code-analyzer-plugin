global with sharing class LoopValues {
	public enum Level { READ_LEVEL, WRITE_LEVEL }
	public class Validator {
		Set<Level> levels;
		public Validator(Set<Level> levels) {
			this.levels = levels;
		}
		public void run() {
			if (levels.contains(Level.READ_LEVEL)) {
				List<Opportunity> rows = [SELECT StageName FROM Opportunity];
			}
		}
	}
	global static void emptyStaticMapThenType() {
		Describer.describe('Account');
		Describer.typeOf('Contact');
	}
	global static void assignedInLoop(List<String> names) {
		Describer.describe('Account');
		for (String n : names) {
			Describer.typeOf(n);
		}
	}
	global static void repeatedWithoutLookup() {
		Describer.typeOf('Account');
		Describer.describe('Contact');
		Describer.describe('Lead');
	}
	global static void setLiteralContains() {
		Set<Level> levels = new Set<Level>{ Level.READ_LEVEL };
		if (levels.contains(Level.WRITE_LEVEL)) {
			List<Account> rows = [SELECT Name FROM Account];
		}
		if (levels.contains(Level.READ_LEVEL)) {
			List<Contact> rows = [SELECT LastName FROM Contact];
		}
	}
	global static void enumSetThroughConstructor() {
		Validator v = new Validator(new Set<Level>{ Level.READ_LEVEL });
		v.run();
	}
}
