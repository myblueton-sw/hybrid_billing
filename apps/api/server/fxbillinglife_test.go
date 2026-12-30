package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func (v fxV10) row(t *testing.T) map[string]any {
	t.Helper()
	return billRunRows(t, billRunGet(v.world, v.as(AdminLogin), "/2026-12"))["sample-contract-01"]
}

func (v fxV10) rateRevision(revision int, value string) {
	v.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxV10Key, Revision: revision, Unit: 1, Value: value, Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxV10Key, revision, "boss", "ok")
		}
		return err
	})
}

func (v fxV10) cycle(t *testing.T) {
	t.Helper()
	closingCalendar(t, v.world)
	closingCycle(t, v.world, "2026-12", "sample-contract-01")
}

func (v fxV10) approveCharge(t *testing.T, id, candidate, digest string) reply {
	t.Helper()
	p := v.request(id, candidate, digest)
	v.ok(t, id+" requested", p, approvals.StatePending, "")
	return v.world.run(v.as(AdminLogin), "financial_charge.approve", id, map[string]string{"digest": field(p, "digest")})
}

func rowCandidate(t *testing.T, row map[string]any) map[string]any {
	t.Helper()
	listed, _ := row["candidates"].([]any)
	if len(listed) != 1 {
		t.Fatalf("row candidates %v", row["candidates"])
	}
	return readObject(t, listed[0])
}

func TestAConvertedV10RowSeparatesRatedAndAdjustedCharges(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	v.captured(t, "c-dec")
	v.cycle(t)
	row := v.row(t)
	candidate := rowCandidate(t, row)
	charge, _ := row["charge"].([]any)
	margin, _ := row["margin"].([]any)
	adjusted, _ := row["charge_after_adjustments"].([]any)
	if len(charge) != 1 || len(margin) != 1 || len(adjusted) != 1 || readObject(t, charge[0])["currency"] != "USD" || readObject(t, charge[0])["amount"] != "15" || readObject(t, adjusted[0])["currency"] != "KRW" || readObject(t, adjusted[0])["amount"] != "20250" {
		t.Fatalf("charge %v adjusted %v margin %v", charge, adjusted, margin)
	}
	m := readObject(t, margin[0])
	if m["currency"] != "KRW" || m["charge"] != "20250" || m["absent_reason"] != "different_currencies_no_recorded_conversion" || m["cost"] != nil || m["margin"] != nil || m["margin_percent"] != nil {
		t.Fatalf("incomparable costs %v", m)
	}
	if candidate["rating_total"] != "15" || candidate["currency"] != "USD" || candidate["converted_total"] != "20250" || candidate["converted_currency"] != "KRW" || candidate["fx_snapshot"] != "snap-dec" {
		t.Fatalf("row candidate %v", candidate)
	}
}

