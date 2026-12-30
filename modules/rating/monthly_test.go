package rating

import "testing"

func TestMonthlyServiceFee(t *testing.T) {
	fee := Rule{ID: "monthly-fee", Level: Contract, Type: MonthlyFee, Amount: "50"}
	makePolicy := func(extra ...Rule) (*Compiled, error) {
		return Compile(profileOf(t, 12, 4, 14), testLimits(), policy(append([]Rule{byDefault(PassThrough, nil)}, extra...)...))
	}
	c, err := makePolicy(fee)
	if err != nil {
		t.Fatal(err)
	}
	for _, period := range []Period{{"2027-12-01", "2028-01-01"}, {"2028-01-01", "2028-02-01"}, {"2028-02-01", "2028-03-01"}} {
		out, err := c.RateIn(period, []Line{cost("a", "100"), cost("b", "10")})
		if err != nil || out.Total != "160" || len(out.Charges) != 3 || len(out.Covered) != 0 || out.Charges[2].Line != "" {
			t.Fatal(err, out)
		}
	}
	for _, period := range []Period{{}, {"x", "2028-01-01"}, {"2028-02-01", "2028-02-29"}, {"2028-12-01", "2029-01-02"}, {"2028-01-02", "2028-02-01"}, {"2028-01-01", "2028-03-01"}} {
		if _, err := c.RateIn(period, nil); err == nil {
			t.Fatal(period)
		}
	}
	other := fee
	other.ID = "other"
	if _, err := makePolicy(fee, other); err == nil {
		t.Fatal("duplicate")
	}
	for _, amount := range []string{"0", "-10", "0.1"} {
		fee.Amount = amount
		if _, err := makePolicy(fee); err == nil {
			t.Fatal(amount)
		}
	}
}
