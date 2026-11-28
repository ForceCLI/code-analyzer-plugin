public with sharing class CsrfController {
    public CsrfController() {
        insert new Account(Name = 'a');
    }

    {
        update [SELECT Id FROM Contact LIMIT 1];
    }

    static {
        delete [SELECT Id FROM Lead LIMIT 1];
    }

    public void init() {
        upsert new Account(Name = 'b');
    }

    public void INIT(Integer x) {
        undelete [SELECT Id FROM Account LIMIT 1 ALL ROWS];
    }

    public void other() {
        insert new Account(Name = 'c');
    }

    @IsTest
    static void init(String s) {
        insert new Account(Name = 'd');
    }

    public class Inner {
        public Inner() {
            insert new Contact(LastName = 'e');
        }
    }

    @SuppressWarnings('PMD.ApexCSRF')
    public class Suppressed {
        public Suppressed() {
            insert new Contact(LastName = 'f');
        }
    }

    public class NoDml {
        public NoDml() {
            Integer i = 0;
        }
    }
}
