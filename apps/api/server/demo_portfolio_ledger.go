package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

var ledgerNames = [2]string{"Mirae", "Hanul"}
var businessServices = []string{"Commerce", "Analytics", "Platform", "Operations", "AI"}

type sampleReceipt struct {
	recipient, sourceID                                                           string
	rules                                                                         [4]*appliedPolicy
	hidden                                                                        [4]bool
	Meters                                                                        *[4]customerMeter `json:",omitempty"`
	Parent                                                                        string            `json:",omitempty"`
	Profile, Provider, Name, Account, Owner, Workload, Service, Contract, Version string
	Facts                                                                         [4][]portfolioFact
	Cost                                                                          [4]int64
	References                                                                    [4]string
}
type supplementalReceipt struct {
	Provider, Name, Version, Account, Unit string
	Periods                                [4]cycleAmounts
}
type sampleExport struct {
	scheduled    []scheduledInput
	Rates        map[string]int `json:",omitempty"`
	Origin       string         `json:",omitempty"`
	Tenant       string
	Sources      []sampleReceipt
	Supplemental []supplementalReceipt
}
type customerAssignment struct{ Customer, Service, Contract string }
type frozenMonth struct {
	Handoff          *approvedSchedule           `json:",omitempty"`
	Automatic        map[string]approvedSchedule `json:",omitempty"`
	Locked           *time.Time                  `json:",omitempty"`
	Digest           string
	At               time.Time
	Bills            []sampleBill
	Documents        map[string]issuance.Snapshot
	Split            bool                        `json:",omitempty"`
	Final, Published *time.Time                  `json:",omitempty"`
	Changes          map[string]ledgerCorrection `json:",omitempty"`
}
type ledgerState struct {
	Schedules      *scheduleBook                `json:",omitempty"`
	Overrides      map[string]map[string]string `json:",omitempty"`
	Practice       bool                         `json:",omitempty"`
	Policies       map[string]string            `json:",omitempty"`
	Rates          map[string]int               `json:",omitempty"`
	Tenant, Source string
	Revision       int
	Collected      time.Time
	Assignments    map[string]customerAssignment
	Months         map[string]frozenMonth
	Cases          []portalCaseRow
}
type sampleLedger struct {
	common, original *sampleLedger
	legacy           string
	sourceCosts      [4]int64
	inputs           func() ([]scheduledInput, error)
	export           sampleExport
	state            ledgerState
	file, orgFile    string
	checked          time.Time
	failure          error
}
type ledgerEnvelope struct {
	Digest  string
	Payload json.RawMessage
}

