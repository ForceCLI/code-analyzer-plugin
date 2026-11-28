public with sharing class Queries {
    public void queries() {
        List<Account> a = [SELECT Id FROM Account];
        List<Account> b = [SELECT Id FROM Account WHERE Name = 'x'];
        List<Account> c = [SELECT Id FROM Account LIMIT 10];
        List<Account> d = [SELECT Id, (SELECT Id FROM Contacts WHERE LastName = 'y') FROM Account];
        List<Account> e = [SELECT Id, (SELECT Id FROM Contacts) FROM Account LIMIT 5];
        List<List<SObject>> f = [FIND 'x' IN ALL FIELDS RETURNING Account];
        List<List<SObject>> g = [FIND 'x' IN ALL FIELDS RETURNING Account LIMIT 5];
        List<List<SObject>> h = [FIND 'x' IN ALL FIELDS RETURNING Account(Id WHERE Name = 'z')];
        List<Account> i = [SELECT Id, Somewhere__c FROM Account];
        List<Account> j = [SELECT Id FROM Account]; // NOPMD
        Integer k = [SELECT COUNT() FROM Account];
    }
}
