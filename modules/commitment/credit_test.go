package commitment

import (
	"strings"
	"testing"
)

func creditPeriod(t *testing.T, adjustments ...Adjustment) Period {
	t.Helper()
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	lines := []Line{used("l1", "acct-a", "60", "0", "100"), used("l2", "acct-b", "25", "0", "50"), unused("l3", "15", "0")}
	lines[0].Usage, lines[1].Usage = "u1", "u2"
	if _, err := r.RecordPeriod("ws", "c1", "2026-03", 1, Facts{Recurring: "100", Amortized: "0", Lines: lines, Adjustments: adjustments}); err != nil {
		t.Fatal(err)
	}
	return sealed(t, r, "c1", "2026-03", 1)
}

func credited(policy AllocationPolicy, customer string) AllocationPolicy {
	policy.CreditCustomer = customer
	return policy
}

func TestACreditOnALine(t *testing.T) {
	p := creditPeriod(t, credit("k5", PartRecurring, "5", "l1"))
	a, err := Allocate(p, accounts(), bear(BearMSP, ""))
	if err != nil {
		t.Fatal(err)
	}
	v := a.View()
	if v.Label != AllocationLblV2 || v.Customers[0].UsedRecurring != "60" || v.Customers[0].CreditRecurring != "5" || v.Customers[0].Savings != "45" ||
		len(v.Credits) != 1 || v.Credits[0].Customer != "A" || v.UnattributedCreditRec != "0" {
		t.Fatalf("view: %+v", v)
	}
	at, _ := Sell(a, []SalePolicy{costPlus("A", "0", false), costPlus("B", "0", false)})
	if at.Charges[0].Exact != "55" {
		t.Fatalf("A before the fee: %s", at.Charges[0].Exact)
	}
	if got := sell(t, p, bear(BearMSP, ""), costPlus("A", "0.1", false), costPlus("B", "0.1", false)); got != "A=60.5 B=27.5 | total 88 cost 95 recovered 0 result -7 below true priced true" {
		t.Fatalf("sale: %s", got)
	}
	if got := sell(t, p, bear(BearMSP, ""), share("A", "0.5"), share("B", "0.5")); got != "A=77.5 B=37.5 | total 115 cost 95 recovered 0 result 20 below false priced true" {
		t.Fatalf("savings with a credit: %s", got)
	}
}

func TestAnUnlinedCreditIsUnattributed(t *testing.T) {
	p := creditPeriod(t, credit("k5", PartRecurring, "5", ""), credit("k2", PartAmortized, "0", ""))
	a, _ := Allocate(p, accounts(), bear(BearMSP, ""))
	v := a.View()
	if v.UnattributedCreditRec != "5" || v.UnattributedCreditAm != "0" || v.Credits[1].Customer != "" || v.Customers[0].CreditRecurring != "0" {
		t.Fatalf("unattributed: %+v", v)
	}
	if got := sell(t, p, bear(BearMSP, ""), costPlus("A", "0.1", false), costPlus("B", "0.1", false)); got != "A=66 B=27.5 | total 93.5 cost 95 recovered 0 result -1.5 below true priced true" {
		t.Fatalf("an unattributed credit is not passed on: %s", got)
	}
	settled := credited(bear(BearMSP, ""), "B")
	b, _ := Allocate(p, accounts(), settled)
	if b.View().Customers[1].CreditRecurring != "5" || b.View().UnattributedCreditRec != "0" || b.View().CreditCustomer != "B" {
		t.Fatalf("a policy naming the credit bearer: %+v", b.View())
	}
	if got := sell(t, p, settled, costPlus("A", "0.1", false), costPlus("B", "0.1", false)); got != "A=66 B=22 | total 88 cost 95 recovered 0 result -7 below true priced true" {
		t.Fatalf("settled: %s", got)
	}
	if b.View().PolicyDigest != printed("commitment_allocation_policy_v2", "alloc", "1", BearMSP, "", "B") || a.View().PolicyDigest != printed("commitment_allocation_policy_v1", "alloc", "1", BearMSP, "") {
		t.Fatal("policy digests")
	}
	if _, err := Allocate(p, accounts(), credited(bear(BearMSP, ""), "b b")); kind(err) != "invalid" {
		t.Fatal("a credit bearer form")
	}
	_, plain := example(t)
	if c, _ := Allocate(plain, accounts(), credited(bear(BearMSP, ""), "B")); c.View().Label != AllocationLblV2 {
		t.Fatal("a credit bearer alone makes the allocation v2")
	}
	r := exchanged(t)
	if _, err := r.RecordPeriod("ws", "c1", "2026-06", 1, monthly("c1", "o", "0", "", swap(AdjustExchangeOut, "x", "300", "c2"))); err != nil {
		t.Fatal(err)
	}
	put(t, r, "c2", "2026-06", 1, monthly("c2", "i", "10", "", swap(AdjustExchangeIn, "x", "300", "c1"), refund("r1", "5")))
	d, _ := Allocate(sealed(t, r, "c2", "2026-06", 1), accounts(), bear(BearMSP, ""))
	if v := d.View(); v.Label != AllocationLbl || len(v.Credits) != 0 || v.UnattributedCreditRec != "0" || v.Customers[0].UsedAmortized != "10" {
		t.Fatalf("an exchange and a refund are not credits: %+v", v)
	}
}

