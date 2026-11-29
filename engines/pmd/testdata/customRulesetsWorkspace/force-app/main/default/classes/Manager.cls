public with sharing class Manager {
    public void run() {
        Schema.DescribeSObjectResult r = Account.SObjectType.getDescribe(SObjectDescribeOptions.DEFAULT);
        Integer i = 0;
        while (i < 3) {
            i++;
            Database.query('SELECT Id FROM Account');
        }
    }
}
