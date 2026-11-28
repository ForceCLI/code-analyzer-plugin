public with sharing class Loops {
    public void loops(List<Account> accounts) {
        for (Account a : [SELECT Id FROM Account]) {
            update a;
            Database.insert(new Contact());
            Approval.process(null);
            Messaging.sendEmail(new List<Messaging.SingleEmailMessage>());
            Messaging.renderStoredEmailTemplate(null, null, null);
            System.enqueueJob(null);
            System.schedule('a', 'b', null);
            System.scheduleBatch(null, 'c', 1);
            Schema.getGlobalDescribe();
            System.Schema.describeSObjects(new List<String>{'Account'});
            List<List<SObject>> s = [FIND 'x' RETURNING Account];
            System.debug('not limited');
        }
        for (Integer i = 0; i < 2; i++) {
            insert new Account();
        }
        Integer j = 0;
        while (j < 2) {
            delete accounts;
            j++;
        }
        do {
            undelete accounts;
            merge accounts[0] accounts[1];
            upsert accounts;
        } while (j < 0);
        insert accounts;
        Schema.getGlobalDescribe();
    }

    public Account first() {
        for (Integer i = 0; i < 2; i++) {
            return [SELECT Id FROM Account LIMIT 1];
        }
        return null;
    }

    public void suppressed() {
        while (true) {
            insert new Account(); // NOPMD
        }
    }

    public void nestedClassInLoop() {
        for (Account a : new List<Account>()) {
            Object o = new Inner();
        }
    }

    public class Inner {
        public void run() {
            for (Integer i = 0; i < 1; i++) {
                List<Contact> c = Database.query('SELECT Id FROM Contact');
            }
        }
    }
}
