package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/protected"
	"github.com/myblueton-sw/hybrid_billing/modules/receivables"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const approvalKind = "approval_review"
const approvalField = "approval_evidence"
const approvalCap = 1000

type approvalIndex struct {
	Workspace string
	ID        string
	Target    string
	Basis     string
}

func (s *Server) initApprovals() error {
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "prelaunch-approval", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80})
	if err != nil {
		return err
	}
	s.approvalKey = random(32)
	s.financialCharges = make(map[string]financialChargeBinding)
	s.financialFinals = make(map[string]financialFinalBinding)
	s.financialPolicies = make(map[string]financialPolicyBinding)
	s.erpFinalPolicies = make(map[string]financialPolicyBinding)
	s.financialAuthorities = make(map[string]financialAuthorityBinding)
	s.erpFinalAuthorities = make(map[string]financialAuthorityBinding)
	s.formulaPolicies = make(map[string]financialPolicyBinding)
	s.formulaAuthorities = make(map[string]financialAuthorityBinding)
	s.fxPolicyPolicies, s.fxSnapshotPolicies = make(map[string]financialPolicyBinding), make(map[string]financialPolicyBinding)
	s.fxPolicyAuthorities, s.fxSnapshotAuthorities = make(map[string]financialAuthorityBinding), make(map[string]financialAuthorityBinding)
	s.approvals, err = approvals.NewRegistry(profile, approvals.Limits{Workspaces: 100, Admins: 4, Proposals: 100, Authorities: 100, Requests: approvalCap, Items: 100, Executions: 1000}, s.clock)
	if err != nil {
		return err
	}
	if s.cfg.Seed == SeedSample {
		s.financialIssuance, err = newFinancialIssuance(s)
	}
	return err
}

func claimsDecimalProfile() (decimal.Profile, error) { return decimal.NewProfile(candidateProfile()) }

func costPoolProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "costpool", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80}
}

func costPoolDecimalProfile() (decimal.Profile, error) { return decimal.NewProfile(costPoolProfile()) }

func sharedPoolProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "sharedpool", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80}
}

func sharedPoolDecimalProfile() (decimal.Profile, error) {
	return decimal.NewProfile(sharedPoolProfile())
}

