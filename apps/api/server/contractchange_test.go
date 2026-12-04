package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func amendFields(contract string, base, change map[string]string) map[string]string {
	fields := map[string]string{"contract": contract}
	for _, m := range []map[string]string{base, change} {
		for name, value := range m {
			if value == "" {
				delete(fields, name)
				continue
			}
			fields[name] = value
		}
	}
	return fields
}

func (f world) proposeContractChange(a actor, contract string, change map[string]string) reply {
	f.t.Helper()
	return f.run(a, "contract.change_propose", contract, amendFields(contract, map[string]string{"from": "2026-12-01", "revision": "1"}, change))
}

func (f world) decideAmend(a actor, command, contract, digest string) reply {
	f.t.Helper()
	return f.run(a, "contract."+command, contract, map[string]string{"contract": contract, "digest": digest})
}

func (f world) startFresh(root, second actor, change map[string]string) {
	f.t.Helper()
	f.freshTerms(root, second, freshContract)
	digest := ok(f.t, "propose the start", f.proposeStart(root, freshContract, change))["digest"].(string)
	ok(f.t, "approve the start", f.decideStart(second, "approve", freshContract, digest))
}

func TestAChangeIsWrittenOnlyThroughAnotherEntitledAdministrator(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	proposed := ok(t, "propose", f.proposeContractChange(root, "sample-contract-01", nil))
	if proposed["state"] != proposalProposed || proposed["event_kind"] != "change" || proposed["previous_revision"] != "2" || proposed["revision"] != "1" ||
		proposed["eligibility_gained"] != "0" || proposed["eligibility_lost"] != "0" || proposed["proposer"] != SampleAdmin || proposed["term_end"] != "" {
		t.Fatalf("proposal %v", proposed)
	}
	digest := proposed["digest"].(string)
	if seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-01"); seq != 1 {
		t.Fatalf("a proposal wrote the lifecycle: %d", seq)
	}
	read := proposalsOf(f.contract(second, "sample-contract-01", ""))
	if len(read) != 1 || read[0]["kind"] != proposalChange || read[0]["viewer_may_approve"] != true {
		t.Fatalf("proposals %v", read)
	}
	if c := read[0]["change"].(map[string]any); c["from"] != "2026-12-01" || c["event_kind"] != "change" || fmt.Sprint(c["contract_sequence"]) != "1" ||
		fmt.Sprint(read[0]["terms"].(map[string]any)["previous_revision"]) != "2" {
		t.Errorf("change row %v", read[0])
	}
	if mine := proposalsOf(f.contract(root, "sample-contract-01", "")); mine[0]["viewer_may_approve"] != false {
		t.Errorf("the proposer may approve %v", mine)
	}
	f.code(t, "self approval", f.decideAmend(root, changeApprove, "sample-contract-01", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", f.decideAmend(second, changeApprove, "sample-contract-01", "x"), http.StatusConflict, string(commands.ApprovalStale))
	f.code(t, "a second change", f.proposeContractChange(second, "sample-contract-01", map[string]string{"from": "2027-01-01"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	approved := ok(t, "approve", f.decideAmend(second, changeApprove, "sample-contract-01", digest))
	if approved["state"] != proposalApproved || approved["sequence"] != "2" || approved["previous_revision"] != "2" {
		t.Fatalf("approval %v", approved)
	}
	detail := f.contract(root, "sample-contract-01", "?from=2026-11-01&until=2027-01-01")
	if s := segmentsOf(detail); s != "2026-11-01/2026-12-01/active/2 2026-12-01/2027-01-01/active/1" {
		t.Errorf("segments %s", s)
	}
	records := detail.body["records"].([]any)
	if r := records[0].(map[string]any); r["actor"] != SampleAdmin2 || r["kind"] != "batch" {
		t.Errorf("the change record %v", r)
	}
	if len(proposalsOf(detail)) != 0 {
		t.Errorf("a decided proposal is still pending")
	}
}

func segmentsOf(detail reply) string {
	out := ""
	for _, raw := range detail.body["segments"].([]any) {
		s := raw.(map[string]any)
		if out != "" {
			out += " "
		}
		out += s["from"].(string) + "/" + s["until"].(string) + "/" + s["state"].(string) + "/" + fmt.Sprint(s["revision"])
	}
	return out
}

func TestChangeProposalRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	invalid, stage, missing := http.StatusUnprocessableEntity, string(commands.InvalidStage), string(commands.PrerequisiteFailed)
	cases := []struct {
		name, contract string
		change         map[string]string
		status         int
		code, field    string
	}{
		{"from before today", "sample-contract-01", map[string]string{"from": "2026-11-15"}, invalid, string(commands.InvalidRequest), "from"},
		{"from after the horizon", "sample-contract-01", map[string]string{"from": mustAdd(contractDay(2026, 11, 16), horizonDays+1).String()}, invalid, string(commands.InvalidRequest), "from"},
		{"neither a revision nor a term end", "sample-contract-01", map[string]string{"revision": ""}, invalid, string(commands.InvalidRequest), "revision"},
		{"revision zero", "sample-contract-01", map[string]string{"revision": "0"}, invalid, string(commands.InvalidRequest), "revision"},
		{"a term end on from", "sample-contract-01", map[string]string{"term_end": "2026-12-01"}, invalid, string(commands.InvalidRequest), "term_end"},
		{"a term end after the horizon", "sample-contract-01", map[string]string{"term_end": mustAdd(contractDay(2026, 11, 16), horizonDays+1).String()}, invalid,
			string(commands.InvalidRequest), "term_end"},
		{"the revision in force", "sample-contract-01", map[string]string{"revision": "2"}, invalid, stage, ""},
		{"an ended contract", "sample-contract-03", nil, invalid, stage, ""},
		{"a settled contract", "sample-contract-04", nil, invalid, stage, ""},
		{"a change before the start", "sample-contract-05", map[string]string{"revision": "", "term_end": "2027-06-01"}, invalid, stage, ""},
		{"a missing revision", "sample-contract-01", map[string]string{"revision": "9"}, invalid, missing, ""},
	}
	for _, c := range cases {
		got := f.proposeContractChange(root, c.contract, c.change)
		f.code(t, c.name, got, c.status, c.code)
		if fields, _ := got.body["fields"].([]any); c.field != "" && (len(fields) != 1 || fields[0] != c.field) {
			t.Errorf("%s: fields %v", c.name, got.raw)
		}
	}
	f.code(t, "another contract named", f.run(root, "contract.change_propose", "sample-contract-01",
		amendFields("sample-contract-02", map[string]string{"from": "2026-12-01", "revision": "1"}, nil)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "an unknown contract", f.proposeContractChange(root, "sample-contract-99", nil), http.StatusForbidden, string(commands.PermissionDenied))
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.code(t, "a broken binding", f.proposeContractChange(root, "sample-contract-01", nil), http.StatusUnprocessableEntity, missing)
	f.setProfileState("sample-profile-north", organizations.Active)
	limits := f.s.lifecycleLimits
	f.s.lifecycleLimits.Writes = 1
	f.code(t, "the write limit", f.proposeContractChange(root, "sample-contract-01", nil), http.StatusUnprocessableEntity, missing)
	f.s.lifecycleLimits = limits
	f.s.cfg.Access.ContractProposals = 1
	f.code(t, "the proposal limit", f.proposeContractChange(root, "sample-contract-01", nil), http.StatusUnprocessableEntity, missing)
	if len(f.s.contracts.proposals[planKey(SampleWorkspace, "sample-contract-01")]) != 0 {
		t.Error("a refused proposal was stored")
	}
}

func TestATermIsExtendedOrLiftedOnlyThroughAChangeWithATermEnd(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.startFresh(root, second, map[string]string{"from": "2026-11-20", "term_end": "2026-12-01"})
	digest := ok(t, "terms revision 2", f.proposeTerms(root, freshContract, freshContract, map[string]string{"components": "cloud-usage,provider_charge,sample-le-seller,true"}))["digest"].(string)
	ok(t, "approve revision 2", f.decideTerms(second, "approve", freshContract, freshContract, digest))
	if before := f.contract(root, freshContract, ""); before.body["term_end"] != "2026-12-01" {
		t.Errorf("term end before the start %v", before.body["term_end"])
	}
	f.advance(20 * 24 * time.Hour)
	root, second = f.as(AdminLogin), f.as(Admin2Login)
	detail := f.contract(root, freshContract, "")
	for _, command := range []string{"contract.end", "contract.renew"} {
		if a := actionOf(detail, command); a["hint"] != endOrExtend {
			t.Errorf("%s hint %v", command, a)
		}
	}
	if a := actionOf(detail, "contract.suspend"); a["hint"] != nil || a["blocked"] != "lapsed" {
		t.Errorf("suspend hint %v", a)
	}
	f.code(t, "a revision without a term end while lapsed", f.proposeContractChange(root, freshContract, map[string]string{"from": "2026-12-07", "revision": "2"}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	lifted := ok(t, "extend", f.proposeContractChange(root, freshContract, map[string]string{"from": "2026-12-07", "revision": "2", "term_end": "2027-12-01"}))
	if lifted["event_kind"] != "change" || lifted["previous_revision"] != "1" || lifted["eligibility_lost"] != "2" {
		t.Errorf("lifting change %v", lifted)
	}
	ok(t, "approve the extension", f.decideAmend(second, changeApprove, freshContract, lifted["digest"].(string)))
	if lapsed := f.contract(root, freshContract, ""); lapsed.body["term_end"] != "2026-12-01" {
		t.Errorf("term end before the extension takes effect %v", lapsed.body["term_end"])
	}
	after := f.contract(root, freshContract, "?from=2026-12-01&until=2027-01-01")
	if s := segmentsOf(after); s != "2026-12-01/2026-12-07/lapsed/1 2026-12-07/2027-01-01/active/2" {
		t.Errorf("segments %s", s)
	}
	if a := actionOf(after, "contract.end"); a["hint"] != nil {
		t.Errorf("hint after the extension %v", a)
	}
	extend := ok(t, "renew to a later end", f.proposeContractChange(root, freshContract, map[string]string{"from": "2027-06-01", "revision": "", "term_end": "2028-06-01"}))
	if extend["event_kind"] != "renew" || extend["eligibility_gained"] != "0" || extend["eligibility_lost"] != "0" {
		t.Errorf("extension %v", extend)
	}
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.code(t, "an extension with a broken binding", f.decideAmend(second, changeApprove, freshContract, extend["digest"].(string)), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	ok(t, "withdraw the extension", f.decideAmend(root, changeWithdraw, freshContract, extend["digest"].(string)))
	shorten := ok(t, "a shortening change with a broken binding", f.proposeContractChange(root, freshContract, map[string]string{"from": "2027-06-01", "revision": "",
		"term_end": "2027-09-01"}))
	ok(t, "approve the shortening", f.decideAmend(second, changeApprove, freshContract, shorten["digest"].(string)))
	f.code(t, "a revision change with a broken binding", f.proposeContractChange(root, freshContract, map[string]string{"from": "2027-07-01", "revision": "1",
		"term_end": ""}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestAChangeApprovalRechecksTheContractLive(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	digest := ok(t, "propose", f.proposeContractChange(root, "sample-contract-01", nil))["digest"].(string)
	ok(t, "suspend", f.run(second, "contract.suspend", "sample-contract-01", map[string]string{"from": "2027-02-01"}))
	f.code(t, "a moved contract", f.decideAmend(second, changeApprove, "sample-contract-01", digest), http.StatusConflict, string(commands.ApprovalStale))
	f.code(t, "withdraw by another", f.decideAmend(second, changeWithdraw, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "withdraw another digest", f.decideAmend(root, changeWithdraw, "sample-contract-01", "x"), http.StatusConflict, string(commands.RevisionConflict))
	ok(t, "withdraw", f.decideAmend(root, changeWithdraw, "sample-contract-01", digest))
	f.code(t, "approve a withdrawn change", f.decideAmend(second, changeApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	digest = ok(t, "propose for tomorrow", f.proposeContractChange(root, "sample-contract-01", map[string]string{"from": "2026-11-17"}))["digest"].(string)
	f.advance(2 * 24 * time.Hour)
	root, second = f.as(AdminLogin), f.as(Admin2Login)
	f.code(t, "a day now past", f.decideAmend(second, changeApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	ok(t, "withdraw the past change", f.decideAmend(root, changeWithdraw, "sample-contract-01", digest))
	digest = ok(t, "propose again", f.proposeContractChange(root, "sample-contract-01", nil))["digest"].(string)
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.code(t, "a binding broken since", f.decideAmend(second, changeApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.setProfileState("sample-profile-north", organizations.Active)
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	closed := ok(t, "a proposer without the right", f.decideAmend(second, changeApprove, "sample-contract-01", digest))
	if closed["state"] != proposalClosed || closed["reason"] != requesterLostRight {
		t.Fatalf("closing %v", closed)
	}
	if seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-01"); seq != 2 {
		t.Errorf("a closed proposal wrote: %d", seq)
	}
}

func TestWithdrawingAFutureStartPointsToVoid(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	detail := f.contract(root, "sample-contract-05", "")
	event := detail.body["events"].([]any)[0].(map[string]any)
	if event["kind"] != "start" || event["withdraw_blocked"] != withdrawUseVoid {
		t.Fatalf("future start %v", event)
	}
	got := f.run(root, "contract.withdraw", "sample-contract-05", map[string]string{"event": "ev-05-start"})
	f.code(t, "withdraw a future start", got, http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if a := actionOf(detail, "contract.void"); a["allowed"] != true {
		t.Errorf("void hint %v", a)
	}
	if past := f.contract(root, "sample-contract-01", "").body["events"].([]any)[0].(map[string]any); past["withdraw_blocked"] != notWithdrawable {
		t.Errorf("past start %v", past)
	}
	if seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-05"); seq != 1 {
		t.Errorf("the refused withdrawal wrote: %d", seq)
	}
}

func TestTheDetailTermEndIsTheTermInForceOnTheDay(t *testing.T) {
	day := func(m, d int) contracts.Day { return contractDay(2027, m, d) }
	events := []contracts.Event{{ID: "s", Kind: contracts.Start, From: day(1, 1), Revision: 1, TermEnd: day(6, 1)}, {ID: "c", Kind: contracts.Change, From: day(3, 1), Revision: 2},
		{ID: "r", Kind: contracts.Renew, From: day(5, 1), TermEnd: day(12, 1)}, {ID: "x", Kind: contracts.Suspend, From: day(7, 1)}}
	for on, want := range map[contracts.Day]string{contractDay(2026, 12, 1): "2027-06-01", day(1, 1): "2027-06-01", day(3, 1): "2027-06-01", day(4, 30): "2027-06-01", day(5, 1): "2027-12-01",
		day(8, 1): "2027-12-01"} {
		if got := termEndOn(events, termDay(events, on)).String(); got != want {
			t.Errorf("%s: %s, want %s", on, got, want)
		}
	}
	open := []contracts.Event{{ID: "s", Kind: contracts.Start, From: day(1, 1), Revision: 1}}
	if got := termEndOn(open, day(2, 1)); got.Valid() || termEndOn(nil, day(2, 1)).Valid() || termDay(nil, day(2, 1)) != day(2, 1) {
		t.Errorf("an open-ended or voided contract %s", got)
	}
}
