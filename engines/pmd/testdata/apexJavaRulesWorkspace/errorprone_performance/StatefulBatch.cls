public with sharing class StatefulBatch implements Database.Batchable<SObject>, Database.Stateful {
    private List<Database.SaveResult> saveResults;
    private Database.UpsertResult upsertResult;
    private transient Database.DeleteResult transientResult;
    private static Database.MergeResult staticResult;
    private Map<Id, database.leadconvertresult> converts;
    private Database.Error error;
    public Database.EmptyRecycleBinResult binResult { get; set; }

    public Database.QueryLocator start(Database.BatchableContext ctx) {
        return Database.getQueryLocator('SELECT Id FROM Account');
    }

    public void execute(Database.BatchableContext ctx, List<SObject> scope) {
        Database.SaveResult local;
    }

    public void finish(Database.BatchableContext ctx) {
    }

    public class Inner {
        private Database.SaveResult innerResult;
    }
}
