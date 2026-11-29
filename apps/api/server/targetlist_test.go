package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/targetlists"
)

func (f world) fixList(a actor, query, seenBasis, seenCount string) reply {
	f.t.Helper()
	fields := fieldsOf(query)
	fields["area"], fields["seen_basis"], fields["seen_count"] = areaUsers, seenBasis, seenCount
	return f.run(a, "target_list.fix", targetListTarget, fields)
}

func (f world) listTargets(a actor, id string) ([]string, []map[string]any) {
	f.t.Helper()
	ids, rows := []string{}, []map[string]any{}
	for after := ""; ; {
		path := "/api/v1/target-lists/" + id + "/targets?area=" + areaUsers + "&limit=2"
		if after != "" {
			path += "&after=" + after
		}
		got := f.readAs(a, path)
		if got.status != 200 || got.body["order"] != "id" {
			f.t.Fatalf("targets %s", got.raw)
		}
		for _, row := range got.body["rows"].([]any) {
			x := row.(map[string]any)
			ids, rows = append(ids, x["id"].(string)), append(rows, x)
		}
		if after, _ = got.body["next"].(string); after == "" {
			return ids, rows
		}
	}
}

func TestTargetListFixesTheMatchedUsersAndPagesThemByID(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	for _, query := range []string{"", "membership=active", "role=member", "q=u-&status=active&role=member"} {
		want, _ := f.walk(root, query)
		slices.Sort(want)
		basis := f.s.listVersion()
		got := f.fixList(root, query, basis, fmt.Sprint(len(want)))
		id := field(got, "target_list")
		if got.status != 200 || got.body["business_state"] != "open" || id == "" || field(got, "matched") != fmt.Sprint(len(want)) ||
			field(got, "basis_changed") != "false" || field(got, "count_changed") != "false" || len(field(got, "digest")) != 64 {
			t.Fatalf("%q: %s", query, got.raw)
		}
		for key, value := range fieldsOf(query) {
			if field(got, "filter."+key) != value {
				t.Errorf("%q: filter.%s %s", query, key, got.raw)
			}
		}
		if ids, _ := f.listTargets(root, id); !slices.Equal(ids, want) {
			t.Errorf("%q: listed %v, want %v", query, ids, want)
		}
		sum := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers)
		if sum.status != 200 || whole(sum.body["matched_at_fix"]) != len(want) || whole(sum.body["visible_now"]) != len(want) || whole(sum.body["excluded_visible"]) != 0 ||
			sum.body["digest"] != field(got, "digest") || sum.body["basis_changed"] != false || sum.body["state"] != "open" {
			t.Errorf("%q: summary %s", query, sum.raw)
		}
		if got := f.run(root, "target_list.discard", id, map[string]string{"area": areaUsers}); got.status != 200 || got.body["business_state"] != "discarded" {
			t.Fatalf("%q: discard %s", query, got.raw)
		}
		if gone := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers); gone.status != 404 {
			t.Errorf("%q: a discarded list reads as not found: %s", query, gone.raw)
		}
	}
}

func TestTargetListSaysWhenTheBasisOrCountMovedWithoutRefusing(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	got := f.fixList(root, "role=member", "an-older-basis", "1")
	if got.status != 200 || field(got, "basis_changed") != "true" || field(got, "count_changed") != "true" {
		t.Fatalf("%s", got.raw)
	}
	for _, seen := range []string{"-1", "01", "x"} {
		f.fieldRefused(t, "seen count "+seen, f.fixList(root, "role=member", "b", seen), "seen_count")
	}
	if got := f.fixList(root, "q=nobody-at-all", "b", "0"); code(got) != "prerequisite_failed" {
		t.Errorf("nothing matched %s", got.raw)
	}
}

