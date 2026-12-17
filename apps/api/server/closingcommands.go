package server

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	closingCommand      = "closing."
	billRunCommand      = "bill_run."
	closingPolicyTarget = "closing-policy"
	closingCyclePrefix  = "bill-run-"
	closingContractsMax = 100
)

var closingSeparation = map[string]string{
	"closing.calendar_approve": "approve by another member with approve_closing (self_approval_denied); the proposer may approve alone only while closing.approval_policy_set is off, recorded as policy_off",
	"closing.waiver_approve":   "approve by another member with approve_closing (self_approval_denied); only the requester withdraws (not_requester)",
	"bill_run.close_approve":   "approve by another member with approve_closing (self_approval_denied); digest must equal the pending close and a fresh snapshot (evidence_stale); no reopen after close",
}

var closingPeriodForm = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

var closingCommandRights = map[string]gate.Action{
	closingOpPolicy: gate.AdministerInstallation, closingOpCalendarPropose: gate.OperateClosing, closingOpCalendarApprove: gate.ApproveClosing,
	closingOpCycleOpen: gate.OperateClosing, closingOpTargetsAdd: gate.OperateClosing, closingOpItemComplete: gate.OperateClosing, closingOpItemHold: gate.OperateClosing,
	closingOpItemRelease: gate.OperateClosing, closingOpWaiverRequest: gate.OperateClosing, closingOpWaiverApprove: gate.ApproveClosing,
	closingOpWaiverWithdraw: gate.OperateClosing, billRunOpPropose: gate.OperateClosing, billRunOpApprove: gate.ApproveClosing, billRunOpWithdraw: gate.OperateClosing,
}

var closingCommandOrder = []string{closingOpPolicy, closingOpCalendarPropose, closingOpCalendarApprove, closingOpCycleOpen, closingOpTargetsAdd, closingOpItemComplete,
	closingOpItemHold, closingOpItemRelease, closingOpWaiverRequest, closingOpWaiverApprove, closingOpWaiverWithdraw}

var billRunCommandOrder = []string{billRunOpPropose, billRunOpApprove, billRunOpWithdraw}

var closingReasons = []string{closing.RefusalNotPending, closing.RefusalNotApproved, closing.RefusalOutsideCalendar, closing.RefusalStageOrder, closing.RefusalWaiverPending,
	closing.RefusalState, closing.RefusalNotRequester, closing.RefusalZoneUnavailable, closing.RefusalTargetPresent, closing.RefusalCalendarPending, "not_found", "limit",
	reasonUnknownContract, reasonApprovalNotReady, reasonStageUnavailable, reasonRunClosed, reasonClosePending, reasonCustomerHeld, reasonNotReady, reasonNoCustomers, reasonIssueEvidenceStale}

type closingHandler struct {
	s    *Server
	kind string
}

func closingCommandID(kind string) string {
	if strings.HasPrefix(kind, "close_") {
		return billRunCommand + kind
	}
	return closingCommand + kind
}

