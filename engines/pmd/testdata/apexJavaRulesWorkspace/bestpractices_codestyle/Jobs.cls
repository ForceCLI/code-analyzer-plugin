public class Jobs implements Queueable {
    public void execute(QueueableContext ctx) {
        Integer n = 1;
    }
    public void execute(QueueableContext ctx, Integer extra) {}
    public class WithFinalizer implements queueable {
        public void Execute(queueablecontext c) {
            System.attachFinalizer(new F());
        }
    }
    public class F implements Finalizer {
        public void execute(FinalizerContext c) {}
    }
}