func TestTargetListExclusionsCheckTheDigestAndNeverWiden(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	got := f.fixList(root, "role=member", "b", "0")
	id, digest := field(got, "target_list"), field(got, "digest")
	ids, _ := f.listTargets(root, id)
	ex := f.run(root, "target_list.exclude", id, map[string]string{"area": areaUsers, "digest": digest, "ids": ids[0] + "\n" + ids[1]})
	if ex.status != 200 || field(ex, "excluded") != "2" || field(ex, "digest") == digest || field(ex, "matched") != fmt.Sprint(len(ids)) {
		t.Fatalf("exclude %s", ex.raw)
	}
	if stale := f.run(root, "target_list.exclude", id, map[string]string{"area": areaUsers, "digest": digest, "ids": ids[2]}); code(stale) != "revision_conflict" {
		t.Errorf("a stale digest %s", stale.raw)
	}
	if wide := f.run(root, "target_list.exclude", id, map[string]string{"area": areaUsers, "digest": field(ex, "digest"), "ids": "u-not-in-the-list"}); code(wide) != "invalid_request" {
		t.Errorf("an ID outside the list %s", wide.raw)
	}
	_, rows := f.listTargets(root, id)
	if rows[0]["excluded"] != true || rows[0]["excluded_reason"] != "user" || rows[2]["excluded"] != false {
		t.Errorf("rows carry their exclusion %v", rows[:3])
	}
	sum := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers)
	if whole(sum.body["excluded_visible"]) != 2 || whole(sum.body["visible_now"]) != len(ids) {
		t.Errorf("summary %s", sum.raw)
	}
	in := f.run(root, "target_list.include", id, map[string]string{"area": areaUsers, "digest": field(ex, "digest"), "ids": ids[0] + "\n" + ids[1]})
	if in.status != 200 || field(in, "excluded") != "0" || field(in, "digest") != digest {
		t.Errorf("include restores the fixed digest %s", in.raw)
	}
}

func TestTargetListIsTheOwnersAlone(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id := field(f.fixList(root, "role=member", "b", "0"), "target_list")
	member := f.as("ann@example.invalid")
	body, _ := json.Marshal(map[string]any{"request_id": "req-member", "target_id": targetListTarget, "idempotency_key": "key-member", "expected_revision": f.s.Revision(),
		"rationale": "sample reason", "body": map[string]string{"area": areaUsers, "seen_basis": "b", "seen_count": "0", "role": "member"}})
	if got := f.call("target_list.fix", string(body), member.cookie, member.csrf); code(got) != "permission_denied" {
		t.Errorf("a caller without the bulk right cannot fix %s", got.raw)
	}
	for _, path := range []string{"/api/v1/target-lists/" + id + "?area=" + areaUsers, "/api/v1/target-lists/" + id + "/targets?area=" + areaUsers} {
		if got := f.readAs(member, path); got.status != 403 || code(got) != "permission_denied" {
			t.Errorf("%s as a member is refused at admission, before any list is looked up: %s", path, got.raw)
		}
	}
	for name, cmd := range map[string]reply{
		"unknown list": f.run(root, "target_list.discard", "tl-999", map[string]string{"area": areaUsers}),
		"malformed":    f.run(root, "target_list.discard", "tl-0", map[string]string{"area": areaUsers}),
	} {
		if code(cmd) != "invalid_stage" {
			t.Errorf("%s: %s", name, cmd.raw)
		}
	}
	if got := f.readAs(root, "/api/v1/target-lists/tl-999?area="+areaUsers); got.status != 404 {
		t.Errorf("unknown list read %s", got.raw)
	}
	for _, path := range []string{"/api/v1/target-lists/" + id, "/api/v1/target-lists/" + id + "?area=other", "/api/v1/target-lists/" + id + "?area=" + areaUsers + "&x=1",
		"/api/v1/target-lists/" + id + "/targets?area=" + areaUsers + "&limit=101", "/api/v1/target-lists/" + id + "/targets?area=" + areaUsers + "&after=a%20b"} {
		if got := f.readAs(root, path); got.status != 422 && got.status != 400 {
			t.Errorf("%s: %d %s", path, got.status, got.raw)
		}
	}
	if got := f.run(root, "target_list.fix", id, map[string]string{"area": areaUsers, "seen_basis": "b", "seen_count": "0"}); code(got) != "invalid_request" {
		t.Errorf("fix aims at the collection, not a list %s", got.raw)
	}
}

