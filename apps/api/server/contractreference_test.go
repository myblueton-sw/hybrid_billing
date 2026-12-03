package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func (f world) held(id string) string {
	f.t.Helper()
	if _, err := f.s.preserve.keep(SampleWorkspace, preservedItem{ID: id, Kind: evidence.Result, Version: "v1", Body: []byte("contract-evidence-" + id)}); err != nil {
		f.t.Fatal(err)
	}
	return "artifact:" + id
}

func (f world) unheld(id string) string {
	f.t.Helper()
	spec := evidence.ArtifactSpec{WorkspaceID: SampleWorkspace, ID: id, Kind: evidence.Result, Version: "v1", Digest: "0123456789abcdef", Size: 1,
		Custody: evidence.Custody{Kind: evidence.Remote, Location: "loc-" + id}}
	if _, err := f.s.preserve.registry.Register(spec); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.s.preserve.registry.DeleteArtifact(SampleWorkspace, id, evidence.WrongRegistration); err != nil {
		f.t.Fatal(err)
	}
	return "artifact:" + id
}

func contractRefusal(got reply) string {
	return fmt.Sprintf("%d %v %v %v %v", got.status, got.body["code"], got.body["fields"], got.body["next_action"], got.body["retry"])
}

func evidenceRows(detail reply) []map[string]any {
	rows := []map[string]any{}
	for _, row := range detail.body["evidence"].([]any) {
		rows = append(rows, row.(map[string]any))
	}
	return rows
}

