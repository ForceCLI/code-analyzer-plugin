global with sharing class Entry {
	global void passCatchVariable() {
		try {
			Integer i = 1;
		} catch (Exception e) {
			Recorder.save(e);
		}
	}

	global void passCastCatchVariable() {
		try {
			Integer i = 1;
		} catch (Exception e) {
			Recorder.save((Exception) e);
		}
	}

	global void collectCatchVariable() {
		Recorder recorder = new Recorder();
		try {
			Integer i = 1;
		} catch (Exception e) {
			recorder.add(e);
		}
		recorder.log();
	}

	global void passProperty(Summary s, String id) {
		Recorder.saveName(id, s.name);
	}

	global void passField(Summary s, String id) {
		Recorder.saveName(id, s.label);
	}

	global void passPropertyCopiedToLocal(Summary s, String id) {
		String n = s.name;
		Recorder.saveName(id, n);
	}
}