func TestTargetListLeavesOutTargetsTheCallerCanNoLongerSee(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	id := field(f.fixList(root, "", "b", "0"), "target_list")
	ids, _ := f.listTargets(root, id)
	area := f.s.targetAreas()[areaUsers]
	hidden := ids[1]
	area.visible = func(s *Server, actor identity.Verifier, list []string) (map[string]listedTarget, error) {
		got := map[string]listedTarget{}
		for _, id := range list {
			if id != hidden {
				got[id] = listedTarget{ID: id}
			}
		}
		return got, nil
	}
	seen, excluded := []string{}, 0
	if _, err := f.s.visibleTargets(area, identity.Verifier{}, SampleWorkspace, SampleAdmin, id, "", -1, func(t targetlists.Target, row listedTarget) {
		seen = append(seen, row.ID)
		if t.Reason != "" {
			excluded++
		}
	}); err != nil {
		t.Fatal(err)
	}
	page, more := []string{}, ""
	if more, _ = f.s.visibleTargets(area, identity.Verifier{}, SampleWorkspace, SampleAdmin, id, ids[0], 1, func(_ targetlists.Target, row listedTarget) { page = append(page, row.ID) }); len(page) != 1 || page[0] != ids[2] || more != ids[2] {
		t.Errorf("a page skips the hidden target and resumes after the last listed: %v %q", page, more)
	}
	if len(seen) != len(ids)-1 || slices.Contains(seen, hidden) {
		t.Errorf("a target the caller cannot see is left out: %v", seen)
	}
}

func TestTargetListOfOneAdministratorIsNotFoundForAnother(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	got := f.fixList(root, "role=member", "b", "0")
	id, digest := field(got, "target_list"), field(got, "digest")
	f.must(f.s.grantBulk(SampleAdmin3, f.s.clock()))
	other := f.as(Admin3Login)
	if probe := f.fixList(other, "role=member", "b", "0"); probe.status != 200 {
		t.Fatalf("the second administrator holds the bulk right: %s", probe.raw)
	}
	for _, path := range []string{"/api/v1/target-lists/" + id + "?area=" + areaUsers, "/api/v1/target-lists/" + id + "/targets?area=" + areaUsers} {
		if got := f.readAs(other, path); got.status != 404 {
			t.Errorf("%s as another administrator: %s", path, got.raw)
		}
	}
	unknown := f.readAs(other, "/api/v1/target-lists/tl-999?area="+areaUsers)
	theirs := f.readAs(other, "/api/v1/target-lists/"+id+"?area="+areaUsers)
	if unknown.status != theirs.status || code(unknown) != code(theirs) {
		t.Errorf("someone else's list and an unknown list answer alike: %s / %s", unknown.raw, theirs.raw)
	}
	body, _ := json.Marshal(map[string]any{"request_id": "req-other", "target_id": id, "idempotency_key": "key-other", "expected_revision": f.s.Revision(),
		"rationale": "sample reason", "body": map[string]string{"area": areaUsers, "digest": digest, "ids": "u-ann"}})
	if got := f.call("target_list.exclude", string(body), other.cookie, other.csrf); code(got) != "invalid_stage" {
		t.Errorf("another administrator cannot change the list: %s", got.raw)
	}
	if sum := f.readAs(root, "/api/v1/target-lists/"+id+"?area="+areaUsers); sum.body["digest"] != digest {
		t.Errorf("the owner's list is unchanged: %s", sum.raw)
	}
}

