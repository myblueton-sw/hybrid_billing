package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	testWorkKind = "test_work"
	testOnceKind = "test_once"
	testWorker   = "system:test-worker"
	otherSpace   = "other-workspace"
)

type jobWorld struct {
	world
}

func newJobWorld(t *testing.T) jobWorld {
	t.Helper()
	f := setup(t, SeedSample).ready()
	kinds := jobKinds()
	kinds[testWorkKind] = jobs.KindLimits{PerType: 10, PerWorkspace: 10, Batch: 10, Workers: []string{testWorker}, Repeatable: true, Cancellable: true}
	kinds[testOnceKind] = jobs.KindLimits{PerType: 10, PerWorkspace: 10, Batch: 10, Workers: []string{testWorker}, Cancellable: true}
	var err error
	f.s.jobs, err = jobs.NewRegistry(jobs.Limits{Jobs: 100, Tasks: 10, Attempts: 10, Changes: 1000, UnknownDisplay: jobs.UnknownAlways, Kinds: kinds}, f.s.clock)
	if err != nil {
		t.Fatal(err)
	}
	f.s.jobKindTable[testWorkKind] = jobKind{limits: kinds[testWorkKind], action: gate.RevokeAccessInBulk, startedBy: "test.start"}
	f.s.jobKindTable[testOnceKind] = jobKind{limits: kinds[testOnceKind], action: gate.RevokeAccessInBulk, startedBy: "test.start"}
	return jobWorld{f}
}

func (f jobWorld) create(workspace, id, kind string, repeatable bool, tasks ...string) {
	f.t.Helper()
	specs := []jobs.TaskSpec{}
	for _, name := range tasks {
		specs = append(specs, jobs.TaskSpec{ID: name, Input: "secret-input-" + name, Repeatable: repeatable})
	}
	if _, err := f.s.jobs.Create(workspace, id, kind, f.s.cfg.Access.jobPolicy(), specs); err != nil {
		f.t.Fatal(err)
	}
}

func (f jobWorld) unknown(kind string) jobs.Lease {
	f.t.Helper()
	leases, err := f.s.jobs.Lease(testWorker, []string{kind}, 1)
	if err != nil || len(leases) != 1 {
		f.t.Fatalf("lease %v %v", leases, err)
	}
	if _, err := f.s.jobs.Unknown(leases[0].Ref(), "timeout_after_send"); err != nil {
		f.t.Fatal(err)
	}
	return leases[0]
}

func (f jobWorld) readJob(a actor, id string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/jobs/"+id, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (f jobWorld) state(workspace, id string) jobs.JobView {
	f.t.Helper()
	v, err := f.s.jobs.Job(workspace, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f jobWorld) serviceAnswer() gate.Answer {
	f.t.Helper()
	root := f.as(AdminLogin)
	svc := f.newService(root, "jobs-robot")
	id, ref, _ := f.issued(root, svc, "30")
	raw := secretBytes(f.t, f.collect(root, ref).body["secret"].(string))
	answer, err := f.s.identity.Boundary().AccessByCredential(id, verifierOf(raw))
	if err != nil || answer.Kind() != identity.Service {
		f.t.Fatalf("service answer %+v %v", answer, err)
	}
	return gate.Answer(answer)
}

func (f jobWorld) direct(answer gate.Answer, command, target string, fields ...commands.Value) commands.Result {
	f.t.Helper()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	f.s.answer = answer
	defer func() { f.s.answer = gate.Answer{} }()
	n := keys.Add(1)
	return f.s.commands.Execute(commands.Call{Answer: answer, Client: ConsoleClient, Request: "req-direct", Command: command, Target: target,
		Key: fmt.Sprintf("direct-%d", n), Expected: f.s.Revision(), Rationale: "direct", Fields: fields})
}

func (f jobWorld) handlerRefusesClients(t *testing.T, h commands.Handler, target string, fields map[string]string) {
	t.Helper()
	for _, client := range []string{"service-client-1", ""} {
		f.s.domain.Lock()
		_, err := h.Apply(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin2, Client: client, Target: target, Rationale: "api", Fields: fields})
		f.s.domain.Unlock()
		if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.PermissionDenied {
			t.Errorf("client %q: %v", client, err)
		}
	}
}

