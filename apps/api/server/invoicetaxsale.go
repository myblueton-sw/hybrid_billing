package server

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
)

const taxSaleKind = "erp_tax_sale_v1"
const ordinaryTaxBytes = 30 << 20

type saleReservation struct {
	SourceKeys                      []string `json:",omitempty"`
	Contract, Request, Actor, Basis string
	Submission                      erpledger.Submission
}
type saleReceipt struct {
	Raw, Gross string
}
type saleEvent struct {
	Workspace, Key, Action             string
	Reservation                        *saleReservation `json:",omitempty"`
	Receipt                            *saleReceipt     `json:",omitempty"`
	Actor, Reference, Digest, Previous string
}
type saleState struct {
	RowDigests            map[string]bool
	Reservation           saleReservation
	Ready                 string
	History               []saleReceipt
	Current, External     string
	Revision              int
	Investigation, Intent saleEvent
	Completion            string
	Held                  bool
}

func (s saleState) overlaps(customer, contract, period, candidate string) bool {
	sub := s.Reservation.Submission
	return sub.TaxCandidate == candidate || sub.Customer == customer && sub.Period == period && s.Reservation.Contract == contract
}

func (f *taxFreeze) validReservation(key string, r saleReservation) bool {
	sub := r.Submission
	e := f.latest[r.Request]
	if len(f.sales) >= financialDocumentLimit || !validRequestID(r.Actor) || !validPlanHash(r.Basis) || e.ConfirmedBy == "" || e.Digest != sub.TaxApproval || sub.Key != key || sub.Purpose != erpledger.PurposeInvoice || sub.Path != erpledger.PathDirect || !validRequestID(sub.Connection) || len(sub.Lines) < 1 || len(sub.Lines) > financialDocumentLimit || sub.TaxBinding != erpledger.TaxBinding(f.workspace, sub) {
		return false
	}
	receipt, err := e.receipt(true)
	v := receipt.Snapshot.Preview
	scope := v.Evidence.Scope
	if err != nil || !v.Evidence.ERP || scope.Workspace != f.workspace || scope.Digest != sub.TaxCandidate || scope.Contract != r.Contract || scope.Customer != sub.Customer || v.Calculation.Total == nil || selfAmount(v.Calculation.Total.Gross) != sub.TaxGross || len(v.Calculation.Lines) != len(sub.Lines) {
		return false
	}
	if len(r.SourceKeys) == 0 || len(r.SourceKeys) > 2*financialDocumentLimit {
		return false
	}
	for i, k := range r.SourceKeys {
		if !validPlanHash(k) || i > 0 && r.SourceKeys[i-1] >= k {
			return false
		}
	}
	sources := map[string]bool{}
	for _, l := range sub.Lines {
		if !validRequestID(l.Source) || sources[l.Source] {
			return false
		}
		sources[l.Source] = true
	}
	for _, s := range f.sales {
		for _, k := range s.Reservation.SourceKeys {
			if _, found := slices.BinarySearch(r.SourceKeys, k); found {
				return false
			}
		}
		if s.overlaps(sub.Customer, r.Contract, sub.Period, sub.TaxCandidate) {
			return false
		}
		for _, l := range s.Reservation.Submission.Lines {
			if sources[l.Source] {
				return false
			}
		}
	}
	return true
}

