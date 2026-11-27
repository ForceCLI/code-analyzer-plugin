public with sharing class ReceiverService {
	public void one() {
		insert new Account(Name = 'one');
	}
	public void two() {
		insert new Contact(LastName = 'two');
	}
	public void three() {
		insert new Lead(Company = 'three');
	}
	public void four() {
		insert new Opportunity(Name = 'four');
	}
	public void five() {
		insert new Case(Subject = 'five');
	}
}
