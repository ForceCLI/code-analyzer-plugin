trigger AssertTrigger on Account (before insert) {
    Integer unusedInTrigger = 1;
    for (Account a : Trigger.new) {
        Integer x = 2;
        System.assert(a != null);
    }
}