func closingFields(kind string) []commands.Field {
	contract := commands.Field{Name: "contract", Type: commands.ID, Required: true}
	stage := commands.Field{Name: "stage", Type: commands.Enum, Required: true, Values: closingCycleStages}
	approveStage := commands.Field{Name: "stage", Type: commands.Enum, Required: true, Values: []string{closing.StageApprove}}
	reason := commands.Field{Name: "reason", Type: commands.ID, Required: true}
	switch kind {
	case closingOpPolicy:
		return []commands.Field{{Name: "calendar_approval", Type: commands.Enum, Required: true, Values: []string{closingPolicyOn, closingPolicyOff}}}
	case closingOpCalendarPropose:
		return []commands.Field{{Name: "zone", Type: commands.Text, Required: true}, {Name: "weekend", Type: commands.Text}, {Name: "holidays", Type: commands.Text},
			{Name: "close_minute", Type: commands.Integer, Required: true}, {Name: "covers_from", Type: commands.Text, Required: true}, {Name: "covers_to", Type: commands.Text, Required: true}}
	case closingOpCalendarApprove:
		return []commands.Field{{Name: "revision", Type: commands.Integer, Required: true}}
	case closingOpCycleOpen:
		out := []commands.Field{{Name: "period", Type: commands.Text, Required: true}, {Name: "calendar", Type: commands.ID, Required: true}, {Name: "calendar_revision", Type: commands.Integer, Required: true}}
		for _, st := range closingCycleStages {
			out = append(out, commands.Field{Name: st + "_days", Type: commands.Integer, Required: true}, commands.Field{Name: st + "_business", Type: commands.Boolean, Required: true})
		}
		return out
	case closingOpTargetsAdd:
		return []commands.Field{{Name: "contracts", Type: commands.Text, Required: true}, reason}
	case closingOpItemComplete:
		return []commands.Field{contract, stage, {Name: "approval", Type: commands.ID}}
	case closingOpItemHold:
		return []commands.Field{contract, stage, reason}
	case closingOpItemRelease:
		return []commands.Field{contract, stage}
	case closingOpWaiverRequest:
		return []commands.Field{contract, approveStage, reason, {Name: "evidence", Type: commands.ID, Required: true}}
	case closingOpWaiverApprove, closingOpWaiverWithdraw:
		return []commands.Field{contract, approveStage}
	case billRunOpApprove:
		return []commands.Field{{Name: "digest", Type: commands.ID, Required: true}}
	}
	return []commands.Field{}
}

func closingRefusals(kind string) []commands.Code {
	switch kind {
	case closingOpCalendarApprove, closingOpWaiverApprove:
		return []commands.Code{commands.SelfApprovalDenied}
	case billRunOpApprove:
		return []commands.Code{commands.SelfApprovalDenied, commands.EvidenceStale}
	}
	return nil
}

func (s *Server) closingDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range append(append([]string(nil), closingCommandOrder...), billRunCommandOrder...) {
		reasons := closingReasons
		if kind == billRunOpPropose || kind == billRunOpApprove {
			reasons = append(append([]string(nil), closingReasons...), "adjustment_pending", "adjustment_superseded", "adjustment_missing")
		}
		if kind == closingOpWaiverApprove {
			reasons = append(append([]string(nil), closingReasons...), "adjustment_superseded")
		}
		out = append(out, commands.Definition{ID: closingCommandID(kind), Permission: commands.Permission{Action: closingCommandRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: closingFields(kind), Refusals: closingRefusals(kind), Reasons: reasons, Handler: closingHandler{s: s, kind: kind}})
	}
	return out
}

func (h closingHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !closingID(target) {
		return commands.Target{}, commands.NotFound
	}
	if !s.closingUsable() {
		return commands.Target{}, commands.Unavailable
	}
	found := true
	switch h.kind {
	case closingOpPolicy:
		found = target == closingPolicyTarget
	case closingOpCalendarPropose, closingOpCycleOpen:
	case closingOpCalendarApprove:
		found = len(s.calendarRevisions(workspace, target)) > 0
	default:
		found = s.closingCycleSeq(workspace, target) > 0
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func closingID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func (s *Server) calendarRevisions(workspace, id string) []closing.CalendarView {
	list, err := s.closing.registry.Calendars(workspace)
	if err != nil {
		return nil
	}
	out := []closing.CalendarView{}
	for _, v := range list {
		if v.Calendar.ID == id {
			out = append(out, v)
		}
	}
	return out
}

func (s *Server) closingCycleSeq(workspace, id string) int {
	v, err := s.closing.registry.CycleOf(workspace, id)
	if err != nil {
		return 0
	}
	return v.Sequence
}

func closingRefusal(err error) error {
	var refusal closing.Refusal
	var failure *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failure):
		return err
	case errors.As(err, &refusal):
		switch refusal.Reason {
		case closing.RefusalAINotAllowed, closing.RefusalNotHuman:
			return refuse(commands.PermissionDenied)
		case closing.RefusalSelfApproval:
			return refuse(commands.SelfApprovalDenied)
		case closing.RefusalBasisMismatch, closing.RefusalNotSystem, closing.RefusalPostponePending, closing.RefusalNotLater:
			return refuse(commands.InternalError)
		}
		return refuse(commands.PrerequisiteFailed, refusal.Reason)
	case errors.Is(err, closing.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, closing.ErrNotFound):
		return refuse(commands.PrerequisiteFailed, "not_found")
	case errors.Is(err, closing.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, closing.ErrLimit):
		return refuse(commands.PrerequisiteFailed, "limit")
	}
	return refuse(commands.DependencyUnavailable)
}

