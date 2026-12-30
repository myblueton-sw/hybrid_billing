package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

const scheduleIssueCommand = "bill_run.schedule_issue"
const invoiceHorizon = 5 * time.Minute
const invoiceGrace = 30 * time.Second

type scheduledInvoice struct {
	workspace, operator, cycle, contract, draft, digest, job, plan string
	due                                                            time.Time
	caller                                                         identity.Verifier
	owner                                                          sessionOwner
}

type scheduleIssueHandler struct{ s *Server }

func (h scheduleIssueHandler) Resolve(ws, target string) (commands.Target, commands.Resolution) {
	return (billRunIssueHandler{s: h.s}).Resolve(ws, target)
}

func (h scheduleIssueHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if s.invoiceQueue == nil {
		return commands.Outcome{}, refuse(commands.UnsupportedCapability)
	}
	at, err := time.Parse(time.RFC3339Nano, ctx.Fields["issue_at"])
	now := s.clock()
	if err != nil && ctx.Fields["issue_at"] != "" {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}
	found, ok := s.sessions.get(s.caller)
	v := scheduledInvoice{workspace: ctx.Workspace, operator: ctx.User, cycle: ctx.Target, contract: ctx.Fields["contract"], draft: ctx.Fields["document"], digest: ctx.Fields["document_digest"], due: at.UTC(), caller: s.caller, owner: found.owner}
	if s.cfg.InvoicePlanDir != "" {
		at, v.plan, err = s.monthlyTime(v, now)
		v.due = at
	}
	if err != nil || !at.After(now) || at.After(now.Add(invoiceHorizon)) {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}

	limit, mfa := s.stepUpTerms(ctx.Workspace, ctx.User, scheduleIssueCommand, ctx.Target)
	if !ok || mfa || at.After(found.authenticated.Add(limit)) || !at.Before(found.idleUntil) {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed)
	}

	hash, err := normalizedDigest([]string{v.workspace, v.operator, v.cycle, v.contract, v.draft, v.digest, v.due.Format(time.RFC3339Nano)})
	if err != nil {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	v.job = "scheduled-" + hash
	if err := s.checkScheduledInvoice(v, true); err != nil {
		return commands.Outcome{}, err
	}
	key := [2]string{v.workspace, v.draft}
	if _, exists := s.invoiceQueue[key]; exists || len(s.invoiceQueue) >= 256 {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed)
	}
	s.invoiceQueue[key] = v
	return commands.Outcome{BusinessState: "scheduled", ResultRevision: s.Next(), Fields: map[string]string{"job": v.job, "issue_at": v.due.Format(time.RFC3339Nano), "document": v.draft}}, nil
}

func (s *Server) checkScheduledInvoice(v scheduledInvoice, checkOnly bool) error {
	if !s.closingUsable() || s.financialIssuance == nil || s.held() || len(s.stranded) > 0 || s.checkpoint != nil && (s.checkpoint.failed.Load() || s.demoLoad.view().State == demoLoadRunning) {
		return refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human || s.answer.User() != v.operator || s.answer.Workspace() != v.workspace || !s.gate.Decide(s.answer, ConsoleClient, gate.Request{Action: gate.OperateClosing, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: v.workspace}}).Allowed {
		return refuse(commands.PermissionDenied)
	}
	cycle, err := s.closing.registry.CycleOf(v.workspace, v.cycle)
	if err != nil || s.closing.closed(v.workspace, v.cycle) {
		return refuse(commands.PrerequisiteFailed)
	}
	period := cycle.Cycle.Period
	if err := s.issuedDocument(v.workspace, v.operator, v.cycle, period, v.contract, v.draft, v.digest); err != nil {
		return err
	}
	p := s.financialIssuance.drafts[v.draft]
	if p.Application == nil || !selfSetup(p.Application.Configuration.Spec) || !validPlanHash(p.Application.Source.Basis.TaxApproval) {
		return refuse(commands.UnsupportedCapability)
	}
	if stale, err := s.issueEvidenceStale(v.workspace, v.cycle, period, v.contract, v.draft); err != nil || stale {
		return refuse(commands.EvidenceStale)
	}
	if err := s.closing.registry.CheckComplete(v.workspace, v.cycle, v.contract, closing.StageIssue, closing.Evidence{Kind: closing.EvidenceInternal, Reference: v.draft}, closing.Actor{ID: v.operator, Kind: closing.KindHuman}); err != nil {
		return closingRefusal(err)
	}
	return s.authorizedSelfInvoice(v.workspace, v.operator, v.draft, v.job, checkOnly)
}

