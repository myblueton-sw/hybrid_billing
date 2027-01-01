package server

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"time"
)

func (s *Server) runRecurring() {
	defer func() {
		if recover() != nil {
			s.domain.Lock()
			defer s.domain.Unlock()
			s.enterHold("erp_dispatch_interrupted")
		}
	}()
	h := s.recurring
	for _, j := range s.recurringBatch() {
		select {
		case <-s.stop:
			return
		default:
		}
		current := func() bool {
			if j.ManualDigest != "" {
				s.simulation.mu.Lock()
				defer s.simulation.mu.Unlock()
				if !s.simulation.ledgers[0].currentManual(j) {
					return false
				}
			}
			s.domain.RLock()
			defer s.domain.RUnlock()
			return s.scheduleAccess(SampleAdmin) && s.scheduleAccess(SampleAdmin2) && s.recurringAllowed(j.Customer, j.Contract, j.Month)
		}
		if !current() {
			continue
		}
		result := h.transfer(j, current, h.queue[j.Key] != newInvoice)
		if filePresent(h.dir, "attempt-"+j.Key+".json") {
			h.queue[j.Key] = awaitingReceipt
		}
		s.simulation.mu.Lock()
		h.results[j.Key] = result
		s.simulation.mu.Unlock()
	}
}

func (s *Server) recurringBatch() []recurringJob {
	sim := s.simulation
	sim.mu.Lock()
	defer sim.mu.Unlock()
	s.domain.RLock()
	defer s.domain.RUnlock()
	if !s.scheduleAccess(SampleAdmin) || !s.scheduleAccess(SampleAdmin2) {
		return nil
	}
	now := s.clock()
	l, e := sim.ledger(session{workspace: SampleWorkspace}, now)
	if e != nil || l.export.Origin == "" || l.state.Schedules == nil {
		return nil
	}
	h := s.recurring
	for i := range portfolioPeriods {
		if err := l.issueDue(i, now, h.binding, s.recurringAllowed); err != nil {
			s.log.Error("msp_invoice_schedule", "period", portfolioPeriods[i])
			break
		}
	}
	if h.revision != l.state.Revision {
		h.jobs = nil
		for _, m := range portfolioPeriods {
			h.jobs = append(h.jobs, l.state.Months[m].recurringJobs(m)...)
		}
		h.revision = l.state.Revision
		h.cursor = [3]int{}
		h.queue = make(map[string]int, len(h.jobs))
		for _, j := range h.jobs {
			if filePresent(h.dir, "posted-"+j.Key+".json") {
				h.queue[j.Key] = savedReceipt
			} else if filePresent(h.dir, "attempt-"+j.Key+".json") || filePresent(h.dir, "draft-"+j.Key+".json") {
				h.queue[j.Key] = awaitingReceipt
			}
		}
	}
	return h.takeDue(now, s.recurringAllowed)
}

const (
	newInvoice = iota
	awaitingReceipt
	savedReceipt
)

func (h *recurringHost) takeDue(now time.Time, allowed func(string, string, string) bool) []recurringJob {
	var batch []recurringJob
	for _, lane := range []int{savedReceipt, awaitingReceipt, newInvoice} {
		quota := [3]int{16, 64, 512}[lane]
		for n := 0; n < len(h.jobs) && quota > 0; n++ {
			j := h.jobs[h.cursor[lane]]
			h.cursor[lane] = (h.cursor[lane] + 1) % len(h.jobs)
			if h.queue[j.Key] != lane || j.Binding != h.binding || h.results[j.Key].State == "posted" || h.next[j.Key].After(now) || !allowed(j.Customer, j.Contract, j.Month) {
				continue
			}
			batch = append(batch, j)
			h.next[j.Key] = now.Add(10 * time.Second)
			quota--
		}
	}
	return batch
}

func (h *recurringHost) exchange(j recurringJob, current func() bool) erpconnect.Result {
	return h.transfer(j, current, false)
}

func (h *recurringHost) transfer(j recurringJob, current func() bool, statusOnly bool) erpconnect.Result {
	fail := erpconnect.Result{State: "reconcile"}
	scope, ok := h.customers[j.Customer]
	if !ok || j.Key != recurringKey(j.Month, j.Account) || j.Binding != h.binding || j.Charge <= 0 {
		return fail
	}
	amount := fmt.Sprintf("%d.%02d", j.Charge/100, j.Charge%100)
	sub := erpconnect.Submission{Scope: scope, Invoice: erpconnect.Invoice{Key: j.Key, Date: j.Issued.UTC().Format(time.DateOnly), Net: amount, Tax: "0.00", Gross: amount}}
	attempt := "attempt-" + j.Key + ".json"
	var prior erpconnect.Submission
	op := "status"
	ctx, cancel := scheduleDeadline(context.Background(), scheduleERPDispatch)
	defer cancel()
	if filePresent(h.dir, attempt) {
		if !readPrivate(h.dir, attempt, &prior) || cycleDigest(prior) != cycleDigest(sub) {
			return fail
		}
	} else {
		if statusOnly || filePresent(h.dir, "draft-"+j.Key+".json") || filePresent(h.dir, "posted-"+j.Key+".json") || h.registry.CheckMode(ctx, scope, false, 0) != nil || !current() {
			return fail
		}
		raw, _ := json.Marshal(sub)
		if exclusiveInvoiceFile(h.dir, attempt, raw) != nil {
			return fail
		}
		op = "submit"
	}
	var draft, posted erpconnect.Result
	if filePresent(h.dir, "draft-"+j.Key+".json") && (!readPrivate(h.dir, "draft-"+j.Key+".json", &draft) || draft.ID <= 0 || draft.State != "draft" || draft.Key != j.Key) {
		return fail
	}
	if filePresent(h.dir, "posted-"+j.Key+".json") {
		if !readPrivate(h.dir, "posted-"+j.Key+".json", &posted) || posted.ID <= 0 || posted.Key != j.Key || posted.State != "posted" || posted.Number == "" || posted.Number == "/" || draft.ID != 0 && draft.ID != posted.ID {
			return fail
		}
		return posted
	}
	if !current() {
		return fail
	}
	r, err := h.registry.Exchange(ctx, sub, op)
	if err != nil || draft.ID != 0 && r.ID != draft.ID {
		return fail
	}
	if r != draft {
		raw, _ := json.Marshal(r)
		if exclusiveInvoiceFile(h.dir, r.State+"-"+j.Key+".json", raw) != nil {
			return fail
		}
	}
	return r
}
