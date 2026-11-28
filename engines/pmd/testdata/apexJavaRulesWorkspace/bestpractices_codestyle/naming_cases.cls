@isTest
public abstract class naming_cases {
    public static final Integer badConstant = 1;
    public static final Integer GOOD_CONSTANT = 1;
    final Integer Final_Field = 1;
    static Integer Static_Field;
    Integer Instance_Field, goodField;
    @auraenabled public String auraField;
    @AURAENABLED
    public Integer BadProperty { get; set; }
    public static Integer Static_Property { get; set; }
    public enum colors { red, GREEN }
    public interface inner_interface {}
    public class inner_class {}
    @isTEST static void Test_Method() {}
    public static void Static_Method(final Integer Final_Param, Integer Bad_Param) {
        final Integer Final_Local = 1;
        Integer Bad_Local = 2;
    }
    public void Instance_Method() {}
    public override String toString() { return ''; }
    public naming_cases() {}
    @unknownAnnotation void x() {}
    @SuppressWarnings('PMD.MethodNamingConventions')
    public void Suppressed_Method() {}
    public void Nopmd_Method() {} // NOPMD
}