func TestAContractEvidenceReferenceMustBeHeldInTheSessionWorkspace(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	p := f.s.preserve
	until := f.s.clock().AddDate(1, 0, 0)
	keepBundle(t, p, SampleWorkspace, "contract-b1", "ft-contract", until)
	keepBundle(t, p, otherSpace, "foreign-b1", "ft-foreign", until)
	if _, err := p.keep(otherSpace, preservedItem{ID: "foreign-a1", Kind: evidence.Result, Version: "v1", Body: []byte("foreign")}); err != nil {
		t.Fatal(err)
	}
	gone := f.unheld("gone-a1")
	id := "sample-contract-03"
	secured := func(reference string) reply {
		return f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": reference, "covered_until": "2026-10-01"})
	}
	missingArtifact, missingBundle := secured("artifact:none-a1"), secured("bundle:none-b1")
	f.code(t, "a missing artifact", missingArtifact, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "a missing bundle", missingBundle, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if got := secured("artifact:foreign-a1"); contractRefusal(got) != contractRefusal(missingArtifact) {
		t.Errorf("another workspace's artifact differs from a missing one: %s vs %s", got.raw, missingArtifact.raw)
	}
	if got := secured("bundle:foreign-b1"); contractRefusal(got) != contractRefusal(missingBundle) {
		t.Errorf("another workspace's bundle differs from a missing one: %s vs %s", got.raw, missingBundle.raw)
	}
	f.code(t, "a deleted artifact", secured(gone), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "an artifact named as a bundle", secured("bundle:foreign-a1"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	unknownGap := f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": "artifact:none-a1", "covered_until": "2026-10-01", "resolves": "cw-none"})
	if unknownGap.status != http.StatusUnprocessableEntity || fmt.Sprint(unknownGap.body["fields"]) != "[resolves]" {
		t.Errorf("an unknown gap is reported before the reference: %s", unknownGap.raw)
	}
	notPending := f.run(root, "contract.evidence", "sample-contract-01", map[string]string{"kind": "secured", "reference": "artifact:none-a1", "covered_until": "2026-10-01"})
	f.code(t, "the stage is reported before the reference", notPending, http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, id); seq != 2 {
		t.Fatalf("a refused reference was written: %d", seq)
	}
	f.s.fault = func(step string) bool { return step == "contract-reference" }
	f.code(t, "the evidence registry unavailable", secured("bundle:contract-b1"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.fault = nil
	saved := f.s.preserve
	f.s.preserve = nil
	f.code(t, "no evidence registry", secured("bundle:contract-b1"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.preserve = saved
	ok(t, "an own bundle", secured("bundle:contract-b1"))
	ok(t, "an own artifact", secured(f.held("own-a1")))
	rows := evidenceRows(f.contract(root, id, ""))
	if len(rows) != 3 || rows[1]["reference_standing"] != referenceHeld || rows[1]["coverage"] != coverageNotChecked || rows[2]["reference_standing"] != referenceHeld ||
		rows[1]["owner_standing"] != "" || rows[1]["follow_up_standing"] != "" {
		t.Errorf("rows %+v", rows)
	}
	seed := evidenceRows(f.contract(root, "sample-contract-04", ""))
	if len(seed) != 1 || seed[0]["reference"] != "sample-final-04" || seed[0]["reference_standing"] != referenceNotFound || seed[0]["coverage"] != coverageNotChecked {
		t.Errorf("the seeded bare reference %+v", seed)
	}
	f.s.preserve = nil
	if rows := evidenceRows(f.contract(root, id, "")); rows[1]["reference_standing"] != referenceUnavailable {
		t.Errorf("no registry %+v", rows[1])
	}
	f.s.preserve = saved
}

func TestReferenceStandingOfEveryShape(t *testing.T) {
	f := setup(t, SeedSample).ready()
	keepBundle(t, f.s.preserve, SampleWorkspace, "shape-b1", "ft-shape", f.s.clock().AddDate(1, 0, 0))
	held := f.held("shape-a1")
	gone := f.unheld("shape-gone")
	cases := map[string]string{
		held: referenceHeld, "bundle:shape-b1": referenceHeld, gone: referenceNotHeld, "artifact:shape-b1": referenceNotFound, "bundle:shape-a1": referenceNotFound,
		"shape-a1": referenceNotFound, "artifact:": referenceNotFound, "Artifact:shape-a1": referenceNotFound, "": referenceNotFound,
		"bundle:has space": referenceNotFound,
	}
	for reference, want := range cases {
		if got := f.s.referenceStanding(SampleWorkspace, reference); got != want {
			t.Errorf("%q: %s want %s", reference, got, want)
		}
		if got := f.s.referenceStanding(otherSpace, reference); got == referenceHeld || got == referenceNotHeld {
			t.Errorf("%q in another workspace: %s", reference, got)
		}
	}
}

func TestSettlementRechecksTheLatestSecuredReference(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-03"
	ok(t, "held", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03"), "covered_until": "2026-10-01", "resolves": "cw-03-gap"}))
	ok(t, "later, not held", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03b"), "covered_until": "2026-10-01"}))
	f.advance(14 * 24 * time.Hour)
	root = f.as(AdminLogin)
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["allowed"] != true {
		t.Fatalf("settle hint %+v", a)
	}
	if _, err := f.s.preserve.registry.DeleteArtifact(SampleWorkspace, "final-03b", evidence.WrongRegistration); err != nil {
		t.Fatal(err)
	}
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != "reference_not_held" {
		t.Errorf("settle hint after the purge %+v", a)
	}
	f.code(t, "a deleted latest reference", f.run(root, "contract.settle", id, map[string]string{"as_of": "2026-11-30"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	saved := f.s.preserve
	f.s.preserve = nil
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != "reference_unavailable" {
		t.Errorf("settle hint without a registry %+v", a)
	}
	f.code(t, "no evidence registry", f.run(root, "contract.settle", id, map[string]string{"as_of": "2026-11-30"}), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.preserve = saved
	ok(t, "a new held reference", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03c"), "covered_until": "2026-10-01"}))
	ok(t, "settle", f.run(root, "contract.settle", id, map[string]string{"as_of": "2026-11-30"}))
}

func TestAGapOwnerIsRecheckedAtRead(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-03"
	ok(t, "gap", f.run(f.as(Admin2Login), "contract.evidence", id, map[string]string{"kind": "missing", "reason": "provider_refused", "follow_up": "ticket-7"}))
	rows := evidenceRows(f.contract(root, id, ""))
	if len(rows) != 2 || rows[0]["owner_standing"] != ownerMember || rows[1]["owner_standing"] != ownerMember || rows[1]["follow_up_standing"] != followUpUnverified ||
		rows[1]["reference_standing"] != "" || rows[1]["coverage"] != "" {
		t.Fatalf("rows %+v", rows)
	}
	u, _, err := f.s.identity.Installation().User(SampleAdmin2)
	f.must(err)
	f.must(f.s.identity.Installation().SuspendUser(seedOperator, SampleAdmin2, u.Epoch))
	detail := f.contract(root, id, "")
	rows = evidenceRows(detail)
	if rows[0]["owner_standing"] != ownerMember || rows[1]["owner_standing"] != ownerLost || rows[1]["owner"] != SampleAdmin2 || rows[1]["resolved"] != false {
		t.Errorf("a lost owner %+v", rows)
	}
	if row := contractRowOf(t, f.contractsRead(root, ""), id); fmt.Sprint(row["open_gaps"]) != "2" {
		t.Errorf("a lost owner hid the gap %+v", row)
	}
	f.s.fault = func(step string) bool { return step == "contract-owner" }
	if rows := evidenceRows(f.contract(root, id, "")); rows[0]["owner_standing"] != ownerUnknown {
		t.Errorf("identity unavailable %+v", rows[0])
	}
	f.s.fault = nil
}
