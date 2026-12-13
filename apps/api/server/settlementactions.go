package server

import (
	"math"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	settlementApprovals        = "approvals_waiting"
	settlementAccountsNoCharge = "accounts_with_data_no_charge"
	settlementNotCalculated    = "customers_not_calculated"
	settlementReconciliations  = "reconciliations_to_confirm"
	settlementInquiries        = "inquiries_open"
	settlementNotIssued        = "invoices_not_issued_after_close"
	settlementCloseDeadline    = "close_deadline"
	settlementDataNotReceived  = "data_not_received"

	settlementStateOK            = "ok"
	settlementStateUnavailable   = "unavailable"
	settlementStateNotApplicable = "not_applicable"

	settlementNotWired           = "source_not_wired"
	settlementDependency         = "dependency_unavailable"
	settlementAuthority          = "authority_unavailable"
	settlementScanLimit          = "scan_limit"
	settlementNoRun              = "no_bill_run"
	settlementRunClosed          = "run_closed"
	settlementNoCloseStage       = "no_approve_stage"
	settlementReconcileScanLimit = 10000
)

var settlementActionOrder = []string{settlementApprovals, settlementAccountsNoCharge, settlementNotCalculated, settlementReconciliations, settlementInquiries,
	settlementNotIssued, settlementCloseDeadline, settlementDataNotReceived}

type settlementRight struct {
	Right string `json:"right"`
	Kind  string `json:"kind"`
}

type settlementTarget struct {
	Screen  string            `json:"screen"`
	Filters map[string]string `json:"filters"`
}

type settlementAction struct {
	Kind    string            `json:"kind"`
	State   string            `json:"state"`
	Reason  string            `json:"reason,omitzero"`
	Count   *int              `json:"count,omitempty"`
	DueAt   time.Time         `json:"due_at,omitzero"`
	PastDue bool              `json:"past_due,omitzero"`
	Target  settlementTarget  `json:"target"`
	Act     []settlementRight `json:"act"`
}

type settlementViewer struct {
	answer    gate.Answer
	workspace string
	user      string
	now       time.Time
}

type settlementCheck struct {
	action gate.Action
	kind   string
	fields []string
}

func (s *Server) settlementAllowed(v settlementViewer, checks ...settlementCheck) (bool, bool) {
	unavailable := false
	for _, c := range checks {
		decision := s.gate.Decide(v.answer, ConsoleClient, gate.Request{Action: c.action, Kind: c.kind, Fields: c.fields, Resource: gate.Resource{WorkspaceID: v.workspace}})
		if decision.Allowed {
			return true, false
		}
		unavailable = unavailable || decision.Code == gate.AuthorityUnavailable
	}
	return false, unavailable
}

func settlementCount(n int) *int { return &n }

func settlementItem(kind, state, reason string, count *int) settlementAction {
	return settlementAction{Kind: kind, State: state, Reason: reason, Count: count}
}

func settlementTargetOf(kind, period, cycle string) settlementTarget {
	filters := map[string]string{}
	screen := ""
	switch kind {
	case settlementApprovals:
		screen, filters["view"], filters["kind"], filters["assignee"] = "B09", "pending", "billing_result", "me"
	case settlementAccountsNoCharge:
		screen, filters["period"], filters["blocker"] = "B08", period, "account_data_no_charge"
	case settlementNotCalculated:
		screen, filters["period"], filters["status"] = "B08", period, billRunNotCalculated
	case settlementReconciliations:
		screen, filters["state"] = "S06", string(reconcile.Open)
	case settlementInquiries:
		screen, filters["view"], filters["state"] = "B11", "cases", "open"
	case settlementNotIssued:
		screen, filters["period"], filters["state"] = "I01", period, "not_issued"
	case settlementCloseDeadline:
		screen, filters["cycle"] = "U02", cycle
		if cycle == "" {
			filters["cycle"] = closingCyclePrefix + period
		}
	case settlementDataNotReceived:
		screen, filters["view"], filters["period"] = "S03", "completeness", period
	}
	return settlementTarget{Screen: screen, Filters: filters}
}

