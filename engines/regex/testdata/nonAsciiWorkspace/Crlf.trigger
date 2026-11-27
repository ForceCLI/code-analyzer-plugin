trigger T on Account (before insert) {   


    for (Account a : Trigger.new) { Limits.getHeapSize(); }
}
