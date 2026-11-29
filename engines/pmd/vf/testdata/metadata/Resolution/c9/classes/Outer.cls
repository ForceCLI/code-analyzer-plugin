public with sharing class Outer {
    public Outer(ApexPages.StandardController c) {}
    public Decimal amount { get; private set; }
    public String getLabel() { return 'x'; }
    public interface Shape {
        Integer getSides();
    }
    public class Square implements Shape {
        public Integer getSides() { return 4; }
        public Boolean isSquare() { return true; }
    }
    public Time getStart() { return null; }
    public List<String> getNames() { return null; }
    public Map<String, Integer> getCounts() { return null; }
}
