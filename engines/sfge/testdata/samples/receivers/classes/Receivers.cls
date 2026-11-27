global with sharing class Receivers {
	private static ReceiverService lazySvc {
		get {
			if (lazySvc == null) {
				lazySvc = new ReceiverService();
			}
			return lazySvc;
		}
		set;
	}
	private static ReceiverService fieldSvc;
	private static ReceiverService initSvc = new ReceiverService();
	private ReceiverService inst;
	public Receivers() {
		inst = new ReceiverService();
	}
	global void viaLazyProperty() {
		lazySvc.one();
	}
	global void viaUnassignedStaticField() {
		fieldSvc.two();
	}
	global void viaInitializedStaticField() {
		initSvc.three();
	}
	global void viaInstanceField() {
		inst.four();
	}
	global void viaParameter(ReceiverService p) {
		p.five();
	}
	global static void setField() {
		fieldSvc = new ReceiverService();
	}
}
