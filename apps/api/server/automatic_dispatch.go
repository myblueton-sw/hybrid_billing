package server

import (
	"context"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

type dispatchRecord struct {
	Job, Policy, Contract, Period, Snapshot string
	Submission                              erpconnect.Submission
}
type dispatch struct {
	Record     dispatchRecord
	Next       time.Time
	Reads      int
	StatusOnly bool
}

func (s *Server) queueDispatch(m mandate, d financialDraftRecord, v issuance.Snapshot) bool {
	b := d.Application.Source.Basis
	gross, ok := new(big.Rat).SetString(v.Draft.Total)
	if !ok || !sameAmount(v.Draft.Total, b.TaxGross) || v.External || v.Statutory || v.IssuerKind != issuance.KindSystem || v.Draft.Currency != b.Subject.Currency || v.Draft.Contract != m.Policy.Contract || v.Draft.Customer != m.Policy.Customer || v.Draft.Entity != m.Policy.Issuer {
		return false
	}
	loc, e := time.LoadLocation(m.Plan.Zone)
	if e != nil {
		return false
	}
	invoice := erpconnect.Invoice{Key: v.Issuer, Date: v.IssuedAt.In(loc).Format(time.DateOnly), Net: b.Net, Tax: b.Tax, Gross: gross.FloatString(b.Scale)}
	invoice.Lines, ok = deliveryLines(*m.Policy.Route, b)
	if !ok {
		return false
	}
	rec := dispatchRecord{v.Issuer, m.Digest, m.Policy.Contract, b.Period, v.Digest, erpconnect.Submission{Scope: m.Policy.Route.Scope, Invoice: invoice}}
	return s.storeDispatch(rec)
}
func (s *Server) storeDispatch(rec dispatchRecord) bool {
	raw, e := json.Marshal(rec)
	if e != nil || exclusiveInvoiceFile(s.cfg.InvoicePlanDir, "outbox-"+rec.Job+".json", raw) != nil {
		return false
	}
	s.automation.pending[rec.Job] = dispatch{Record: rec}
	return true
}

func (s *Server) recoverDispatch(m mandate) {
	if m.Paused || m.Policy.Route == nil {
		return
	}
	dir := s.cfg.InvoicePlanDir
	files, e := os.ReadDir(dir)
	if e != nil {
		return
	}
	for _, file := range files {
		name := file.Name()
		if !strings.HasPrefix(name, "outbox-monthly-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		var r dispatchRecord
		if !readPrivate(dir, name, &r) || r.Contract != m.Policy.Contract || r.Policy != m.Digest || r.Submission.Scope != m.Policy.Route.Scope || !validPlanHash(r.Snapshot) {
			continue
		}
		hash, _ := normalizedDigest([]string{m.Policy.Workspace, r.Contract, r.Period})
		if r.Job != "monthly-"+hash || name != "outbox-"+r.Job+".json" || r.Submission.Invoice.Key != r.Job {
			continue
		}
		var complete scheduledReceipt
		if !readPrivate(dir, "complete-"+r.Job+".json", &complete) || complete.SnapshotDigest != r.Snapshot {
			continue
		}
		if _, e := os.Lstat(filepath.Join(dir, "posted-"+r.Job+".json")); !os.IsNotExist(e) {
			continue
		}
		if _, ok := s.automation.pending[r.Job]; !ok {
			s.automation.pending[r.Job] = dispatch{Record: r, StatusOnly: true}
		}
	}
}

func (s *Server) nextDispatch() (dispatchRecord, erpconnect.Registry, string) {
	s.domain.Lock()
	defer s.domain.Unlock()
	dir := s.cfg.InvoicePlanDir
	for key, item := range s.automation.pending {
		r := item.Record
		if item.Next.After(s.clock()) || item.Reads >= 1440 {
			continue
		}
		m, ok := s.automation.policies[r.Contract]
		if !ok && s.demoOdoo != nil && item.StatusOnly && r.Job == "monthly-"+s.demoOdoo.claim && r.Period == s.demoOdoo.period {
			m = s.demoOdoo.recovery
			ok = m.Digest == r.Policy && s.demoOdooActive(m)
		} else {
			ok = ok && s.activeMandate(m, r.Period)
		}
		if !ok || m.Paused || m.Digest != r.Policy || m.Policy.Route == nil {
			continue
		}
		route := m.Policy.Route
		var live dispatchRecord
		if !readPrivate(dir, "outbox-"+key+".json", &live) || !reflect.DeepEqual(live, r) || route.Scope != r.Submission.Scope || os.Getenv("HB_ODOO_ORIGIN") != route.Origin || os.Getenv("HB_ODOO_DATABASE") != route.Database {
			continue
		}
		reg := s.automationERP(*route)
		if reg == nil {
			continue
		}
		op := "status"
		if !item.StatusOnly {
			item.StatusOnly = true
			if exclusiveInvoiceFile(dir, "attempt-"+key+".json", []byte("{}")) == nil {
				op = "submit"
			}
		}
		item.Next = s.clock().Add(time.Minute)
		if s.demoOdoo != nil {
			item.Next = s.clock().Add(5 * time.Second)
		}
		item.Reads++
		s.automation.pending[key] = item
		return r, reg, op
	}
	return dispatchRecord{}, nil, ""
}

func (s *Server) runDispatch() {
	defer func() {
		if recover() != nil {
			s.domain.Lock()
			defer s.domain.Unlock()
			s.enterHold("erp_dispatch_interrupted")
		}
	}()
	select {
	case <-s.stop:
		return
	default:
	}
	r, reg, op := s.nextDispatch()
	if op == "" {
		return
	}
	ctx, cancel := scheduleDeadline(context.Background(), scheduleERPDispatch)
	defer cancel()
	result, e := reg.Exchange(ctx, r.Submission, op)
	s.domain.Lock()
	defer s.domain.Unlock()
	status := "reconcile"
	if e == nil {
		data, _ := json.Marshal(result)
		name := result.State + "-" + r.Job + ".json"
		var prior erpconnect.Result
		if readPrivate(s.cfg.InvoicePlanDir, "draft-"+r.Job+".json", &prior) && prior.ID != result.ID {
			e = ErrConfig
		}
		if e == nil && (exclusiveInvoiceFile(s.cfg.InvoicePlanDir, name, data) == nil || readPrivate(s.cfg.InvoicePlanDir, name, &prior) && prior == result) {
			status = result.State
			if status == "posted" {
				delete(s.automation.pending, r.Job)
			}
		}
	}
	s.log.Info("erp_invoice", "job", r.Job, "result", status)
}

func deliveryLines(route autoRoute, b financialIssuanceSource) ([]erpconnect.InvoiceLine, bool) {
	if route.Aggregate == route.PerLine {
		return nil, false
	}
	if route.Aggregate {
		return nil, route.Scope.Currency != "KRW" || len(b.Rows) <= 1
	}
	if len(b.Rows) == 0 || len(b.Rows) > 100 || b.Scale < 0 || b.Scale > 4 {
		return nil, false
	}
	lines := make([]erpconnect.InvoiceLine, 0, len(b.Rows))
	for _, row := range b.Rows {
		n, ok := new(big.Rat).SetString(row.Net)
		t, valid := new(big.Rat).SetString(row.Tax)
		if !ok || !valid || n.Sign() <= 0 || t.Sign() < 0 || !sameAmount(row.Net, n.FloatString(b.Scale)) || !sameAmount(row.Tax, t.FloatString(b.Scale)) {
			return nil, false
		}
		lines = append(lines, erpconnect.InvoiceLine{Net: n.FloatString(b.Scale), Tax: t.FloatString(b.Scale), Gross: new(big.Rat).Add(n, t).FloatString(b.Scale)})
	}
	return lines, true
}
