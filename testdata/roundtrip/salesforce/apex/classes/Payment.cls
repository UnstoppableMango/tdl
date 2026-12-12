public class Payment {
    public enum Kind { Cash, Card }
    public Kind kind;
    public Card card;
    public class Card { public String digits; }
}
