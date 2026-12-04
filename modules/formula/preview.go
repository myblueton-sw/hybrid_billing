package formula

import "github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"

type Preview struct {
	Set      Set
	Print    string
	Digest   string
	Findings []Finding
}

func Prepare(profile decimal.Profile, limits Limits, textBytes int, text string) (Preview, *SyntaxError, error) {
	set, failure, err := Parse(profile, limits, textBytes, text)
	if err != nil || failure != nil {
		return Preview{}, failure, err
	}
	copied, structural := structure(profile, limits, set)
	if structural != nil {
		return Preview{Findings: structural}, nil, nil
	}
	printed := Print(copied)
	_, findings, err := compile(profile, limits, copied)
	if err != nil {
		return Preview{}, nil, err
	}
	return Preview{Set: copied, Print: printed, Digest: contentDigest(copied), Findings: append([]Finding{}, findings...)}, nil, nil
}
