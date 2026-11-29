package server

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/bulkrevoke"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

func TestEventTypeRevokeIsAnAuditedStop(t *testing.T) {
	f := newJobWorld(t)
	root, third, member := f.as(AdminLogin), f.as(Admin3Login), f.withMember()
	target := eventTypeTarget + typeJobState + ":" + schemaVersion
	f.code(t, "a member", f.runWith(member, f.s.Revision(), "integrations.event_type_revoke", target, map[string]string{}), 403, string(commands.PermissionDenied))
	f.code(t, "an unknown type", f.run(root, "integrations.event_type_revoke", eventTypeTarget+"none:1", nil), 403, string(commands.PermissionDenied))
	f.code(t, "a malformed target", f.run(root, "integrations.event_type_revoke", eventTypeTarget+typeJobState, nil), 403, string(commands.PermissionDenied))
	if got := f.direct(f.serviceAnswer(), "integrations.event_type_revoke", target); got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Errorf("a service subject %+v", got.Err)
	}
	f.handlerRefusesClients(t, eventTypeHandler{s: f.s}, target, nil)
	if !f.s.events.Active(f.s.bootWorkspace, typeJobState, schemaVersion) {
		t.Fatal("revoked by a refusal")
	}
	start := f.s.commands.JournalStart()
	f.ok(t, "revoke", f.run(third, "integrations.event_type_revoke", target, nil), eventTypeRevoked,
		"map[target:"+target+" type:"+typeJobState+" version:"+schemaVersion+"]")
	if f.s.events.Active(f.s.bootWorkspace, typeJobState, schemaVersion) || f.s.integ.approvedType(typeJobState) {
		t.Error("the type is still active")
	}
	if row := rowWith(t, f.integrations(root), "events", "types", "name", typeJobState); row["state"] != eventTypeRevoked {
		t.Errorf("the type row %v", row)
	}
	recorded := false
	for _, entry := range f.s.commands.Journal(start, 1000) {
		recorded = recorded || entry.Command == "integrations.event_type_revoke" && entry.User == SampleAdmin3 && entry.Outcome == string(commands.Completed)
	}
	if !recorded {
		t.Error("the revocation is not in the command journal")
	}
	f.code(t, "revoke twice", f.run(root, "integrations.event_type_revoke", target, nil), 422, string(commands.InvalidStage))
	f.create(SampleWorkspace, "job-after", testWorkKind, true, "t1")
	f.s.relayRound()
	if st := f.s.outboxStatus(f.s.bootWorkspace); st.Skipped == 0 || f.s.jobLane().Skipped != st.Skipped {
		t.Errorf("job changes after the revocation are not skipped per workspace %+v %+v", st, f.s.jobLane())
	}
}

func TestJobEventIDFitsTheEventIDLimit(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.activate("wa", typeJobState, "job_id", "state", "reason")
	longest := strings.Repeat("j", maxJobIDBytes)
	e := jobStateEvent(jobs.Change{Workspace: "wa", Job: longest, State: jobs.Queued, Revision: math.MaxUint64})
	if len(e.ID) != 128 || e.Source != "hybrid-billing/jobs" {
		t.Fatalf("event %d %s", len(e.ID), e.Source)
	}
	if _, err := f.s.events.Publish("wa", e, outboxReaderActor); err != nil {
		t.Errorf("the longest job event %v", err)
	}
	over := jobStateEvent(jobs.Change{Workspace: "wa", Job: longest + "j", State: jobs.Queued, Revision: math.MaxUint64})
	if _, err := f.s.events.Publish("wa", over, outboxReaderActor); err == nil {
		t.Error("an event id over the limit was accepted")
	}
	if id := bulkrevoke.DraftID(math.MaxUint64); len(id) > maxJobIDBytes {
		t.Errorf("a bulk job id %s exceeds %d bytes", id, maxJobIDBytes)
	}
	if got := len(strconv.FormatUint(math.MaxUint64, 10)) + 1; maxJobIDBytes+got != 128 {
		t.Errorf("bound %d", maxJobIDBytes+got)
	}
	if !strings.HasPrefix(e.ID, longest+":") || e.Subject != longest {
		t.Errorf("id %s subject %s", e.ID, e.Subject)
	}
}
