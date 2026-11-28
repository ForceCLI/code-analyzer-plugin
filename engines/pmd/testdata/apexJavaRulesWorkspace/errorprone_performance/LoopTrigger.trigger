trigger LoopTrigger on Account (before insert) {
    for (Account a : Trigger.new) {
        insert new Contact(LastName = a.Name);
    }
}
