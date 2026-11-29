public with sharing class Repeated {
    public static Integer first(List<Account> accounts) {
        Integer total = 0;
        for (Account a : accounts) {
            total += a.NumberOfEmployees;
        }
        return total;
    }
    public static Integer second(List<Account> ACCOUNTS) {
        Integer total = 0;
        for (Account a : accounts) {
            total += a.NumberOfEmployees;
        }
        return total;
    }
    // CPD-OFF
    public static Integer third(List<Account> accounts) {
        Integer total = 0;
        for (Account a : accounts) {
            total += a.NumberOfEmployees;
        }
        return total;
    }
    // CPD-ON
    public static String greeting = 'Hello 😀 world';
    public static Integer fourth(List<Account> accounts) {
        Integer total = 0;
        for (Account a : accounts) {
            total += a.NumberOfEmployees;
        }
        return total;
    }
}
