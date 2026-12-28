package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

func TestAWSInternalMappingAndReceipt(t *testing.T) {
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	args := map[string]string{"provider": "aws", "source_version": focusExport, "expected": "0"}
	if w.run(a, nz(mappingDeclareKind), normalizeTarget, args).status == 200 {
		t.Fatal("AWS on demo")
	}
	w.s.cfg.Seed = SeedNone
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.initConnection(t, "conn-1")
	expect(t, "declare", w.run(a, nz(mappingDeclareKind), normalizeTarget, args), 200, "")
	adoption := map[string]string{"provider": "aws", "source_version": focusExport, "revision": "1"}
	expect(t, "propose", w.run(a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), 200, "")
	expect(t, "approve", w.run(w.as(Admin2Login), nz(mappingAdoptApproveKind), normalizeTarget, adoption), 200, "")
	if _, ok := w.s.mappingExpect(func(k string) string {
		return map[string]string{"provider": "aws", "source_version": focusExport, "mapping_target": focusTarget, "mapping_revision": "1", "cost_field": "BilledCost", "currency_field": "BillingCurrency"}[k]
	}); ok {
		t.Fatal("generic AWS upload")
	}
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	gz.Write(bytes.ReplaceAll(gunzip(t, focusCSV(t, "")), []byte("synthetic-sub-a"), []byte(connAccount)))
	gz.Close()
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, data.Bytes()))
	req := focusread.Request{Workspace: "aws-" + connAccount, Connection: "aws-focus", SubAccountID: connAccount, Period: focusPeriod, Export: focusExportID, Bucket: focusBucket, Prefix: focusPrefix, Downloads: w.downloads, LogKey: bytes.Repeat([]byte{7}, 32), ExpectedExportARN: "arn:aws:bcm-data-exports:us-east-1:" + connAccount + ":export/" + focusExportID + "-0000"}
	ctx := context.Background()
	r, err := focusread.Read(ctx, focusread.Dir{Root: w.source}, req)
	if err != nil || r.State != focusread.Complete {
		t.Fatal(r.State, err)
	}
	b := focusread.Handoff{Workspace: SampleWorkspace, Connection: "conn-1", Period: focusPeriod, Account: connAccount}
	if err = b.Publish(w.secrets, req, r); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Verify(ctx, w.secrets, w.downloads, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Verify(ctx, w.secrets, w.downloads, time.Now().Add(time.Hour), false); err == nil {
		t.Fatal("expired")
	}
	c := w.focusView(t, "conn-1").Connection
	if c.Provider != "aws" {
		t.Fatal("provider")
	}
	c.Scope = focusconn.ScopeOrganization
	if check, _ := w.s.readFocusDelivery(ctx, SampleWorkspace, c, focusPeriod); check.State != focusconn.Failed {
		t.Fatal("organization")
	}
	c.Scope = focusconn.ScopeAccount
	w.s.clock = time.Now
	check, dir := w.s.readFocusDelivery(ctx, SampleWorkspace, c, focusPeriod)
	if check.State != string(focusread.Complete) {
		t.Fatal(check.State, check.Reason)
	}
	check.Period = focusPeriod
	check = w.s.registerFocusFile(SampleWorkspace, c, check, dir)
	if check.Outcome != focusconn.Registered {
		t.Fatal(check.Outcome, check.Reason)
	}

	check.At = time.Now()
	check.Started = check.At
	check.Trigger = focusconn.TriggerPoll
	op, write := w.s.focusConns.store.Record(SampleWorkspace, c.ID, check)
	if !write || w.s.focusConns.store.Apply(op) != nil {
		t.Fatal("receipt record")
	}
	spec := w.connectionArtifacts()[0].Spec
	if !w.s.currentAWSArtifact(spec.Subject, spec) {
		t.Fatal("authenticated artifact not selectable")
	}
	spec.OriginalNumber = "other"
	if w.s.currentAWSArtifact(spec.Subject, spec) {
		t.Fatal("wrong execution accepted")
	}
	if dup, register := w.s.focusConns.store.Plan(SampleWorkspace, c.ID, check); register || dup.Outcome != focusconn.Duplicate {
		t.Fatal("duplicate registration")
	}
}
