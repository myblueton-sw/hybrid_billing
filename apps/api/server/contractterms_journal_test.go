package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func TestBillingLoweringWritesAreExemptFromTheBinding(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-01"
	suspend := ok(t, "suspend", f.run(root, "contract.suspend", id, map[string]string{"from": "2026-12-01"}))["event"].(string)
	resume := ok(t, "resume", f.run(root, "contract.resume", id, map[string]string{"from": "2027-01-01"}))["event"].(string)
	renew := ok(t, "renew", f.run(root, "contract.renew", id, map[string]string{"from": "2027-02-01"}))["event"].(string)
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.setProfileState("sample-profile-north-cb", organizations.Suspended)
	hints := map[string]string{}
	for _, e := range f.contract(root, id, "").body["events"].([]any) {
		row := e.(map[string]any)
		hints[row["id"].(string)] = row["withdraw_blocked"].(string)
	}
	if hints[resume] != "" || hints[renew] != "binding_broken" || hints[suspend] != "breaks_lifecycle" {
		t.Errorf("withdraw hints %v", hints)
	}
	f.code(t, "withdraw a future renew", f.run(root, "contract.withdraw", id, map[string]string{"event": renew}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "withdraw a future suspension before its resume", f.run(root, "contract.withdraw", id, map[string]string{"event": suspend}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	f.setProfileState("sample-profile-north", organizations.Active)
	ok(t, "withdraw the renew while bound", f.run(root, "contract.withdraw", id, map[string]string{"event": renew}))
	f.setProfileState("sample-profile-north", organizations.Suspended)
	ok(t, "withdraw a future resume", f.run(root, "contract.withdraw", id, map[string]string{"event": resume}))
	f.code(t, "withdraw a future suspension", f.run(root, "contract.withdraw", id, map[string]string{"event": suspend}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "resume", f.run(root, "contract.resume", id, map[string]string{"from": "2027-03-01"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "a second suspension is a stage refusal before the binding", f.run(root, "contract.suspend", id, map[string]string{"from": "2027-03-01"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	end := ok(t, "end", f.run(root, "contract.end", id, map[string]string{"from": "2027-03-01"}))["event"].(string)
	f.code(t, "withdraw a future end", f.run(root, "contract.withdraw", id, map[string]string{"event": end, "cancel": "contract_continues"}), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	future := "sample-contract-05"
	detail := f.contract(root, future, "")
	if a := actionOf(detail, "contract.suspend"); a["allowed"] != true || bindingOfDetail(detail) != "broken profile" {
		t.Errorf("suspend hint with a broken binding %+v", a)
	}
	f.code(t, "resume of an active contract is a stage refusal", f.run(root, "contract.resume", future, map[string]string{"from": "2027-02-01"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	f.code(t, "renew", f.run(root, "contract.renew", future, map[string]string{"from": "2027-02-01"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "suspend with a broken binding", f.run(root, "contract.suspend", future, map[string]string{"from": "2027-02-01"}))
}

func (f world) termsHistory(root, second actor) {
	f.t.Helper()
	approved := ok(f.t, "propose 01", f.proposeTerms(root, "sample-contract-01", "sample-contract-01", nil))["digest"].(string)
	ok(f.t, "approve 01", f.decideTerms(second, "approve", "sample-contract-01", "sample-contract-01", approved))
	withdrawn := ok(f.t, "propose 02", f.proposeTerms(second, "sample-contract-02", "sample-contract-02", nil))["digest"].(string)
	ok(f.t, "withdraw 02", f.decideTerms(second, "withdraw", "sample-contract-02", "sample-contract-02", withdrawn))
	ok(f.t, "propose 02 again", f.proposeTerms(root, "sample-contract-02", "sample-contract-02", map[string]string{"components": "cloud-usage,provider_charge,sample-le-seller,true"}))
	fresh := ok(f.t, "propose a new contract", f.proposeTerms(root, contractsTarget, "new-contract", nil))["digest"].(string)
	ok(f.t, "approve a new contract", f.decideTerms(second, "approve", contractsTarget, "new-contract", fresh))
	ok(f.t, "propose its revision 2", f.proposeTerms(second, contractsTarget, "new-contract", map[string]string{"components": "cloud-usage,provider_charge,sample-le-seller,false"}))
}

func proposalState(s *Server) string {
	parts := []string{}
	for _, key := range []string{"sample-contract-01", "sample-contract-02", "new-contract"} {
		for _, p := range s.contracts.proposals[planKey(SampleWorkspace, key)] {
			parts = append(parts, strings.Join([]string{p.contract, p.kind, p.digest, p.proposer, p.state, p.decider, p.reason, termsDigest(p.terms)}, "/"))
		}
		parts = append(parts, key+"="+itoa(int(s.revisionCount(SampleWorkspace, key))))
	}
	return strings.Join(parts, "\n")
}

func TestRestartKeepsPendingAndDecidedTermsProposals(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.termsHistory(root, second)
	want, reads := proposalState(f.s), f.contractReads(root)
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	decisions := []string{}
	for _, entry := range entries[9:] {
		command := contractCommandOf(t, entry)
		if command.Op != nil || command.Contract != nil || command.Proposal == nil {
			t.Fatalf("a terms record %s", entry.Body)
		}
		decisions = append(decisions, command.Proposal.Decision+":"+itoa(len(command.Revisions)))
	}
	if strings.Join(decisions, " ") != "proposed:0 approved:1 proposed:0 withdrawn:0 proposed:0 proposed:0 approved:1 proposed:0" {
		t.Fatalf("decisions %v", decisions)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	admin, other := g.as(AdminLogin), g.as(Admin2Login)
	if got := proposalState(g.s); got != want {
		t.Fatalf("proposals after restart\n%s\nwant\n%s", got, want)
	}
	for index, read := range g.contractReads(admin) {
		if read != reads[index] {
			t.Fatalf("read %d after restart:\n%s\n---\n%s", index, reads[index], read)
		}
	}
	pending := g.s.contracts.pending(SampleWorkspace, "sample-contract-02", proposalTerms)
	ok(t, "approve after restart", g.decideTerms(other, "approve", "sample-contract-02", "sample-contract-02", pending.digest))
	if g.revisions("sample-contract-02") != 2 {
		t.Error("the approval after restart did not append")
	}
	g.must(g.s.Close())
}

func TestTheProposalRecordsArePinned(t *testing.T) {
	terms := revisionRecord{Contract: "c1", Revision: 2, Workspace: "ws", ProviderRef: "pr", Customer: "cu", Seller: "se", Path: "resale",
		Components: []componentRecord{{ID: "x", Kind: "provider_charge", Responsible: "se", SellerBillable: true}}}
	digest := termsDigest(terms)
	if digest != "29a5ee554b11930093b0b4a9bb15293af421f1b570f582eb0bb606b2b7a4af3f" {
		t.Fatalf("digest %s", digest)
	}
	proposed := contractEntry{Actor: "u1", Reason: "r", Proposal: &proposalRecord{Kind: proposalTerms, Decision: proposalProposed, Workspace: "ws", Contract: "c1",
		Digest: "d", Terms: &terms}}
	closed := contractEntry{Actor: "u2", Reason: "r", Proposal: &proposalRecord{Kind: proposalTerms, Decision: proposalClosed, Workspace: "ws", Contract: "c1",
		Digest: "d", Reason: requesterLostRight}}
	approved := contractEntry{Actor: "u2", Reason: "r", Revisions: []revisionRecord{terms}, Proposal: &proposalRecord{Kind: proposalTerms, Decision: proposalApproved,
		Workspace: "ws", Contract: "c1", Digest: "d"}}
	for _, c := range []struct {
		entry contractEntry
		want  string
		max   int
	}{
		{proposed, `{"actor":"u1","reason":"r","proposal":{"kind":"terms","decision":"proposed","workspace":"ws","contract":"c1","digest":"d","terms":{"contract":"c1","revision":2,"workspace":"ws","provider_ref":"pr","customer":"cu","seller":"se","path":"resale","components":[{"id":"x","kind":"provider_charge","responsible":"se","seller_billable":true}]}}}`, contractTermsMaximum},
		{closed, `{"actor":"u2","reason":"r","proposal":{"kind":"terms","decision":"closed","workspace":"ws","contract":"c1","digest":"d","reason":"requester_lost_right"}}`, contractSmallMaximum},
		{approved, `{"actor":"u2","reason":"r","revisions":[{"contract":"c1","revision":2,"workspace":"ws","provider_ref":"pr","customer":"cu","seller":"se","path":"resale","components":[{"id":"x","kind":"provider_charge","responsible":"se","seller_billable":true}]}],"proposal":{"kind":"terms","decision":"approved","workspace":"ws","contract":"c1","digest":"d"}}`, contractTermsMaximum},
	} {
		encoded, _ := json.Marshal(c.entry)
		if string(encoded) != c.want || (&contractJournal{batch: 8}).maximum(c.entry) != c.max || reservable(c.entry) {
			t.Errorf("record %s", encoded)
		}
		var back contractEntry
		err := strictDecode(encoded, &back)
		again, _ := json.Marshal(back)
		if err != nil || back.Proposal == nil || string(again) != string(encoded) {
			t.Errorf("round trip %v", err)
		}
	}
	plain, _ := json.Marshal(contractEntry{Actor: "a", Reason: "r"})
	if string(plain) != `{"actor":"a","reason":"r"}` {
		t.Errorf("an entry without a proposal changed its bytes: %s", plain)
	}
}

func TestTermsRecordMaximaHoldTheLargestContent(t *testing.T) {
	id := func(c string) string { return strings.Repeat(c, 128) }
	terms := revisionRecord{Contract: id("c"), Revision: ^uint64(0), Workspace: id("w"), ProviderRef: id("v"), Customer: id("u"), Seller: id("s"), Path: string(organizations.Resale)}
	for n := 0; n < maxTermsTuples; n++ {
		terms.Components = append(terms.Components, componentRecord{ID: id("i"), Kind: string(organizations.ProviderCharge), Responsible: id("s"), SellerBillable: true})
	}
	reason := strings.Repeat("r", maxRationale)
	decision := func(kind string) *proposalRecord {
		return &proposalRecord{Kind: proposalTerms, Decision: kind, Workspace: id("w"), Contract: id("c"), Digest: strings.Repeat("d", 64), Reason: requesterLostRight}
	}
	proposed := decision(proposalProposed)
	proposed.Reason, proposed.Terms = "", &terms
	log := &contractJournal{batch: 8}
	for name, entry := range map[string]contractEntry{
		"proposal":  {Actor: id("a"), Reason: reason, Proposal: proposed},
		"approval":  {Actor: id("a"), Reason: reason, Revisions: []revisionRecord{terms}, Proposal: decision(proposalApproved)},
		"closing":   {Actor: id("a"), Reason: reason, Proposal: decision(proposalClosed)},
		"withdrawn": {Actor: id("a"), Reason: reason, Proposal: decision(proposalWithdrawn)},
	} {
		encoded, _ := json.Marshal(entry)
		if len(encoded) > log.maximum(entry) {
			t.Errorf("%s: %d bytes over %d", name, len(encoded), log.maximum(entry))
		}
		t.Logf("%s: %d bytes of %d", name, len(encoded), log.maximum(entry))
	}
	settings, _ := json.Marshal(contractJournalSettings{Workspaces: 4096, Contracts: 100000, Writes: 100000, Reserve: 1000, Batch: 64, Proposals: 1000, JournalMiB: 4096,
		JournalReserveMiB: 1024})
	if len(settings)+contractLineOverhead > contractSettingsMax+contractLineOverhead || contractSettingsLimit*(contractSettingsMax+contractLineOverhead)+5*(contractTermsMaximum+contractLineOverhead) > contractFixedBytes {
		t.Errorf("settings record %d bytes; the fixed allowance does not hold the settings and seed records", len(settings))
	}
}

func TestADamagedTermsRecordStopsTheStart(t *testing.T) {
	other := func(p contractEntry) contractEntry {
		terms := *p.Proposal.Terms
		terms.Contract = "sample-contract-02"
		decision := *p.Proposal
		decision.Contract, decision.Terms, decision.Digest = terms.Contract, &terms, termsDigest(terms)
		p.Proposal = &decision
		return p
	}
	approval := func(p contractEntry) contractEntry {
		terms := *p.Proposal.Terms
		terms.Components = append([]componentRecord(nil), terms.Components...)
		decision := *p.Proposal
		decision.Decision, decision.Terms = proposalApproved, nil
		return contractEntry{Actor: SampleAdmin2, Reason: "r", Revisions: []revisionRecord{terms}, Proposal: &decision}
	}
	cases := map[string]func(p contractEntry) contractEntry{
		"an approval by the proposer": func(p contractEntry) contractEntry { a := approval(p); a.Actor = p.Actor; return a },
		"a decision without its pending proposal": func(p contractEntry) contractEntry {
			a := approval(p)
			a.Proposal.Digest = strings.Repeat("0", 64)
			return a
		},
		"an approval with other terms": func(p contractEntry) contractEntry {
			a := approval(p)
			a.Revisions[0].Components[0].SellerBillable = false
			return a
		},
		"a proposal whose digest does not match": func(p contractEntry) contractEntry {
			q := other(p)
			q.Proposal.Digest = strings.Repeat("0", 64)
			return q
		},
		"a revision without a lifecycle write or a proposal": func(p contractEntry) contractEntry { a := approval(p); a.Proposal = nil; return a },
		"a proposal outside the boot workspace": func(p contractEntry) contractEntry {
			q := other(p)
			q.Proposal.Workspace, q.Proposal.Terms.Workspace = "other-ws", "other-ws"
			q.Proposal.Digest = termsDigest(*q.Proposal.Terms)
			return q
		},
		"an unknown proposal kind": func(p contractEntry) contractEntry { q := other(p); q.Proposal.Kind = "other"; return q },
		"a closing for another reason": func(p contractEntry) contractEntry {
			a := approval(p)
			a.Revisions, a.Proposal.Decision, a.Proposal.Reason = nil, proposalClosed, "other"
			return a
		},
		"a withdrawal by another member": func(p contractEntry) contractEntry {
			a := approval(p)
			a.Revisions, a.Proposal.Decision = nil, proposalWithdrawn
			return a
		},
		"a second pending proposal": func(p contractEntry) contractEntry { return p },
		"a proposed revision number that does not follow": func(p contractEntry) contractEntry {
			q := other(p)
			q.Proposal.Terms.Revision = 5
			q.Proposal.Digest = termsDigest(*q.Proposal.Terms)
			return q
		},
	}
	reasons := map[string]string{"an approval by the proposer": "an approval by the proposer", "a decision without its pending proposal": "without its pending proposal",
		"an approval with other terms": "other terms than proposed", "a proposal whose digest does not match": "does not match the terms",
		"a revision without a lifecycle write or a proposal": "without a lifecycle write or a proposal decision", "a proposal outside the boot workspace": "outside the boot workspace",
		"an unknown proposal kind": "unknown proposal kind", "a closing for another reason": "closing reason", "a withdrawal by another member": "another member than the proposer",
		"a second pending proposal": "a second pending proposal", "a proposed revision number that does not follow": "does not follow"}
	for name, damage := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
		ok(t, name, f.proposeTerms(f.as(AdminLogin), "sample-contract-01", "sample-contract-01", nil))
		f.must(f.s.Close())
		entries := contractJournalEntries(t, dir)
		appendContractRecord(t, dir, recordContractCommand, damage(contractCommandOf(t, entries[len(entries)-1])))
		s, err := startContracts(t, dir, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), reasons[name]) {
			t.Errorf("%s: %v", name, err)
		}
		if s.contractLog != nil || len(s.contracts.byKey) != 0 || len(s.contracts.proposals) != 0 {
			t.Errorf("%s: a failed start kept partial contract state", name)
		}
	}
}

func TestLoweringTheProposalLimitBelowTheJournalRefusesStart(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root := f.as(AdminLogin)
	digest := ok(t, "propose", f.proposeTerms(root, "sample-contract-01", "sample-contract-01", nil))["digest"].(string)
	ok(t, "withdraw", f.decideTerms(root, "withdraw", "sample-contract-01", "sample-contract-01", digest))
	ok(t, "a new contract", f.proposeTerms(root, contractsTarget, "new-contract", nil))
	f.must(f.s.Close())
	for _, c := range []struct {
		change  func(*AccessSettings)
		setting string
	}{
		{func(s *AccessSettings) { s.ContractProposals = 1 }, "contract_proposals"},
		{func(s *AccessSettings) { s.ContractContracts = 5 }, "contract_contracts"},
	} {
		_, err := startContracts(t, dir, func(cfg *Config) {
			cfg.Access = DefaultAccessSettings()
			c.change(&cfg.Access)
		})
		if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": "+c.setting) {
			t.Errorf("%s: %v", c.setting, err)
		}
	}
}

func TestAFailedTermsAppendStopsContractWrites(t *testing.T) {
	for _, step := range []string{"contract-append", "contract-apply"} {
		t.Run(step, func(t *testing.T) {
			dir := t.TempDir() + "/data"
			f := setupWith(t, func(c *Config) { c.Data = dir })
			root := f.as(AdminLogin)
			f.s.fault = func(name string) bool { return name == step }
			f.code(t, "a failed append", f.proposeTerms(root, "sample-contract-01", "sample-contract-01", nil), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
			f.s.fault = nil
			f.code(t, "a lifecycle write after the failure", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}), http.StatusServiceUnavailable,
				string(commands.DependencyUnavailable))
			f.code(t, "a terms write after the failure", f.proposeTerms(root, "sample-contract-02", "sample-contract-02", nil), http.StatusServiceUnavailable,
				string(commands.DependencyUnavailable))
			if got := f.contract(root, "sample-contract-01", ""); got.status != http.StatusOK {
				t.Errorf("reads after the failure %s", got.raw)
			}
			f.must(f.s.Close())
			g := setupWith(t, func(c *Config) { c.Data = dir })
			pending := g.s.contracts.pending(SampleWorkspace, "sample-contract-01", proposalTerms)
			if (step == "contract-apply") != (pending != nil) {
				t.Errorf("after restart the proposal is %+v", pending)
			}
			g.must(g.s.Close())
		})
	}
}

func TestTheSeedBindingIsCheckedBeforeAnyWrite(t *testing.T) {
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone})
	if err != nil {
		t.Fatal(err)
	}
	if err := run(s.orgWorkspace, s.seedOrganizations); err != nil {
		t.Fatal(err)
	}
	s.lifecycles, _ = restoredRegistry(ContractLimits(), s.clock)
	p, version, _ := s.orgs.BillingProfile(s.Workspace(), "sample-profile-north")
	p.State = organizations.Suspended
	if _, err := s.orgs.PutBillingProfile(p, version); err != nil {
		t.Fatal(err)
	}
	if err := s.seedContracts(); err == nil || err.Error() != "the sample contract sample-contract-01 is not bound: profile" {
		t.Fatalf("seed %v", err)
	}
	if seq, _ := s.lifecycles.Sequence(s.Workspace(), "sample-contract-01"); seq != 0 || s.contracts.get(s.Workspace(), "sample-contract-01") != nil {
		t.Error("an unbound sample contract was written")
	}
	if _, err := s.orgs.ContractRevision(s.Workspace(), "sample-contract-01", 1); !errors.Is(err, organizations.ErrNotFound) {
		t.Error("an unbound sample contract's revisions were appended")
	}
}

func TestARevisionThatDoesNotApplyIsRefusedBeforeTheModuleWrite(t *testing.T) {
	f := setup(t, SeedSample).ready()
	size := f.s.contractLog.journal.Size()
	entry := contractEntry{Actor: "test", Reason: "test", Revisions: []revisionRecord{{Contract: "sample-contract-01", Revision: 3, Workspace: SampleWorkspace,
		ProviderRef: "sample-provider-01", Customer: "sample-le-north", Path: "direct", Components: []componentRecord{{ID: "x", Kind: "provider_charge", Responsible: "nobody"}}}}}
	called := false
	err := f.s.contractWrite(SampleWorkspace, "sample-contract-01", "cw-x", entry, func() error { called = true; return nil })
	if err == nil || called || f.s.contractLog.journal.Size() != size || f.s.contractsUnavailable() {
		t.Fatalf("a revision that does not apply: %v called %v", err, called)
	}
}
