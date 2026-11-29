package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/targetlists"
)

func (f world) fixUsers(a actor, query string) (string, string, []string) {
	f.t.Helper()
	got := f.fixList(a, query, "b", "0")
	if got.status != 200 {
		f.t.Fatalf("fix %s", got.raw)
	}
	ids, _ := f.listTargets(a, field(got, "target_list"))
	return field(got, "target_list"), field(got, "digest"), ids
}

func (f world) fromList(a actor, id, digest string) reply {
	f.t.Helper()
	return f.run(a, "bulk_revocation.add_target_list", bulkTarget, map[string]string{"target_list": id, "digest": digest})
}

func TestBulkRevocationTakesAFixedTargetListAndUsesItUp(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, ids := f.fixUsers(root, "role=member")
	got := f.fromList(root, id, digest)
	if got.status != 200 || got.body["business_state"] != "draft" || field(got, "target_list") != id || field(got, "not_available") != "0" || field(got, "excluded_by_you") != "0" ||
		field(got, "filter.role") != "member" || field(got, "count") != field(got, "matched") {
		t.Fatalf("%s", got.raw)
	}
	users := f.draftUsers(SampleAdmin, field(got, "draft"))
	slices.Sort(users)
	if !slices.Equal(users, ids) {
		t.Errorf("the draft holds the list's targets: %v, list %v", users, ids)
	}
	if again := f.fromList(root, id, digest); code(again) != "invalid_stage" {
		t.Errorf("a used list cannot be taken twice: %s", again.raw)
	}
	if read := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers); read.status != 404 {
		t.Errorf("a used list reads as not found: %s", read.raw)
	}
	f.discard(root, field(got, "draft"))
}

func TestBulkRevocationLeavesOutWhatTheOwnerExcluded(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, ids := f.fixUsers(root, "role=member")
	ex := f.run(root, "target_list.exclude", id, map[string]string{"area": areaUsers, "digest": digest, "ids": ids[0]})
	if stale := f.fromList(root, id, digest); code(stale) != "revision_conflict" {
		t.Errorf("a stale digest %s", stale.raw)
	}
	got := f.fromList(root, id, field(ex, "digest"))
	if got.status != 200 || field(got, "excluded_by_you") != "1" {
		t.Fatalf("%s", got.raw)
	}
	users := f.draftUsers(SampleAdmin, field(got, "draft"))
	if slices.Contains(users, ids[0]) || len(users) != len(ids)-1 {
		t.Errorf("the excluded target stays out: %v", users)
	}
}

func TestBulkRevocationRefusesAListItCannotUse(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, _ := f.fixUsers(root, "role=member")
	f.must(f.s.grantBulk(SampleAdmin3, f.s.clock()))
	other := f.as(Admin3Login)
	if got := f.fromList(other, id, digest); code(got) != "invalid_stage" {
		t.Errorf("another holder cannot take the owner's list: %s", got.raw)
	}
	for _, list := range []string{"tl-999", "tl-0"} {
		if got := f.fromList(root, list, digest); code(got) != "invalid_stage" {
			t.Errorf("%s: %s", list, got.raw)
		}
	}
	ownID, ownDigest, _ := f.fixUsers(other, "role=member")
	f.withoutThirdAdmin()
	body, _ := json.Marshal(map[string]any{"request_id": "req-lost", "target_id": bulkTarget, "idempotency_key": "key-lost", "expected_revision": f.s.Revision(),
		"rationale": "sample reason", "body": map[string]string{"target_list": ownID, "digest": ownDigest}})
	if got := f.call("bulk_revocation.add_target_list", string(body), other.cookie, other.csrf); code(got) != "permission_denied" {
		t.Errorf("a holder whose installation right was taken away between fix and use: %s", got.raw)
	}
	if got := f.fromList(root, id, digest); got.status != 200 {
		t.Errorf("the owner's list is still usable: %s", got.raw)
	}
}

func TestBulkRevocationHoldsBackTargetsTheCallerMayNoLongerChange(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, _ := f.fixUsers(root, "role=member")
	delete(f.s.dir.holders, SampleAdmin)
	if got := f.fromList(root, id, digest); code(got) != "prerequisite_failed" {
		t.Fatalf("every target is held back, so no draft is made: %s", got.raw)
	}
	if sum := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers); sum.status != 200 || sum.body["state"] != "open" {
		t.Errorf("a refused use leaves the list open: %s", sum.raw)
	}
}

func TestBulkRevocationLeavesTheListOpenWhenTheDraftIsRefused(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, _ := f.fixUsers(root, "role=member")
	open := f.match(root, "role=member")
	if open.status != 200 {
		t.Fatal(open.raw)
	}
	if got := f.fromList(root, id, digest); code(got) != "prerequisite_failed" {
		t.Errorf("an open revocation draft refuses another: %s", got.raw)
	}
	f.discard(root, field(open, "draft"))
	if got := f.fromList(root, id, digest); got.status != 200 {
		t.Errorf("the list is still usable once the open draft is gone: %s", got.raw)
	}
}

func TestBulkRevocationCountsTargetsTheCallerCanNoLongerSeeWithoutNamingThem(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id, digest, ids := f.fixUsers(root, "role=member")
	hidden := ids[1]
	area := f.s.areas[areaUsers]
	area.visible = func(s *Server, actor identity.Verifier, list []string) (map[string]listedTarget, error) {
		got, err := usersAreaVisible(s, actor, list)
		delete(got, hidden)
		return got, err
	}
	f.s.areas[areaUsers] = area
	got := f.fromList(root, id, digest)
	if got.status != 200 || field(got, "not_available") != "1" || field(got, "count") != fmt.Sprint(len(ids)-1) || strings.Contains(got.raw, hidden) {
		t.Fatalf("%s", got.raw)
	}
	if users := f.draftUsers(SampleAdmin, field(got, "draft")); slices.Contains(users, hidden) {
		t.Errorf("a target the caller cannot see now is not staged: %v", users)
	}
}

func TestBulkRevocationDiscardsTheDraftWhenTheListCannotBeUsed(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	want, _ := f.walk(root, "role=member")
	at, calls := f.s.clock(), 0
	reg, err := targetlists.New(targetlists.Limits{MaxTargets: 100, MaxChange: 10, OpenPer: 3, Capacity: 1000, Lifetime: time.Minute}, func() time.Time {
		calls++
		if calls >= 3 {
			return at.Add(time.Hour)
		}
		return at
	})
	if err != nil {
		t.Fatal(err)
	}
	f.s.targets = reg
	v, err := reg.Fix(targetlists.Fix{Area: areaUsers, Workspace: SampleWorkspace, Owner: SampleAdmin, Basis: "b", Revision: f.s.Revision(), Targets: want, FixedAt: at, Bound: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.fromList(root, v.ID, v.Digest); code(got) != "invalid_stage" {
		t.Fatalf("a list that expires between reading and using it refuses the command: %s", got.raw)
	}
	page := f.bulkRead(root, "?limit=5")
	if page.status != 200 || page.body["open_draft"] != nil && page.body["open_draft"] != "" && page.body["open_draft"] != false {
		t.Errorf("no open draft is left behind: %s", page.raw)
	}
	if again := f.match(root, "role=member"); again.status != 200 {
		t.Errorf("a new draft can be made, so the failed one was discarded: %s", again.raw)
	}
}
