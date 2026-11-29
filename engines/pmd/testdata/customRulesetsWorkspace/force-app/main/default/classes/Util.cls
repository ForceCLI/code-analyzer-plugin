public class Util {
    public Integer count;
    private String name;

    public void go() {
        String foo = 'a';
        String bar = 'b';
        String baz = 'c';
        System.debug('no level');
        System.debug(LoggingLevel.INFO, 'info');
        System.debug(LoggingLevel.FINEST, 'finest');
        for (Account a : [SELECT Id FROM Account]) {
            List<Contact> cs = [SELECT Id FROM Contact WHERE AccountId = :a.Id];
            Schema.DescribeSObjectResult d = Account.SObjectType.getDescribe();
            Schema.getGlobalDescribe();
        }
        if (foo == bar) {
        }
        try {
            insert new Account();
        } catch (Exception e) {
        }
    }

    public void quiet() {
        System.debug(LoggingLevel.WARN, 'warn');
    }

    public Integer add(Integer a, Integer b, Integer c, Integer d) {
        return a + b + c + d;
    }

    public class Helper {
        public void x() {
        }
    }
}
