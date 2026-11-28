@Foo
public with sharing class BadAnnotations {
    @Bar
    public String field;

    @Baz
    public String prop { get; set; }

    @Qux @AuraEnabled
    public void method() {
    }

    @AuraEnabled
    public String good;

    @isTest
    static void lowerCaseKnown() {
    }

    @Unknown
    public enum Color { RED }

    @Unknown2
    public interface Shape {
    }

    @SuppressWarnings('PMD.AvoidNonExistentAnnotations') @Ignored
    public void suppressed() {
    }

    @JsonAccess(serializable='always')
    public class Payload {
        @Mystery
        public Integer n;
    }
}