func TestAWithdrawnOrStaleSnapshotDropsTheConvertedV10ChargeAndAdmitsARecapture(t *testing.T) {
	for _, change := range []string{"withdrawn", "stale"} {
		t.Run(change, func(t *testing.T) {
			v := fxV10World(t, "1350")
			v.release(t, "snap-dec")
			got := v.take("c-dec")
			v.ok(t, "captured", got, "captured", "")
			v.cycle(t)
			v.chargeSetup(t)
			pending := v.request("charge-pending", "c-dec", field(got, "digest"))
			v.ok(t, "requested", pending, approvals.StatePending, "")
			if change == "withdrawn" {
				ok(t, "withdraw", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "snap-dec", "reason", "stopped"))
			} else {
				v.rateRevision(2, "1400")
				if got := v.s.drainFXRecheck(); got["snap-dec"] != fxRecheckStale {
					t.Fatalf("recheck %v", got)
				}
			}
			row := v.row(t)
			if row["status"] != billRunNotCalculated || !strings.Contains(billRunBlockers(row), "changed_after_calculation") {
				t.Fatalf("the row after the snapshot was %s: %v", change, row)
			}
			if err := fxChargeEvidence(v.world, "charge-pending"); !fxStaleCode(err) {
				t.Fatalf("the pending request evidence: %v", err)
			}
			v.code(t, "the pending request approved", v.world.run(v.as(AdminLogin), "financial_charge.approve", "charge-pending", map[string]string{"digest": field(pending, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
			v.release(t, "snap-dec-2")
			again := v.captured(t, "c-dec-2")
			if again.Envelope.Input.FX.Snapshot != "snap-dec-2" {
				t.Fatalf("the recapture bound %+v", again.Envelope.Input.FX)
			}
		})
	}
}

func TestAnApprovedConvertedV10ChargeFollowsALaterSnapshotChange(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	got := v.take("c-dec")
	v.ok(t, "captured", got, "captured", "")
	v.cycle(t)
	v.chargeSetup(t)
	v.ok(t, "approved", v.approveCharge(t, "charge-dec", "c-dec", field(got, "digest")), approvals.StateApproved, "")
	if err := fxChargeEvidence(v.world, "charge-dec"); err != nil {
		t.Fatalf("current evidence refused: %v", err)
	}
	v.release(t, "snap-dec-2")
	row := v.row(t)
	if !strings.Contains(billRunBlockers(row), "approval_stale") {
		t.Fatalf("a second released snapshot left the row %v", row)
	}
	c := billingCharge{billingWorld: v.billingWorld}
	if c.sealable("c-dec") {
		t.Fatal("the seal accepted a candidate with two released snapshots")
	}
	if got := v.take("c-dec-2"); got.status == http.StatusOK {
		t.Fatalf("a recapture with two released snapshots: %s", got.raw)
	}
	if _, err := v.s.chargeProducer.candidates.read(SampleWorkspace, "c-dec-2"); err == nil {
		t.Fatal("a refused recapture was stored")
	}
	ok(t, "withdraw the second", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "snap-dec-2", "reason", "stopped"))
	if !c.sealable("c-dec") {
		t.Fatal("withdrawing the second snapshot did not restore the seal")
	}
	ok(t, "withdraw the first", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "snap-dec", "reason", "stopped"))
	if err := fxChargeEvidence(v.world, "charge-dec"); !fxStaleCode(err) {
		t.Fatalf("the approved request passed with a withdrawn snapshot: %v", err)
	}
	if _, err := readSubject(v.world, "probe-dec", "c-dec", field(got, "digest")); !fxStaleCode(err) {
		t.Fatalf("a candidate with a withdrawn snapshot gave a subject: %v", err)
	}
	digest := v.fw.prepared(t, "self", fxV10Need)
	ok(t, "request", v.fw.onSnapshot(v.fw.b, fxSnapshotRequestApproval, "self", "digest", digest))
	ok(t, "approve", v.fw.onSnapshot(v.fw.c, fxSnapshotApprove, "self", "digest", digest))
	v.code(t, "the preparer releases", v.fw.onSnapshot(v.fw.a, fxSnapshotRelease, "self", "digest", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	ok(t, "release", v.fw.onSnapshot(v.fw.c, fxSnapshotRelease, "self", "digest", digest))
	v.captured(t, "c-dec-3")
}

func TestWithdrawingOnlyTheFirstOfTwoSnapshotsAdmitsARecaptureOnTheSecond(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	got := v.take("c-dec")
	v.ok(t, "captured", got, "captured", "")
	v.cycle(t)
	v.chargeSetup(t)
	v.ok(t, "approved", v.approveCharge(t, "charge-dec", "c-dec", field(got, "digest")), approvals.StateApproved, "")
	v.release(t, "snap-dec-2")
	ok(t, "withdraw the first", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "snap-dec", "reason", "stopped"))
	if err := fxChargeEvidence(v.world, "charge-dec"); !fxStaleCode(err) {
		t.Fatalf("the approved request passed with its snapshot withdrawn: %v", err)
	}
	row := v.row(t)
	if row["status"] != billRunNotCalculated || !strings.Contains(billRunBlockers(row), "changed_after_calculation") {
		t.Fatalf("the row after the first snapshot was withdrawn: %v", row)
	}
	again := v.captured(t, "c-dec-2")
	if again.Envelope.Input.FX.Snapshot != "snap-dec-2" || again.Envelope.FXResult.Total != "20250" {
		t.Fatalf("the recapture bound %+v", again.Envelope.Input.FX)
	}
}
