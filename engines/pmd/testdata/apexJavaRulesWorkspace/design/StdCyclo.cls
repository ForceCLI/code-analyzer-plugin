public class StdCyclo {
    Integer initial = 1 > 0 ? 1 : 2;
    public interface Shape {
        Integer area();
    }
    public enum Color { RED, GREEN }
    public Integer busy(Integer a) {
        try {
            for (Integer i = 0; i < a; i++) {
                if (a > 1) { a--; } else { a++; }
                do { a--; } while (a > 10);
            }
            for (Integer x : new List<Integer>()) {
                while (x > 0) { x--; }
            }
            Boolean b = a > 2 && (a > 3 ? true : false);
            a = a > 4 ? 5 : 6;
            if (a == 7) { a = 8; }
            if (a == 9) { a = 10; }
            if (a == 11) { a = 12; }
        } catch (Exception e) {
            a = 0;
        }
        return a;
    }
}
