public with sharing class CrudConstructorDml {
    public CrudConstructorDml(Account a) {
        Database.insert(a);
    }

    public CrudConstructorDml() {
        checkAccount();
    }

    private void checkAccount() {
        Boolean b = Schema.sObjectType.Account.isCreateable();
    }
}
