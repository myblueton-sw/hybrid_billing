package server

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

type internalLine struct {
	Unit, Provider, Service, Account, Reference string
	Cost, Share                                 int64
	Rule                                        *appliedPolicy `json:",omitempty"`
	Recipient                                   string         `json:",omitempty"`
	Division                                    string         `json:",omitempty"`
}
type internalBasis struct {
	SourceRevision                   string `json:",omitempty"`
	Tenant, Profile, Month, Currency string
	Cost, Amount                     int64
	Lines                            []internalLine
}
type internalRecord struct {
	Basis                                  internalBasis
	Digest, Submitter, Reviewer, Published string
	Submitted, Approved                    time.Time
}
type internalStatus struct {
	Phase    string
	Digest   string `json:",omitempty"`
	Approved string `json:",omitempty"`
}

func internalProfile(profile string) bool {
	return profile == "single_enterprise" || profile == "group"
}
func (l *sampleLedger) internalMonth(profile, month string, m portfolioMapping) (internalRecord, string, error) {
	d, e := l.directory(profile)
	if e != nil {
		return internalRecord{}, "", e
	}
	return l.basisFor(d, month, m)
}
func (l *sampleLedger) basisFor(d unitDirectory, month string, m portfolioMapping) (internalRecord, string, error) {
	profile := d.Profile
	h := slices.Index(portfolioPeriods, month)
	if !internalProfile(profile) || h < 0 || h >= len(portfolioPeriods)-1 || l.state.Tenant != SampleWorkspace+"/"+ledgerNames[0] || l.export.Tenant != l.state.Tenant || m.Workspace != SampleWorkspace {
		return internalRecord{}, "", errPortfolioDenied
	}
	b := internalBasis{Tenant: l.state.Tenant, Profile: profile, Month: month, Currency: "USD"}
	if l.original != nil {
		b.SourceRevision = l.state.Source
	}
	units := map[string]bool{}
	for _, u := range d.units("all") {
		units[u.ID] = true
	}
	seen := map[string]bool{}
	sources, e := d.sources(l)
	if e != nil {
		return internalRecord{}, "", e
	}
	for i := range sources {
		s := &sources[i]
		if !s.active(h) {
			continue
		}
		if s.Profile != profile {
			continue
		}
		a, rule := d.resolve(s, month, l.assignment(s, h, m))
		cost := s.Cost[h]
		var raw int64
		for _, f := range s.Facts[h] {
			raw += f.BilledCost
		}
		if !units[a.Customer] || seen[s.Account] || s.References[h] == "" || raw != cost || cost <= 0 || !eligibleCycle(s.Provider) {
			return internalRecord{}, "", errSimulation
		}
		seen[s.Account] = true
		share := rule.share(cost)
		line := internalLine{Unit: a.Customer, Provider: s.Provider, Service: a.Service, Account: s.Account, Reference: s.References[h], Cost: cost, Share: share}
		if rule.ID != "" {
			line.Rule = &rule
		}
		if x := d.get(a.Customer); x.Kind == "unit" || x.Kind == "org" {
			line.Recipient = x.Name
			line.Division = x.Division
		}
		b.Lines = append(b.Lines, line)
		b.Amount += share
		b.Cost += cost
	}
	if b.Amount <= 0 || b.Amount > b.Cost {
		return internalRecord{}, "", errSimulation
	}
	path := l.file + "." + profile + "." + month + ".internal"
	var rec internalRecord
	digest := cycleDigest(b)
	err := readPortfolioLedger(path, &rec)
	if errors.Is(err, os.ErrNotExist) {
		return internalRecord{Basis: b, Digest: digest}, path, nil
	}
	if err != nil || rec.Digest != digest || cycleDigest(rec.Basis) != digest || rec.Submitter != SampleAdmin || rec.Submitted.IsZero() {
		return internalRecord{}, "", errSimulationConflict
	}
	if rec.Reviewer == "" {
		if rec.Published != "" || !rec.Approved.IsZero() {
			return internalRecord{}, "", errSimulationConflict
		}
	} else {
		if rec.Reviewer != replayReviewUser || rec.Approved.Before(rec.Submitted) {
			return internalRecord{}, "", errSimulationConflict
		}
		published, e := rec.publish()
		if e != nil || published != rec.Published {
			return internalRecord{}, "", errSimulationConflict
		}
	}
	return rec, path, nil
}

func internalUSD(cents int64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%d.%02d", cents/100, cents%100), "0"), ".")
}