func TestTargetListRefusesTooManyAndTooManyOpenLists(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	want, _ := f.walk(root, "")
	f.s.cfg.Access.BulkMaxMatching = len(want) - 1
	if got := f.fixList(root, "", "b", "0"); code(got) != "prerequisite_failed" {
		t.Errorf("more matches than the area bound %s", got.raw)
	}
	f.s.cfg.Access.BulkMaxMatching = 5000
	for i := 0; i < 3; i++ {
		if got := f.fixList(root, "role=member", "b", "0"); got.status != 200 {
			t.Fatalf("open list %d: %s", i, got.raw)
		}
	}
	if got := f.fixList(root, "role=member", "b", "0"); code(got) != "prerequisite_failed" {
		t.Errorf("a fourth open list %s", got.raw)
	}
	if f.s.targets.Reserved() == 0 {
		t.Errorf("open lists reserve their targets")
	}
}

func TestTargetListNeedsTheInstallationRightAsWellAsTheBulkRight(t *testing.T) {
	f, _, _ := swept(filteredWorld(t))
	f.must(f.s.grantBulk(SampleAdmin3, f.s.clock()))
	other := f.as(Admin3Login)
	id := field(f.fixList(other, "role=member", "b", "0"), "target_list")
	if id == "" {
		t.Fatal("the holder of both rights fixes a list")
	}
	f.withoutThirdAdmin()
	body, _ := json.Marshal(map[string]any{"request_id": "req-lost", "target_id": targetListTarget, "idempotency_key": "key-lost", "expected_revision": f.s.Revision(),
		"rationale": "sample reason", "body": map[string]string{"area": areaUsers, "seen_basis": "b", "seen_count": "0", "role": "member"}})
	if got := f.call("target_list.fix", string(body), other.cookie, other.csrf); code(got) != "permission_denied" {
		t.Errorf("a bulk holder without administer_installation cannot fix %s", got.raw)
	}
	for _, path := range []string{"/api/v1/target-lists/" + id + "?area=" + areaUsers, "/api/v1/target-lists/" + id + "/targets?area=" + areaUsers} {
		if got := f.readAs(other, path); got.status != 403 || code(got) != "permission_denied" {
			t.Errorf("%s after the right was lost: %s", path, got.raw)
		}
	}
}

func TestOwnOpenTargetListsAreListedForTheOwnerOnly(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	first := field(f.fixList(root, "role=member", "b", "0"), "target_list")
	second := field(f.fixList(root, "", "b", "0"), "target_list")
	own := f.readAs(root, "/api/v1/target-lists?area="+areaUsers)
	lists, _ := own.body["lists"].([]any)
	if own.status != 200 || len(lists) != 2 || lists[0].(map[string]any)["target_list"] != first || lists[1].(map[string]any)["target_list"] != second {
		t.Fatalf("the owner's open lists, oldest first: %s", own.raw)
	}
	if whole(lists[0].(map[string]any)["visible_now"]) == 0 {
		t.Errorf("each list carries its current visible count: %v", lists[0])
	}
	f.must(f.s.grantBulk(SampleAdmin3, f.s.clock()))
	other := f.readAs(f.as(Admin3Login), "/api/v1/target-lists?area="+areaUsers)
	if other.status != 200 || len(other.body["lists"].([]any)) != 0 {
		t.Errorf("another holder sees none of the owner's lists: %s", other.raw)
	}
	other3 := f.as(Admin3Login)
	f.fixList(other3, "role=member", "b", "0")
	f.withoutThirdAdmin()
	if lost := f.readAs(other3, "/api/v1/target-lists?area="+areaUsers); lost.status != 403 {
		t.Errorf("a holder who lost the installation right cannot list their lists: %s", lost.raw)
	}
	f.run(root, "target_list.discard", first, map[string]string{"area": areaUsers})
	if got := f.readAs(root, "/api/v1/target-lists?area="+areaUsers); len(got.body["lists"].([]any)) != 1 {
		t.Errorf("a discarded list is no longer listed: %s", got.raw)
	}
	for _, path := range []string{"/api/v1/target-lists", "/api/v1/target-lists?area=other", "/api/v1/target-lists?area=" + areaUsers + "&x=1",
		"/api/v1/target-lists?area=" + areaUsers + "&area=" + areaUsers} {
		if got := f.readAs(root, path); got.status != 422 && got.status != 400 {
			t.Errorf("%s: %d %s", path, got.status, got.raw)
		}
	}
}
