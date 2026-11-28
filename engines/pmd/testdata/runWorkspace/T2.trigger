trigger T2 on Account (before update) {
    Account a = Trigger.old[0];
    Account b = Trigger.new[1]; // NOPMD
}
