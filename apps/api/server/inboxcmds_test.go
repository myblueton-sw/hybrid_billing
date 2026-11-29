package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
)

const (
	sourceBind    = integrationCommand + sourceBindKind
	sourceApprove = integrationCommand + sourceApproveKind
	sourceUnbind  = integrationCommand + sourceUnbindKind
)

func bindFields(source, connection string) map[string]string {
	return map[string]string{"source": source, "connection": connection}
}

func (f inboxWorld) binding(source string) events.Binding {
	f.t.Helper()
	b, err := f.s.events.SourceOf(SampleWorkspace, source)
	f.must(err)
	return b
}

func TestSourceBindingIsDualControlled(t *testing.T) {
	f := newInboxWorld(t)
	j := jobWorld{f.world}
	root, second, third, member := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login), f.withMember()
	target := eventSourceTarget + hookSource
	service := j.serviceAnswer()
	f.code(t, "a member", f.runWith(member, f.s.Revision(), sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), 403, string(commands.PermissionDenied))
	f.code(t, "without administer_channels", f.run(third, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), 403, string(commands.PermissionDenied))
	f.failed(t, "an unknown connection", f.run(root, sourceBind, eventSourcesTarget, bindFields(hookSource, "erp-none")), commands.InvalidRequest, "connection")
	f.failed(t, "another workspace's connection", f.run(root, sourceBind, eventSourcesTarget, bindFields(hookSource, otherConnection)), commands.InvalidRequest, "connection")
	f.failed(t, "a malformed source", f.run(root, sourceBind, eventSourcesTarget, bindFields("urn:a@b", hookConnection)), commands.InvalidRequest, "source")
	if got := j.direct(service, sourceBind, eventSourcesTarget, commands.Value{Name: "source", Value: hookSource}, commands.Value{Name: "connection", Value: hookConnection}); got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Errorf("a service subject %+v", got.Err)
	}
	j.handlerRefusesClients(t, sourceHandler{s: f.s, kind: sourceBindKind}, eventSourcesTarget, bindFields(hookSource, hookConnection))
	if _, err := f.s.events.SourceOf(SampleWorkspace, hookSource); err == nil {
		t.Fatal("bound by a refusal")
	}
	f.ok(t, "propose", f.run(root, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), events.StateProposed,
		"map[connection:"+hookConnection+" source:"+hookSource+" target:"+target+"]")
	f.ok(t, "propose again", f.run(root, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), events.StateProposed, "")
	f.code(t, "another proposer", f.run(second, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), 422, string(commands.InvalidStage))
	f.refused(t, "a proposed source receives nothing", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), events.ReasonSourceNotBound)
	f.code(t, "self approval", f.run(root, sourceApprove, target, nil), 403, string(commands.SelfApprovalDenied))
	f.code(t, "without approve_channels", f.run(third, sourceApprove, target, nil), 403, string(commands.PermissionDenied))
	if got := j.direct(service, sourceApprove, target); got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Errorf("a service subject approving %+v", got.Err)
	}
	j.handlerRefusesClients(t, sourceHandler{s: f.s, kind: sourceApproveKind}, target, nil)
	if b := f.binding(hookSource); b.State != events.StateProposed || b.Approver != "" {
		t.Fatalf("approved by a refusal %+v", b)
	}
	f.code(t, "an unknown source", f.run(second, sourceApprove, eventSourceTarget+"urn:none", nil), 403, string(commands.PermissionDenied))
	f.ok(t, "approve", f.run(second, sourceApprove, target, nil), events.StateActive, "")
	if b := f.binding(hookSource); b.Proposer != SampleAdmin || b.Approver != SampleAdmin2 || b.Connection != hookConnection {
		t.Errorf("binding %+v", b)
	}
	f.code(t, "approve twice", f.run(second, sourceApprove, target, nil), 422, string(commands.InvalidStage))
	f.accepted(t, "a bound source", status("e1", "1", erpledger.StateDraft), "applied")
	j.handlerRefusesClients(t, sourceHandler{s: f.s, kind: sourceUnbindKind}, target, nil)
	f.ok(t, "unbind", f.run(third, sourceUnbind, target, nil), events.StateRevoked, "")
	f.code(t, "unbind twice", f.run(third, sourceUnbind, target, nil), 422, string(commands.InvalidStage))
	f.refused(t, "an unbound source", SampleWorkspace, hookConnection, status("e2", "2", erpledger.StatePosted), events.ReasonSourceNotBound)
	if v := f.submission(); v.State != erpledger.StateDraft || v.Revision != 1 {
		t.Errorf("submission %+v", v)
	}
}

func TestSourceApprovalClosesWhenTheProposerLostTheRight(t *testing.T) {
	f := newInboxWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	target := eventSourceTarget + hookSource
	f.ok(t, "propose", f.run(second, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), events.StateProposed, "")
	f.setRights(t, SampleAdmin2)
	f.ok(t, "approve after the loss", f.run(root, sourceApprove, target, nil), integrationClosed, "map[reason:"+blockedLostRight+" target:"+target+"]")
	if b := f.binding(hookSource); b.State != events.StateRevoked || b.Approver != "" {
		t.Errorf("a lost-right proposal %+v", b)
	}
	f.refused(t, "a closed proposal receives nothing", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), events.ReasonSourceNotBound)
}

func TestSourceCommandsUnderATrustHold(t *testing.T) {
	f := newInboxWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.ok(t, "propose before the hold", f.run(root, sourceBind, eventSourcesTarget, bindFields(hookSource, hookConnection)), events.StateProposed, "")
	f.s.enterHold("synthetic-test")
	f.code(t, "propose under a hold", f.run(root, sourceBind, eventSourcesTarget, bindFields("urn:held", hookConnection)), 503, string(commands.DependencyUnavailable))
	f.code(t, "approve under a hold", f.run(second, sourceApprove, eventSourceTarget+hookSource, nil), 503, string(commands.DependencyUnavailable))
	if b := f.binding(hookSource); b.State != events.StateProposed {
		t.Errorf("approved under a hold %+v", b)
	}
	f.ok(t, "unbind under a hold", f.run(root, sourceUnbind, eventSourceTarget+sampleERPSource, nil), events.StateRevoked, "")
}

func TestSampleSeedBindsTheSyntheticConnection(t *testing.T) {
	f := setup(t, SeedSample).ready()
	active, err := f.s.events.SourceOf(f.s.bootWorkspace, sampleERPSource)
	if err != nil || active.State != events.StateActive || active.Connection != syntheticDocumentConnection || active.Proposer != SampleAdmin || active.Approver != SampleAdmin2 {
		t.Errorf("active %+v %v", active, err)
	}
	pending, err := f.s.events.SourceOf(f.s.bootWorkspace, samplePending)
	if err != nil || pending.State != events.StateProposed || pending.Proposer != SampleAdmin {
		t.Errorf("pending %+v %v", pending, err)
	}
	if !f.s.events.Active(f.s.bootWorkspace, typeERPObserved, schemaVersion) || !f.s.integ.approvedType(typeERPObserved) {
		t.Error("the seed does not activate erp.submission_observed")
	}
}
