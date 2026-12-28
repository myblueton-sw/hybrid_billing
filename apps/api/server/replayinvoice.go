package server

import (
	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"reflect"
	"sort"
	"strings"
	"time"
)

func (s *Server) replayFile(c chargeCandidate) (demoload.DatasetFile, bool) {
	var empty demoload.DatasetFile
	if s == nil || !s.demoSignIn() || s.cfg.replay == nil || s.demoLoad.view().State != demoLoadDone {
		return empty, false
	}
	in := c.Envelope.Input
	d, _, err := s.cfg.replay.Project(s.demoLoad.started)
	if err != nil || in.Workspace != SampleWorkspace || in.SourceMode != "synthetic" || in.FX != nil || c.Envelope.FXResult != nil || c.Envelope.Result.Currency != "USD" || in.Normalized.Contract.CustomerID != in.Customer {
		return empty, false
	}
	for _, f := range d.Files {
		if f.Account.Customer != in.Customer || f.Label() != in.Normalized.Binding.Period || f.Account.Provider != in.Normalized.Binding.Provider || len(in.Lines) != len(f.ReplayLines) {
			continue
		}
		expected := map[string]demoload.ReplayLine{}
		for _, row := range f.ReplayLines {
			expected[row.SKU] = row
		}
		for _, l := range in.Lines {
			row, ok := expected[l.SKU]
			cost, e := parseBillRunAmount(l.Cost)
			billed, b := parseBillRunAmount(row.Billed)
			if !ok || e != nil || b != nil || l.Currency != "USD" || cost.String() != billed.String() {
				return empty, false
			}
			delete(expected, l.SKU)
		}
		return f, len(expected) == 0
	}
	return empty, false
}

func replayNet(c chargeCandidate, f demoload.DatasetFile) ([]rating.Charge, string, bool) {
	return replayCharges(c, f, false)
}

func replayCharges(c chargeCandidate, f demoload.DatasetFile, bundle bool) ([]rating.Charge, string, bool) {
	in, res := c.Envelope.Input, c.Envelope.Result
	if len(res.Charges) != len(in.Lines)+1 || len(in.Policy.Rules) != 2 || len(res.Excluded) != 0 || len(res.NotSold) != 0 || res.Quantum != "0.01" {
		return nil, "", false
	}
	var key, percent string
	for _, row := range f.ReplayLines {
		if row.Discount != "" {
			if key != "" {
				return nil, "", false
			}
			key, percent = row.SKU, row.Discount
		}
	}
	rule := in.Policy.Rules[1]
	if key == "" || rule.Level != rating.SKU || rule.Key != key || rule.ID != "contract-discount" || len(rule.Discounts) != 1 || rule.Discounts[0] != (rating.Discount{Percent: percent}) {
		return nil, "", false
	}
	ids := map[string]string{}
	for _, line := range in.Lines {
		ids[line.ID] = line.SKU
	}
	var rows []rating.Charge
	var discount billRunAmount
	index := -1
	for _, ch := range res.Charges {
		amount, err := parseBillRunAmount(ch.Amount)
		if err != nil || amount.scale > 2 {
			return nil, "", false
		}
		if ch.Kind == rating.DiscountCharge {
			if ch.Rule != rule.ID || ch.Line != "" || discount.unscaled != nil || amount.unscaled.Sign() >= 0 {
				return nil, "", false
			}
			discount = amount
			continue
		}
		valid := ch.Kind == rating.Rated && amount.unscaled.Sign() > 0
		if bundle && ch.Rule == in.Policy.Rules[0].ID {
			valid = ch.Kind == rating.Rated && amount.unscaled.Sign() >= 0 || ch.Kind == rating.PassedAtCost && amount.unscaled.Sign() <= 0
		}
		if !valid || ids[ch.Line] == "" || ch.Rule != rule.ID && ch.Rule != in.Policy.Rules[0].ID {
			return nil, "", false
		}
		if ch.Rule == rule.ID {
			if index != -1 || ids[ch.Line] != key {
				return nil, "", false
			}
			index = len(rows)
		}
		rows = append(rows, ch)
		delete(ids, ch.Line)
	}
	if index < 0 || len(ids) != 0 || discount.unscaled == nil {
		return nil, "", false
	}
	amount, _ := parseBillRunAmount(rows[index].Amount)
	net := amount.plus(discount, 1)
	if net.unscaled.Sign() <= 0 {
		return nil, "", false
	}
	rows[index].Amount = net.String()
	if !previewTotal(rows, res.Total) {
		return nil, "", false
	}
	return rows, discount.String(), true
}