func (rec internalRecord) publish() (string, error) {
	p, e := sharedPoolDecimalProfile()
	if e != nil {
		return "", e
	}
	r, e := sharedpool.NewRegistry(sharedPoolLimits, p, func() time.Time { return rec.Approved })
	if e != nil {
		return "", e
	}
	b := rec.Basis
	start, e := time.Parse("2006-01", b.Month)
	if e != nil {
		return "", e
	}
	pool := "internal-" + b.Profile
	run := "cb-" + b.Month
	ws := SampleWorkspace
	maker, reviewer := rec.Submitter, rec.Reviewer
	grouped := map[string]int64{}
	for _, x := range b.Lines {
		if x.Share > 0 {
			grouped[x.Unit] += x.Share
		}
	}
	weights := []sharedpool.Weight{}
	for _, id := range slices.Sorted(maps.Keys(grouped)) {
		weights = append(weights, sharedpool.Weight{Target: id, Bearer: sharedpool.Organization, Weight: internalUSD(grouped[id])})
	}
	if e = r.OpenPool(sharedpool.Spec{WorkspaceID: ws, Pool: pool, Version: 1, Currency: b.Currency, PeriodStart: start, PeriodEnd: start.AddDate(0, 1, 0), Amount: internalUSD(b.Amount), Quantum: "0.01", Denominator: sharedpool.ByAmount, ResidualBearer: sharedpool.Unattributed}, maker); e != nil {
		return "", e
	}
	if e = r.ApproveVersion(ws, pool, 1, reviewer); e != nil {
		return "", e
	}
	if _, e = r.StartRun(ws, pool, 1, sharedpool.RunSpec{ID: run, Purpose: sharedpool.Chargeback, Chunks: (len(weights) + sharedPoolLimits.ChunkWeights - 1) / sharedPoolLimits.ChunkWeights}, maker); e != nil {
		return "", e
	}
	chunk := 0
	for batch := range slices.Chunk(weights, sharedPoolLimits.ChunkWeights) {
		chunk++
		if _, e = r.StageChunk(ws, pool, 1, run, chunk, batch, maker); e != nil {
			return "", e
		}
	}
	if _, e = r.Seal(ws, pool, 1, run, maker); e != nil {
		return "", e
	}
	digest, e := r.Review(ws, pool, 1, run, reviewer)
	if e != nil {
		return "", e
	}
	if _, e = r.Publish(ws, pool, 1, run, sharedpool.Approval{Approver: reviewer, Digest: digest}); e != nil {
		return "", e
	}
	after := ""
	for {
		totals, e := r.Totals(ws, pool, 1, run, after, sharedPoolLimits.Page)
		if e != nil || len(totals.Items) == 0 {
			return "", errSimulation
		}
		for _, v := range totals.Items {
			if v.Bearer == sharedpool.Unattributed && v.Amount == "0" {
				continue
			}
			if v.Bearer != sharedpool.Organization || grouped[v.Target] <= 0 || v.Amount != internalUSD(grouped[v.Target]) {
				return "", errSimulation
			}
			delete(grouped, v.Target)
		}
		if !totals.More {
			break
		}
		after = totals.Items[len(totals.Items)-1].Target
	}
	if len(grouped) != 0 {
		return "", errSimulation
	}
	return digest, nil
}

func (l *sampleLedger) decideInternal(profile string, cmd ledgerCommand, actor string, m portfolioMapping, now time.Time) error {
	if actor != SampleAdmin && actor != replayReviewUser || actor == SampleAdmin && cmd.Action != "submit-internal" || actor == replayReviewUser && cmd.Action != "approve-internal" {
		return errPortfolioDenied
	}
	if cmd.Version != l.version() || cmd != (ledgerCommand{Action: cmd.Action, Month: cmd.Month, Version: cmd.Version, Digest: cmd.Digest}) {
		return errSimulationConflict
	}
	if l.original != nil && (l.original.common != l || !l.original.validInput()) {
		return errSimulationConflict
	}
	rec, path, e := l.internalMonth(profile, cmd.Month, m)
	if e != nil {
		return e
	}
	if rec.Digest != cmd.Digest {
		return errSimulationConflict
	}
	if actor == SampleAdmin {
		if rec.Submitter != "" {
			return errSimulationConflict
		}
		rec.Submitter = actor
		rec.Submitted = now.UTC()
	} else {
		if rec.Submitter != SampleAdmin || rec.Reviewer != "" || now.Before(rec.Submitted) {
			return errSimulationConflict
		}
		rec.Reviewer = actor
		rec.Approved = now.UTC()
		rec.Published, e = rec.publish()
		if e != nil {
			return e
		}
	}
	return writePortfolioLedger(path, rec)
}

func (l *sampleLedger) pendingInternal(m portfolioMapping) ([]internalRecord, error) {
	var out []internalRecord
	for _, p := range []string{"single_enterprise", "group"} {
		for _, month := range portfolioPeriods[:len(portfolioPeriods)-1] {
			r, _, e := l.internalMonth(p, month, m)
			if e != nil {
				return nil, e
			}
			if r.Submitter != "" && r.Reviewer == "" {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

func (l *sampleLedger) internalView(v *portfolioView, q portfolioQuery, m portfolioMapping, canSubmit bool) error {
	if !internalProfile(q.Profile) || q.Month == portfolioPeriods[len(portfolioPeriods)-1] {
		return nil
	}
	rec, _, e := l.internalMonth(q.Profile, q.Month, m)
	if e != nil {
		return e
	}
	status := &internalStatus{Phase: "preview"}
	v.Internal = status
	switch {
	case rec.Reviewer != "":
		status.Phase = "approved"
		status.Approved = stamp(rec.Approved)
		for i := range v.Rows {
			internalNumber(&v.Rows[i], q.Month)
		}
		if v.Detail != nil {
			internalNumber(v.Detail, q.Month)
		}
	case rec.Submitter != "":
		status.Phase = "pending"
	case canSubmit && q.ID == "" && q.Scope == "" && q.Provider == "" && q.Service == "" && q.Account == "" && q.State == "" && q.Search == "" && q.Manager == "" && q.Page == 1 && v.Summary.Cost == rec.Basis.Cost && v.AccountCount == len(rec.Basis.Lines):
		status.Digest = rec.Digest
	}
	return nil
}

func internalNumber(row *portfolioRow, month string) {
	if row.Cost > 0 {
		row.Document = "CB-" + month + "-" + row.ID
	}
}
