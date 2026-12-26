/**
 * A customer, as a REST callout returns it.
 */
public class Customer {
    public String name { get; set; }
    // Kept as a plain field.
    public Integer visits;
    public List<Address> addresses { set; get; }
    public Address billing { get; set; }
}
