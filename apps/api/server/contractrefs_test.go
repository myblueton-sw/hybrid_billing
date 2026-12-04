package server

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func TestTheContractReferencePortAnswersFromTheLifecycleRegistry(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractWorkspaces, access.ContractJournalMiB, access.ContractJournalReserveMiB = 2, 1024, 48
	f := setupWith(t, func(c *Config) { c.Access = access })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	today := contractToday(f.s.clock())
	refs := f.s.contractRefs()
	seeded, err := refs.Ref(SampleWorkspace, "sample-contract-01", today)
	f.must(err)
	if !seeded.Known || seeded.Voided || seeded.State != contracts.Active || seeded.Revision != 2 || !seeded.Bound || seeded.Sequence == 0 ||
		seeded.Policy.Cycle != contracts.Monthly || seeded.Policy.GraceDays != contractDefaultGraceDays {
		t.Fatalf("seeded contract %+v", seeded)
	}
	start := contracts.Event{ID: "ev-o", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 1}
	f.must(testContractWrite(f.s, func() error {
		return errOf(f.s.lifecycles.Amend("other-ws", "other-contract", 0, "cw-o", nil, []contracts.Event{start}, "", defaultContractPolicy()))
	}))
	f.s.contracts.byKey[planKey("other-ws", "other-contract")] = &contractMeta{workspace: "other-ws", id: "other-contract", name: "x"}
	missing, err := refs.Ref(SampleWorkspace, "never-contract", today)
	f.must(err)
	for name, id := range map[string][2]string{"another workspace's contract": {SampleWorkspace, "other-contract"}, "a seeded ID read from another workspace": {"other-ws", "sample-contract-01"}} {
		got, err := refs.Ref(id[0], id[1], today)
		if err != nil || got != missing || got.Known {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	f.freshTerms(root, second, freshContract)
	if got, _ := refs.Ref(SampleWorkspace, freshContract, today); got.Known {
		t.Errorf("terms without a lifecycle %+v", got)
	}
	digest := ok(t, "propose the start", f.proposeStart(root, freshContract, nil))["digest"].(string)
	if got, _ := refs.Ref(SampleWorkspace, freshContract, today); got.Known {
		t.Errorf("a pending start %+v", got)
	}
	ok(t, "approve the start", f.decideStart(second, "approve", freshContract, digest))
	pending, err := refs.Ref(SampleWorkspace, freshContract, today)
	f.must(err)
	if !pending.Known || pending.Voided || pending.State != contracts.NotStarted || !pending.Bound || pending.Sequence != 1 {
		t.Fatalf("approved future start %+v", pending)
	}
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	voided, err := refs.Ref(SampleWorkspace, freshContract, today)
	f.must(err)
	if !voided.Known || !voided.Voided || voided.Sequence != 2 {
		t.Fatalf("voided %+v", voided)
	}
	f.s.contracts.byKey[planKey(SampleWorkspace, "ghost-contract")] = &contractMeta{workspace: SampleWorkspace, id: "ghost-contract", name: "x", profile: "sample-profile-north"}
	if ghost, err := refs.Ref(SampleWorkspace, "ghost-contract", today); commandCode(err) != commands.DependencyUnavailable || ghost != missing {
		t.Errorf("metadata without a lifecycle %+v %v", ghost, err)
	}
	delete(f.s.contracts.byKey, planKey(SampleWorkspace, "ghost-contract"))
	policyDigest := ok(t, "propose a policy", f.proposeContractPolicy(root, "sample-contract-01", nil))["digest"].(string)
	ok(t, "approve the policy", f.decideAmend(second, policyApprove, "sample-contract-01", policyDigest))
	for day, cycle := range map[contracts.Day]contracts.Cycle{today: contracts.Monthly, contractDay(2027, 1, 1): contracts.Quarterly} {
		if got, _ := refs.Ref(SampleWorkspace, "sample-contract-01", day); got.Policy.Cycle != cycle {
			t.Errorf("policy on %s: %+v", day, got.Policy)
		}
	}
	f.setProfileState("sample-profile-north", organizations.Suspended)
	broken, err := refs.Ref(SampleWorkspace, "sample-contract-01", today)
	f.must(err)
	m := f.s.contracts.get(SampleWorkspace, "sample-contract-01")
	if broken.Bound || f.s.bindingOf(m, f.s.heldEvents(SampleWorkspace, "sample-contract-01")).Rule != bindingProfile {
		t.Errorf("the port's binding departs from the contract module's rule: %+v", broken)
	}
	held := f.s.lifecycles
	f.s.lifecycles = &contracts.Registry{}
	if got, err := refs.Ref(SampleWorkspace, "sample-contract-01", today); commandCode(err) != commands.DependencyUnavailable || got.Known {
		t.Errorf("an unbuilt registry: %+v %v", got, err)
	}
	f.s.lifecycles = held
	f.s.fault = func(step string) bool { return step == "contract-ref" }
	if _, err := refs.Ref(SampleWorkspace, "sample-contract-01", today); commandCode(err) != commands.DependencyUnavailable {
		t.Errorf("unavailable: %v", err)
	}
}

func commandCode(err error) commands.Code {
	var failure *commands.Failure
	if errors.As(err, &failure) {
		return failure.Code
	}
	return ""
}

func termConfiguration(w *publicTermWorld, contract string) financialIssuanceConfiguration {
	f := w.f
	f.t.Helper()
	spec := configurationSpec()
	spec.ID, spec.Contract, spec.ContractRevision = contract+"-configuration", contract, 1
	p, err := proposeConfigurationAs(f, f.as(AdminLogin), spec)
	f.must(err)
	c, err := confirmConfigurationAs(f, f.as(Admin3Login), p)
	f.must(err)
	return c
}

func (w *publicTermWorld) approvedTermOf(t *testing.T, c financialIssuanceConfiguration, term string) string {
	t.Helper()
	recorded := termWrite(w.f, w.author, "record_term", c, map[string]string{"term": term, "net_days": "30"})
	w.f.ok(t, "record "+term, recorded, "pending", "")
	approved := termWrite(w.f, w.approver, "approve_term", c, map[string]string{"term": term, "term_digest": field(recorded, "term_digest")})
	w.f.ok(t, "approve "+term, approved, "approved", "")
	return field(approved, "term_digest")
}

func termBindFields(binding, term, digest string) map[string]string {
	return map[string]string{"binding": binding, "term": term, "term_digest": digest, "from": "2026-12-01", "reason": "initial"}
}

func TestPaymentTermsBindOnlyToAContractTheLifecycleRegistryHolds(t *testing.T) {
	w := publicTerms(t)
	f, a := w.f, w.f.s.financialIssuance
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	publicDigest := w.approvedTerm(t)
	seeded := termWrite(f, w.author, "bind_term", w.c, termBindFields("seeded-binding", "public-term", publicDigest))
	f.ok(t, "a seeded contract", seeded, "pending", "")
	f.ok(t, "approve on a seeded contract", termWrite(f, w.approver, "approve_term_binding", w.c, map[string]string{"binding": "seeded-binding", "binding_digest": field(seeded, "binding_digest")}), "approved", "")

	f.freshTerms(root, second, freshContract)
	fresh := termConfiguration(w, freshContract)
	digest := w.approvedTermOf(t, fresh, "fresh-term")
	refused := func(name, kind string, c financialIssuanceConfiguration, fields map[string]string) {
		t.Helper()
		bindings, revision := fmt.Sprint(a.bindingIntents), f.s.Revision()
		f.code(t, name, termWrite(f, w.author, kind, c, fields), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
		if fmt.Sprint(a.bindingIntents) != bindings || f.s.Revision() != revision {
			t.Errorf("%s changed state", name)
		}
	}
	refused("unknown to the lifecycle registry", "bind_term", fresh, termBindFields("fresh-binding", "fresh-term", digest))
	startDigest := ok(t, "propose the start", f.proposeStart(root, freshContract, nil))["digest"].(string)
	refused("a pending start only", "bind_term", fresh, termBindFields("fresh-binding", "fresh-term", digest))
	ok(t, "approve the start", f.decideStart(second, "approve", freshContract, startDigest))
	bound := termWrite(f, w.author, "bind_term", fresh, termBindFields("fresh-binding", "fresh-term", digest))
	f.ok(t, "a started contract", bound, "pending", "")
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	approve := map[string]string{"binding": "fresh-binding", "binding_digest": field(bound, "binding_digest")}
	bindings := fmt.Sprint(a.bindingIntents)
	f.code(t, "approval after the void", termWrite(f, w.approver, "approve_term_binding", fresh, approve), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if fmt.Sprint(a.bindingIntents) != bindings || a.bindingIntents["fresh-binding"].State != "pending" {
		t.Errorf("approval after the void changed the binding %+v", a.bindingIntents["fresh-binding"])
	}
	refused("a voided contract", "bind_term", fresh, termBindFields("fresh-binding-2", "fresh-term", digest))
	f.s.fault = func(step string) bool { return step == "contract-ref" }
	f.code(t, "an unreadable registry", termWrite(f, w.author, "bind_term", w.c, termBindFields("unreadable-binding", "public-term", publicDigest)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.fault = nil
	held := f.s.lifecycles
	f.s.lifecycles = &contracts.Registry{}
	f.code(t, "an unbuilt registry", termWrite(f, w.author, "bind_term", w.c, termBindFields("unbuilt-binding", "public-term", publicDigest)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.lifecycles = held

	f.freshTerms(root, second, "foreign-contract")
	foreign := termConfiguration(w, "foreign-contract")
	foreignDigest := w.approvedTermOf(t, foreign, "foreign-term")
	f.s.contracts.byKey[planKey("other-ws", "foreign-contract")] = &contractMeta{workspace: "other-ws", id: "foreign-contract", name: "x", profile: "sample-profile-north"}
	refused("held only in another workspace", "bind_term", foreign, termBindFields("foreign-binding", "foreign-term", foreignDigest))
}

func TestAnApprovedBindingIsNotOfferedOrConsumedOnceItsContractIsVoided(t *testing.T) {
	w := publicTerms(t)
	f, a := w.f, w.f.s.financialIssuance
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	fresh := termConfiguration(w, freshContract)
	digest := w.approvedTermOf(t, fresh, "fresh-term")
	startDigest := ok(t, "propose the start", f.proposeStart(root, freshContract, nil))["digest"].(string)
	ok(t, "approve the start", f.decideStart(second, "approve", freshContract, startDigest))
	bound := termWrite(f, w.author, "bind_term", fresh, termBindFields("fresh-binding", "fresh-term", digest))
	f.ok(t, "bind", bound, "pending", "")
	approved := termWrite(f, w.approver, "approve_term_binding", fresh, map[string]string{"binding": "fresh-binding", "binding_digest": field(bound, "binding_digest")})
	f.ok(t, "approve the binding", approved, "approved", "")
	bindingDigest := field(approved, "binding_digest")
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	offered := func() []map[string]string {
		t.Helper()
		choices, err := a.contextBindingChoices(fresh, at)
		f.must(err)
		return choices
	}
	if choices := offered(); len(choices) != 1 || choices[0]["binding"] != "fresh-binding" {
		t.Fatalf("before the void the approved binding is offered once, got %v", choices)
	}
	if _, err := a.ownedBindingForConsumption(fresh.Workspace, "fresh-binding", bindingDigest); err != nil {
		t.Fatalf("before the void the binding is consumable: %v", err)
	}
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	if a.bindingIntents["fresh-binding"].State != "approved" {
		t.Fatalf("the void does not rewrite the binding record %+v", a.bindingIntents["fresh-binding"])
	}
	if choices := offered(); len(choices) != 0 {
		t.Errorf("a binding to a voided contract is still offered: %v", choices)
	}
	_, err := a.ownedBindingForConsumption(fresh.Workspace, "fresh-binding", bindingDigest)
	if commandCode(err) != commands.PrerequisiteFailed {
		t.Errorf("consuming a binding to a voided contract answers %v, want %s", err, commands.PrerequisiteFailed)
	}
	f.s.fault = func(step string) bool { return step == "contract-ref" }
	if _, err := a.contextBindingChoices(fresh, at); commandCode(err) != commands.DependencyUnavailable {
		t.Errorf("an unreadable registry offers choices: %v", err)
	}
	if _, err := a.ownedBindingForConsumption(fresh.Workspace, "fresh-binding", bindingDigest); commandCode(err) != commands.DependencyUnavailable {
		t.Errorf("an unreadable registry admits consumption: %v", err)
	}
	f.s.fault = nil
}
