public with sharing class Selector {
	private Boolean forEdit = false;
	public Selector(Boolean forEdit) {
		this.forEdit = forEdit;
	}
	public void selectAll() {
		if (this.forEdit) {
			insert new Account(Name = 'for edit');
		} else {
			insert new Contact(LastName = 'for read');
		}
	}
}
