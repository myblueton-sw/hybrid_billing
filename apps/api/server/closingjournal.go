package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
)

const (
	closingOpPolicy           = "approval_policy_set"
	closingOpCalendarPropose  = "calendar_propose"
	closingOpCalendarApprove  = "calendar_approve"
	closingOpCycleOpen        = "cycle_open"
	closingOpTargetsAdd       = "targets_add"
	closingOpItemComplete     = "item_complete"
	closingOpItemReplace      = "item_replace"
	closingOpItemHold         = "item_hold"
	closingOpItemRelease      = "item_release"
	closingOpWaiverRequest    = "waiver_request"
	closingOpWaiverApprove    = "waiver_approve"
	closingOpWaiverWithdraw   = "waiver_withdraw"
	billRunOpPropose          = "close_propose"
	billRunOpApprove          = "close_approve"
	billRunOpWithdraw         = "close_withdraw"
	closingCustomerApproved   = "approved"
	closingCustomerWaived     = "waived"
	closingTimeFormat         = time.RFC3339Nano
	closingEvidenceWaiverKind = "waiver"
)

type closingCalendarRecord struct {
	ID       string   `json:"id"`
	Zone     string   `json:"zone"`
	Weekend  []int    `json:"weekend,omitempty"`
	Holidays []string `json:"holidays,omitempty"`
	Close    int      `json:"close"`
	From     string   `json:"from"`
	To       string   `json:"to"`
}

type closingStageRecord struct {
	Stage    string `json:"stage"`
	Days     int    `json:"days"`
	Business bool   `json:"business,omitempty"`
	Basis    string `json:"basis"`
}

type closingCycleRecord struct {
	ID       string               `json:"id"`
	Period   string               `json:"period"`
	Calendar string               `json:"calendar"`
	Revision int                  `json:"revision"`
	Stages   []closingStageRecord `json:"stages"`
}

type closingEvidenceRecord struct {
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
}

type closingWaiverRecord struct {
	Reason   string `json:"reason"`
	Evidence string `json:"evidence"`
}

type closingRecord struct {
	V         int                    `json:"v"`
	Op        string                 `json:"op"`
	Workspace string                 `json:"workspace"`
	Actor     string                 `json:"actor"`
	At        string                 `json:"at"`
	Rationale string                 `json:"rationale,omitempty"`
	Calendar  *closingCalendarRecord `json:"calendar,omitempty"`
	Revision  int                    `json:"revision,omitempty"`
	Approval  string                 `json:"approval,omitempty"`
	Cycle     *closingCycleRecord    `json:"cycle,omitempty"`
	CycleID   string                 `json:"cycle_id,omitempty"`
	Period    string                 `json:"period,omitempty"`
	Dues      []string               `json:"dues,omitempty"`
	Contracts []string               `json:"contracts,omitempty"`
	Reason    string                 `json:"reason,omitempty"`
	Contract  string                 `json:"contract,omitempty"`
	Stage     string                 `json:"stage,omitempty"`
	Evidence  *closingEvidenceRecord `json:"evidence,omitempty"`
	Waiver    *closingWaiverRecord   `json:"waiver,omitempty"`
	Policy    string                 `json:"policy,omitempty"`
	Digest    string                 `json:"digest,omitempty"`
	Customers []billRunCustomer      `json:"customers,omitempty"`
	Seq       int                    `json:"seq,omitempty"`
}

type closingResult struct {
	calendar closing.CalendarView
	cycle    closing.CycleView
	item     closing.ItemView
}

func decodeClosingRecord(body []byte) (closingRecord, error) {
	var rec closingRecord
	if err := strictDecode(body, &rec); err != nil {
		return rec, err
	}
	canonical, err := json.Marshal(rec)
	switch {
	case err != nil || !bytes.Equal(canonical, body):
		return rec, errors.New("a record that is not in its canonical form")
	case rec.V != closingRecordVersion || rec.Actor == "" || rec.Workspace == "":
		return rec, errors.New("a record without its version, actor or workspace")
	}
	if _, err := time.Parse(closingTimeFormat, rec.At); err != nil {
		return rec, errors.New("a record without its time")
	}
	return rec, nil
}

func (c closingCalendarRecord) calendar() closing.Calendar {
	out := closing.Calendar{ID: c.ID, Zone: c.Zone, Holidays: append([]string(nil), c.Holidays...), Close: c.Close, Covers: closing.Range{From: c.From, To: c.To}}
	for _, day := range c.Weekend {
		out.Weekend = append(out.Weekend, time.Weekday(day))
	}
	return out
}

func (c closingCycleRecord) cycle() closing.Cycle {
	out := closing.Cycle{ID: c.ID, Period: c.Period, Calendar: c.Calendar, Revision: c.Revision}
	for _, st := range c.Stages {
		out.Stages = append(out.Stages, closing.StageSpec{Stage: st.Stage, Rule: closing.Rule{Days: st.Days, Business: st.Business}, Basis: st.Basis})
	}
	return out
}

func cycleDues(v closing.CycleView) []string {
	out := []string{}
	for _, st := range v.Stages {
		out = append(out, st.OriginalDue.UTC().Format(closingTimeFormat))
	}
	return out
}

