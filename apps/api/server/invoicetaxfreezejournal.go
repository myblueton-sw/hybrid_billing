package server

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
)

const taxEventKind = "invoice_tax_v1"

type taxEntry struct {
	Workspace, Request, Digest, Preparer string
	Revision                             uint64
	Data                                 json.RawMessage
	ConfirmedBy                          string `json:",omitempty"`
	ConfirmedAt                          string `json:",omitempty"`
}

type taxFreeze struct {
	sales     map[string]saleState
	dir       string
	server    *Server
	workspace string
	resolve   taxResolver
	journal   *appendjournal.Journal
	confirmed map[string]taxEntry
	latest    map[string]taxEntry
	count     int
	stopped   bool
}

func (e taxEntry) receipt(confirmed bool) (taxReceipt, error) {
	r := taxReceipt{Status: "pending", Digest: e.Digest}
	if json.Unmarshal(e.Data, &r.Snapshot) != nil {
		return taxReceipt{}, errTaxEvidence
	}
	canonical, err := json.Marshal(r.Snapshot)
	if err != nil || !bytes.Equal(canonical, e.Data) {
		return taxReceipt{}, errTaxEvidence
	}
	if digest, err := normalizedDigest(r.Snapshot); err != nil || digest != e.Digest {
		return taxReceipt{}, errTaxEvidence
	}
	if r.Snapshot.Preview.Calculation.Total == nil {
		r.Status = "blocked"
	} else if confirmed {
		r.Status = "approved"
	}
	return r, nil
}

func (s *Server) openTaxFreeze(dir string, resolve taxResolver) (*taxFreeze, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	if s.cfg.Seed != SeedSample || s.checkpoint != nil || s.bootWorkspace == "" || s.taxBook != nil && (!s.taxBook.stopped || s.taxBook.dir != dir) {
		return nil, errTaxEvidence
	}
	s.taxBook = &taxFreeze{dir: dir, stopped: true}
	f, err := s.loadTaxFreeze(dir, resolve)
	if err != nil {
		return nil, err
	}
	s.taxBook = f
	return f, nil
}

func (s *Server) loadTaxFreeze(dir string, resolve taxResolver) (*taxFreeze, error) {
	if s.cfg.Seed != SeedSample || resolve == nil || s.bootWorkspace == "" {
		return nil, errTaxEvidence
	}
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "invoice-tax", MaxBytes: 32 << 20})
	if err != nil {
		return nil, errTaxEvidence
	}
	f := &taxFreeze{confirmed: map[string]taxEntry{}, sales: map[string]saleState{}, dir: dir, server: s, workspace: s.bootWorkspace, resolve: resolve, journal: j, latest: map[string]taxEntry{}}
	for _, entry := range entries {
		if entry.Kind == taxSaleKind && f.replaySale(entry.Body) {
			continue
		}
		var next taxEntry
		if entry.Kind != taxEventKind || json.Unmarshal(entry.Body, &next) != nil || !f.accepts(next) {
			j.Close()
			return nil, errTaxEvidence
		}
		encoded, err := json.Marshal(next)
		if err != nil || !bytes.Equal(encoded, entry.Body) {
			j.Close()
			return nil, errTaxEvidence
		}
		f.latest[next.Request] = next
		if next.ConfirmedBy != "" {
			f.confirmed[next.Digest] = next
		}
		f.count++
	}
	return f, nil
}

func (f *taxFreeze) accepts(e taxEntry) bool {
	if f.count >= 4096 || e.Workspace != f.workspace || !validRequestID(e.Request) || !validRequestID(e.Preparer) || e.Revision == 0 {
		return false
	}
	r, err := e.receipt(false)
	if err != nil {
		return false
	}
	snap := r.Snapshot
	scope := snap.Preview.Evidence.Scope
	if snap.Request != e.Request || snap.Revision != e.Revision || scope.Workspace != e.Workspace ||
		snap.Authority != taxLocalAuthority || snap.Stage != approvals.StageCharge || !validPlanHash(snap.ChargeDigest) ||
		!validRequestID(snap.Decision.Actor) || snap.Decision.Actor == e.Preparer || snap.Decision.Decision.Verdict != approvals.VerdictApprove {
		return false
	}
	old := f.latest[e.Request]
	if e.ConfirmedBy == "" {
		return e.ConfirmedAt == "" && e.Revision > old.Revision
	}
	_, err = time.Parse(time.RFC3339Nano, e.ConfirmedAt)
	return err == nil && r.Status == "pending" && e.ConfirmedBy == snap.Decision.Actor && old.ConfirmedBy == "" && old.Preparer == e.Preparer && old.Revision == e.Revision && old.Digest == e.Digest && bytes.Equal(e.Data, old.Data)
}

func (f *taxFreeze) save(e taxEntry) error {
	if !f.accepts(e) {
		return errTaxEvidence
	}
	raw, err := json.Marshal(e)
	if err != nil || !f.fits(len(raw)) {
		return errTaxEvidence
	}
	if err := f.journal.Append(taxEventKind, e); err != nil {
		f.stopped = true
		return errTaxEvidence
	}
	f.latest[e.Request] = e
	if e.ConfirmedBy != "" {
		f.confirmed[e.Digest] = e
	}
	f.count++
	return nil
}

func (f *taxFreeze) close() error {
	f.server.domain.Lock()
	defer f.server.domain.Unlock()
	f.stopped = true
	return f.journal.Close()
}
