public class SharingNone {
    public List<Account> a() { return [SELECT Id FROM Account]; }
    public void b(Account acc) { insert acc; update acc; }
    public class InnerWith {
        void c() { delete [SELECT Id FROM Contact]; }
    }
    public with sharing class InnerShared {
        void d() { Database.query('SELECT Id FROM Lead'); }
    }
}