func (f *taxFreeze) saleTransition(e saleEvent) (map[string]saleState, bool) {
	if e.Workspace != f.workspace || !validRequestID(e.Key) {
		return nil, false
	}
	s, found := f.sales[e.Key]
	if !found && e.Action != "reserve" || found && e.Action == "reserve" || s.Held && e.Action != "receipt" {
		return nil, false
	}
	next := maps.Clone(f.sales)
	want := saleEvent{Workspace: f.workspace, Key: e.Key, Action: e.Action}
	switch e.Action {
	case "reserve":
		if e.Reservation == nil || !f.validReservation(e.Key, *e.Reservation) {
			return nil, false
		}
		want.Reservation = e.Reservation
		r, err := f.latest[e.Reservation.Request].receipt(true)
		if err != nil {
			return nil, false
		}
		s.RowDigests = map[string]bool{}
		for _, line := range r.Snapshot.Preview.Evidence.Lines {
			if line.RowDigest == "" {
				return nil, false
			}
			for _, old := range f.sales {
				if old.RowDigests[line.RowDigest] {
					return nil, false
				}
			}
			s.RowDigests[line.RowDigest] = true
		}
		s.Reservation = *e.Reservation
		s.Reservation.SourceKeys = slices.Clone(e.Reservation.SourceKeys)
		s.Reservation.Submission.Lines = slices.Clone(e.Reservation.Submission.Lines)
	case "ready":
		if s.Ready != "" || !validPlanHash(e.Digest) {
			return nil, false
		}
		want.Digest = e.Digest
		s.Ready = e.Digest
	case "hold":
		if s.Ready == "" {
			return nil, false
		}
		s.Held = true
	case "receipt":
		if e.Receipt == nil || s.Ready == "" || len(s.History) >= 8 || slices.Contains(s.History, *e.Receipt) {
			return nil, false
		}
		p, err := parseResultPacket(e.Receipt.Raw)
		if err != nil || p.Preparation != e.Key || len(e.Receipt.Gross) > 64 || e.Receipt.Gross == "" {
			return nil, false
		}
		want.Receipt = e.Receipt
		s.History = append(slices.Clone(s.History), *e.Receipt)
		if p.PreparationDigest != s.Ready || p.Connection != s.Reservation.Submission.Connection || p.Revision <= s.Revision || s.External != "" && s.External != p.External || s.Intent.Action != "" {
			s.Held = true
		}
		for k, other := range next {
			if k == e.Key {
				continue
			}
			for _, seen := range other.History {
				q, err := parseResultPacket(seen.Raw)
				if err != nil {
					return nil, false
				}
				if p.Connection == q.Connection && p.External == q.External {
					other.Held, s.Held = true, true
					next[k] = other
					break
				}
			}
		}
		if !s.Held {
			s.Current, err = normalizedDigest(*e.Receipt)
			if err != nil {
				return nil, false
			}
			s.External, s.Revision = p.External, p.Revision
			s.Investigation = saleEvent{}
		}
	case "investigate":
		if len(s.History) < 2 || s.Investigation.Action != "" || s.Intent.Action != "" || !validRequestID(e.Actor) || !validRequestID(e.Reference) {
			return nil, false
		}
		want.Actor, want.Reference, want.Digest = e.Actor, e.Reference, s.Current
		var err error
		want.Previous, err = normalizedDigest(s.History[len(s.History)-2])
		if err != nil {
			return nil, false
		}
		s.Investigation = e
	case "intent":
		if s.Current == "" || len(s.History) > 1 && s.Investigation.Action == "" || s.Intent.Action != "" || !validRequestID(e.Actor) || !validRequestID(e.Reference) || !validPlanHash(e.Digest) {
			return nil, false
		}
		want.Actor, want.Reference, want.Digest, want.Previous = e.Actor, e.Reference, e.Digest, s.Current
		s.Intent = e
	case "complete":
		if s.Intent.Action == "" || s.Completion != "" || !validPlanHash(e.Digest) {
			return nil, false
		}
		want.Previous, want.Digest = s.Intent.Digest, e.Digest
		s.Completion = e.Digest
	default:
		return nil, false
	}
	if !reflect.DeepEqual(want, e) {
		return nil, false
	}
	next[e.Key] = s
	return next, true
}

func (f *taxFreeze) replaySale(raw []byte) bool {
	var e saleEvent
	if json.Unmarshal(raw, &e) != nil {
		return false
	}
	encoded, err := json.Marshal(e)
	if err != nil || !bytes.Equal(encoded, raw) || !saleSize(e, len(raw)) {
		return false
	}
	next, ok := f.saleTransition(e)
	if ok {
		f.sales = next
	}
	return ok
}

func reservedSaleAction(action string) bool {
	return action == "ready" || action == "intent" || action == "complete" || action == "hold"
}