func approvalHash(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func (s *Server) seedApprovals(now time.Time) error {
	ws := s.Workspace()
	claimsScope := gate.Scope{WorkspaceID: ws, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	claimsValidity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	for _, right := range gate.ClaimRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: claimsScope}
		grants := []gate.Grant{{ID: "claims-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: claimsValidity}}
		for _, user := range []string{SampleAdmin, SampleAdmin2} {
			grants = append(grants, gate.Grant{ID: "claims-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: claimsValidity})
		}
		for _, grant := range grants {
			if err := s.admin.AddGrant(grant); err != nil {
				return err
			}
		}
	}
	terms := gate.Terms{Action: gate.View, Kind: approvalKind, Fields: []string{approvalField}, Period: gate.AnyPeriod(), Scope: gate.Scope{WorkspaceID: ws, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(readerValidity)}
	if err := s.admin.AddGrant(gate.Grant{ID: "approval-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); err != nil {
		return err
	}
	for _, user := range []string{SampleAdmin, SampleAdmin2, SampleAdmin3} {
		if err := s.admin.AddGrant(gate.Grant{ID: "approval-" + user, SubjectID: user, Terms: terms, Validity: validity}); err != nil {
			return err
		}
	}
	human := func(id string) approvals.Actor { return approvals.Actor{ID: id, Kind: approvals.KindHuman} }
	if _, err := s.approvals.Open(ws, []string{SampleAdmin, SampleAdmin2}, human(SampleAdmin)); err != nil {
		return err
	}
	if s.cfg.DemoGrants {
		if _, err := s.approvals.Propose(ws, approvals.Proposal{ID: "demo-approval-admin", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3}, human(SampleAdmin)); err != nil {
			return err
		}
		if _, err := s.approvals.Confirm(ws, "demo-approval-admin", human(SampleAdmin2)); err != nil {
			return err
		}
	}
	for _, stage := range []string{approvals.StageCharge, approvals.StageERPFinal, approvals.StageFormula} {
		p := approvals.Proposal{ID: "sample-" + stage, Kind: approvals.ProposePolicy, Policy: approvals.Policy{Stage: stage, Revision: 1, Approvals: 1, Required: []string{"input", "result"}, Validity: 24 * time.Hour}}
		if stage == approvals.StageFormula {
			p.Policy.Required, p.Policy.Validity = []string{"input", "result", "rule"}, 7*24*time.Hour
		}
		if _, err := s.approvals.Propose(ws, p, human(SampleAdmin)); err != nil {
			return err
		}
		if _, err := s.approvals.Confirm(ws, p.ID, human(SampleAdmin2)); err != nil {
			return err
		}
	}
	for i := 1; i <= 30; i++ {
		id := fmt.Sprintf("sample-approval-%03d", i)
		stage := approvals.StageCharge
		if i%2 == 0 {
			stage = approvals.StageERPFinal
		}
		subject := approvals.Subject{ID: id, Stage: stage, Target: fmt.Sprintf("sample-result-%03d", i), Author: SampleAdmin, Amount: "1234.56789012", Currency: "USD", Digests: map[string]string{"input": approvalHash(id + ":input"), "result": approvalHash(id + ":result")}}
		if _, err := s.approvals.Request(ws, subject, human(SampleAdmin)); err != nil {
			return err
		}
		if i == 30 {
			if _, err := s.approvals.Decide(ws, id, approvals.Decision{Verdict: approvals.VerdictReject, Reason: "missing_evidence"}, human(SampleAdmin2)); err != nil {
				return err
			}
		}
		s.approvalIndex = append(s.approvalIndex, approvalIndex{Workspace: ws, ID: id, Target: subject.Target, Basis: "gross"})
	}
	return s.seedClaimsRevisions(ws)
}

func newFinancialIssuance(s *Server) (*financialIssuance, error) {
	if s == nil || s.cfg.Seed != SeedSample {
		return nil, commands.Fail(commands.UnsupportedCapability)
	}
	fields, err := protected.NewRegistry(protected.Limits{Workspaces: 1, Channels: 100, Changes: 100}, s.clock)
	if err != nil {
		return nil, err
	}
	profile, err := decimal.NewProfile(candidateProfile())
	if err != nil {
		return nil, err
	}
	terms, err := receivables.NewRegistry(profile, receivables.Limits{Workspaces: 1, Terms: 100, Bindings: 100, Receivables: 100, Allocations: 100, Extensions: 100, Holds: 100, NetDays: 365, Freshness: 24 * time.Hour}, s.clock, time.LoadLocation)
	if err != nil {
		return nil, err
	}
	documents, err := issuance.NewRegistry(issuance.Config{Fields: fields, Terms: terms, Details: unavailableIssuanceContent{}, Renderer: unavailableIssuanceContent{}, Zones: time.LoadLocation}, issuance.Limits{Workspaces: 1, Kinds: 100, Drafts: 100, Documents: 100, Numbers: 100, Attempts: 10, Downloads: 100, Lease: time.Minute}, s.clock)
	if err != nil {
		return nil, err
	}
	return &financialIssuance{configurations: map[string]financialIssuanceConfiguration{}, configurationScopes: map[string]string{}, draftReviews: map[string]financialDraftReview{}, draftReviewOrders: map[string][]string{}, drafts: map[string]financialDraftRecord{}, draftScopes: map[string]string{}, changes: map[string]financialChangeRecord{}, changeOrders: map[string][]string{}, channels: map[string]financialChannelRecord{}, kindReservations: map[string]financialKindReservation{}, attestations: map[string]financialAttestation{}, termIntents: map[string]financialTermRecord{}, termScopes: map[string]string{}, bindingIntents: map[string]financialTermBinding{}, server: s, fields: fields, terms: terms, documents: documents, profiles: map[string]financialIssuanceProfile{}, scopes: map[string]string{}}, nil
}