func replayWithoutMonthly(c chargeCandidate, fee rating.Charge) (chargeCandidate, bool) {
	total, err := parseBillRunAmount(c.Envelope.Result.Total)
	n, err2 := parseBillRunAmount(fee.Amount)
	if err != nil || err2 != nil || n.unscaled.Sign() <= 0 {
		return chargeCandidate{}, false
	}
	policy := &c.Envelope.Input.Policy
	var rules []rating.Rule
	for _, r := range policy.Rules {
		if r.Type != rating.MonthlyFee {
			rules = append(rules, r)
		}
	}
	policy.Rules = rules
	result := &c.Envelope.Result
	var rows []rating.Charge
	for _, row := range result.Charges {
		if row != fee {
			rows = append(rows, row)
		}
	}
	result.Charges = rows
	result.Total = total.plus(n, -1).String()
	return c, true
}

func (s *Server) replayERP(c chargeCandidate) chargeCandidate {
	if s != nil && s.issuanceDemo() && len(c.Envelope.Result.Netted) > 0 {
		return demoNetted(c)
	}
	if fee, ok := monthlyCharge(c); ok {
		if _, found := s.replayFile(c); !found {
			return s.replayUsageERP(c)
		}
		stripped, valid := replayWithoutMonthly(c, fee)
		if !valid {
			return chargeCandidate{}
		}
		projected := s.replayUsageERP(stripped)
		if projected.Envelope.Input.ID == "" {
			return chargeCandidate{}
		}
		c.Envelope.Input.Lines = projected.Envelope.Input.Lines
		c.Envelope.Input.Normalized.Rows = projected.Envelope.Input.Normalized.Rows
		c.Envelope.Result.Charges = append(projected.Envelope.Result.Charges, fee)
		return c
	}
	return s.replayUsageERP(c)
}

func (s *Server) replayUsageERP(c chargeCandidate) chargeCandidate {
	if s.replayAccess() {
		in := c.Envelope.Input
		if in.Customer == "sample-le-north" || in.Customer == "demo-fintech" {
			f, ok := s.replayFile(c)
			if !ok {
				return chargeCandidate{}
			}
			return replayBundle(c, f)
		}
	}
	if f, ok := s.replayFile(c); ok {
		if rows, _, ok := replayNet(c, f); ok {
			c.Envelope.Result.Charges = rows
		}
	}
	return c
}

func replayBundle(c chargeCandidate, f demoload.DatasetFile) chargeCandidate {
	in := &c.Envelope.Input
	period := f.Label()
	account, contract, candidate := "north-aws", "sample-contract-01", "focus-"+period+"-candidate"
	if in.Customer == "demo-fintech" {
		account, contract, candidate = "fintech-azure", "demo-contract-fintech", "demo-"+period+"-fintech-azure-candidate"
	} else if in.Customer != "sample-le-north" {
		return chargeCandidate{}
	}
	if f.Account.Key != account || f.Account.Customer != in.Customer || in.ID != candidate || in.Normalized.Contract.ContractID != contract || in.Normalized.Binding.Contract != contract || len(in.Lines) != len(in.Normalized.Rows) || len(in.Lines) != len(f.ReplayLines) || len(in.Lines) > financialDocumentLimit {
		return chargeCandidate{}
	}
	if _, _, ok := replayCharges(c, f, true); !ok {
		return chargeCandidate{}
	}
	total, err := parseBillRunAmount(c.Envelope.Result.Total)
	if err != nil || total.unscaled.Sign() <= 0 {
		return chargeCandidate{}
	}
	lines := map[string]bool{}
	for _, l := range in.Lines {
		if !validRequestID(l.ID) || lines[l.ID] {
			return chargeCandidate{}
		}
		lines[l.ID] = true
	}
	keys := []string{}
	seen := map[normalize.RowKey]bool{}
	for _, r := range in.Normalized.Rows {
		k := r.Key
		if !lines[r.Line] || seen[k] || !validRequestID(k.Key) || !(k.Kind == normalize.EventKeys && k.Document == "" || k.Kind == normalize.LocatorKeys && validRequestID(k.Document)) {
			return chargeCandidate{}
		}
		delete(lines, r.Line)
		seen[k] = true
		id, err := normalizedDigest(k)
		if err != nil {
			return chargeCandidate{}
		}
		keys = append(keys, id)
	}
	sort.Strings(keys)
	key, err := normalizedDigest(struct {
		Workspace, Customer, Account, Contract, Period string
		Sources                                        []string
	}{in.Workspace, in.Customer, f.Account.ID, contract, period, keys})
	if err != nil {
		return chargeCandidate{}
	}
	in.Lines = []rating.Line{{ID: key, Currency: "USD"}}
	in.Normalized.Rows = []normalizedRowOrigin{{Line: key, Key: normalize.RowKey{Kind: normalize.EventKeys, Key: key}}}
	c.Envelope.Result.Charges = []rating.Charge{{Line: key, Rule: "monthly-bundle", Kind: rating.Rated, Amount: total.String()}}
	return c
}

