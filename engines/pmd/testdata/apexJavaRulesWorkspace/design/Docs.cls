/**
 * Documented class.
 */
public class Docs {
    public Integer undocumentedField;

    /**
     * @description has no main description before the tag
     */
    public Integer documentedProperty { get; set; }

    public String undocumentedProperty { get; set; }

    /**
     * Adds numbers.
     * @param a the first
     * @param c not a parameter
     * @return the sum
     */
    public Integer add(Integer a, Integer b) {
        return a + b;
    }

    /**
     * Returns nothing.
     * @return nothing
     */
    public void nothing() {}

    /**
     * Returns something without saying so.
     */
    global String something() { return ''; }

    /**
     *
     * @param x the value
     */
    public void noDescription(Integer x) {}

    /** One line description */
    public void oneLine() {}

    /***/
    public void empty() {}

    public void missing() {}

    private void hidden() {}

    protected void guarded() {}

    public override String toString() { return ''; }

    @IsTest
    public static void aTest() {}

    public Docs() {}

    public class InnerUndocumented {
        public void inner() {}
    }

    /**
     * Interface.
     */
    public interface Documented {
        Integer value();
    }
}
