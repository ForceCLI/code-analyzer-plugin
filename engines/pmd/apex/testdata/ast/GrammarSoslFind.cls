public class SoslFind {
void m() { List<List<SObject>> r = [FIND :q IN NAME FIELDS RETURNING Account(Name) WITH NETWORK = 'x' LIMIT :l]; }
}