type replayRecipient struct {
	user, login, customer, contract, account, name, provider, number, percent string
}

var replayRecipients = []replayRecipient{
	{SampleMember, MemberLogin, "demo-media", "demo-contract-media", "media-oci", "Demo Media Group", "Oracle", "MEDIA", "10"},
	{"sample-member-north", "north@example.invalid", "sample-le-north", "sample-contract-01", "north-aws", "North Holdings", "AWS", "NORTH", "3"},
	{"sample-member-fintech", "fintech@example.invalid", "demo-fintech", "demo-contract-fintech", "fintech-azure", "Demo Fintech Ltd.", "Azure", "FINTECH", "5"},
	{"sample-member-retail", "retail@example.invalid", "demo-retail", "demo-contract-retail", "retail-gcp", "Demo Retail Co.", "Google Cloud", "RETAIL", "4"},
}

func (s *Server) replayPortal(user string) (map[string]any, bool) {
	var recipient replayRecipient
	for _, r := range replayRecipients {
		if r.user == user {
			recipient = r
			break
		}
	}
	if recipient.user == "" {
		return nil, false
	}
	return s.replayStatement(recipient, "")
}

func (s *Server) replayStatement(recipient replayRecipient, document string) (map[string]any, bool) {
	contract := recipient.contract
	empty := []portalInvoice{}
	page := map[string]any{"recipient": recipient.name, "invoices": empty, "expires_in": 60, "demo": true}
	if s.demoLoad.view().State != demoLoadDone {
		return page, true
	}
	d, _, err := s.cfg.replay.Project(s.demoLoad.started)
	if err != nil || !s.closingUsable() {
		return nil, false
	}
	period := d.Chargeable().Format("2006-01")
	_, refs, stale, err := s.billRunTargetCandidates(SampleWorkspace, contract, period)
	if err != nil || len(stale) > 0 || len(refs) != 1 {
		return nil, false
	}
	ref := refs[0]
	c := ref.view
	f, ok := s.replayFile(c)
	candidate := "demo-" + period + "-" + recipient.account + "-candidate"
	if recipient.account == "north-aws" {
		candidate = "focus-" + period + "-candidate"
	}
	in := c.Envelope.Input
	if !ok || f.Account.Customer != recipient.customer || f.Account.Key != recipient.account || in.Normalized.Contract.ContractID != contract || in.Normalized.Binding.Contract != contract || ref.id != candidate || in.ID != candidate {
		return nil, false
	}
	if _, ok := s.coveringApproval(SampleWorkspace, ref); !ok {
		return page, true
	}
	usage := c
	fee, monthly := monthlyCharge(c)
	if monthly {
		usage, ok = replayWithoutMonthly(c, fee)
		if !ok {
			return nil, false
		}
	}
	rows, discount, ok := replayCharges(usage, f, recipient.account == "north-aws" || recipient.account == "fintech-azure")
	if !ok {
		return nil, false
	}
	names := map[string]string{}
	for _, l := range f.ReplayLines {
		names[l.SKU] = l.Service
	}
	services := map[string]string{}
	for _, l := range c.Envelope.Input.Lines {
		services[l.ID] = names[l.SKU]
	}
	v := portalInvoice{Issuer: "Demo MSP", Period: period, Currency: "USD", Total: c.Envelope.Result.Total}
	totals := map[string]billRunAmount{}
	discountName := ""
	off, _ := parseBillRunAmount(discount)
	for _, row := range rows {
		name := services[row.Line]
		if name == "" {
			return nil, false
		}
		if name == "COMPUTE" {
			name = "Compute"
		}
		if name == "OPENSEARCH" {
			name = "OpenSearch"
		}
		if name == "OKE_CONTROL_PLANE" {
			name = "OKE Control Plane"
		}
		if name == "IDENTITY_AND_ACCESS_MANAGEMENT" {
			name = "Identity and Access Management"
		}
		if name == "ORACLE_STREAMING_SERVICE" {
			name = "Oracle Streaming Service"
		}
		if name == "Amazon Relational Database Service" {
			name = "Amazon RDS"
		}
		if recipient.provider == "Oracle" || recipient.provider == "AWS" || recipient.provider == "Azure" && !strings.HasPrefix(name, "Azure ") {
			name = recipient.provider + " · " + name
		}
		amount, _ := parseBillRunAmount(row.Amount)
		if row.Rule == "contract-discount" {
			amount = amount.plus(off, -1)
			discountName = name + " −" + recipient.percent + "%"
		}
		if prev, ok := totals[name]; ok {
			amount = prev.plus(amount, 1)
		}
		totals[name] = amount
	}
	sum := off
	for service, amount := range totals {
		sum = sum.plus(amount, 1)
		v.Lines = append(v.Lines, portalLine{service, amount.String()})
	}
	if monthly {
		amount, err := parseBillRunAmount(fee.Amount)
		if err != nil {
			return nil, false
		}
		sum = sum.plus(amount, 1)
		v.Lines = append(v.Lines, portalLine{"Monthly service fee", fee.Amount})
	}
	total, err := parseBillRunAmount(v.Total)
	if err != nil || !reportEqual(sum, total) || discountName == "" {
		return nil, false
	}
	sort.Slice(v.Lines, func(i, j int) bool {
		x, _ := parseBillRunAmount(v.Lines[i].Amount)
		y, _ := parseBillRunAmount(v.Lines[j].Amount)
		if reportEqual(x, y) {
			return v.Lines[i].Service < v.Lines[j].Service
		}
		return x.plus(y, -1).unscaled.Sign() > 0
	})
	proof, err := s.adjustmentForDocument(c)
	if err != nil {
		return nil, false
	}
	if proof != nil {
		e := s.adjustments.active(SampleWorkspace, contract, period)
		if !applyStatementAdjustment(&v, proof, e) {
			return nil, false
		}
	}
	page["discount_line"] = len(v.Lines)
	v.Lines = append(v.Lines, portalLine{discountName, discount})
	cycle := closingCyclePrefix + period
	item, err := s.closing.registry.Item(SampleWorkspace, cycle, contract, closing.StageIssue, time.Time{})
	if err != nil {
		return nil, false
	}
	evidence, done := lastCompletion(item)
	if !done {
		page["case_document"] = caseTarget(recipient, v).Document
		page["statement"] = v
		return page, true
	}
	if evidence.Kind != closing.EvidenceInternal || s.financialIssuance == nil || document != "" && evidence.Reference != document {
		return nil, false
	}
	p, err := s.financialIssuance.retainedDraft(SampleWorkspace, evidence.Reference)
	if err != nil || !p.HasReview || p.Review.State != billRunIssuedReview || s.financialIssuance.observeDraft(p).Module != billRunIssuedModule {
		return nil, false
	}
	source, err := draftOriginSource(p.Draft)
	b := source.Basis
	covered, coverErr := s.issueCandidates(SampleWorkspace, cycle, contract, period)
	net, e := parseBillRunAmount(b.Net)
	if err != nil || coverErr != nil || e != nil || !reflect.DeepEqual(proof, b.Adjustment) || net.String() != v.Total || len(covered) != 1 || !coveredCandidate(covered, ref.id, ref.digest) || b.Workspace != SampleWorkspace || b.Candidate != ref.id || b.CandidateDigest != ref.digest || b.Contract.ContractID != contract || b.Customer != f.Account.Customer || b.Period != period || p.Draft.Draft.Currency != v.Currency {
		return nil, false
	}
	for i := len(item.History) - 1; i >= 0; i-- {
		if item.History[i].Kind == closing.EventCompleted {
			page["recorded_utc"] = item.History[i].At.UTC().Format(time.DateOnly)
			break
		}
	}
	if !replayMonthlyMatches(b, fee.Amount) || !replayIssuedAmounts(p.Draft, evidence.Reference, recipient, b.Net, b.Tax, v.Currency) {
		return nil, false
	}
	v.Issued = p.Review.Coverage.Date
	v.Number = "DEMO-" + recipient.number + "-" + period + "-" + p.Draft.Digest[:12]
	if b.Schema == selfSchema {
		snap, e := s.financialIssuance.selfSnapshot(p.Draft)
		if e != nil {
			return nil, false
		}
		v.Number = snap.Number
		v.Issued = snap.IssuedAt.UTC().Format(time.DateOnly)
	}
	v.Tax = b.Tax
	v.Total = p.Draft.Draft.Total
	if !validPortalInvoice(v, s.clock()) {
		return nil, false
	}
	page["case_document"] = caseTarget(recipient, v).Document
	page["invoices"] = []portalInvoice{v}
	return page, true
}