func settlementActOf(kind string) []settlementRight {
	switch kind {
	case settlementApprovals:
		return []settlementRight{{Right: string(gate.Approve), Kind: "charge_approval"}}
	case settlementAccountsNoCharge, settlementNotCalculated:
		return []settlementRight{{Right: string(gate.UsePricingPolicy), Kind: pricingauthority.ResourceKind}}
	case settlementReconciliations:
		return []settlementRight{{Right: string(gate.ApproveReconciliation), Kind: gate.InstallationKind}}
	case settlementNotIssued:
		return []settlementRight{{Right: string(gate.SubmitIssuanceDraft), Kind: draftauthority.ResourceKind}}
	case settlementCloseDeadline:
		return []settlementRight{{Right: string(gate.OperateClosing), Kind: gate.InstallationKind}, {Right: string(gate.ApproveClosing), Kind: gate.InstallationKind}}
	}
	return []settlementRight{}
}

func (s *Server) settlementActions(v settlementViewer, period string, current settlementRun) []settlementAction {
	out := []settlementAction{}
	for _, kind := range settlementActionOrder {
		item, shown := s.settlementActionOf(v, kind, period, current)
		if !shown {
			continue
		}
		item.Target = settlementTargetOf(kind, period, current.cycle.Cycle.ID)
		item.Act = settlementActOf(kind)
		out = append(out, item)
	}
	return out
}

func (s *Server) settlementActionOf(v settlementViewer, kind, period string, current settlementRun) (settlementAction, bool) {
	switch kind {
	case settlementApprovals:
		return s.settlementApprovalsItem(v)
	case settlementNotCalculated:
		if !current.found {
			return settlementItem(kind, settlementStateNotApplicable, settlementNoRun, nil), true
		}
		return settlementItem(kind, settlementStateOK, "", settlementCount(current.summary.Counts[billRunNotCalculated])), true
	case settlementReconciliations:
		return s.settlementReconcileItem(v)
	case settlementCloseDeadline:
		return settlementDeadlineItem(v.now, current, s.closing.closed(v.workspace, current.cycle.Cycle.ID)), true
	case settlementDataNotReceived:
		allowed, unavailable := s.settlementAllowed(v, settlementCheck{action: gate.View, kind: ReaderKind, fields: []string{ReaderField}})
		if !allowed && !unavailable {
			return settlementAction{}, false
		}
		if unavailable {
			return settlementItem(kind, settlementStateUnavailable, settlementAuthority, nil), true
		}
	case settlementNotIssued:
		allowed, unavailable := s.settlementAllowed(v, settlementCheck{action: gate.ViewCost, kind: draftauthority.ResourceKind, fields: []string{draftauthority.EvidenceField}})
		if !allowed && !unavailable {
			return settlementAction{}, false
		}
		if unavailable {
			return settlementItem(kind, settlementStateUnavailable, settlementAuthority, nil), true
		}
	}
	return settlementItem(kind, settlementStateUnavailable, settlementNotWired, nil), true
}

