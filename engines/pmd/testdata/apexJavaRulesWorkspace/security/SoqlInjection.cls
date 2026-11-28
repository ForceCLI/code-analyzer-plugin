public class SoqlInjection {
    String fieldName = 'Name';
    String baseQuery = 'SELECT Id FROM Account';
    public void a(String name, Integer count, Id recordId, Schema.SObjectType objType) {
        Database.query('SELECT Id FROM Account WHERE Name = \'' + name + '\'');
        Database.query('SELECT Id FROM Account LIMIT ' + count);
        Database.query('SELECT Id FROM Account WHERE Id = \'' + recordId + '\'');
        Database.query('SELECT Id FROM ' + objType);
        Database.query('SELECT ' + fieldName + ' FROM Account');
        String escaped = String.escapeSingleQuotes(name);
        Database.query('SELECT Id FROM Account WHERE Name = \'' + escaped + '\'');
        Database.query('SELECT Id FROM Account WHERE Name = \'' + String.escapeSingleQuotes(name) + '\'');
        String q = 'SELECT Id FROM Account WHERE Name = \'' + name + '\'';
        Database.query(q);
        String safeQ = 'SELECT Id FROM Account WHERE Name = \'' + escaped + '\'';
        Database.query(safeQ);
        String literalQ = 'select Id from Contact';
        Database.query(literalQ);
        Database.countQuery('SELECT COUNT() FROM Account WHERE Name LIKE \'%' + name + '%\'');
        Database.query(baseQuery + ' WHERE Name = :name');
        String joined = 'SELECT Id FROM Account WHERE Id IN (' + String.join(new List<String>{name}, ',') + ')';
        Database.query('SELECT Id FROM Account WHERE Id IN (\'' + String.join(ids(), '\',\'') + '\')');
        Database.query(q + ' LIMIT 1'); // NOPMD
    }
    List<String> ids() { return new List<String>(); }
}
