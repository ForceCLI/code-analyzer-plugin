public with sharing class EndOfLineController {
	public PageReference save() {
		insert new Account(Name = 'end of line');
		return null;
	}
	public void refresh() {
		insert new Account(Name = 'refresh');
	}
}