func writePortfolioLedger(path string, v any) error {
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	var envelope []byte
	envelope, e = json.Marshal(ledgerEnvelope{cycleDigest(data), data})
	if e != nil || len(envelope) > 96*mib {
		return errSimulation
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".ledger-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(envelope)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func readPortfolioLedger(path string, v any) error {
	info, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() || info.Size() > 96*mib {
		return errSimulation
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var box ledgerEnvelope
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&box) != nil || d.Decode(new(any)) != io.EOF || box.Digest != cycleDigest([]byte(box.Payload)) {
		return errSimulation
	}
	return strictDecode(box.Payload, v)
}
func collectPortfolio(index int) (sampleExport, error) {
	out := sampleExport{Tenant: SampleWorkspace + "/" + ledgerNames[index]}
	basis, e := portfolioCatalog()
	if e != nil {
		return out, e
	}
	versions := map[string]string{}
	for _, p := range demoload.FocusProfiles() {
		if sampleIdentity(p, "connect").check(p) != "" {
			return out, errSimulation
		}
		versions[p.ID] = p.Version
		if eligibleCycle(p.ID) {
			continue
		}
		for n := 1; n <= 2; n++ {
			extra := supplementalReceipt{Provider: p.ID, Name: p.Name, Version: p.Version, Account: fmt.Sprintf("%s-%02d", p.ID, n)}
			for h, month := range portfolioPeriods {
				data, e := p.SampleMonth(month)
				if e != nil {
					return out, e
				}
				line, e := allocateReceipt(p, month, cycleReceipt{p.Account(), p.ID, month, p.Version, cycleDigest(p.Columns()), data}, "auto")
				if e != nil {
					return out, e
				}
				extra.Unit = p.Unit
				extra.Periods[h] = cycleAmounts{Usage: line.Usage * (n + index), Estimate: line.Estimate * (n + index)}
			}
			out.Supplemental = append(out.Supplemental, extra)
		}
	}
	seen := map[string]bool{}
	for _, profile := range portfolioProfiles {
		for i, u := range portfolioUnits(profile, "all") {
			position := 0
			capture := &portfolioAnalysis{}
			capture.collect = func(b portfolioBasis, j int, id, name string, weight func(int) int) {
				r := sampleReceipt{Profile: profile, Provider: b.ID, Name: b.Name, Owner: u.ID, Workload: id, Account: u.ID + "-" + b.ID, Service: name, Version: versions[b.ID]}
				seed := (i+1)*23 + j*7
				if profile == "single_enterprise" {
					if weight(3) == 0 {
						return
					}
					r.Account = id + "-" + b.ID
					seed = j * 7
				}
				if profile == "msp" {
					r.Contract = fmt.Sprintf("%s-%02d", u.ID, position%(1+(i+1)%3)+1)
					r.Service = businessServices[seed%len(businessServices)]
				}
				position++
				for h, month := range portfolioPeriods {
					w := weight(h)
					if index == 1 {
						w += max(1, w/3)
					}
					r.Cost[h] = portfolioMeter(b, h, w, seed, id, u.ID, &portfolioAnalysis{raw: &r.Facts[h]})
					r.References[h] = cycleDigest([]any{out.Tenant, profile, b.ID, r.Account, id, month, r.Facts[h]})
				}
				out.Sources = append(out.Sources, r)
			}
			portfolioRows(profile, 3, u, portfolioMapping{}, basis, capture)
		}
	}
	for _, r := range out.Sources {
		key := r.Profile + "/" + r.Account
		if seen[key] || r.Version == "" {
			return out, errSimulation
		}
		seen[key] = true
		for h, amount := range r.Cost {
			var n int64
			for _, f := range r.Facts[h] {
				n += f.BilledCost
			}
			if n <= 0 || n != amount {
				return out, errSimulation
			}
		}
	}
	return out, nil
}

var errLedgerPending = errors.New("sample ledger pending")

func (m *focusSimulation) refreshLedger(i int, now time.Time) {
	m.mu.Lock()
	prior := m.ledgers[i]
	revision := 0
	if prior != nil {
		revision = prior.state.Revision
	}
	m.mu.Unlock()

	candidate := m.readLedger(i, now, revision)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ledgers[i] != prior || prior != nil && prior.state.Revision != revision {
		return
	}
	m.ledgers[i] = candidate
}

func (m *focusSimulation) pollLedger(i int, now time.Time) {
	revision := 0
	if prior := m.ledgers[i]; prior != nil {
		revision = prior.state.Revision
	}
	m.ledgers[i] = m.readLedger(i, now, revision)
}

func (m *focusSimulation) readLedger(i int, now time.Time, revision int) (l *sampleLedger) {
	dir := filepath.Dir(m.file)
	prefix := filepath.Join(dir, "portfolio-v1-"+ledgerNames[i])
	scheduled := i == 0 && m.inputs != nil
	if scheduled {
		prefix = filepath.Join(dir, "portfolio-metered-v2-"+ledgerNames[i])
	}
	l = &sampleLedger{file: prefix + "-state.json", orgFile: prefix + "-org.json", failure: errSimulation}
	l.state.Revision = revision
	if i == 0 {
		l.orgFile = filepath.Join(dir, "sample-organization-v1.json")
	}
	if scheduled {
		l.inputs = m.inputs
	}
	fresh, e := m.collectLedger(i)
	if e != nil {
		l.failure = e
		return
	}
	digest := cycleDigest(fresh)
	var stored sampleExport
	path := prefix + "-sources.json"
	e = readPortfolioLedger(path, &stored)
	init := errors.Is(e, os.ErrNotExist)
	if init {
		if _, err := os.Lstat(l.file); !errors.Is(err, os.ErrNotExist) {
			return
		}
		if writePortfolioLedger(path, fresh) != nil {
			return
		}
		stored = fresh
	} else if e != nil || cycleDigest(stored) != digest {
		return
	}
	var state ledgerState
	e = readPortfolioLedger(l.file, &state)
	if errors.Is(e, os.ErrNotExist) {
		if !init || l.state.Revision != 0 {
			return
		}
		state = ledgerState{Tenant: fresh.Tenant, Revision: 1, Source: digest, Collected: now.UTC(), Assignments: map[string]customerAssignment{}, Months: map[string]frozenMonth{}, Cases: []portalCaseRow{}}
		if writePortfolioLedger(l.file, state) != nil {
			return
		}
	} else if e != nil || state.Tenant != fresh.Tenant || state.Source != digest || state.Revision < max(1, l.state.Revision) || state.Assignments == nil || state.Months == nil {
		return
	}
	check := sampleLedger{state: state, export: stored}
	if state.Practice && !scheduled || !check.validSettings() {
		return
	}
	if b := state.Schedules; b != nil {
		if !scheduled || b.Rules == nil {
			return
		}
		for k, r := range b.Rules {
			if k != r.Contract || !r.valid() || r.manual() || r.Mode == "inherit" {
				return
			}
		}
		if p := b.Pending; p != nil && (!p.validRequest() || p.Operator != SampleAdmin || p.Reviewer != "" || !validPlanHash(p.Binding)) {
			return
		}
	}
	for period, f := range state.Months {
		if f.Handoff != nil && (!scheduled || state.Schedules == nil || !f.validHandoff(period)) {
			return
		}
		partial := !f.Split && len(f.Automatic) > 0
		if len(f.Automatic) > 0 && (!scheduled || f.Locked == nil || state.Schedules == nil || len(f.Documents) == 0) {
			return
		}
		if !slices.Contains(portfolioPeriods, period) || f.Digest != cycleDigest(f.Bills) || len(f.Bills) == 0 || !f.Split && (f.Final != nil || f.Published != nil || len(f.Changes) > 0 || !partial && len(f.Documents) > 0 && len(f.Documents) != len(f.Bills)) {
			return
		}
		h := slices.Index(portfolioPeriods, period)
		consistent, err := check.freeze(h, f.At)
		if err != nil || consistent.Digest != f.Digest {
			return
		}
		if scheduled {
			if f.Locked != nil && f.Locked.Before(f.At) || f.Split && (f.Locked == nil || f.Final == nil || f.Final.Before(*f.Locked)) || !f.Split && !partial && len(f.Documents) > 0 {
				return
			}
		} else if f.Locked != nil {
			return
		}
		if f.Split || partial {
			if check.splitMonth(&f, h, now, false) != nil {
				return
			}
		} else if len(f.Documents) > 0 {
			for _, b := range f.Bills {
				doc, ok := f.Documents[b.Customer]
				n := 10000 + i*10000 + h*1000 + customerNumber(b.Customer)
				if !ok || doc.Workspace != SampleWorkspace || doc.IssuedAt.Before(f.At) || doc.Number != fmt.Sprintf("DEMO-%06d", n) || !reflect.DeepEqual(doc.Draft, b.draft(period, ledgerNames[i])) {
					return
				}
			}
		}
	}
	for _, x := range state.Cases {
		doc, ok := state.Months[x.Period].document(x.Customer, x.Number)
		if !ok || doc.Digest != x.Document || doc.Number != x.Number || x.Total != doc.Draft.Total || x.Currency != "USD" {
			return
		}
		if validMemberRequest(x) {
			f := state.Months[x.Period]
			if state.Tenant != SampleWorkspace+"/"+ledgerNames[0] || f.Published == nil || x.Recipient != portfolioCustomer(1) {
				return
			}
			if x.Reissued != "" {
				found := false
				for account, orig := range f.Documents {
					if orig.Digest == x.Document {
						replacement := f.Changes[account].Replacement
						found = replacement != nil && replacement.Number == x.Reissued
						break
					}
				}
				if !found {
					return
				}
			}
		} else if x.ID != cycleDigest([]string{state.Tenant, doc.Digest, x.Topic}) {
			return
		}
	}
	l.export = stored
	l.export.scheduled = fresh.scheduled
	l.state = state
	l.checked = now.UTC()
	if scheduled && l.prepareCommon(fresh.scheduled) != nil {
		return
	}
	l.failure = nil
	return
}
func (m *focusSimulation) ledger(active session, now time.Time) (*sampleLedger, error) {
	i := 0
	if active.alternateSample {
		i = 1
	}
	if m.background {
		if m.ledgers[i] == nil || m.ledgers[i].failure == errLedgerPending {
			return nil, errLedgerPending
		}
	} else if m.ledgers[i] == nil || m.ledgers[i].failure != nil && i == 0 && m.inputs != nil {
		m.pollLedger(i, now)
	}
	l := m.ledgers[i]
	if l.failure != nil || l.state.Tenant != active.workspace+"/"+ledgerNames[i] {
		return nil, errors.New("sample ledger unavailable")
	}
	return l, nil
}
func (l *sampleLedger) version() string {
	return cycleDigest([]any{l.state.Tenant, l.state.Source, l.state.Revision})
}
func (l *sampleLedger) commit(next ledgerState) error {
	next.Revision++
	if e := writePortfolioLedger(l.file, next); e != nil {
		return e
	}
	l.state = next
	return nil
}
