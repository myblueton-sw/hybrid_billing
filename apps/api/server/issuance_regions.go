package server

import _ "time/tzdata"

func (s *Server) sampleCurrency() string {
	if s.cfg.SampleInvoiceCurrency != "" {
		return s.cfg.SampleInvoiceCurrency
	}
	return "USD"
}

type invoiceRegion struct {
	Code, Currency, Zone string
	Scale                int
}

func selfRegion(currency string) (invoiceRegion, bool) {
	switch currency {
	case "USD":
		return invoiceRegion{"US", "USD", "UTC", 2}, true
	case "KRW":
		return invoiceRegion{"KR", "KRW", "Asia/Seoul", 0}, true
	case "AED":
		return invoiceRegion{"AE", "AED", "Asia/Dubai", 2}, true
	case "SAR":
		return invoiceRegion{"SA", "SAR", "Asia/Riyadh", 2}, true
	}
	return invoiceRegion{}, false
}

func (v invoiceRegion) matches(spec financialConfigurationSpec) bool {
	return v.Code != "" && spec.Mode == selfMode && spec.Profile == selfProfile && spec.Region == v.Code && spec.Tax == "synthetic-tax" && spec.Zone == v.Zone
}

func selfCurrencyScale(currency string) (int, bool) {
	v, ok := selfRegion(currency)
	return v.Scale, ok
}