func (h *closingHost) apply(rec *closingRecord, replay bool) (closingResult, error) {
	at, err := time.Parse(closingTimeFormat, rec.At)
	if err != nil {
		return closingResult{}, closing.ErrInvalid
	}
	h.at = at
	actor := closing.Actor{ID: rec.Actor, Kind: closing.KindHuman}
	ws, id := rec.Workspace, rec.CycleID
	var out closingResult
	switch rec.Op {
	case closingOpPolicy:
		if rec.Policy != closingPolicyOn && rec.Policy != closingPolicyOff {
			return out, closing.ErrInvalid
		}
		h.policies[ws] = closingPolicy{Value: rec.Policy, Actor: rec.Actor, At: at}
		return out, nil
	case closingOpCalendarPropose:
		if rec.Calendar == nil {
			return out, closing.ErrInvalid
		}
		out.calendar, err = h.registry.ProposeCalendar(ws, rec.Calendar.calendar(), actor)
		if err == nil {
			err = h.settle(rec, replay, out.calendar.Revision, nil)
		}
		return out, err
	case closingOpCalendarApprove:
		if rec.Calendar == nil {
			return out, closing.ErrInvalid
		}
		if rec.Approval == closing.ApprovalPolicyOff {
			out.calendar, err = h.registry.SelfApproveCalendar(ws, rec.Calendar.ID, rec.Revision, actor)
		} else {
			out.calendar, err = h.registry.ApproveCalendar(ws, rec.Calendar.ID, rec.Revision, actor)
		}
		if err == nil && replay && out.calendar.Approval != rec.Approval {
			return out, errClosingReplay
		}
		rec.Approval = out.calendar.Approval
		return out, err
	case closingOpCycleOpen:
		if rec.Cycle == nil {
			return out, closing.ErrInvalid
		}
		out.cycle, err = h.registry.OpenCycle(ws, rec.Cycle.cycle(), actor)
		if err == nil {
			err = h.settle(rec, replay, out.cycle.Sequence, cycleDues(out.cycle))
		}
		return out, err
	case closingOpTargetsAdd:
		out.cycle, err = h.registry.AddTargets(ws, id, closing.Addition{Targets: append([]string(nil), rec.Contracts...), Reason: rec.Reason}, actor)
		if err == nil {
			err = h.settle(rec, replay, out.cycle.Sequence, nil)
		}
		return out, err
	}
	switch rec.Op {
	case closingOpItemComplete:
		if rec.Evidence == nil {
			return out, closing.ErrInvalid
		}
		out.item, err = h.registry.Complete(ws, id, rec.Contract, rec.Stage, closing.Evidence{Kind: rec.Evidence.Kind, Reference: rec.Evidence.Reference}, actor)
	case closingOpItemReplace:
		out.item, err = h.replaceIssue(rec, actor, replay)
	case closingOpItemHold:
		out.item, err = h.registry.Hold(ws, id, rec.Contract, rec.Stage, rec.Reason, actor)
	case closingOpItemRelease:
		out.item, err = h.registry.Release(ws, id, rec.Contract, rec.Stage, actor)
	case closingOpWaiverRequest:
		if rec.Waiver == nil {
			return out, closing.ErrInvalid
		}
		out.item, err = h.registry.RequestWaiver(ws, id, rec.Contract, rec.Stage, closing.Waiver{Reason: rec.Waiver.Reason, Evidence: rec.Waiver.Evidence}, actor)
	case closingOpWaiverApprove:
		out.item, err = h.registry.ApproveWaiver(ws, id, rec.Contract, rec.Stage, actor)
	case closingOpWaiverWithdraw:
		out.item, err = h.registry.WithdrawWaiver(ws, id, rec.Contract, rec.Stage, actor)
	default:
		return out, closing.ErrInvalid
	}
	if err != nil {
		return out, err
	}
	cycle, err := h.registry.CycleOf(ws, id)
	if err != nil {
		return out, err
	}
	out.cycle = cycle
	return out, h.settle(rec, replay, cycle.Sequence, nil)
}

func (h *closingHost) settle(rec *closingRecord, replay bool, seq int, dues []string) error {
	if replay {
		if rec.Seq != seq || dues != nil && !slices.Equal(rec.Dues, dues) {
			return errClosingReplay
		}
		return nil
	}
	rec.Seq, rec.Dues = seq, dues
	return nil
}

func (h *closingHost) applyClose(rec closingRecord) error {
	at, err := time.Parse(closingTimeFormat, rec.At)
	if err != nil || rec.CycleID == "" || rec.Digest == "" {
		return closing.ErrInvalid
	}
	key := [2]string{rec.Workspace, rec.CycleID}
	current := h.closes[key]
	switch rec.Op {
	case billRunOpPropose:
		if current != nil || len(rec.Customers) == 0 || rec.Period == "" {
			return errClosingReplay
		}
		h.closes[key] = &billRunClose{Cycle: rec.CycleID, Period: rec.Period, State: closingClosePending, Proposer: rec.Actor, Proposed: at, Digest: rec.Digest,
			Customers: append([]billRunCustomer(nil), rec.Customers...)}
	case billRunOpApprove:
		if current == nil || current.State != closingClosePending || current.Digest != rec.Digest || current.Proposer == rec.Actor {
			return errClosingReplay
		}
		current.State, current.Approver, current.Approved = closingCloseClosed, rec.Actor, at
	case billRunOpWithdraw:
		if current == nil || current.State != closingClosePending || current.Digest != rec.Digest || current.Proposer != rec.Actor {
			return errClosingReplay
		}
		delete(h.closes, key)
	default:
		return closing.ErrInvalid
	}
	return nil
}
