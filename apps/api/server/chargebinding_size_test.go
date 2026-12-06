package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func largestBindingRequest() chargeBindingRequest {
	long := func(c string, n int) string { return strings.Repeat(c, n) }
	in := chargeBindingRequest{Customer: long("c", 128), Entity: long("e", 128), Contract: long("k", 128), BillingProfile: long("b", 128), From: "2026-12-01", To: "2027-12-01",
		Provider: long("p", 128), SourceVersion: long("s", 128), MappingRevision: long("9", 128), Fields: map[string]string{"class": long("f", 128), "quantity": long("q", 128), "sku": long("k", 128), "service": long("v", 128), "group": long("g", 128)}, Classes: map[string]string{long("x", 128): "csp_usage"},
		Usage: long("u", 128), Outcome: long("o", 128)}
	for width := 1; ; width++ {
		next := in
		next.Accounts = nil
		for i := 0; i < 100; i++ {
			next.Accounts = append(next.Accounts, fmt.Sprintf("%0*d", width, i))
		}
		if body, _ := json.Marshal(next); len(body) > pricingPolicyFieldBytes {
			break
		}
		in = next
	}
	return in
}

func TestChargeBindingAndLinkRecordSizes(t *testing.T) {
	in := largestBindingRequest()
	body, err := json.Marshal(in)
	if err != nil || len(in.Accounts) != 100 {
		t.Fatal(err, len(in.Accounts))
	}
	spec, mapping, err := parseChargeBinding(string(body), strings.Repeat("w", 128))
	if err != nil {
		t.Fatal("the largest command mapping is refused", err)
	}
	long := strings.Repeat("r", 128)
	ref := &pricingpolicy.Ref{ID: long, Number: 1 << 20, Digest: strings.Repeat("f", 64)}
	at := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	draft := pricingpolicy.Draft{Kind: pricingpolicy.KindBinding, Family: long, Supersedes: &pricingpolicy.Ref{ID: long, Digest: ref.Digest}, Spec: spec, Binding: &mapping}
	op := pricingpolicy.Op{Kind: pricingpolicy.OpDraft, At: at, Workspace: spec.Scope.Workspace, Actor: long, ID: long, Reason: strings.Repeat(`"`, 1024), Draft: &draft, Digest: ref.Digest}
	proposed, err := encodeFormulaRecord(pricingEntry{Actor: op.Actor, Reason: op.Reason, Op: op})
	if err != nil {
		t.Fatal(err)
	}
	scope := spec.Scope
	run := pricingpolicy.Run{ID: long, Closed: true, Effective: true, Provider: long, Account: long, SourceVersion: long, MappingRevision: long, From: at, To: at}
	link := pricingpolicy.Op{Kind: pricingpolicy.OpLink, At: at, Workspace: scope.Workspace, Actor: long, Scope: &scope, Run: &run, Live: true, Binding: ref}
	linked, err := encodeFormulaRecord(pricingEntry{Actor: link.Actor, Op: link})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("largest binding proposal %d bytes, largest link %d bytes (maximum %d)", len(proposed), len(linked), pricingCommandMax)
	if len(proposed) > pricingCommandMax || len(linked) > pricingCommandMax || len(proposed) < pricingCommandMax/8 {
		t.Fatal("binding or link records do not fit the command maximum")
	}
	h := pricingTestHost(t, DefaultAccessSettings())
	h.actor = long
	for name, op := range map[string]pricingpolicy.Op{"proposal": op, "link": link} {
		if err := h.Record(op); err != nil {
			t.Errorf("the largest %s refused: %v", name, err)
		}
	}
	module := draft
	wide := mapping
	wide.Accounts, wide.Fields, wide.Classes = nil, map[string]string{}, nil
	for i := 0; i < 100; i++ {
		wide.Accounts = append(wide.Accounts, fmt.Sprintf("%0128d", i))
		wide.Fields[fmt.Sprintf("f%0127d", i)] = fmt.Sprintf("s%0127d", i)
	}
	module.Binding = &wide
	oversized := op
	oversized.Draft = &module
	size := h.journal.Size()
	if err := h.Record(oversized); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingTooLarge) || h.journal.Size() != size {
		t.Fatalf("a module-maximum mapping beyond the command field: %v", err)
	}
}
