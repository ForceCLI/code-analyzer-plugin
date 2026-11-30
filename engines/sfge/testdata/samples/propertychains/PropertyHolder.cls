public with sharing class PropertyHolder {
	public Integer size {
		get {
			if (size == null) {
				size = [SELECT Id FROM Account WHERE Name = 'size'].size();
			}
			return size;
		}
		private set;
	}

	public static PropertyHolder shared {
		get {
			if (shared == null) {
				shared = new PropertyHolder();
				List<Contact> owners = [SELECT LastName FROM Contact LIMIT 1];
			}
			return shared;
		}
		private set;
	}
}
