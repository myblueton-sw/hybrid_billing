package normalize

type Model string

const (
	CostModel  Model = ""
	SaleCharge Model = "sale_charge"
)

func (m Model) known() bool { return m == CostModel || m == SaleCharge }

func (m Model) holds(cost CostKind) bool {
	if m == SaleCharge {
		return cost == Sale
	}
	return cost.target()
}

const (
	ProviderFeed    = "provider_original"
	ProFormaFeed    = "pro_forma"
	DistributorFeed = "distributor_sales"
)

func (m Model) feeds(feed string) bool {
	switch feed {
	case ProFormaFeed, DistributorFeed:
		return m == SaleCharge
	case ProviderFeed:
		return m == CostModel
	case "":
		return m == CostModel
	}
	return false
}

func SaleChargeTarget() Target {
	return Target{ID: "sale_charge_v1", Model: SaleCharge, CostCurrency: "currency", PeriodStart: "charge_start", PeriodEnd: "charge_end", Fields: []Field{
		{Name: "sale_amount", Kind: Cost, Cost: Sale, Format: true, Billing: true},
		{Name: "currency", Kind: Currency, Format: true, Billing: true},
		{Name: "seller", Kind: Text, Format: true, Billing: true},
		{Name: "buyer", Kind: Text, Format: true, Billing: true},
		{Name: "document_number", Kind: Text, Format: true, Billing: true},
		{Name: "charge_start", Kind: Time, Format: true},
		{Name: "charge_end", Kind: Time, Format: true},
	}}
}
