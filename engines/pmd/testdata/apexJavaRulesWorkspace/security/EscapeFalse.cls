public class EscapeFalse {
    public void a(Account acc, String message) {
        acc.addError(message, false);
        acc.addError('Literal only', false);
        acc.addError(message + acc.Name, false);
        acc.addError(message, true);
        acc.addError(message);
        acc.Name.addError(message, FALSE);
    }
}
