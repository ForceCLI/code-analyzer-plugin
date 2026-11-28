public with sharing class CsrfQueueable implements Queueable {
    public CsrfQueueable() {
        insert new Account(Name = 'a');
    }

    public void execute(QueueableContext ctx) {
    }
}
