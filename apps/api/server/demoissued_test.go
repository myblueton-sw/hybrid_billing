package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"testing"
	"time"
)

func TestDemoReapprovalWindow(t *testing.T) {
	now := time.Unix(2000000000, 0)
	p := approvals.Policy{Revision: 2, Validity: 24 * time.Hour}
	v := approvals.RequestView{State: approvals.StateApproved, Policy: 2, ApprovedAt: now.Add(-p.Validity)}
	if expiredDemoApproval(v, p, now) {
		t.Fatal("inclusive approval deadline")
	}
	now = now.Add(time.Second)
	if !expiredDemoApproval(v, p, now) {
		t.Fatal("expired")
	}
	v.State = approvals.StateSuperseded
	if !expiredDemoApproval(v, p, now) {
		t.Fatal("superseded expired source")
	}
	v.Policy++
	if expiredDemoApproval(v, p, now) {
		t.Fatal("policy change")
	}
	v.Policy--
	v.ApprovedAt = time.Time{}
	if expiredDemoApproval(v, p, now) {
		t.Fatal("unapproved")
	}
}

func TestDemoReapprovalGuard(t *testing.T) {
	for _, c := range []struct {
		state, action string
		allowed       bool
	}{
		{"", demoReapproval, false}, {"blocked", demoReapproval, false}, {"recalculated", "", false}, {"recalculated", "recalculated", false}, {"recalculated", demoReapproval, true}, {"", "recalculated", true}, {"", "", true},
	} {
		value, ok := demoCorrection(c.state, c.action)
		if ok != c.allowed || ok && c.action == demoReapproval && value != "recalculated" {
			t.Fatal(c)
		}
	}
}