func (s *Server) executeScheduledInvoice(v scheduledInvoice) (status string) {
	previous, answer := s.caller, s.answer
	defer func() {
		s.caller, s.answer = previous, answer
		if recover() != nil {
			s.enterHold("scheduled_invoice_interrupted")
			status = "reconcile"
		}
	}()
	now := s.clock()
	if now.Before(v.due) || now.After(v.due.Add(invoiceGrace)) {
		return "expired"
	}
	if s.sweepRoles() {
		s.counter++
	}
	found, ok := s.sessions.get(v.caller)
	if !ok || found.owner != v.owner || found.workspace != v.workspace || found.handle == "" || s.sessions.isDenied(v.caller) || s.stale(found) {
		return "denied"
	}
	a, _, err := s.identity.Boundary().Peek(v.caller, v.workspace)
	if err != nil || found.owner != (sessionOwner{a.User(), a.Workspace(), a.Epoch()}) || a.User() != v.operator {
		return "denied"
	}
	if fresh, _ := s.freshness(a, found); !fresh || s.stepUpCheck(v.caller, v.operator, scheduleIssueCommand, v.cycle) != "" {
		return "denied"
	}
	s.caller, s.answer = v.caller, gate.Answer(a)
	if v.plan != "" {
		if _, hash, e := s.monthlyTime(v, now); e != nil || hash != v.plan {
			return "blocked"
		}
	}
	if err := s.checkScheduledInvoice(v, false); err != nil {
		return "blocked"
	}
	s.counter++

	if !s.recordScheduledInvoice(v) {
		return "reconcile"
	}
	return "issued"
}

func invoiceTicks(stop <-chan struct{}, interval time.Duration, run func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			run()
		}
	}
}

func (s *Server) startInvoiceScheduler() {
	if s.cfg.UnattendedInvoices {
		s.startAutomation()
	}
	s.invoiceQueue = make(map[[2]string]scheduledInvoice)
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		invoiceTicks(s.stop, time.Second, s.runScheduledInvoices)
	}()
}

func (s *Server) runScheduledInvoices() {
	s.domain.Lock()
	defer s.domain.Unlock()
	due := make([]scheduledInvoice, 0)
	now := s.clock()
	for _, v := range s.invoiceQueue {
		if !now.Before(v.due) {
			due = append(due, v)
		}
	}
	slices.SortFunc(due, func(a, b scheduledInvoice) int {
		if n := a.due.Compare(b.due); n != 0 {
			return n
		}
		if a.job < b.job {
			return -1
		}
		if a.job > b.job {
			return 1
		}
		return 0
	})
	for _, v := range due {
		select {
		case <-s.stop:
			return
		default:
		}
		delete(s.invoiceQueue, [2]string{v.workspace, v.draft})
		result := s.executeScheduledInvoice(v)
		s.log.Info("scheduled_invoice", "job", v.job, "operator", v.operator, "result", result)
	}
}

type scheduledReceipt struct {
	Number, Draft, DraftDigest, SnapshotDigest string
}

func (s *Server) recordScheduledInvoice(v scheduledInvoice) bool {
	snap, err := s.financialIssuance.selfSnapshot(s.financialIssuance.drafts[v.draft])
	if err != nil || snap.IssuerKind != issuance.KindSystem || snap.Issuer != v.job || !validPlanHash(snap.Digest) {
		return false
	}
	f, err := os.OpenFile(filepath.Join(s.cfg.Data, v.job+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false
	}
	err = json.NewEncoder(f).Encode(scheduledReceipt{Number: snap.Number, Draft: v.draft, DraftDigest: v.digest, SnapshotDigest: snap.Digest})
	if err == nil {
		err = f.Sync()
	}
	return f.Close() == nil && err == nil
}