func TestJobCancelRefusals(t *testing.T) {
	f := newJobWorld(t)
	root, third, member := f.as(AdminLogin), f.as(Admin3Login), f.withMember()
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1", "t2")
	f.create(SampleWorkspace, "bulk-cleanup-a", cleanupKind, true, "chunk-1")
	f.create(otherSpace, "job-x", testWorkKind, true, "t1")
	f.code(t, "no cancel_job", f.run(third, "jobs.cancel", jobTarget+"job-a", nil), 403, string(commands.PermissionDenied))
	f.code(t, "a member", f.runWith(member, f.s.Revision(), "jobs.cancel", jobTarget+"job-a", map[string]string{}), 403, string(commands.PermissionDenied))
	f.must(f.s.grantJobs(SampleAdmin3, f.s.clock()))
	f.code(t, "no kind action", f.run(third, "jobs.cancel", jobTarget+"job-a", nil), 403, string(commands.PermissionDenied))
	f.code(t, "another workspace", f.run(root, "jobs.cancel", jobTarget+"job-x", nil), 403, string(commands.PermissionDenied))
	f.code(t, "a missing job", f.run(root, "jobs.cancel", jobTarget+"job-none", nil), 403, string(commands.PermissionDenied))
	f.code(t, "bulk cleanup", f.run(root, "jobs.cancel", jobTarget+"bulk-cleanup-a", nil), 422, string(commands.NotCancellable))
	if got := f.direct(f.serviceAnswer(), "jobs.cancel", jobTarget+"job-a"); got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Errorf("a service subject %+v", got.Err)
	}
	f.handlerRefusesClients(t, jobHandler{s: f.s, kind: jobCancelKind}, jobTarget+"job-a", nil)
	for _, id := range []string{"job-a", "bulk-cleanup-a"} {
		if v := f.state(SampleWorkspace, id); v.Cancel != "" {
			t.Errorf("%s was cancelled by a refusal %+v", id, v)
		}
	}
	if v := f.state(otherSpace, "job-x"); v.Cancel != "" {
		t.Errorf("the other workspace's job %+v", v)
	}
}

func TestJobCancelAppliesOnceAndRefusesTerminalJobs(t *testing.T) {
	f := newJobWorld(t)
	root := f.as(AdminLogin)
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1", "t2")
	f.unknown(testWorkKind)
	f.ok(t, "cancel", f.run(root, "jobs.cancel", jobTarget+"job-a", nil), string(jobs.Waiting), "map[job:job-a target:job:job-a]")
	if v := f.state(SampleWorkspace, "job-a"); v.Cancel != jobs.Requested || v.Reason != jobs.CancelPending {
		t.Errorf("after cancel %+v", v)
	}
	f.ok(t, "repeat", f.run(root, "jobs.cancel", jobTarget+"job-a", nil), string(jobs.Waiting), "map[job:job-a repeat:true target:job:job-a]")
	f.create(SampleWorkspace, "job-done", testWorkKind, true, "t1")
	lease, err := f.s.jobs.Lease(testWorker, []string{testWorkKind}, 1)
	if err != nil || len(lease) != 1 || lease[0].JobID != "job-done" {
		t.Fatalf("lease %v %v", lease, err)
	}
	if _, err := f.s.jobs.Complete(lease[0].Ref(), "done"); err != nil {
		t.Fatal(err)
	}
	f.code(t, "a terminal job", f.run(root, "jobs.cancel", jobTarget+"job-done", nil), 422, string(commands.InvalidStage))
}

