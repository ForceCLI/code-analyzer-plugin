public with sharing class CrudSchemaOnly {
    public void m(Account a) {
        if (Schema.sObjectType.isAccessible()) {
            insert a;
        }
    }

    public void n(Contact c) {
        insert c;
    }
}