func (h closingHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.closingUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	now := s.clock().UTC().Round(0)
	if now.Before(s.closing.at) {
		now = s.closing.at
	}
	s.closing.at = now
	rec := closingRecord{V: closingRecordVersion, Op: h.kind, Workspace: ctx.Workspace, Actor: ctx.User, At: now.Format(closingTimeFormat), Rationale: ctx.Rationale}
	if _, err := encodeClosingRecord(rec); err != nil {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}
	switch h.kind {
	case billRunOpPropose, billRunOpApprove, billRunOpWithdraw:
		return h.billRun(ctx, rec)
	case closingOpPolicy:
		return h.setPolicy(ctx, rec)
	case closingOpCalendarPropose, closingOpCalendarApprove:
		return h.calendar(ctx, rec)
	case closingOpCycleOpen:
		return h.openCycle(ctx, rec)
	}
	return h.cycleWrite(ctx, rec)
}

func (h closingHandler) setPolicy(ctx commands.Context, rec closingRecord) (commands.Outcome, error) {
	s, c := h.s, h.s.closing
	before := c.policy(ctx.Workspace)
	value := ctx.Fields["calendar_approval"]
	if before.Value != value {
		rec.Policy = value
		if _, err := c.apply(&rec, false); err != nil {
			return commands.Outcome{}, refuse(commands.InternalError)
		}
		if err := c.append(recordClosingCommand, rec); err != nil {
			return h.journalFailed(err)
		}
		s.log.Info("closing_policy_set", "user", ctx.User, "from", before.Value, "to", value)
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: value, Fields: map[string]string{"calendar_approval": value}}, nil
}

func (h closingHandler) journalFailed(err error) (commands.Outcome, error) {
	h.s.log.Error("closing_journal_failed", "kind", h.kind, "error", err.Error())
	return commands.Outcome{}, refuse(commands.DependencyUnavailable)
}

func parseWeekend(text string) ([]int, bool) {
	out := []int{}
	if text == "" {
		return out, true
	}
	for _, part := range strings.Split(text, ",") {
		day, err := strconv.Atoi(part)
		if err != nil || strconv.Itoa(day) != part || day < 0 || day > 6 {
			return nil, false
		}
		out = append(out, day)
	}
	return out, true
}

func splitList(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}

func (h closingHandler) calendar(ctx commands.Context, rec closingRecord) (commands.Outcome, error) {
	s, c := h.s, h.s.closing
	ws, id := ctx.Workspace, ctx.Target
	before := s.calendarRevisions(ws, id)
	if h.kind == closingOpCalendarPropose {
		weekend, ok := parseWeekend(ctx.Fields["weekend"])
		if !ok {
			return commands.Outcome{}, refuse(commands.InvalidRequest, "weekend")
		}
		minute, _ := strconv.Atoi(ctx.Fields["close_minute"])
		rec.Calendar = &closingCalendarRecord{ID: id, Zone: ctx.Fields["zone"], Weekend: weekend, Holidays: splitList(ctx.Fields["holidays"]), Close: minute, From: ctx.Fields["covers_from"], To: ctx.Fields["covers_to"]}
		out, err := c.apply(&rec, false)
		if err != nil {
			return commands.Outcome{}, closingRefusal(err)
		}
		return h.calendarDone(ctx, rec, out.calendar, out.calendar.Revision > len(before))
	}
	revision, _ := strconv.Atoi(ctx.Fields["revision"])
	if revision < 1 || revision > len(before) {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, "not_found")
	}
	current := before[revision-1]
	actor := closing.Actor{ID: ctx.User, Kind: closing.KindHuman}
	if current.State == closing.StateActive {
		v, err := c.registry.ApproveCalendar(ws, id, revision, actor)
		if err != nil {
			return commands.Outcome{}, closingRefusal(err)
		}
		return h.calendarDone(ctx, rec, v, false)
	}
	rec.Approval = closing.ApprovalSecondPerson
	if current.Proposer == ctx.User {
		if c.policy(ws).Value != closingPolicyOff {
			return commands.Outcome{}, refuse(commands.SelfApprovalDenied)
		}
		rec.Approval = closing.ApprovalPolicyOff
	}
	rec.Calendar, rec.Revision = &closingCalendarRecord{ID: id}, revision
	out, err := c.apply(&rec, false)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	return h.calendarDone(ctx, rec, out.calendar, true)
}

