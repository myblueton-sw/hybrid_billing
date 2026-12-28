package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const focusExport = "focus-1.2-export"

var awsFocusColumns = []string{"x_Discounts", "x_Operation", "x_ServiceCode"}

type focusSource struct {
	target  normalize.Target
	entries []normalize.Entry
	profile decimal.Profile
}

func focusProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "focus-exact", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 90}
}

func newFocusSource(normal *normalize.Registry, inputs *intake.Registry) (focusSource, error) {
	profile, err := decimal.NewProfile(focusProfile())
	if err != nil {
		return focusSource{}, err
	}
	target, entries, err := normalize.ContractMapping(focus.Contract12(), focus.Digest12)
	if err != nil {
		return focusSource{}, err
	}
	if target.ID != focusTarget {
		return focusSource{}, normalize.ErrInvalid
	}
	target.Profile = profile.ID()
	if err := normal.AddProfile(profile); err != nil {
		return focusSource{}, err
	}
	if err := inputs.AddProfile(profile); err != nil {
		return focusSource{}, err
	}
	if err := normal.DeclareTarget(target); err != nil {
		return focusSource{}, err
	}
	return focusSource{target: target, entries: entries, profile: profile}, nil
}

func (p *normalizedCharges) targetFor(sourceVersion string) normalize.Target {
	if sourceVersion == focusUsage15 {
		return p.usage15.target
	}
	if sourceVersion == focusExport {
		return p.focus.target
	}
	return p.target
}

func (p *normalizedCharges) declarable(key normalize.MappingKey) bool {
	return syntheticMapping(key) && key.Target != "" && key.Target == p.targetFor(key.SourceVersion).ID
}

func (p *normalizedCharges) profileFor(sourceVersion string) (decimal.Profile, string) {
	if sourceVersion == focusUsage15 {
		return p.usage15.profile, usageProfile15
	}
	if sourceVersion == focusExport {
		return p.focus.profile, p.focus.profile.ID()
	}
	return p.sourceProfile, ""
}

func (p *normalizedCharges) declaredEntries(sourceVersion string) []normalize.Entry {
	if sourceVersion == focusExport {
		return append([]normalize.Entry(nil), p.focus.entries...)
	}
	if sourceVersion == focusUsage15 {
		return append([]normalize.Entry(nil), p.usage15.entries...)
	}
	return syntheticCloudEntries(p.target)
}

func billingCost(target normalize.Target) string {
	for _, field := range target.Fields {
		if field.Kind == normalize.Cost && field.Billing {
			return field.Name
		}
	}
	return ""
}

func (p *normalizedCharges) amountFor(sourceVersion, text string) (string, error) {
	profile, _ := p.profileFor(sourceVersion)
	value, err := decimal.Parse(profile, text)
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

func (p *normalizedCharges) sumRecords(sourceVersion string, records []intake.Record) (map[string]string, error) {
	profile, _ := p.profileFor(sourceVersion)
	sums := map[string]decimal.Decimal{}
	for _, record := range records {
		amount, err := decimal.Parse(profile, record.Amount)
		if err != nil {
			return nil, err
		}
		total, seen := sums[record.Currency]
		if !seen {
			sums[record.Currency] = amount
			continue
		}
		if sums[record.Currency], err = decimal.Add(profile, total, amount); err != nil {
			return nil, err
		}
	}
	out := make(map[string]string, len(sums))
	for currency, total := range sums {
		out[currency] = total.String()
	}
	return out, nil
}

func (p *normalizedCharges) profileNamed(id string) (decimal.Profile, bool) {
	switch id {
	case "", p.sourceProfile.ID():
		return p.sourceProfile, true
	case usageProfile15:
		return p.usage15.profile, p.usageRow15 != nil
	case p.focus.profile.ID():
		return p.focus.profile, true
	}
	return decimal.Profile{}, false
}

func (p *normalizedCharges) artifactProfile(workspace string, records []intake.ManifestRecord) (decimal.Profile, error) {
	named := ""
	for i, record := range records {
		held, err := p.intake.Artifact(workspace, record.Artifact)
		if err != nil || i > 0 && held.Spec.Profile != named {
			return decimal.Profile{}, errCandidateInvalid
		}
		named = held.Spec.Profile
	}
	profile, known := p.profileNamed(named)
	if !known {
		return decimal.Profile{}, errCandidateInvalid
	}
	return profile, nil
}

func focusContractDigest() string { return focus.Digest12 }

func (p *normalizedCharges) ignorableColumns(sourceVersion string) map[string]bool {
	out := map[string]bool{}
	if sourceVersion != focusExport {
		return out
	}
	for _, name := range append(focus.Columns12(), awsFocusColumns...) {
		out[name] = true
	}
	for _, entry := range p.focus.entries {
		delete(out, entry.Source)
	}
	return out
}

func (p *normalizedCharges) registerUsage15() error {
	spec := focusProfile()
	spec.ID = usageProfile15
	profile, err := decimal.NewProfile(spec)
	if err != nil {
		return err
	}
	target, entries, err := normalize.ContractMapping(focus.Usage15(), focus.UsageDigest15)
	if err != nil || target.ID != focusTarget15 || target.Subset == nil || target.Subset.SpecCommit != focus.SpecCommit15 {
		return normalize.ErrInvalid
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Source
	}
	layout, err := focus.UsageLayout15(names)
	if err != nil {
		return err
	}
	target.Profile = profile.ID()
	if err = p.normal.AddProfile(profile); err != nil {
		return err
	}
	if err = p.intake.AddProfile(profile); err != nil {
		return err
	}
	if err = p.normal.DeclareTarget(target); err != nil {
		return err
	}
	p.usage15 = focusSource{target: target, entries: entries, profile: profile}
	p.usageRow15 = layout.CheckRow
	return nil
}

func usage15Mapping() string {
	return pyDigest(map[string]any{"source": focusEvidenceSource, "contract": focus.UsageDigest15, "structure": focus.Digest15, "target": focusTarget15})
}

var monthDecimal, _ = decimal.NewProfile(focusProfile())

type monthAmount struct{ decimal.Decimal }

func parseMonthAmount(text string) (monthAmount, error) {
	v, err := decimal.Parse(monthDecimal, text)
	return monthAmount{v}, err
}

func (m monthAmount) plus(value monthAmount) (monthAmount, error) {
	v, err := decimal.Add(monthDecimal, m.Decimal, value.Decimal)
	return monthAmount{v}, err
}
