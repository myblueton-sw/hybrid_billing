package server

import (
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const (
	fxRequestNotFound    = "not_found"
	fxRequestUnavailable = "unavailable"
)

type fxDecisionRead struct {
	Actor   string `json:"actor"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
	At      string `json:"at"`
}

type fxApprovalRead struct {
	Request     string           `json:"request"`
	State       string           `json:"state"`
	Current     bool             `json:"current"`
	Requester   string           `json:"requester"`
	RequestedAt string           `json:"requested_at"`
	Decisions   []fxDecisionRead `json:"decisions"`
}

type fxVersionRead struct {
	fx.VersionView
	ApprovalRequest *fxApprovalRead `json:"approval_request"`
}

type fxPolicyRead struct {
	ID         string              `json:"id"`
	Attributes fx.PolicyAttributes `json:"attributes"`
	Versions   []fxVersionRead     `json:"versions"`
}

func (s *Server) fxApprovalOf(workspace string, subject *fxSubject) *fxApprovalRead {
	if subject.recorded == nil {
		return nil
	}
	out := &fxApprovalRead{Request: subject.recorded.Request, State: fxRequestNotFound, Requester: subject.recorded.Requester, RequestedAt: stampOr(subject.recorded.At),
		Decisions: []fxDecisionRead{}}
	if s.approvals == nil {
		out.State = fxRequestUnavailable
		return out
	}
	s.fxLoad(workspace, subject)
	r := subject.request
	if r == nil {
		return out
	}
	out.State, out.Current, out.Requester, out.RequestedAt = r.State, subject.current(), r.Requester, stampOr(r.Written)
	for _, d := range r.Decisions {
		out.Decisions = append(out.Decisions, fxDecisionRead{Actor: d.Actor, Verdict: d.Decision.Verdict, Reason: d.Decision.Reason, At: stampOr(d.At)})
	}
	return out
}

func (s *Server) fxReadPolicy(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	found, err := registry.Policy(workspace, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	out := fxPolicyRead{ID: found.ID, Attributes: found.Attributes, Versions: make([]fxVersionRead, 0, len(found.Versions))}
	for _, view := range found.Versions {
		subject := &fxSubject{name: approvals.StageFXPolicy, kind: "rule", target: fxPolicyApprovalTarget(workspace, found.ID, view.Version), author: view.Author,
			digest: view.Digest, currency: found.Attributes.Target, recorded: view.Request}
		out.Versions = append(out.Versions, fxVersionRead{VersionView: view, ApprovalRequest: s.fxApprovalOf(workspace, subject)})
	}
	return out, nil
}

func (s *Server) fxSnapshotApproval(workspace string, snap fx.Snapshot) *fxApprovalRead {
	currency := ""
	if len(snap.Entries) > 0 {
		currency = snap.Entries[0].Need.Target
	}
	return s.fxApprovalOf(workspace, &fxSubject{name: approvals.StageFXSnapshot, kind: "fx", target: fxSnapshotApprovalTarget(workspace, snap.ID), author: snap.Preparer,
		digest: snap.ContentDigest, currency: currency, recorded: snap.Request})
}

func (s *Server) fxFeedOf(registry *fx.Registry, workspace string) *fx.FeedPlan {
	plan, err := registry.Plan(workspace)
	if err != nil {
		return nil
	}
	return &plan
}