func (h closingHandler) calendarDone(ctx commands.Context, rec closingRecord, v closing.CalendarView, changed bool) (commands.Outcome, error) {
	s := h.s
	if changed {
		if err := s.closing.append(recordClosingCommand, rec); err != nil {
			return h.journalFailed(err)
		}
		s.log.Info("closing_command", "kind", h.kind, "calendar", v.Calendar.ID, "revision", v.Revision, "state", v.State, "approval", v.Approval, "user", ctx.User)
	}
	fields := map[string]string{"calendar": v.Calendar.ID, "revision": strconv.Itoa(v.Revision), "state": v.State, "proposer": v.Proposer}
	if v.Approver != "" {
		fields["approver"], fields["approval"] = v.Approver, v.Approval
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: v.State, Fields: fields}, nil
}

func (h closingHandler) openCycle(ctx commands.Context, rec closingRecord) (commands.Outcome, error) {
	s, c := h.s, h.s.closing
	period := ctx.Fields["period"]
	if !closingPeriodForm.MatchString(period) || ctx.Target != closingCyclePrefix+period {
		return commands.Outcome{}, refuse(commands.InvalidRequest, "period")
	}
	revision, _ := strconv.Atoi(ctx.Fields["calendar_revision"])
	cycle := &closingCycleRecord{ID: ctx.Target, Period: period, Calendar: ctx.Fields["calendar"], Revision: revision}
	for _, st := range closingCycleStages {
		days, _ := strconv.Atoi(ctx.Fields[st+"_days"])
		cycle.Stages = append(cycle.Stages, closingStageRecord{Stage: st, Days: days, Business: ctx.Fields[st+"_business"] == "true", Basis: closing.BasisInternal})
	}
	rec.Cycle = cycle
	before := s.closingCycleSeq(ctx.Workspace, ctx.Target)
	out, err := c.apply(&rec, false)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	return h.cycleDone(ctx, rec, out, before == 0)
}

func (h closingHandler) cycleDone(ctx commands.Context, rec closingRecord, out closingResult, changed bool) (commands.Outcome, error) {
	s := h.s
	if changed {
		if err := s.closing.append(recordClosingCommand, rec); err != nil {
			return h.journalFailed(err)
		}
		s.log.Info("closing_command", "kind", h.kind, "cycle", out.cycle.Cycle.ID, "sequence", out.cycle.Sequence, "contract", rec.Contract, "stage", rec.Stage, "user", ctx.User)
	}
	fields := map[string]string{"cycle": out.cycle.Cycle.ID, "period": out.cycle.Cycle.Period, "sequence": strconv.Itoa(out.cycle.Sequence), "targets": strconv.Itoa(len(out.cycle.Targets))}
	state := "open"
	if out.item.Stage != "" {
		state = out.item.State
		fields["contract"], fields["stage"], fields["state"], fields["waiver"] = out.item.Target, out.item.Stage, out.item.State, "none"
		if out.item.Waiver != nil {
			fields["waiver"] = "pending"
		}
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: state, Fields: fields}, nil
}

