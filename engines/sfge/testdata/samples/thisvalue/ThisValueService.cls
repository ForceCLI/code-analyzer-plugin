public with sharing class ThisValueService {
	public List<Account> rows() {
		return [SELECT Name FROM Account];
	}

	public ThisValueService self() {
		return this;
	}

	public void runWithThis() {
		new Runner(this).run();
	}

	public void runWithNew() {
		new Runner(new ThisValueService()).run();
	}

	public void callThroughLocal() {
		ThisValueService s = this;
		s.rows();
	}

	public class Runner {
		ThisValueService service;

		public Runner(ThisValueService s) {
			this.service = s;
		}

		public void run() {
			service.rows();
		}
	}
}
