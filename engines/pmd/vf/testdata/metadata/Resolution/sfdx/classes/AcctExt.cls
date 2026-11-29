public class AcctExt {
    public AcctExt(ApexPages.StandardController c) {}
    public Integer myInt { get; set; }
    public String myString { get; set; }
    public InnerC getInner() { return null; }
    public class InnerC {
        public Integer getCount() { return 1; }
    }
}