func TestJobResolutionDualControl(t *testing.T) {
	f := newJobWorld(t)
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1", "t2")
	f.create(SampleWorkspace, "job-once", testOnceKind, false, "t1")
	f.create(otherSpace, "job-x", testWorkKind, true, "t1")
	f.unknown(testWorkKind)
	f.unknown(testOnceKind)
	propose := func(a actor, job, task, resolution string) reply {
		return f.run(a, "jobs.resolution_propose", jobTarget+job, map[string]string{"task": task, "resolution": resolution})
	}
	f.code(t, "no right", propose(third, "job-a", "t1", "failed"), 403, string(commands.PermissionDenied))
	f.code(t, "another workspace", propose(root, "job-x", "t1", "failed"), 403, string(commands.PermissionDenied))
	f.code(t, "a task that is not unknown", propose(root, "job-a", "t2", "failed"), 422, string(commands.InvalidStage))
	f.failed(t, "a missing task", propose(root, "job-a", "t9", "failed"), commands.InvalidRequest, "task")
	f.code(t, "retry without a recorded key", propose(root, "job-once", "t1", "retry"), 422, string(commands.RetryNotSafe))
	got := propose(root, "job-a", "t1", "failed")
	f.ok(t, "propose", got, resolutionProposed, "")
	if fields := got.body["fields"].(map[string]any); len(fields) != 4 || fields["job"] != "job-a" || fields["task"] != "t1" {
		t.Errorf("proposal fields %v", fields)
	}
	target := field(got, "target")
	f.code(t, "a second proposal", propose(second, "job-a", "t1", "succeeded"), 422, string(commands.InvalidStage))
	f.code(t, "self approval", f.run(root, "jobs.resolution_approve", target, nil), 403, string(commands.SelfApprovalDenied))
	f.code(t, "approver without the right", f.run(third, "jobs.resolution_approve", target, nil), 403, string(commands.PermissionDenied))
	if got := f.direct(f.serviceAnswer(), "jobs.resolution_approve", target); got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Errorf("a service subject %+v", got.Err)
	}
	f.handlerRefusesClients(t, jobHandler{s: f.s, kind: resolveApproveKind}, target, nil)
	if v := f.state(SampleWorkspace, "job-a"); v.Tasks[0].State != jobs.Unknown {
		t.Fatalf("resolved by a refusal %+v", v.Tasks[0])
	}
	f.ok(t, "approve", f.run(second, "jobs.resolution_approve", target, nil), string(jobs.TaskFailed), "")
	if v := f.state(SampleWorkspace, "job-a"); v.Tasks[0].State != jobs.TaskFailed {
		t.Errorf("after approval %+v", v.Tasks[0])
	}
	f.code(t, "approve twice", f.run(second, "jobs.resolution_approve", target, nil), 422, string(commands.InvalidStage))
	f.code(t, "a missing proposal", f.run(second, "jobs.resolution_approve", resolutionTarget+"99", nil), 403, string(commands.PermissionDenied))
	f.ok(t, "propose for a non-repeatable task", propose(root, "job-once", "t1", "succeeded"), resolutionProposed, "")
}

func TestJobResolutionGoesStaleWhenTheTaskMovesOn(t *testing.T) {
	f := newJobWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1")
	lease := f.unknown(testWorkKind)
	got := f.run(root, "jobs.resolution_propose", jobTarget+"job-a", map[string]string{"task": "t1", "resolution": "succeeded"})
	f.ok(t, "propose", got, resolutionProposed, "")
	if _, err := f.s.jobs.Resolve(SampleWorkspace, "job-a", "t1", lease.Token, jobs.ResolveRetry); err != nil {
		t.Fatal(err)
	}
	f.unknown(testWorkKind)
	f.code(t, "stale", f.run(second, "jobs.resolution_approve", field(got, "target"), nil), 409, string(commands.ApprovalStale))
	if v := f.state(SampleWorkspace, "job-a"); v.Tasks[0].State != jobs.Unknown {
		t.Errorf("a stale approval resolved %+v", v.Tasks[0])
	}
	again := f.run(second, "jobs.resolution_propose", jobTarget+"job-a", map[string]string{"task": "t1", "resolution": "succeeded"})
	f.ok(t, "a fresh proposal", again, resolutionProposed, "")
	f.ok(t, "approve the fresh one", f.run(root, "jobs.resolution_approve", field(again, "target"), nil), string(jobs.TaskSucceeded), "")
}

func TestJobCommandsUnderATrustHold(t *testing.T) {
	f := newJobWorld(t)
	root := f.as(AdminLogin)
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1")
	f.create(SampleWorkspace, "job-b", testWorkKind, true, "t1")
	f.unknown(testWorkKind)
	got := f.run(root, "jobs.resolution_propose", jobTarget+"job-a", map[string]string{"task": "t1", "resolution": "failed"})
	f.ok(t, "propose before the hold", got, resolutionProposed, "")
	f.s.enterHold("synthetic-test")
	f.code(t, "propose under a hold", f.run(root, "jobs.resolution_propose", jobTarget+"job-a", map[string]string{"task": "t1", "resolution": "failed"}), 503,
		string(commands.DependencyUnavailable))
	f.code(t, "approve under a hold", f.run(f.as(Admin2Login), "jobs.resolution_approve", field(got, "target"), nil), 503, string(commands.DependencyUnavailable))
	f.ok(t, "cancel under a hold", f.run(root, "jobs.cancel", jobTarget+"job-b", nil), string(jobs.Cancelled), "")
	f.ok(t, "revoke a type under a hold", f.run(root, "integrations.event_type_revoke", eventTypeTarget+typeJobState+":"+schemaVersion, nil), eventTypeRevoked, "")
}

