public with sharing class HardcodedIds {
    public static final String ACCOUNT_ID = '001000000000001';
    public static final String VALID18 = '001A0000006Vm9rIAC';
    public static final String INVALID18 = '001A0000006Vm9rAAA';
    public static final String LOWER = '00a5x00000AbCdE';
    public static final String TOO_SHORT = '00100000000001';
    public static final String NOT_ZERO = '001111111111111';
    public static final String WITH_NEWLINE = '001000000000001\n';
    public static final String WITH_SPACE = '001000000000001 ';
    public String noPmd = '001000000000002'; // NOPMD

    public void query() {
        List<Account> a = [SELECT Id FROM Account WHERE Id = '001000000000003'];
        Id x = Id.valueOf('003000000000004');
    }
}