func replayMonthlyMatches(source financialIssuanceSource, expected string) bool {
	id := "line-" + monthlySource(source.Workspace, source.Contract.ContractID, source.Period)
	found := false
	for _, row := range source.Rows {
		if row.Line != id {
			continue
		}
		net, netErr := parseBillRunAmount(row.Net)
		fee, feeErr := parseBillRunAmount(expected)
		quantity, quantityErr := parseBillRunAmount(row.Quantity)
		if found || netErr != nil || feeErr != nil || quantityErr != nil || quantity.String() != "1" || net.unscaled.Sign() <= 0 || !reportEqual(net, fee) {
			return false
		}
		found = true
	}
	return found == (expected != "")
}

func replayIssuedAmounts(record financialDraftRecord, document string, recipient replayRecipient, net, tax, currency string) bool {
	d := record.Draft
	if record.Workspace != SampleWorkspace || !validPlanHash(record.Digest) || document == "" || record.Spec.ID != document || d.ID != document || d.Customer != recipient.customer || d.Contract != recipient.contract || d.Currency != currency || len(d.Lines) == 0 {
		return false
	}
	n, t := billRunZero(), billRunZero()
	for _, line := range d.Lines {
		v, err := parseBillRunAmount(line.Amount)
		if err != nil || v.unscaled.Sign() <= 0 || v.scale > d.Scale {
			return false
		}
		if line.Tax {
			t = t.plus(v, 1)
		} else {
			n = n.plus(v, 1)
		}
	}
	for _, pair := range []struct {
		value string
		want  billRunAmount
	}{{net, n}, {tax, t}, {d.Total, n.plus(t, 1)}} {
		a, err := parseBillRunAmount(pair.value)
		if err != nil || !reportEqual(a, pair.want) {
			return false
		}
	}
	return true
}

