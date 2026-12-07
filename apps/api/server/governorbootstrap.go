package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	governorNominationTTL = time.Hour
	governorNominate      = "governor_bootstrap.nominate"
	governorWithdraw      = "governor_bootstrap.withdraw"
	governorPrefix        = "governor-nomination-"
	governorRoute         = "governor/respond"
)

type governorNomination struct {
	id        string
	nominator string
	nominee   string
	digest    string
	expires   time.Time
}

type governorWindow struct {
	pending *governorNomination
	closed  bool
	next    uint64
}

func (s *Server) governorHolders() []string {
	now := s.clock()
	seen := map[string]bool{}
	for _, g := range s.admin.Grants() {
		if g.SubjectID != "" && g.Terms.Action == gate.AdministerInstallation && g.Effective && !g.Closed && g.Terms.Scope.WorkspaceID == s.bootWorkspace &&
			!now.Before(g.Validity.NotBefore) && now.Before(g.Validity.NotAfter) {
			seen[g.SubjectID] = true
		}
	}
	out := []string{}
	for user := range seen {
		out = append(out, user)
	}
	sort.Strings(out)
	return out
}

func (s *Server) soleGovernor(user string) bool {
	holders := s.governorHolders()
	return len(holders) == 1 && holders[0] == user
}

func (s *Server) nomineeDigest(f accessFacts, nominator, nominee string) (string, bool) {
	m, ok := f.members[nominee]
	u := f.users[nominee]
	if !ok || nominee == nominator || m.Role != identity.Administrator || !m.Effective || m.UserState != identity.Active || u.Kind != identity.Human ||
		u.State != identity.Active || f.holdsAdmin(nominee) {
		return "", false
	}
	return inputAuthorityFingerprint(struct{ Workspace, Nominator, Nominee string }{s.bootWorkspace, f.person(nominator), f.person(nominee)}), true
}

func (s *Server) governorPending() *governorNomination {
	p := s.governors.pending
	if p != nil && !s.clock().Before(p.expires) {
		s.endNomination("expired")
		return nil
	}
	return p
}

func (s *Server) endNomination(reason string) {
	if p := s.governors.pending; p != nil {
		s.log.Info("governor_nomination_ended", "nomination", p.id, "reason", reason)
	}
	s.governors.pending = nil
}

type governorCommand struct {
	s    *Server
	kind string
}

func (h governorCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if workspace != h.s.bootWorkspace || !validRequestID(target) {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (h governorCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if s.cfg.Seed == SeedSample {
		return commands.Outcome{}, commands.Fail(commands.UnsupportedCapability)
	}
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest)
	}
	if err := s.humanActor(ctx.User); err != nil {
		return commands.Outcome{}, err
	}
	pending := s.governorPending()
	if h.kind == governorWithdraw {
		if pending == nil || pending.id != ctx.Target {
			return commands.Outcome{}, commands.Fail(commands.InvalidStage)
		}
		if pending.nominator != ctx.User {
			return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
		}
		s.endNomination("withdrawn")
		return commands.Outcome{ResultRevision: s.Next(), BusinessState: "withdrawn", Fields: map[string]string{"nomination": ctx.Target}}, nil
	}
	switch {
	case s.governors.closed || pending != nil:
		return commands.Outcome{}, commands.Fail(commands.InvalidStage)
	case s.held() || s.ledgerBlocksIncrease():
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	case !s.soleGovernor(ctx.User):
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	}
	f, err := s.accessFacts(s.caller)
	if err != nil {
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	}
	digest, ok := s.nomineeDigest(f, ctx.User, ctx.Target)
	if !ok {
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	}
	s.governors.next++
	p := &governorNomination{id: governorPrefix + strconv.FormatUint(s.governors.next, 10), nominator: ctx.User, nominee: ctx.Target, digest: digest,
		expires: s.clock().Add(governorNominationTTL)}
	s.governors.pending = p
	s.log.Info("governor_nominated", "nomination", p.id, "nominator", p.nominator, "nominee", p.nominee)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: "nominated", Fields: map[string]string{"nomination": p.id, "digest": p.digest,
		"nominee": p.nominee, "expires_at": stamp(p.expires)}}, nil
}

