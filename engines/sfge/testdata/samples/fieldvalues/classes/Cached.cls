global with sharing class Cached {
	private static Boolean loaded {
		get {
			if (loaded == null) {
				loaded = false;
				insert new Account(Name = 'loading');
			}
			return loaded;
		}
		set;
	}
	global static void readTwice() {
		if (loaded) {
			insert new Contact(LastName = 'loaded');
		}
	}
}
