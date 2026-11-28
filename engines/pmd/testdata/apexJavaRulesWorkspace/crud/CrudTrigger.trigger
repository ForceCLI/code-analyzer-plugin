trigger CrudTrigger on Account (before insert) {
    insert new Contact(LastName = 'x');
    List<Contact> contacts = [SELECT Id FROM Contact];
}