func TestCreditHolds(t *testing.T) {
	for name, check := range map[string]struct {
		adjustments []Adjustment
		policy      AllocationPolicy
		attribution Attribution
		hold        string
	}{
		"a credit above the line's customer":    {[]Adjustment{credit("k", PartRecurring, "60.01", "l1")}, bear(BearMSP, ""), accounts(), HoldCreditExceedsUse},
		"credits that add above the use":        {[]Adjustment{credit("k", PartRecurring, "30", "l1"), credit("j", PartRecurring, "30.01", "")}, credited(bear(BearMSP, ""), "A"), accounts(), HoldCreditExceedsUse},
		"an amortized credit without amortized": {[]Adjustment{credit("k", PartAmortized, "1", "l1")}, bear(BearMSP, ""), accounts(), HoldCreditExceedsUse},
		"a credit bearer without use":           {[]Adjustment{credit("k", PartRecurring, "1", "")}, credited(bear(BearMSP, ""), "Z"), accounts(), HoldCreditExceedsUse},
		"a credit equal to the use":             {[]Adjustment{credit("k", PartRecurring, "60", "l1")}, bear(BearMSP, ""), accounts(), ""},
		"a used line without attribution":       {[]Adjustment{credit("k", PartRecurring, "1", "l1")}, bear(BearMSP, ""), Attribution{ID: "attr", Version: "1", Mappings: accounts().Mappings[:1]}, HoldAccountNotAttributed},
	} {
		p := creditPeriod(t, check.adjustments...)
		a, err := Allocate(p, check.attribution, check.policy)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		v := a.View()
		if v.Hold != check.hold || (check.hold != "" && (len(v.Customers) != 0 || len(v.Credits) != 0)) {
			t.Errorf("%s: %q %+v", name, v.Hold, v)
		}
		if check.hold != "" {
			if _, err := Sell(a, nil); kind(err) != "invalid" {
				t.Errorf("%s: a held allocation is sold", name)
			}
		}
	}
}

func recoveredPeriod(t *testing.T, recovered []string) (*Registry, Period) {
	t.Helper()
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	if len(recovered) > 0 {
		approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: recovered})
	}
	write(t, r, "c1", "2026-03", 1, "20", "150", used("l1", "acct-a", "10", "100", "150"), used("l2", "acct-b", "10", "50", "80"))
	return r, sealed(t, r, "c1", "2026-03", 1)
}

func TestRecoveredCustomersPerVersion(t *testing.T) {
	_, p := recoveredPeriod(t, []string{"A"})
	a, err := Allocate(p, accounts(), bear(BearMSP, ""))
	if err != nil {
		t.Fatal(err)
	}
	v := a.View()
	if v.Label != AllocationLblV2 || strings.Join(v.RecoveredCustomers, ",") != "A" || v.Customers[0].Recovered != "100" || v.Customers[1].Recovered != "0" {
		t.Fatalf("view: %+v", v)
	}
	shared := a.View()
	shared.RecoveredCustomers[0] = "Z"
	if a.View().RecoveredCustomers[0] != "A" {
		t.Fatal("a view shares its recovered customers")
	}
	s, _ := Sell(a, []SalePolicy{costPlus("A", "0", false), costPlus("B", "0", false)})
	if charges(s) != "A=10 B=60 | total 70 cost 70 recovered 100 result 0 below false priced true" || s.Charges[0].Recovered != "100" || s.Charges[1].Recovered != "" || s.Label != SaleLblV2 {
		t.Fatalf("A's amortized part is left out and B's is charged: %s %+v", charges(s), s.Charges)
	}
	held, _ := Sell(a, []SalePolicy{share("A", "0.5"), share("B", "0.5")})
	if held.Charges[0].Hold != HoldRecoveredWithSavingsShare || held.Charges[1].Hold != "" || held.Charges[1].Amount != "70" {
		t.Fatalf("savings share: %+v", held.Charges)
	}
	_, plain := recoveredPeriod(t, nil)
	b, _ := Allocate(plain, accounts(), bear(BearMSP, ""))
	if b.View().Label != AllocationLbl || len(b.View().RecoveredCustomers) != 0 {
		t.Fatal("no recovered customers keeps v1")
	}
	if got := sell(t, plain, bear(BearMSP, ""), costPlus("A", "0", false), costPlus("B", "0", false)); got != "A=110 B=60 | total 170 cost 170 recovered 0 result 0 below false priced true" {
		t.Fatalf("without recovered customers: %s", got)
	}
}

