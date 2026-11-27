global with sharing class KnownValues {
	public enum Action { CREATE, REMOVE }
	global static void constantBranch() {
		Boolean flag = false;
		if (flag) {
			insert new Account(Name = 'never');
		}
		String s = '';
		if (s == null) {
			delete [SELECT Id FROM Account];
		}
		insert new Contact(LastName = 'always');
	}
	global static void constantArgument() {
		execute(Action.CREATE);
	}
	global static void unknownArgument(Action a) {
		execute(a);
	}
	global static void endsInThrow() {
		insert new Account(Name = 'before');
		throw new IllegalArgumentException('x');
	}
	global static void ternarySwitch(String action) {
		String text = (String.isBlank(action) ? '' : action.toLowerCase());
		switch on (text) {
			when 'create' {
				insert new Account(Name = 'create');
			}
			when else {
				insert new Account(Name = 'other');
			}
		}
	}
	static void execute(Action a) {
		switch on a {
			when CREATE {
				insert new Opportunity(Name = 'create');
			}
			when REMOVE {
				delete [SELECT Id FROM Opportunity];
			}
		}
	}
}
