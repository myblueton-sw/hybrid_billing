package cloudsetup

import contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"

func Embedded() (*Rules, error) {
	return Parse(contracts.Rules(), contracts.Guides())
}
