package server

import (
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func (f world) hideFromCaller(ids ...string) {
	area := targetAreaTable()[areaUsers]
	hidden := map[string]bool{}
	for _, id := range ids {
		hidden[id] = true
	}
	area.visible = func(s *Server, actor identity.Verifier, list []string) (map[string]listedTarget, error) {
		got, err := usersAreaVisible(s, actor, list)
		for id := range hidden {
			delete(got, id)
		}
		return got, err
	}
	f.s.areas[areaUsers] = area
}

func TestBulkRevocationRechecksEachTargetAtPrepareAndExecute(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	f.hideFromCaller("u-cat")
	staged := f.stage(root, "", "u-ann", "u-cat", "u-hal")
	got := f.prepare(root, field(staged, "draft"), "suspend_membership")
	if got.status != 200 || field(got, "targets") != "2" {
		t.Fatalf("a target the caller can no longer see is excluded at prepare: %s", got.raw)
	}
	id, digest := field(got, "bulk"), field(got, "digest")
	if reasons := f.reasons(root, id); reasons["u-cat"] != "not_available" || reasons["u-ann"] != "target" || reasons["u-hal"] != "target" {
		t.Errorf("exclusion reasons %v", reasons)
	}
	if raw := f.bulkRead(root, "/"+id+"/targets?kind=excluded&limit=50").raw; strings.Contains(raw, "cat@example.invalid") {
		t.Errorf("a person the caller can no longer see is not named in the exclusions: %s", raw)
	}
	f.hideFromCaller("u-hal")
	run := f.execute(root, id, digest)
	if run.status != 202 {
		t.Fatalf("execute %s", run.raw)
	}
	outcomes := map[string]string{}
	for _, item := range f.items(root, id, "?limit=50") {
		user, _ := item["user_id"].(string)
		outcome, _ := item["outcome"].(string)
		reason, _ := item["reason"].(string)
		outcomes[user] = outcome + "/" + reason
	}
	if outcomes["u-hal"] != "held/not_available" || strings.HasPrefix(outcomes["u-ann"], "held") || outcomes["u-cat"] != "excluded/not_available" {
		t.Errorf("a target hidden between prepare and execute is held back, the others are revoked: %v", outcomes)
	}
	if raw := f.bulkRead(root, "/"+id+"/items?limit=50").raw; strings.Contains(raw, "hal@example.invalid") || strings.Contains(raw, "cat@example.invalid") {
		t.Errorf("held and excluded people the caller can no longer see are not named in the items: %s", raw)
	}
	if raw := f.bulkRead(root, "/"+id+"/targets?limit=50").raw; strings.Contains(raw, "hal@example.invalid") || !strings.Contains(raw, "ann@example.invalid") {
		t.Errorf("after execute the targets read no longer names a person the caller can no longer see: %s", raw)
	}
	if !strings.Contains(f.bulkRead(root, "/"+id+"/items?limit=50").raw, "ann@example.invalid") {
		t.Errorf("a target the caller can still see keeps its login")
	}
}

func TestBulkRevocationRefusesAPrepareWhenEveryTargetIsHidden(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	f.hideFromCaller("u-ann", "u-cat")
	staged := f.stage(root, "", "u-ann", "u-cat")
	if got := f.prepare(root, field(staged, "draft"), "suspend_membership"); code(got) != "permission_denied" {
		t.Errorf("nothing the caller may act on: %s", got.raw)
	}
}

func TestBulkRevocationRefusesAPrepareWhenTheCallerMayChangeNoRole(t *testing.T) {
	f, _, root := swept(filteredWorld(t))
	staged := f.stage(root, "", "u-ann", "u-hal")
	draft := field(staged, "draft")
	f.s.dir.holders[SampleAdmin] = f.s.clock().Add(-time.Hour)
	if got := f.prepare(root, draft, "suspend_membership"); code(got) != "permission_denied" {
		t.Errorf("a caller who may change no role is refused outright: %s", got.raw)
	}
}