func (h closingHandler) cycleWrite(ctx commands.Context, rec closingRecord) (commands.Outcome, error) {
	s, c := h.s, h.s.closing
	ws, id := ctx.Workspace, ctx.Target
	rec.CycleID, rec.Contract, rec.Stage, rec.Reason = id, ctx.Fields["contract"], ctx.Fields["stage"], ctx.Fields["reason"]
	if h.kind == closingOpWaiverApprove {
		if !s.adjustments.usable() {
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		if cycle, err := c.registry.CycleOf(ws, id); err == nil && s.adjustments.active(ws, rec.Contract, cycle.Cycle.Period) != nil {
			return commands.Outcome{}, correctionRefuse("adjustment_superseded")
		}
	}
	if c.closed(ws, id) && (h.kind == closingOpTargetsAdd || rec.Stage == closing.StageApprove) {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonRunClosed)
	}
	switch h.kind {
	case closingOpTargetsAdd:
		rec.Contract = ""
		rec.Contracts = splitList(ctx.Fields["contracts"])
		if len(rec.Contracts) > closingContractsMax {
			return commands.Outcome{}, refuse(commands.InvalidRequest, "contracts")
		}
		for _, contract := range rec.Contracts {
			if !closingID(contract) {
				return commands.Outcome{}, refuse(commands.InvalidRequest, "contracts")
			}
			if s.contracts.get(ws, contract) == nil {
				return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonUnknownContract)
			}
		}
	case closingOpItemComplete:
		if rec.Stage != closing.StageApprove {
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonStageUnavailable)
		}
		approval := ctx.Fields["approval"]
		if approval == "" {
			return commands.Outcome{}, refuse(commands.InvalidRequest, "approval")
		}
		if err := s.approvalCovers(ws, id, rec.Contract, approval); err != nil {
			return commands.Outcome{}, err
		}
		rec.Evidence = &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: approval}
	case closingOpWaiverRequest:
		rec.Waiver = &closingWaiverRecord{Reason: rec.Reason, Evidence: ctx.Fields["evidence"]}
		rec.Reason = ""
	}
	before := s.closingCycleSeq(ws, id)
	out, err := c.apply(&rec, false)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	return h.cycleDone(ctx, rec, out, out.cycle.Sequence != before)
}

func (s *Server) approvalCovers(workspace, cycleID, contract, approval string) error {
	cycle, err := s.closing.registry.CycleOf(workspace, cycleID)
	if err != nil {
		return closingRefusal(err)
	}
	candidates, ok, err := s.coverage(workspace, contract, cycle.Cycle.Period)
	if err != nil {
		return refuse(commands.DependencyUnavailable)
	}
	if ok {
		for _, c := range candidates {
			if c.Approval == approval {
				return nil
			}
		}
	}
	return refuse(commands.PrerequisiteFailed, reasonApprovalNotReady)
}

func (s *Server) grantClosing(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.ClosingRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "closing-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "closing-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedClosingGrants(now time.Time) error {
	return run(func() error { return s.grantClosing(SampleAdmin, now) }, func() error { return s.grantClosing(SampleAdmin2, now) })
}

var closingProposalStores = []fallibleProposalStore{{name: "closing_proposals", prefix: "closing", rechecked: false, tally: closingTally},
	{name: "bill_run_close_proposals", prefix: "bill_run", rechecked: false, tally: billRunTally}}

func closingTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	if s.closing == nil {
		return out, nil
	}
	if !s.closingUsable() || s.faulty("closing-impact") {
		return nil, gate.ErrUnavailable
	}
	c, ws := s.closing, s.bootWorkspace
	calendars, err := c.registry.Calendars(ws)
	if err != nil {
		return nil, err
	}
	for _, v := range calendars {
		if v.State == closing.StateProposed {
			out[v.Proposer]++
		}
	}
	cycles, err := c.registry.Cycles(ws)
	if err != nil {
		return nil, err
	}
	for _, id := range cycles {
		cycle, err := c.registry.CycleOf(ws, id)
		if err != nil {
			return nil, err
		}
		for _, target := range cycle.Targets {
			item, err := c.registry.Item(ws, id, target, closing.StageApprove, time.Time{})
			if err != nil {
				return nil, err
			}
			if item.Waiver == nil {
				continue
			}
			for index := len(item.History) - 1; index >= 0; index-- {
				if item.History[index].Kind == closing.EventWaiverRequested {
					out[item.History[index].Actor]++
					break
				}
			}
		}
	}
	return out, nil
}

func billRunTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	if s.closing == nil {
		return out, nil
	}
	if !s.closingUsable() {
		return nil, gate.ErrUnavailable
	}
	for key, c := range s.closing.closes {
		if key[0] == s.bootWorkspace && c.State == closingClosePending {
			out[c.Proposer]++
		}
	}
	return out, nil
}
