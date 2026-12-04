package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func TestTheContractsJournalRecordsArePinned(t *testing.T) {
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	settings, _ := json.Marshal(DefaultAccessSettings().contractJournalSettings())
	if got := string(settings); got != `{"workspaces":1,"contracts":200,"writes":200,"reserve":20,"batch":8,"proposals":20,"journal_mib":512,"journal_reserve_mib":24}` {
		t.Errorf("settings %s", got)
	}
	command := contractEntry{Actor: "user-1", Reason: "stop billing", Op: &contracts.Op{Workspace: "ws", Contract: "c1", Record: contracts.Record{Sequence: 2, At: at,
		Write: "cw-1", Kind: contracts.WriteBatch, Events: []contracts.Event{{ID: "ev-1", Kind: contracts.End, From: contractDay(2026, 12, 1)}}, State: contracts.PendingFinal}}}
	encoded, _ := json.Marshal(command)
	if got := string(encoded); got != `{"actor":"user-1","reason":"stop billing","op":{"workspace":"ws","contract":"c1","record":{"sequence":2,"at":"2026-11-16T09:00:00Z","write":"cw-1","kind":"batch","events":[{"id":"ev-1","kind":"end","from":"2026-12-01"}],"state":"pending_final"}}}` {
		t.Errorf("command %s", got)
	}
	first := contractEntry{Actor: "seed", Reason: "sample seed", Contract: &contractRecord{Name: "N", Profile: "p"}, Revisions: []revisionRecord{revisionRecordOf(organizations.ContractRevision{
		ContractID: "c1", Revision: 1, WorkspaceID: "ws", ProviderRef: "pr", CustomerID: "cu", SellerID: "se", Path: organizations.Resale, Components: []organizations.Component{
			{ID: "x", Kind: organizations.ProviderCharge, ProviderPaymentResponsibleID: "se", SellerBillable: true}, {ID: "y", Kind: organizations.SellerService}}})}}
	encoded, _ = json.Marshal(first)
	if got := string(encoded); got != `{"actor":"seed","reason":"sample seed","contract":{"name":"N","profile":"p"},"revisions":[{"contract":"c1","revision":1,"workspace":"ws","provider_ref":"pr","customer":"cu","seller":"se","path":"resale","components":[{"id":"x","kind":"provider_charge","responsible":"se","seller_billable":true},{"id":"y","kind":"seller_service"}]}]}` {
		t.Errorf("first write %s", got)
	}
	var back contractEntry
	if err := strictDecode(encoded, &back); err != nil || back.Revisions[0].revision().Components[0] != (organizations.Component{ID: "x", Kind: organizations.ProviderCharge,
		ProviderPaymentResponsibleID: "se", SellerBillable: true}) || back.Op != nil {
		t.Errorf("round trip %+v %v", back, err)
	}
}

func TestContractRecordMaximaHoldTheLargestContent(t *testing.T) {
	for _, reason := range []string{strings.Repeat("r", maxRationale), strings.Repeat("<", maxRationale), strings.Repeat(`"`, maxRationale), strings.Repeat("\u00e9", maxRationale/2)} {
		if !contractRationale(reason) {
			t.Fatalf("a worst-case reason is refused: %q", reason)
		}
		contractMaximaHold(t, reason)
	}
	for _, refused := range []string{strings.Repeat("r", maxRationale+1), "a\nb", "a\x00b", "a\u2028b", "a\u0085b", "\xff"} {
		if contractRationale(refused) {
			t.Errorf("%q is admitted", refused)
		}
	}
}

