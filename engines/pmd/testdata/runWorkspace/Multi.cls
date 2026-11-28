public class Multi {
    void a() {
        if (true) {
        } // NOPMD the violation begins on the line before
        if (true) { // NOPMD
        }
        if (true) { /* NOPMD in a block comment */ }
        if (true) { } //NOPMD
        if (true) { } // nopmd
    }
}
