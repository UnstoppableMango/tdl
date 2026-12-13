/** A line of an order. */
public class Line {
    public String sku;
    public Integer quantity;
    public List<Decimal> prices;
    public Payment payment;
}