func contractMaximaHold(t *testing.T, reason string) {
	t.Helper()
	id := func(c string) string { return strings.Repeat(c, 128) }
	far := contractDay(9999, 12, 31)
	at := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	base := func(kind contracts.WriteKind) contractEntry {
		return contractEntry{Actor: id("a"), Reason: reason, Op: &contracts.Op{Workspace: id("w"), Contract: id("c"),
			Record: contracts.Record{Sequence: ^uint64(0), At: at, Write: id("x"), Kind: kind, State: contracts.PendingFinal}}}
	}
	log := &contractJournal{batch: 8}
	policy := &contracts.Policy{From: far, Days: contracts.ActualDays, Suspended: contracts.SkipSuspended, Remainder: contracts.CreditOnApproval, GraceDays: 366, Cycle: contracts.Quarterly}
	batch := base(contracts.WriteBatch)
	for n := 0; n < log.batch; n++ {
		batch.Op.Record.Events = append(batch.Op.Record.Events, contracts.Event{ID: id(string(rune('a' + n))), Kind: contracts.Resume, From: far, Revision: ^uint64(0), TermEnd: far})
	}
	batch.Op.Record.Cancel = contracts.ContractContinues
	void := base(contracts.WriteVoid)
	void.Op.Record.Today = far
	evidence := base(contracts.WriteEvidence)
	evidence.Op.Record.Evidence = contracts.Evidence{Kind: contracts.Secured, Reference: id("e"), CoveredUntil: far, OwnerID: id("o"), FollowUp: id("f")}
	for n := 0; n < maxResolves; n++ {
		evidence.Op.Record.Evidence.Resolves = append(evidence.Op.Record.Evidence.Resolves, id(string(rune('a'+n))))
	}
	settle := base(contracts.WriteSettle)
	settle.Op.Record.AsOf = far
	reopen := base(contracts.WriteReopen)
	reopen.Op.Record.Reopen = contracts.LateSource
	version := base(contracts.WritePolicy)
	version.Op.Record.Policy, version.Op.Record.Today = policy, far
	name := strings.Repeat(`"`, maxContractName)
	digest := strings.Repeat("d", 64)
	start := base(contracts.WriteBatch)
	start.Op.Record.Events, start.Op.Record.Policy = []contracts.Event{{ID: id("s"), Kind: contracts.Start, From: far, Revision: ^uint64(0), TermEnd: far}}, policy
	start.Contract = &contractRecord{Name: name, Profile: id("p")}
	start.Proposal = &proposalRecord{Kind: proposalStart, Decision: proposalApproved, Workspace: id("w"), Contract: id("c"), Digest: digest}
	proposed := contractEntry{Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalStart, Decision: proposalProposed, Workspace: id("w"), Contract: id("c"),
		Digest: digest, Start: &startRecord{Contract: id("c"), Workspace: id("w"), Name: name, Profile: id("p"), Revision: ^uint64(0), From: far, Continuation: untilEnded,
			TermEnd: far, Policy: *policy}}}
	closing := contractEntry{Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalStart, Decision: proposalClosed, Workspace: id("w"), Contract: id("c"),
		Digest: digest, Reason: requesterLostRight}}
	terms := contractEntry{Actor: id("a"), Reason: reason, Revisions: []revisionRecord{{Contract: id("c"), Revision: ^uint64(0), Workspace: id("w"),
		ProviderRef: id("v"), Customer: id("u"), Seller: id("s"), Path: string(organizations.Resale)}}}
	for n := 0; n < 32; n++ {
		terms.Revisions[0].Components = append(terms.Revisions[0].Components, componentRecord{ID: id("i"), Kind: string(organizations.ProviderCharge), Responsible: id("s"), SellerBillable: true})
	}
	for _, c := range []struct {
		name  string
		entry contractEntry
		max   int
	}{
		{"batch of 8", batch, 1024 + 8*512}, {"void", void, 2048}, {"evidence", evidence, 4096}, {"settle", settle, 2048}, {"reopen", reopen, 2048},
		{"policy version", version, 2048}, {"start approval with metadata", start, 4096}, {"start proposal", proposed, 4096}, {"closing", closing, 2048},
		{"terms with 32 components", terms, 24 * 1024},
	} {
		encoded, err := encodeContractEntry(c.entry)
		if err != nil {
			t.Fatal(err)
		}
		if log.maximum(c.entry) != c.max || len(encoded) > c.max {
			t.Errorf("%s with %q: %d bytes, maximum %d of %d", c.name, reason[:1], len(encoded), log.maximum(c.entry), c.max)
		}
		t.Logf("%s with %q: %d bytes of %d", c.name, reason[:1], len(encoded), c.max)
	}
}
