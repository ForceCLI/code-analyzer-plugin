@isTest(SeeAllData=true)
private class UnitTests {
    @IsTest
    static void noMessages() {
        System.assert(true);
        System.assertEquals(1, 1);
        System.assertNotEquals(1, 2);
        Assert.areEqual(1, 1);
        Assert.areNotEqual(1, 2);
        Assert.isTrue(true);
        Assert.isFalse(false);
        Assert.isNull(null);
        Assert.isNotNull(1);
        Assert.isInstanceOfType(1, Integer.class);
        Assert.isNotInstanceOfType(1, String.class);
        Assert.fail();
        SYSTEM.ASSERT(false);
        System.assert(foo(System.assertEquals(1, 2)));
    }

    @IsTest
    static void withMessages() {
        System.assert(true, 'm');
        Assert.fail('m');
        System.runAs(new User()) {
            Integer used = 1;
            System.assertEquals(used, 1, 'm');
        }
    }

    static testMethod void oldStyle() {
        Integer unused = 1;
        System.System.assert(true, 'm');
    }

    @IsTest(seeAllData='TRUE')
    static void seeAll() {
        customAssert(1);
    }

    @IsTest(SeeAllData=false)
    static void noSeeAll() {
        Assert.isTrue(true, 'm');
    }

    static Integer foo(Object o) { return 1; }
    static void customAssert(Integer i) {}

    private class NotATest {
        void m() { System.assert(true); }
        @IsTest static void t() {}
    }

    @IsTest
    private class NestedTest {
        @IsTest static void t() { System.assert(true); }
    }
}