func TestJobReadShapeAndScope(t *testing.T) {
	f := newJobWorld(t)
	root, third := f.as(AdminLogin), f.as(Admin3Login)
	f.create(SampleWorkspace, "job-a", testWorkKind, true, "t1", "t2")
	f.create(otherSpace, "job-x", testWorkKind, true, "t1")
	f.unknown(testWorkKind)
	got := f.readJob(root, "job-a")
	if got.status != 200 {
		t.Fatalf("read %s", got.raw)
	}
	keys := []string{}
	for name := range got.body {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	want := "age_seconds,attention,cancellable,counts,created_at,job_id,over_queue_delay_target,overdue_leases,queue_delay_target_seconds,reason,retention_full,revision,server_time,started_by,state,tasks,transitions,type,unknown_tasks"
	if strings.Join(keys, ",") != want {
		t.Errorf("keys %v", keys)
	}
	b := got.body
	if b["state"] != string(jobs.Waiting) || b["reason"] != string(jobs.OutcomeUnknown) || whole(b["unknown_tasks"]) != 1 || b["attention"] != true || b["started_by"] != "test.start" ||
		b["cancellable"] != true || whole(b["queue_delay_target_seconds"]) != f.s.cfg.Access.JobQueueDelaySeconds {
		t.Errorf("body %s", got.raw)
	}
	if counts := b["counts"].(map[string]any); len(counts) != 6 || whole(counts["unknown"]) != 1 || whole(counts["pending"]) != 1 {
		t.Errorf("counts %v", counts)
	}
	for _, row := range b["tasks"].([]any) {
		for _, secret := range []string{"token", "worker", "input", "checkpoint"} {
			if _, shown := row.(map[string]any)[secret]; shown {
				t.Errorf("task row shows %s: %v", secret, row)
			}
		}
	}
	for _, text := range []string{"secret-input", testWorker, `"token"`} {
		if strings.Contains(got.raw, text) {
			t.Errorf("the read exposes %s: %s", text, got.raw)
		}
	}
	if transitions := b["transitions"].([]any); len(transitions) != 3 || transitions[0].(map[string]any)["event"] != string(jobs.EventCreated) {
		t.Errorf("transitions %v", transitions)
	}
	f.code(t, "another workspace", f.readJob(root, "job-x"), 404, string(commands.UnsupportedCommand))
	f.code(t, "a missing job", f.readJob(root, "job-none"), 404, string(commands.UnsupportedCommand))
	f.code(t, "no kind action", f.readJob(third, "job-a"), 403, string(commands.PermissionDenied))
	f.code(t, "a member", f.readJob(f.withMember(), "job-a"), 403, string(commands.PermissionDenied))
	f.create(SampleWorkspace, "job-q", testOnceKind, false, "t1")
	f.advance(time.Duration(f.s.cfg.Access.JobQueueDelaySeconds+1) * time.Second)
	queued := f.readJob(root, "job-q").body
	if queued["state"] != string(jobs.Queued) || queued["over_queue_delay_target"] != true || queued["attention"] != true || whole(queued["age_seconds"]) != f.s.cfg.Access.JobQueueDelaySeconds+1 {
		t.Errorf("queued %v", queued)
	}
}

func TestAcceptedOutcomesLinkToJobs(t *testing.T) {
	f := newJobWorld(t)
	root := f.as(AdminLogin)
	f.withMember()
	id, digest := f.prepared(t, root, "suspend_membership", SampleMember)
	got := f.execute(root, id, digest)
	if got.status != 202 || got.body["job_id"] != id {
		t.Fatalf("execute %s", got.raw)
	}
	read := f.readJob(root, id)
	if read.status != 200 || read.body["type"] != cleanupKind || read.body["started_by"] != "bulk_revocation.execute" || read.body["cancellable"] != false {
		t.Errorf("the accepted job %s", read.raw)
	}
	for name, k := range jobKindTable() {
		if !k.scheduled && !f.s.mutating[k.startedBy] {
			t.Errorf("kind %s names %s, which is not a mutating command", name, k.startedBy)
		}
	}
	value := 0
	f.register("probe.accepted", &probe{s: f.s, value: &value, accepted: true}, true)
	f.grant(SampleAdmin)
	cookie, csrf := f.login()
	accepted := f.call("probe.accepted", mutation("k-accepted", f.s.Revision()), cookie, csrf)
	if accepted.status != 202 || accepted.body["job_id"] != "job-1" {
		t.Fatalf("accepted %s", accepted.raw)
	}
	f.code(t, "a business id", f.readJob(root, "job-1"), 404, string(commands.UnsupportedCommand))
}