func (s *Server) governorDefinitions() []commands.Definition {
	permission := commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind}
	return []commands.Definition{
		{ID: governorNominate, Permission: permission, Mutating: true, Rationale: true, Handler: governorCommand{s: s, kind: governorNominate}},
		{ID: governorWithdraw, Permission: permission, Mutating: true, Rationale: true, Handler: governorCommand{s: s, kind: governorWithdraw}},
	}
}

type governorAnswer struct {
	Nomination string `json:"nomination"`
	Digest     string `json:"digest"`
	Decision   string `json:"decision"`
}

func (s *Server) respondGovernor(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	found, answer, ok := s.self(w, r)
	if !ok || !s.stepUpRoute(w, found, answer.User(), governorRoute, request) {
		return
	}
	var body governorAnswer
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&body) != nil || body.Nomination == "" || body.Decision != "accept" && body.Decision != "decline" {
		invalidFields(w, request, "nomination", "decision")
		return
	}
	s.caller, s.answer = found.verifier, gate.Answer(answer)
	defer func() { s.caller, s.answer = identity.Verifier{}, gate.Answer{} }()
	state, code := s.answerNomination(answer.User(), body)
	switch code {
	case "":
	case commands.InvalidStage:
		failModule(w, code, http.StatusUnprocessableEntity, false, commands.NextCorrect, request)
		return
	case commands.ApprovalStale:
		failModule(w, code, http.StatusConflict, false, commands.NextInspect, request)
		return
	default:
		failCode(w, code, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]string{"nomination": body.Nomination, "state": state})
}

func (s *Server) answerNomination(user string, body governorAnswer) (string, commands.Code) {
	if s.cfg.Seed == SeedSample {
		return "", commands.UnsupportedCapability
	}
	p := s.governorPending()
	switch {
	case p == nil || p.id != body.Nomination:
		return "", commands.InvalidStage
	case p.nominee != user:
		return "", commands.PermissionDenied
	case body.Decision == "decline":
		s.endNomination("declined")
		s.counter++
		return "declined", ""
	case s.governors.closed:
		return "", commands.InvalidStage
	case s.held() || s.ledgerBlocksIncrease():
		return "", commands.DependencyUnavailable
	}
	f, err := s.accessFacts(s.caller)
	if errors.Is(err, identity.ErrRefused) {
		s.endNomination("stale")
		s.counter++
		return "", commands.ApprovalStale
	}
	if err != nil {
		return "", commands.DependencyUnavailable
	}
	digest, eligible := s.nomineeDigest(f, p.nominator, p.nominee)
	if !s.soleGovernor(p.nominator) || !eligible || digest != p.digest || body.Digest != p.digest {
		s.endNomination("stale")
		s.counter++
		return "", commands.ApprovalStale
	}
	return s.acceptNomination(p, f.members[p.nominee].Version)
}

func (s *Server) acceptNomination(p *governorNomination, version uint64) (string, commands.Code) {
	intent, reason := s.commitIdentity(decisionledger.Decision{Decision: decisionledger.IncreaseIntent, Target: p.nominee, TargetVersion: version,
		Increase: decisionledger.IncreaseCoGovernor, RequestedBy: p.nominator})
	if reason != "" {
		return "", commands.DependencyUnavailable
	}
	if err := s.grantInstallation(p.nominee, s.clock()); err != nil {
		s.commitIdentity(decisionledger.Decision{Decision: decisionledger.IncreaseAborted, Target: p.nominee, IntentSequence: intent.Sequence})
		s.log.Error("governor_grant_failed", "nomination", p.id)
		return "", commands.DependencyUnavailable
	}
	s.governors.closed = true
	s.endNomination("accepted")
	s.counter++
	if s.faulty("governor-confirm") {
		s.ledger.Stop()
	}
	if _, reason := s.commitIdentity(decisionledger.Decision{Decision: decisionledger.IncreaseConfirmed, Target: p.nominee, IntentSequence: intent.Sequence}); reason != "" {
		s.log.Error("governor_not_durable", "nomination", p.id, "reason", reason)
		return "", commands.DependencyUnavailable
	}
	s.log.Info("governor_accepted", "nomination", p.id, "nominator", p.nominator, "nominee", p.nominee)
	return "accepted", ""
}
