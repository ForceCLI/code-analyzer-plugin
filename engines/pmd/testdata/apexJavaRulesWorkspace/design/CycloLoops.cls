public class CycloLoops {
    public void noCondition(Integer a) {
        for (;;) {
            if (a > 1 && a < 5) {
                break;
            }
        }
        if (a == 1) { a = 2; }
        if (a == 2) { a = 3; }
        if (a == 3) { a = 4; }
        if (a == 4) { a = 5; }
        if (a == 5) { a = 6; }
        if (a == 6) { a = 7; }
        if (a == 7) { a = 8; }
        if (a == 8) { a = 9; }
    }
    public void ternaryInit(Integer a, Boolean b, Boolean c) {
        for (Integer i = (b && c || b) ? 1 : 2; i < a; i++) {
            a--;
        }
        if (a == 1) { a = 2; }
        if (a == 2) { a = 3; }
        if (a == 3) { a = 4; }
        if (a == 4) { a = 5; }
        if (a == 5) { a = 6; }
    }
}
