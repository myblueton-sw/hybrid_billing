package server

import (
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const (
	fxSnapshotPrepare         = "snapshot_prepare"
	fxSnapshotCheck           = "snapshot_check"
	fxSnapshotRequestApproval = "snapshot_request_approval"
	fxSnapshotApprove         = "snapshot_approve"
	fxSnapshotReject          = "snapshot_reject"
	fxSnapshotRelease         = "snapshot_release"
	fxSnapshotWithdraw        = "snapshot_withdraw"

	fxNeedLabel     = "fx_need_v1"
	fxNeedParts     = 6
	fxPreparePart   = 250
	fxPrepareHeader = 2 << 10
	fxPrepareChunk  = 128 << 10
	fxMixedTarget   = "snapshot_mixed_target"
	fxUnapproved    = "unapproved_feed_rate"
)

var fxGatedPurposes = map[string]bool{"billing": true, "accounting": true}

func fxNeedID(parts []string) string {
	p := newFormulaPrinter(fxNeedLabel)
	for _, part := range parts {
		p.field(part)
	}
	return "n-" + p.hex()[:24]
}

func parseFXNeeds(text string, offset int) ([]fx.Need, bool) {
	needs := []fx.Need{}
	for _, item := range strings.Split(text, ";") {
		parts := strings.Split(item, ",")
		if len(parts) != fxNeedParts {
			return nil, false
		}
		needs = append(needs, fx.Need{ID: fxNeedID(parts), Purpose: parts[0], Source: parts[1], Target: parts[2], Customer: parts[3], Contract: parts[4], Date: parts[5],
			Offset: offset})
	}
	return needs, true
}

func fxUsesUnapprovedFeed(snap fx.Snapshot) bool {
	for _, entry := range snap.Entries {
		for _, used := range entry.Observations {
			if used.Origin == fx.OriginFeed && used.Reference == "" {
				return true
			}
		}
	}
	return false
}

func fxMixed(snap fx.Snapshot) bool {
	for _, entry := range snap.Entries {
		if entry.Need.Purpose != snap.Entries[0].Need.Purpose || entry.Need.Target != snap.Entries[0].Need.Target {
			return true
		}
	}
	return false
}

func (s *Server) fxFeedTrusted() bool { return s.cfg.Access.FXProvider == FXProviderSynthetic }

func (s *Server) fxReleaseAllowed(snap fx.Snapshot) bool {
	if s.fxFeedTrusted() || s.cfg.Access.FXOwnerDecisions == FXOwnerDecisionsNamed {
		return true
	}
	for _, entry := range snap.Entries {
		if fxGatedPurposes[entry.Need.Purpose] {
			return false
		}
	}
	return true
}

func (s *Server) fxReleaseBasis(snap fx.Snapshot) *fxReleaseBasis {
	return &fxReleaseBasis{Provider: s.cfg.Access.FXProvider, OwnerDecisions: s.cfg.Access.FXOwnerDecisions, UnapprovedFeed: fxUsesUnapprovedFeed(snap)}
}

func (s *Server) fxRoom(needs int) bool {
	r := s.fx.recorder
	parts := int64((needs + fxPreparePart - 1) / fxPreparePart)
	return r.bound-r.reserve-r.journal.Size() >= fxPrepareHeader+parts*fxPrepareChunk
}

func fxSnapshotFields(snap fx.Snapshot) map[string]string {
	return map[string]string{"state": snap.State, "snapshot": snap.ID, "snapshot_state": snap.State, "digest": snap.Digest, "content_digest": snap.ContentDigest,
		"held": strconv.Itoa(snap.Held), "needs": strconv.Itoa(len(snap.Entries))}
}

func (h fxHandler) snapshot(ctx commands.Context) (map[string]string, error) {
	s, f, ws, user := h.s, ctx.Fields, ctx.Workspace, ctx.User
	registry := s.fx.registry
	if h.kind == fxSnapshotPrepare {
		needs, parsed := parseFXNeeds(f["needs"], registry.Offset())
		if !parsed {
			return nil, refuse(commands.InvalidRequest, "needs")
		}
		if !s.fxRoom(len(needs)) {
			return nil, refuse(commands.PrerequisiteFailed, "needs")
		}
		var snap fx.Snapshot
		err := s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
			snap, err = registry.Prepare(ws, f["snapshot"], user, needs)
			return err
		})
		if err == nil && !s.fxFeedTrusted() && fxUsesUnapprovedFeed(snap) {
			s.log.Info("fx_finding", "finding", fxUnapproved, "command", h.kind, "user", user)
		}
		return fxSnapshotFields(snap), err
	}
	snap, err := registry.Snapshot(ws, f["snapshot"])
	if err != nil {
		return nil, err
	}
	switch h.kind {
	case fxSnapshotCheck:
		checked, err := registry.Check(ws, snap.ID)
		if err != nil {
			return nil, err
		}
		out := fxSnapshotFields(snap)
		out["checked_content_digest"], out["changed"] = checked.ContentDigest, strings.Join(checked.Changed, ",")
		return out, nil
	case fxSnapshotWithdraw:
		err := s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
			snap, err = registry.WithdrawSnapshot(ws, snap.ID, user, f["reason"])
			return err
		})
		if err == nil && s.approvals != nil && snap.Request != nil {
			request, found := s.approvals.RequestOf(ws, snap.Request.Request)
			if found == nil && (request.State == approvals.StatePending || request.State == approvals.StateApproved) {
				if _, withdrawn := s.approvals.Withdraw(ws, request.Subject.ID, supersedingWithdrawer(request)); withdrawn != nil {
					s.log.Warn("fx_request_not_withdrawn", "request", request.Subject.ID)
				}
			}
		}
		return fxSnapshotFields(snap), err
	}
	if s.approvals == nil {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	if f["digest"] != snap.Digest {
		return nil, refuse(commands.EvidenceStale)
	}
	if snap.State != fx.SnapshotPrepared {
		return nil, refuse(commands.InvalidStage, "snapshot")
	}
	if fxMixed(snap) {
		s.log.Info("fx_finding", "finding", fxMixedTarget, "command", h.kind, "user", user)
		return nil, refuse(commands.PrerequisiteFailed, "snapshot")
	}
	if h.kind == fxSnapshotRelease && !s.fxReleaseAllowed(snap) {
		return nil, refuse(commands.UnsupportedCapability)
	}
	if (h.kind == fxSnapshotRequestApproval || h.kind == fxSnapshotRelease) && !s.fxFeedTrusted() && fxUsesUnapprovedFeed(snap) {
		s.log.Info("fx_finding", "finding", fxUnapproved, "command", h.kind, "user", user)
		return nil, refuse(commands.PrerequisiteFailed, "snapshot")
	}
	subject := &fxSubject{stage: fxSnapshotStage, field: "snapshot", name: approvals.StageFXSnapshot, kind: "fx", target: fxSnapshotApprovalTarget(ws, snap.ID), author: snap.Preparer,
		digest: snap.ContentDigest, currency: snap.Entries[0].Need.Target, recorded: snap.Request, requests: snap.Requests}
	subject.reset = func(request string) (err error) {
		snap, err = registry.ResetSnapshotRequest(ws, snap.ID, request, user)
		return err
	}
	subject.record = func(request string) (err error) {
		snap, err = registry.RecordSnapshotRequest(ws, snap.ID, request, user)
		return err
	}
	subject.apply = func(request string, _ []string) (err error) {
		if s.fx.recorder.next != nil {
			s.fx.recorder.next.basis = s.fxReleaseBasis(snap)
		}
		snap, err = registry.ReleaseSnapshot(ws, snap.ID, user, request)
		return err
	}
	s.fxLoad(ws, subject)
	state, execution := "", ""
	switch h.kind {
	case fxSnapshotRequestApproval:
		err, state = h.fxRequest(ctx, subject), fxRequested
	case fxSnapshotRelease:
		execution, err = h.fxExecute(ctx, subject, "snapshot")
	default:
		err = h.fxDecide(ctx, subject, h.kind == fxSnapshotReject)
		if err == nil {
			state = subject.request.State
		}
	}
	if err != nil {
		return nil, err
	}
	out := subject.fields(fxSnapshotFields(snap))
	if state != "" {
		out["state"] = state
	}
	if execution != "" {
		out["execution"] = execution
	}
	return out, nil
}
