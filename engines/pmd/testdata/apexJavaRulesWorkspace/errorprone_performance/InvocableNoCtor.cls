global with sharing class InvocableNoCtor {
    @InvocableVariable
    global String name;

    global InvocableNoCtor(String name) {
        this.name = name;
    }

    public InvocableNoCtor() {
    }
}
