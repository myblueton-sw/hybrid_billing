package server

import "github.com/myblueton-sw/hybrid_billing/modules/normalize"

func (p *normalizedCharges) declareAdopted(workspace string, key normalize.MappingKey, expected uint64, entries []normalize.Entry) (uint64, error) {
	number, err := p.normal.DeclareRecordedMapping(key, expected, entries)
	if err != nil {
		return number, err
	}
	return number, p.seedAdoption(workspace, key, number)
}
