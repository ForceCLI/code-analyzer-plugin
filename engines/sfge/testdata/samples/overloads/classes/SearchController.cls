public with sharing class SearchController {
	public String summary {get; set;}

	public SearchController() {
		String q = ApexPages.currentPage()
			.getParameters()
			.get('q');
		List<Account> found = Database.query('SELECT Id, Name FROM Account WHERE Name = \'' + q + '\'');
		summary = found.size() + ' accounts';
	}

	public PageReference logVisit() {
		insert new Task(Subject = 'Visited');
		return null;
	}

	public void notifyPartner() {
		System.debug(summary);
	}
}
