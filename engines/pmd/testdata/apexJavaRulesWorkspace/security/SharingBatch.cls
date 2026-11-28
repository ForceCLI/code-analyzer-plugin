global class SharingBatch implements Database.Batchable<SObject> {
    global Database.QueryLocator start(Database.BatchableContext bc) { return Database.getQueryLocator('SELECT Id FROM Account'); }
    global void execute(Database.BatchableContext bc, List<SObject> scope) { update scope; }
    global void finish(Database.BatchableContext bc) {}
}
