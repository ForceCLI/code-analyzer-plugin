public class FieldsLate {
    Integer first;
    public Integer prop { get; set; }
    Integer afterProperty;
    public void m() {}
    Integer afterMethod, alsoAfterMethod;
    {
        first = 1;
    }
    Integer afterBlock;
    public class Inner {
        public void n() {}
        Integer innerLate;
    }
    Integer afterInner;
}
