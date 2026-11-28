trigger T on Account (before insert) {
    for (Account a : Trigger.new) if (a.Name == null) a.Name = 'x';
    while (false) System.debug('x');
}