func saleSize(e saleEvent, n int) bool {
	if reservedSaleAction(e.Action) {
		return n+512 <= 4096
	}
	return n <= financialDocumentBytes
}

func (f *taxFreeze) fits(n int) bool { return f.journal.Size()+int64(n)+512 <= ordinaryTaxBytes }

func (f *taxFreeze) writeSale(e saleEvent) error {
	if f.stopped || f.server.taxBook != f {
		return errTaxEvidence
	}
	next, ok := f.saleTransition(e)
	raw, err := json.Marshal(e)
	if !ok || err != nil || !saleSize(e, len(raw)) || !reservedSaleAction(e.Action) && !f.fits(len(raw)) {
		return errTaxEvidence
	}
	if f.journal.Append(taxSaleKind, e) != nil {
		f.stopped = true
		return errTaxEvidence
	}
	f.sales = next
	return nil
}

func (f *taxFreeze) reserveSale(b financialDocumentBasis, c chargeCandidate, o financialERPOwnership, retry bool) error {
	keys := sourceKeys(c)
	projected := sourceKeys(f.server.replayERP(c))
	if len(keys) == 0 || len(projected) == 0 {
		return errTaxEvidence
	}
	keys = append(keys, projected...)
	slices.Sort(keys)
	r := saleReservation{SourceKeys: slices.Compact(keys), Contract: c.Envelope.Input.Normalized.Binding.Contract, Request: b.Request, Actor: o.actor, Basis: o.basis, Submission: o.submission}
	key := o.submission.Key
	if retry {
		s, ok := f.sales[key]
		if !ok || s.Held || !reflect.DeepEqual(s.Reservation, r) {
			return errTaxEvidence
		}
		return nil
	}
	return f.writeSale(saleEvent{Workspace: b.Workspace, Key: key, Action: "reserve", Reservation: &r})
}

func (f *taxFreeze) readySale(key, digest string) error {
	s, ok := f.sales[key]
	if !ok || f.stopped || s.Held {
		return errTaxEvidence
	}
	if s.Ready == digest {
		return nil
	}
	return f.writeSale(saleEvent{Workspace: f.workspace, Key: key, Action: "ready", Digest: digest})
}

func (f *taxFreeze) reservedSources(c chargeCandidate) bool {
	in := c.Envelope.Input
	target, err := financialSubjectTarget(in)
	if err != nil || in.Workspace != f.workspace || len(in.Normalized.Rows) == 0 {
		return true
	}
	keys := sourceKeys(c)
	if len(keys) == 0 {
		return true
	}
	ids := map[string]bool{}
	for _, row := range in.Normalized.Rows {
		id, err := documentEconomicSource(in.Workspace, "financial-target-"+target, row.Key)
		if err != nil {
			return true
		}
		ids["source-"+id] = true
	}
	if _, ok := monthlyCharge(c); ok {
		ids["source-"+monthlySource(in.Workspace, in.Normalized.Contract.ContractID, in.Normalized.Binding.Period)] = true
	}
	for _, state := range f.sales {
		for _, k := range keys {
			if _, found := slices.BinarySearch(state.Reservation.SourceKeys, k); found {
				return true
			}
		}
		for _, row := range in.Normalized.Rows {
			if state.RowDigests[row.Digest] {
				return true
			}
		}
		for _, line := range state.Reservation.Submission.Lines {
			if ids[line.Source] {
				return true
			}
		}
	}
	return false
}

func sourceKeys(c chargeCandidate) []string {
	in := c.Envelope.Input
	b := in.Normalized.Binding
	if len(in.Normalized.Rows) > financialDocumentLimit {
		return nil
	}
	keys := make([]string, 0, len(in.Normalized.Rows))
	for _, row := range in.Normalized.Rows {
		if row.Key.Key == "" {
			return nil
		}
		k, err := normalizedDigest([]string{"tax_sale_source_v1", in.Workspace, b.Provider, b.Scope, string(row.Key.Kind), row.Key.Document, row.Key.Key})
		if err != nil {
			return nil
		}
		keys = append(keys, k)
	}
	return keys
}
