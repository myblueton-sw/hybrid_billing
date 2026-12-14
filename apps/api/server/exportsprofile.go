package server

import "github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"

func exportsProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "hb-export", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 18, ResultScale: 4, IntermediateDigits: 60}
}

func exportsDecimalProfile() (decimal.Profile, error) { return decimal.NewProfile(exportsProfile()) }

func exportsTotalProfile() (decimal.Profile, error) {
	spec := exportsProfile()
	spec.InputIntegerDigits = spec.ResultIntegerDigits
	return decimal.NewProfile(spec)
}

func exportCanonical(text string) (string, bool) {
	profile, err := exportsDecimalProfile()
	if err != nil {
		return "", false
	}
	value, err := decimal.Parse(profile, text)
	if err != nil {
		return "", false
	}
	return value.String(), true
}

func exportTotalCanonical(text string) (string, bool) {
	profile, err := exportsTotalProfile()
	if err != nil {
		return "", false
	}
	value, err := decimal.Parse(profile, text)
	if err != nil {
		return "", false
	}
	return value.String(), true
}

func exportSum(values []string) (string, bool) {
	wide, err := exportsTotalProfile()
	if err != nil {
		return "", false
	}
	total, err := decimal.Parse(wide, "0")
	for _, text := range values {
		if err != nil {
			return "", false
		}
		var value decimal.Decimal
		if value, err = decimal.Parse(wide, text); err == nil {
			total, err = decimal.Add(wide, total, value)
		}
	}
	if err != nil {
		return "", false
	}
	return total.String(), true
}