func (s *Server) replayIssuedFields(f map[string]string, p financialDraftObservation) {
	if s == nil || !s.replayAccess() || s.cfg.PortalPublication != "@sample" || s.held() || !p.HasReview || p.Review.State != billRunIssuedReview || p.Module != billRunIssuedModule || p.Draft.Workspace != SampleWorkspace || p.Draft.Spec.ID == "" {
		return
	}
	for _, r := range replayRecipients {
		if r.customer != p.Draft.Draft.Customer || r.contract != p.Draft.Draft.Contract {
			continue
		}
		page, ok := s.replayStatement(r, p.Draft.Spec.ID)
		invoices, _ := page["invoices"].([]portalInvoice)
		if ok && len(invoices) == 1 {
			f["portal_number"] = invoices[0].Number
			f["portal_issued"], _ = page["recorded_utc"].(string)
		}
		return
	}
}

func applyStatementAdjustment(v *portalInvoice, p *adjustmentProof, e *adjustmentHistory) bool {
	if !e.active() || !reflect.DeepEqual(p, e.proof()) || p.Currency != v.Currency {
		return false
	}
	base, err := parseBillRunAmount(v.Total)
	if err != nil {
		return false
	}
	delta := billRunZero()
	var lines []portalLine
	for _, x := range e.view.Differences {
		n, err := parseBillRunAmount(x.Amount)
		if err != nil || n.scale > 2 {
			return false
		}
		label := "One-time adjustment"
		if strings.HasPrefix(x.Entry, "fee-") && n.unscaled.Sign() > 0 {
			label = "Monthly fixed fee"
		}
		if strings.HasPrefix(x.Entry, "discount-") && n.unscaled.Sign() < 0 {
			label = "Additional discount"
		}
		lines = append(lines, portalLine{label, n.String()})
		delta = delta.plus(n, 1)
	}
	total := base.plus(delta, 1)
	if !sameAmount(delta.String(), p.Difference) || !sameAmount(total.String(), p.Total) || total.unscaled.Sign() <= 0 {
		return false
	}
	v.Total = total.String()
	v.Lines = append(v.Lines, lines...)
	return true
}
