@IsTest
private class SharingTest {
    @IsTest static void t() { insert new Account(Name = 'x'); }
    class Inner { void a() { upsert new Account(); } }
}
