public with sharing class CrudDml {
    public void insertUnchecked() {
        Account a = new Account(Name = 'x');
        insert a;
        update a;
        upsert a;
        delete a;
        undelete a;
        merge a a;
    }

    public void insertInline() {
        insert new Account(Name = 'y');
        insert new Contact();
        insert new List<Account>{ new Account(Name = 'z') };
        insert new List<Contact>();
    }

    public void insertChecked() {
        if (Schema.sObjectType.Account.isCreateable() && Schema.sObjectType.Account.isUpdateable()) {
            Account a = new Account(Name = 'x');
            insert a;
            upsert a;
        }
    }

    public void describeChecked(Contact c) {
        if (Contact.sObjectType.getDescribe().isDeletable()) {
            delete c;
        }
        if (Contact.getSObjectType().getDescribe().isUpdateable()) {
            update c;
        }
        merge c c;
    }

    public void runModes(Account a) {
        insert as user a;
        update as system a;
        Database.insert(a, AccessLevel.USER_MODE);
        Database.update(a, System.AccessLevel.SYSTEM_MODE);
        Database.insert(a);
        Database.upsert(a);
        Database.delete(a);
        Database.undelete(a);
        Database.merge(a, a);
        Database.insertAsync(a);
        Database.updateImmediate(a);
        Database.deleteAsync(a);
    }

    public void lists(List<Account> accounts, List<List<Contact>> nested) {
        insert accounts;
        update nested;
    }
}