func TestRecoveredCustomerVersionForms(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	base := Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice"}
	for name, recovered := range map[string][]string{"twice": {"A", "A"}, "form": {"a a"}, "too many": {"A", "B", "C", "D", "E"}} {
		v := base
		v.RecoveredCustomers = recovered
		if _, err := r.ProposeVersion("ws", "c1", v); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	v := base
	v.RecoveredCustomers = []string{"B", "A"}
	proposed, err := r.ProposeVersion("ws", "c1", v)
	if err != nil || strings.Join(proposed.RecoveredCustomers, ",") != "A,B" {
		t.Fatalf("sorted: %+v %v", proposed, err)
	}
	if proposed.Digest != printed("commitment_version_v2", "ws", "c1", "2", "2026-03-01", "payer-1", ScopePayerShared, "0", "2026-12-31", TermActive, "", "alice", "2", "A", "B") {
		t.Fatal("the version print with recovered customers")
	}
	other := v
	other.RecoveredCustomers = []string{"A"}
	if _, err := r.ProposeVersion("ws", "c1", other); kind(err) != "conflict" {
		t.Fatalf("another list: %v", err)
	}
	proposed.RecoveredCustomers[0] = "Z"
	if listed, _ := r.Versions("ws", "c1"); listed.Versions[1].RecoveredCustomers[0] != "A" {
		t.Fatal("a view shares its list")
	}
}

func TestARoundingDifferenceIsRecordedAndBounded(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	write(t, r, "c1", "2026-03", 1, "0.015", "0", used("l1", "acct-a", "0.005", "0", "1"), used("l2", "acct-b", "0.005", "0", "1"), used("l3", "acct-c", "0.005", "0", "1"))
	p := sealed(t, r, "c1", "2026-03", 1)
	three := Attribution{ID: "attr", Version: "1", Mappings: []Mapping{{Account: "acct-a", Customer: "A"}, {Account: "acct-b", Customer: "B"}, {Account: "acct-c", Customer: "C"}}}
	a, _ := Allocate(p, three, bear(BearMSP, ""))
	s, err := Sell(a, []SalePolicy{costPlus("A", "0", false), costPlus("B", "0", false), costPlus("C", "0", false)})
	if err != nil || s.ExactTotal != "0.015" || s.RoundedTotal != "0" || s.Total != "0" || s.RoundingDifference != "-0.015" || s.Label != SaleLbl {
		t.Fatalf("difference: %+v %v", s, err)
	}
	up, _ := Sell(a, []SalePolicy{{Customer: "A", ID: "s", Version: "1", Method: MethodCostPlus, Fee: "0", Mode: "ceiling"}, costPlus("B", "0", false)})
	if up.RoundingDifference != "0" || up.ExactTotal != "0.01" || up.Total != "0.01" {
		t.Fatalf("one up, one down and one held: %+v", up)
	}
	_, example := example(t)
	b, _ := Allocate(example, accounts(), bear(BearMSP, ""))
	if s, _ := Sell(b, []SalePolicy{costPlus("A", "0.1", false), costPlus("B", "0.1", false)}); s.RoundingDifference != "0" || s.ExactTotal != "93.5" || s.RoundedTotal != "93.5" {
		t.Fatalf("an exact sale: %+v", s)
	}
}

func TestAllocationAndSaleDigests(t *testing.T) {
	_, p := example(t)
	pins := map[string][2]string{
		BearMSP:         {"261484989e6f16490855cd06389ab32e654a59b4e3d5dcb7278418960a963e5c", "cac70cc8ba7c9ddb8a373a8faa79f935c024708a4239a59c34860ac290bd5e9f"},
		BearProRataUsed: {"0f059d5a07cbcc5cfa8249cbd3606cd23c4c41c2ae22cdca5284731bfe955f1a", "0b749c8f82f39351d1587dddccd1fcb814195b7fcf7903397ab568a5e34c0cde"},
		BearCustomer:    {"f8cf810615a85d613f1366c047d177e7a037e55afbdd2de6ed041ec9ea97518f", "fc8fa158eef7e88c84622dc28fbc71406288b6f87bc87766fcb2cf62d080b031"},
	}
	for bearing, pin := range pins {
		customer := ""
		if bearing == BearCustomer {
			customer = "A"
		}
		a, _ := Allocate(p, accounts(), bear(bearing, customer))
		s, _ := Sell(a, []SalePolicy{costPlus("A", "0.1", true), share("B", "0.5")})
		if a.View().Digest != pin[0] || s.Digest != pin[1] || a.View().Label != AllocationLbl || s.Label != SaleLbl {
			t.Errorf("%s: the v1 bytes of main changed: %s %s", bearing, a.View().Digest, s.Digest)
		}
	}
	credited := creditPeriod(t, credit("k5", PartRecurring, "5", "l1"))
	a, _ := Allocate(credited, accounts(), bear(BearMSP, ""))
	base := a.View()
	seen := map[string]string{allocationDigest(base): "base"}
	for name, change := range map[string]func(*AllocationView){
		"recovered customers": func(v *AllocationView) { v.RecoveredCustomers = []string{"A"} },
		"credit customer":     func(v *AllocationView) { v.CreditCustomer = "B" },
		"customer credit rec": func(v *AllocationView) { v.Customers[0].CreditRecurring = "4" },
		"customer credit am":  func(v *AllocationView) { v.Customers[0].CreditAmortized = "1" },
		"customer recovered":  func(v *AllocationView) { v.Customers[0].Recovered = "1" },
		"credit source":       func(v *AllocationView) { v.Credits[0].Source = "k6" },
		"credit part":         func(v *AllocationView) { v.Credits[0].Part = PartAmortized },
		"credit amount":       func(v *AllocationView) { v.Credits[0].Amount = "6" },
		"credit customer of a credit": func(v *AllocationView) {
			v.Credits[0].Customer = ""
		},
		"unattributed credit rec": func(v *AllocationView) { v.UnattributedCreditRec = "1" },
		"unattributed credit am":  func(v *AllocationView) { v.UnattributedCreditAm = "1" },
		"no credits":              func(v *AllocationView) { v.Credits = nil },
		"the v1 label":            func(v *AllocationView) { v.Label = AllocationLbl },
	} {
		v := base
		v.Customers = append([]CustomerPart{}, base.Customers...)
		v.Credits = append([]CreditPart{}, base.Credits...)
		change(&v)
		got := allocationDigest(v)
		if earlier, ok := seen[got]; ok {
			t.Errorf("%s has the digest of %s", name, earlier)
		}
		seen[got] = name
	}
	s, _ := Sell(a, []SalePolicy{costPlus("A", "0.1", false), costPlus("B", "0.1", false)})
	sale := s
	seenSales := map[string]string{saleDigest(sale): "base"}
	for name, change := range map[string]func(*Sale){
		"charge recovered": func(s *Sale) { s.Charges[0].Recovered = "1" },
		"exact total":      func(s *Sale) { s.ExactTotal = "1" },
		"rounded total":    func(s *Sale) { s.RoundedTotal = "1" },
		"difference":       func(s *Sale) { s.RoundingDifference = "1" },
		"the v1 label":     func(s *Sale) { s.Label = SaleLbl },
	} {
		changed := sale
		changed.Charges = append([]Charge{}, sale.Charges...)
		change(&changed)
		got := saleDigest(changed)
		if earlier, ok := seenSales[got]; ok {
			t.Errorf("%s has the digest of %s", name, earlier)
		}
		seenSales[got] = name
	}
	view := a.View()
	view.Credits[0].Amount = "999"
	view.RecoveredCustomers = append(view.RecoveredCustomers, "Z")
	if again := a.View(); again.Credits[0].Amount != "5" || len(again.RecoveredCustomers) != 0 {
		t.Fatal("a view shares its lists")
	}
}

func TestTheStepFourSourceHasNoFloatingPointOrComments(t *testing.T) {
	for _, file := range []string{"recovery.go", "allocate.go", "sell.go"} {
		body := readSource(file)
		if body == "" {
			t.Fatalf("%s not read", file)
		}
		for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
			if strings.Contains(body, word) {
				t.Errorf("%s contains %q", file, word)
			}
		}
	}
}
