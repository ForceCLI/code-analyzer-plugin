public with sharing class InvocablePrivateCtor {
    @InvocableVariable
    public String name { get; set; }

    private InvocablePrivateCtor() {
    }

    public InvocablePrivateCtor(String name) {
        this.name = name;
    }

    public class Request {
        @InvocableVariable
        public Integer count;

        public Request(Integer count) {
            this.count = count;
        }
    }

    public class Fine {
        @InvocableVariable
        public Integer count;
    }
}
