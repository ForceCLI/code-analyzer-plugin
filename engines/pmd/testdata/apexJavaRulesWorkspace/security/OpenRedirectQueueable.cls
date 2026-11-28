public class OpenRedirectQueueable implements Queueable {
    public void execute(QueueableContext ctx) {}
    public PageReference a(String target) {
        return new PageReference(target);
    }
}
