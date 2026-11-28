public class Supp {
    public void a() {
        try { insert new Account(); } catch (Exception e) { } // NOPMD
        try { insert new Account(); } catch (Exception e) { }
        if (true) { }
    }
    @SuppressWarnings('PMD.EmptyCatchBlock')
    public void b() {
        try { insert new Account(); } catch (Exception e) { }
        if (true) { }
    }
    @SuppressWarnings('PMD.EmptyIfStmt, PMD.EmptyCatchBlock')
    public void c() {
        try { insert new Account(); } catch (Exception e) { }
        if (true) { }
    }
    @SuppressWarnings('all')
    public void d() {
        if (true) { }
    }
    @SuppressWarnings('pmd')
    public void e() {
        if (true) { }
    }
}