func (s *Server) settlementApprovalsItem(v settlementViewer) (settlementAction, bool) {
	allowed, unavailable := s.settlementAllowed(v, settlementCheck{action: gate.View, kind: approvalKind, fields: []string{approvalField}})
	if !allowed && !unavailable {
		return settlementAction{}, false
	}
	if unavailable {
		return settlementItem(settlementApprovals, settlementStateUnavailable, settlementAuthority, nil), true
	}
	probe := s.gate.CheckApproval(v.answer, v.user, gate.Request{Action: gate.Approve, Kind: "charge_approval", Resource: gate.Resource{WorkspaceID: v.workspace}})
	switch probe.Code {
	case gate.AuthorityUnavailable:
		return settlementItem(settlementApprovals, settlementStateUnavailable, settlementAuthority, nil), true
	case gate.SelfApprovalDenied:
	default:
		return settlementAction{}, false
	}
	if s.faulty("approvals") || s.approvals == nil || len(s.financialCharges) > approvalCap {
		return settlementItem(settlementApprovals, settlementStateUnavailable, settlementDependency, nil), true
	}
	count := 0
	for id, b := range s.financialCharges {
		if b.Workspace != v.workspace {
			continue
		}
		view, _, err := s.financialChargeRecord(v.workspace, id)
		if err != nil {
			return settlementItem(settlementApprovals, settlementStateUnavailable, settlementDependency, nil), true
		}
		if view.State != approvals.StatePending || view.Requester == v.user {
			continue
		}
		decision := s.gate.CheckApproval(v.answer, view.Subject.Author, gate.Request{Action: gate.Approve, Kind: "charge_approval", Resource: gate.Resource{WorkspaceID: v.workspace}})
		if decision.Code == gate.AuthorityUnavailable {
			return settlementItem(settlementApprovals, settlementStateUnavailable, settlementAuthority, nil), true
		}
		if decision.Allowed {
			count++
		}
	}
	return settlementItem(settlementApprovals, settlementStateOK, "", settlementCount(count)), true
}

func (s *Server) settlementReconcileItem(v settlementViewer) (settlementAction, bool) {
	checks := []settlementCheck{}
	for _, right := range gate.ReconcileRights() {
		checks = append(checks, settlementCheck{action: right, kind: gate.InstallationKind})
	}
	allowed, unavailable := s.settlementAllowed(v, checks...)
	if allowed && s.chargeProducer == nil {
		allowed = false
	}
	if !allowed && !unavailable {
		return settlementAction{}, false
	}
	if !allowed {
		return settlementItem(settlementReconciliations, settlementStateUnavailable, settlementAuthority, nil), true
	}
	registry := s.reconciliation
	if registry == nil || registry.Failed() {
		return settlementItem(settlementReconciliations, settlementStateUnavailable, settlementDependency, nil), true
	}
	ids, err := registry.RunIDs(v.workspace)
	if err != nil {
		return settlementItem(settlementReconciliations, settlementStateUnavailable, settlementDependency, nil), true
	}
	if len(ids) > settlementReconcileScanLimit {
		return settlementItem(settlementReconciliations, settlementStateUnavailable, settlementScanLimit, nil), true
	}
	count := 0
	for _, id := range ids {
		if id.Evicted {
			continue
		}
		run, err := registry.Run(v.workspace, id.ID)
		if err != nil {
			return settlementItem(settlementReconciliations, settlementStateUnavailable, settlementDependency, nil), true
		}
		if run.State == reconcile.Open && !run.Superseded {
			count++
		}
	}
	return settlementItem(settlementReconciliations, settlementStateOK, "", settlementCount(count)), true
}

func settlementDeadlineItem(now time.Time, current settlementRun, closed bool) settlementAction {
	switch {
	case !current.found:
		return settlementItem(settlementCloseDeadline, settlementStateNotApplicable, settlementNoRun, nil)
	case closed:
		return settlementItem(settlementCloseDeadline, settlementStateNotApplicable, settlementRunClosed, nil)
	}
	for _, st := range current.cycle.Stages {
		if st.Spec.Stage != closing.StageApprove {
			continue
		}
		due := st.CurrentDue.UTC()
		days := int(math.Ceil(due.Sub(now).Hours() / 24))
		item := settlementItem(settlementCloseDeadline, settlementStateOK, "", settlementCount(days))
		item.DueAt, item.PastDue = due, !now.Before(due)
		return item
	}
	return settlementItem(settlementCloseDeadline, settlementStateUnavailable, settlementNoCloseStage, nil)
}
