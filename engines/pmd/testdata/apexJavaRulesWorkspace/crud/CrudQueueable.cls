public with sharing class CrudQueueable implements Queueable {
    public void execute(QueueableContext context) {
        insert new Account(Name = 'x');
    }
}
