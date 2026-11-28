public with sharing class Queries {
    public void soql() {
        String name = 'x';
        String q = 'SELECT Id FROM Account WHERE Name = :name';
        List<Account> a = Database.query(q);
        Integer lim = 5;
        Database.query('SELECT Id FROM Contact LIMIT :  lim');
        String term = 'abc';
        List<List<SObject>> r = [FIND :term IN ALL FIELDS RETURNING Account];
        Integer notUsed;
        Integer usedInRef = 3;
        String s = String.valueOf(usedInRef);
        Integer UPPER = 1;
        lower = upper;
    }
    Integer lower;
}
