package server

import (
	"errors"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	claimsCommand          = "claim."
	claimsRevisionRecord   = "revision_record"
	claimsRevisionApprove  = "revision_approve"
	claimsRevisionWithdraw = "revision_withdraw"
	claimsAuthorRevoked    = "author_revoked"
	claimsWithdrawn        = "withdrawn"
	claimsApproved         = "approved"
	claimsSeedFrom         = "2026-01-01"
	claimsSeedTo           = "2028-01-01"
	claimsSeedReason       = "sample claims revision"
)

var claimsCommandRights = map[string]gate.Action{claimsRevisionRecord: gate.AuthorClaimRoutes, claimsRevisionApprove: gate.ApproveClaimChanges,
	claimsRevisionWithdraw: gate.AuthorClaimRoutes}

var claimsProposalStores = []fallibleProposalStore{{name: "claims_revision_proposals", prefix: "claim", rechecked: true, tally: claimsRevisionTally}}

var claimsCommandOrder = []string{claimsRevisionRecord, claimsRevisionApprove, claimsRevisionWithdraw}

type claimsHandler struct {
	s    *Server
	kind string
}

func claimsFields(kind string) []commands.Field {
	number := commands.Field{Name: "number", Type: commands.Integer, Required: true}
	switch kind {
	case claimsRevisionRecord:
		return []commands.Field{number, {Name: "revision", Type: commands.Text, Required: true}}
	case claimsRevisionApprove:
		return []commands.Field{number, {Name: "digest", Type: commands.ID, Required: true}}
	}
	return []commands.Field{number}
}

func (s *Server) claimsDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range claimsCommandOrder {
		var refusals []commands.Code
		switch kind {
		case claimsRevisionRecord:
			refusals = []commands.Code{commands.EvidenceStale}
		case claimsRevisionApprove:
			refusals = []commands.Code{commands.SelfApprovalDenied, commands.EvidenceStale}
		}
		out = append(out, commands.Definition{ID: claimsCommand + kind, Permission: commands.Permission{Action: claimsCommandRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: claimsFields(kind), Refusals: refusals, Handler: claimsHandler{s: s, kind: kind}})
	}
	return out
}

func (h claimsHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case workspace != s.bootWorkspace || s.contracts.get(workspace, target) == nil:
		return commands.Target{}, commands.NotFound
	case !s.claimsUsable():
		return commands.Target{}, commands.Unavailable
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func claimsRefusal(err error) error {
	var failure *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failure):
		return err
	case errors.Is(err, errClaimsDenied):
		return refuse(commands.PermissionDenied)
	case errors.Is(err, claims.ErrNotRecorded), errors.Is(err, claims.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, claims.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, claims.ErrNotFound), errors.Is(err, claims.ErrConflict), errors.Is(err, claims.ErrRejected):
		return refuse(commands.InvalidStage)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h claimsHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.claimsUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	number, err := strconv.Atoi(ctx.Fields["number"])
	if err != nil || number < 1 || number > claimsRevisions {
		return commands.Outcome{}, refuse(commands.InvalidRequest, "number")
	}
	kind := ""
	if s.answer.Kind() == identity.Human {
		kind = claimsHuman
	}
	actor := claimsActor{ID: ctx.User, Kind: kind, Client: ctx.Client}
	view, err := h.revision(ctx, actor, number)
	if err != nil {
		return commands.Outcome{}, claimsRefusal(err)
	}
	state := claims.StatePending
	switch {
	case view.WithdrawnBy != "":
		state = claimsWithdrawn
	case view.Approver != "":
		state = claimsApproved
	}
	s.log.Info("claims_command", "kind", h.kind, "contract", view.Contract, "number", view.Number, "state", state, "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: state, Fields: map[string]string{"contract": view.Contract, "number": strconv.Itoa(view.Number),
		"state": state, "digest": view.Digest, "effective_to": view.EffectiveTo}}, nil
}

