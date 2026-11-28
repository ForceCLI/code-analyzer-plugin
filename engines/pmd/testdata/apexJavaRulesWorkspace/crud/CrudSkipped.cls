@IsTest
private class CrudSkipped {
    @IsTest
    static void testInsert() {
        insert new Account(Name = 'x');
    }
}
