global with sharing class PanelController {
	global Boolean isEditMode;
	private Account record = new Account(Name = null);
	global PanelController() {
		isEditMode = false;
	}
	global void save() {
		if (isEditMode) {
			insert new Account(Name = 'edit');
		}
		if (record.Name != null) {
			insert new Contact(LastName = 'named');
		}
		isEditMode = true;
		finish();
	}
	private void finish() {
		if (isEditMode) {
			insert new Lead(Company = 'finished');
		}
	}
}
