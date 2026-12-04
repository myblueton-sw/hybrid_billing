package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func TestAFutureContractIsVoidedByOnePersonWithoutABindingCheck(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractBatch = 2
	f := setupWith(t, func(c *Config) { c.Access = access })
	root := f.as(AdminLogin)
	id := "sample-contract-05"
	for _, step := range []struct{ command, from string }{{"suspend", "2027-02-01"}, {"resume", "2027-03-01"}, {"renew", "2027-04-01"}, {"end", "2027-05-01"}} {
		ok(t, step.command, f.run(root, "contract."+step.command, id, map[string]string{"from": step.from}))
	}
	if events, _ := f.s.lifecycles.Lifecycle(SampleWorkspace, id, 5); len(events) != 5 {
		t.Fatalf("events %d", len(events))
	}
	if a := actionOf(f.contract(root, id, ""), "contract.void"); a["allowed"] != true {
		t.Errorf("void hint %v", a)
	}
	f.setProfileState("sample-profile-north-cb", organizations.Suspended)
	voided := ok(t, "void", f.run(root, "contract.void", id, map[string]string{}))
	if voided["sequence"] != "6" {
		t.Errorf("void %v", voided)
	}
	detail := f.contract(root, id, "?from=2027-01-01&until=2027-07-01")
	row := detail.body["contract"].(map[string]any)
	if detail.status != http.StatusOK || row["voided"] != true || row["start"] != "" || row["end"] != "" || row["settlement"] != "pending_final" || row["state"] != "not_started" ||
		len(detail.body["events"].([]any)) != 0 {
		t.Fatalf("voided detail %s", detail.raw)
	}
	for _, s := range detail.body["segments"].([]any) {
		if s.(map[string]any)["state"] != "not_started" {
			t.Errorf("a voided contract has a %v segment", s)
		}
	}
	for name, a := range detail.body["actions"].(map[string]any) {
		allowed := a.(map[string]any)["allowed"] == true
		if allowed != (name == "contract.settle") {
			t.Errorf("voided hint %s %v", name, a)
		}
	}
	for _, step := range []struct{ command, from string }{{"suspend", "2027-02-01"}, {"resume", "2027-03-01"}, {"renew", "2027-04-01"}, {"end", "2027-05-01"}} {
		f.code(t, step.command+" after the void", f.run(root, "contract."+step.command, id, map[string]string{"from": step.from}), http.StatusUnprocessableEntity,
			string(commands.InvalidStage))
	}
	f.code(t, "void again", f.run(root, "contract.void", id, map[string]string{}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "missing evidence on a voided contract", f.run(root, "contract.evidence", id, map[string]string{"kind": "missing", "reason": "not_attempted", "follow_up": "f"}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "restart a voided contract", f.proposeStart(root, id, map[string]string{"profile": "sample-profile-north-cb"}), http.StatusConflict, string(commands.RevisionConflict))
	if list := f.contractsRead(root, ""); list.status != http.StatusOK || contractRowOf(t, list, id)["voided"] != true || contractRowOf(t, list, "sample-contract-01")["voided"] != false {
		t.Fatalf("list with a voided contract %s", list.raw)
	}
	ok(t, "a voided contract settles without evidence or grace", f.run(root, "contract.settle", id, map[string]string{"as_of": "2026-11-16"}))
}

func TestVoidRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	for _, c := range []struct{ id, hint string }{{"sample-contract-01", "not_voidable"}, {"sample-contract-03", "not_voidable"}, {"sample-contract-04", "settled"}} {
		if a := actionOf(f.contract(root, c.id, ""), "contract.void"); a["allowed"] != false || a["blocked"] != c.hint {
			t.Errorf("%s hint %v", c.id, a)
		}
		f.code(t, c.id, f.run(root, "contract.void", c.id, map[string]string{}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
	second := f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	digest := ok(t, "propose", f.proposeStart(root, freshContract, map[string]string{"from": "2026-11-17"}))["digest"].(string)
	ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	f.advance(24 * time.Hour)
	root = f.as(AdminLogin)
	f.code(t, "on the start day", f.run(root, "contract.void", freshContract, map[string]string{}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestVoidUsesTheWriteReserve(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractWrites, access.ContractReserve = 10, 1
	f := setupWith(t, func(c *Config) { c.Access = access })
	root := f.as(AdminLogin)
	id := "sample-contract-05"
	from := []string{"2027-02-01", "2027-03-01", "2027-04-01", "2027-05-01", "2027-06-01", "2027-07-01", "2027-08-01", "2027-09-01", "2027-10-01"}
	for index, day := range from {
		command := "contract.suspend"
		if index%2 == 1 {
			command = "contract.resume"
		}
		ok(t, day, f.run(root, command, id, map[string]string{"from": day}))
	}
	detail := f.contract(root, id, "")
	if a := actionOf(detail, "contract.resume"); a["blocked"] != "write_limit" {
		t.Fatalf("resume hint %v", a)
	}
	if a := actionOf(detail, "contract.void"); a["allowed"] != true {
		t.Fatalf("void hint at the write limit %v", a)
	}
	ok(t, "void from the reserve", f.run(root, "contract.void", id, map[string]string{}))
}

func TestRenewKeepsOrShortensTheTerm(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	digest := ok(t, "propose", f.proposeStart(root, freshContract, map[string]string{"term_end": "2027-06-01"}))["digest"].(string)
	ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	renew := func(from, end string) reply {
		fields := map[string]string{"from": from}
		if end != "" {
			fields["term_end"] = end
		}
		return f.run(root, "contract.renew", freshContract, fields)
	}
	for _, c := range []struct{ name, from, end string }{
		{"an extension", "2027-01-01", "2027-06-02"}, {"an end on the renew day", "2027-01-01", "2027-01-01"}, {"a malformed end", "2027-01-01", "2027-1-01"},
	} {
		f.code(t, c.name, renew(c.from, c.end), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	f.code(t, "renew while lapsed", renew("2027-06-01", ""), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "renew while lapsed with an end", renew("2027-07-01", "2027-08-01"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "a term on a contract until ended", f.run(root, "contract.renew", "sample-contract-01", map[string]string{"from": "2027-01-01", "term_end": "2027-03-01"}),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	ok(t, "keep", renew("2027-01-01", "2027-06-01"))
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.code(t, "renew without an end needs the binding", renew("2027-02-01", ""), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	shortened := ok(t, "a shortening renew is exempt from the binding", renew("2027-02-01", "2027-05-01"))["event"].(string)
	detail := f.contract(root, freshContract, "?from=2027-05-01")
	if detail.body["segments"].([]any)[0].(map[string]any)["state"] != "lapsed" {
		t.Errorf("the shortened term %s", detail.raw)
	}
	if a := actionOf(f.contract(root, freshContract, ""), "contract.suspend"); a["allowed"] != true {
		t.Errorf("suspend hint %v", a)
	}
	for _, e := range detail.body["events"].([]any) {
		if row := e.(map[string]any); row["id"] == shortened && row["withdraw_blocked"] != "binding_broken" {
			t.Errorf("withdrawing a shortening renew restores a longer term and needs the binding: %v", row)
		}
	}
}

func TestALapsedContractBlocksSuspendResumeAndRenewInTheHints(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	digest := ok(t, "propose", f.proposeStart(root, freshContract, map[string]string{"from": "2026-11-16", "term_end": "2026-11-17"}))["digest"].(string)
	ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	f.advance(24 * time.Hour)
	root = f.as(AdminLogin)
	detail := f.contract(root, freshContract, "")
	for _, command := range []string{"contract.suspend", "contract.resume", "contract.renew"} {
		if a := actionOf(detail, command); a["blocked"] != "lapsed" && !(command == "contract.resume" && a["blocked"] == "not_suspended") {
			t.Errorf("%s hint %v", command, a)
		}
	}
	if a := actionOf(detail, "contract.end"); a["allowed"] != true {
		t.Errorf("end hint %v", a)
	}
	f.code(t, "suspend while lapsed", f.run(root, "contract.suspend", freshContract, map[string]string{"from": "2026-11-17"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	ok(t, "end while lapsed", f.run(root, "contract.end", freshContract, map[string]string{"from": "2026-11-17"}))
}

func TestStartAndVoidRecordsReplayAndArePinned(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	digest := ok(t, "propose", f.proposeStart(root, freshContract, map[string]string{"name": `North <"cloud"> & co`, "suspended": "bill_suspended"}))["digest"].(string)
	ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	f.freshTerms(root, second, "pending-contract")
	ok(t, "a pending start", f.proposeStart(second, "pending-contract", nil))
	want, reads := proposalState(f.s), f.contractReads(root)
	pendingRead := f.contractProposals(root, "pending-contract")
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	kinds := []string{}
	for _, entry := range entries[9:] {
		command := contractCommandOf(t, entry)
		kind := "op"
		if command.Proposal != nil {
			kind = command.Proposal.Kind + ":" + command.Proposal.Decision
		}
		if command.Op != nil && command.Proposal != nil {
			kind += "+op"
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, " "); got != "terms:proposed terms:approved start:proposed start:approved+op op terms:proposed terms:approved start:proposed" {
		t.Fatalf("records %s", got)
	}
	if body := string(entries[12].Body); !strings.Contains(body, `"name":"North <\"cloud\"> & co"`) {
		t.Errorf("the start approval is escaped %s", body)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	admin := g.as(AdminLogin)
	if got := proposalState(g.s); got != want {
		t.Fatalf("after restart\n%s\nwant\n%s", got, want)
	}
	for index, read := range g.contractReads(admin) {
		if read != reads[index] {
			t.Fatalf("read %d after restart:\n%s\n---\n%s", index, reads[index], read)
		}
	}
	if again := g.contractProposals(admin, "pending-contract"); withoutRevision(again) != withoutRevision(pendingRead) {
		t.Errorf("pending start after restart\n%s\n%s", again.raw, pendingRead.raw)
	}
	g.must(g.s.Close())
	record := startRecord{Contract: "c1", Workspace: "ws", Name: "N", Profile: "p", Revision: 1, From: contractDay(2026, 12, 1), Continuation: fixedTerm,
		TermEnd: contractDay(2027, 6, 1), Policy: *defaultContractPolicy()}
	if got := startDigest(record); got != "2774c6f3ce7c6b09255fdcbcc9a95de8090e77e359b4d5fc1a7e92f81973ccab" {
		t.Errorf("start digest %s", got)
	}
	encoded, _ := encodeContractEntry(contractEntry{Actor: "u1", Reason: "r", Proposal: &proposalRecord{Kind: proposalStart, Decision: proposalProposed, Workspace: "ws",
		Contract: "c1", Digest: "d", Start: &record}})
	if string(encoded) != `{"actor":"u1","reason":"r","proposal":{"kind":"start","decision":"proposed","workspace":"ws","contract":"c1","digest":"d","start":{"contract":"c1","workspace":"ws","name":"N","profile":"p","revision":1,"from":"2026-12-01","continuation":"fixed_term","term_end":"2027-06-01","policy":{"day_basis":"actual_days","suspended":"skip_suspended","remainder":"credit_on_approval","grace_days":60,"billing_cycle":"monthly"}}}}` {
		t.Errorf("start proposal %s", encoded)
	}
}

func TestADamagedStartRecordStopsTheStart(t *testing.T) {
	approval := func(p contractEntry) contractEntry {
		start := *p.Proposal.Start
		policy := start.Policy
		op := contracts.Op{Workspace: start.Workspace, Contract: start.Contract, Record: contracts.Record{Sequence: 1, At: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC),
			Write: "cw-x", Kind: contracts.WriteBatch, Events: []contracts.Event{start.event("ev-x")}, Policy: &policy, State: contracts.NoSettlement}}
		return contractEntry{Actor: SampleAdmin2, Reason: "r", Op: &op, Contract: &contractRecord{Name: start.Name, Profile: start.Profile},
			Proposal: &proposalRecord{Kind: proposalStart, Decision: proposalApproved, Workspace: start.Workspace, Contract: start.Contract, Digest: p.Proposal.Digest}}
	}
	cases := map[string]struct {
		damage func(p contractEntry) contractEntry
		reason string
	}{
		"an approval by the proposer": {func(p contractEntry) contractEntry { a := approval(p); a.Actor = p.Actor; return a }, "an approval by the proposer"},
		"another policy": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Policy.GraceDays = 1
			return a
		}, "other than the proposed start"},
		"another start day": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Events[0].From = contractDay(2026, 12, 2)
			return a
		}, "other than the proposed start"},
		"other metadata":                {func(p contractEntry) contractEntry { a := approval(p); a.Contract.Name = "x"; return a }, "metadata other than proposed"},
		"an approval without its write": {func(p contractEntry) contractEntry { a := approval(p); a.Op, a.Contract = nil, nil; return a }, "without its lifecycle write"},
		"a terms decision with a write": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Proposal.Kind = proposalTerms
			return a
		}, "a proposal decision in a lifecycle write"},
		"a start whose digest does not match": {func(p contractEntry) contractEntry {
			p.Proposal.Digest = strings.Repeat("0", 64)
			return p
		}, "a second pending proposal"},
		"a start of a held contract": {func(p contractEntry) contractEntry {
			start := *p.Proposal.Start
			start.Contract = "sample-contract-01"
			p.Proposal.Contract, p.Proposal.Start, p.Proposal.Digest = start.Contract, &start, startDigest(start)
			return p
		}, "a start proposal of a held contract"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
		root, second := f.as(AdminLogin), f.as(Admin2Login)
		f.freshTerms(root, second, freshContract)
		ok(t, name, f.proposeStart(root, freshContract, nil))
		f.must(f.s.Close())
		entries := contractJournalEntries(t, dir)
		appendContractRecord(t, dir, recordContractCommand, c.damage(contractCommandOf(t, entries[len(entries)-1])))
		s, err := startContracts(t, dir, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: %v", name, err)
		}
		if s.contractLog != nil || len(s.contracts.byKey) != 0 || len(s.contracts.proposals) != 0 {
			t.Errorf("%s: a failed start kept partial contract state", name)
		}
	}
}