func (h claimsHandler) revision(ctx commands.Context, actor claimsActor, number int) (claims.EligibilityView, error) {
	s, ws, contract := h.s, ctx.Workspace, ctx.Target
	write := func(call func(*claims.Registry) error) error {
		return s.claimsWrite(ws, actor, claimsCommandRights[h.kind], ctx.Rationale, call)
	}
	var view claims.EligibilityView
	if h.kind == claimsRevisionRecord {
		rev, err := claimsRevisionShape(ctx.Fields["revision"])
		if err != nil {
			return view, err
		}
		if err := s.claimsAgree(ws, contract, rev); err != nil {
			return view, err
		}
		if err := s.claimsRulesKnown(ws, contract, rev); err != nil {
			return view, err
		}
		err = write(func(r *claims.Registry) (err error) {
			view, err = r.RecordEligibility(ws, contract, number, rev, actor.ID)
			return err
		})
		return view, err
	}
	stored, err := s.claims.registry.Eligibility(ws, contract, number)
	if err != nil {
		return view, err
	}
	if h.kind == claimsRevisionWithdraw {
		if stored.Author != actor.ID {
			return view, refuse(commands.PermissionDenied)
		}
		err = write(func(r *claims.Registry) (err error) {
			view, err = r.WithdrawEligibility(ws, contract, number, actor.ID)
			return err
		})
		return view, err
	}
	switch {
	case stored.Author == actor.ID:
		return view, refuse(commands.SelfApprovalDenied)
	case stored.Digest != ctx.Fields["digest"]:
		return view, refuse(commands.EvidenceStale, "digest")
	case stored.WithdrawnBy != "":
		return view, refuse(commands.InvalidStage)
	case stored.Approver == "" && !s.holdsRight(stored.Author, gate.AuthorClaimRoutes, s.clock()):
		return view, refuse(commands.PrerequisiteFailed, claimsAuthorRevoked)
	}
	if stored.Approver == "" {
		if err := s.claimsAgree(ws, contract, stored.Revision); err != nil {
			return view, err
		}
		if err := s.claimsRulesKnown(ws, contract, stored.Revision); err != nil {
			return view, err
		}
	}
	err = write(func(r *claims.Registry) (err error) {
		view, err = r.ApproveEligibility(ws, contract, number, actor.ID)
		return err
	})
	return view, err
}

func claimsRevisionTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	if s.claims == nil {
		return out, nil
	}
	if !s.claimsUsable() || s.faulty("claims-revision-impact") {
		return nil, gate.ErrUnavailable
	}
	for _, meta := range s.contracts.byKey {
		if meta.workspace != s.bootWorkspace {
			continue
		}
		views, err := claimsRevisionViews(s.claims.registry, meta.workspace, meta.id)
		if err != nil {
			return nil, err
		}
		for _, view := range views {
			if view.Approver == "" && view.WithdrawnBy == "" {
				out[view.Author]++
			}
		}
	}
	return out, nil
}

func (s *Server) seedClaimsRevisions(ws string) error {
	author := claimsActor{ID: SampleAdmin, Kind: claimsHuman, Client: ConsoleClient}
	approver := claimsActor{ID: SampleAdmin2, Kind: claimsHuman, Client: ConsoleClient}
	for _, c := range sampleContracts() {
		stored, err := s.claims.registry.Eligibility(ws, c.id, 1)
		switch {
		case err == nil && (stored.Approver != "" || stored.WithdrawnBy != ""):
			continue
		case err == nil && s.claimsAgree(ws, c.id, stored.Revision) != nil:
			continue
		case errors.Is(err, claims.ErrNotFound):
			terms, err := s.claimsTermsOf(ws, c.id)
			if err != nil {
				return err
			}
			rev := terms.derived()
			rev.From, rev.To = claimsSeedFrom, claimsSeedTo
			if err := s.claimsWrite(ws, author, gate.AuthorClaimRoutes, claimsSeedReason, func(r *claims.Registry) error {
				_, err := r.RecordEligibility(ws, c.id, 1, rev, author.ID)
				return err
			}); err != nil {
				return err
			}
		case err != nil:
			return err
		}
		if err := s.claimsWrite(ws, approver, gate.ApproveClaimChanges, claimsSeedReason, func(r *claims.Registry) error {
			_, err := r.ApproveEligibility(ws, c.id, 1, approver.ID)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
