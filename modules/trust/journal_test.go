package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type tape struct {
	ops  []Op
	fail bool
}

func (m *tape) Record(op Op) error {
	if m.fail {
		return errors.New("disk full")
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	var copied Op
	if err := json.Unmarshal(data, &copied); err != nil {
		return err
	}
	m.ops = append(m.ops, copied)
	return nil
}

func recorded(t *testing.T, l Limits) (world, *tape) {
	t.Helper()
	f := setupWith(t, l)
	m := &tape{}
	f.must(f.r.Restore(nil, m))
	return f, m
}

func trustPicture(r *Registry) string {
	lines := []string{}
	for _, workspace := range []string{"w1", "w2"} {
		for _, id := range []string{"c1", "c2", "c3"} {
			view, err := r.ConnectionOf(workspace, id)
			pending := view.Pending
			view.Pending = nil
			lines = append(lines, fmt.Sprintf("%s/%s %+v %v", workspace, id, view, err))
			if pending != nil {
				lines = append(lines, fmt.Sprintf("pending %+v", *pending))
			}
		}
		view, err := r.DestinationOf(workspace, "d1")
		lines = append(lines, fmt.Sprintf("%s/d1 %+v %v", workspace, view, err))
		lines = append(lines, fmt.Sprintf("active %s %v", workspace, r.Active(workspace)))
	}
	for _, label := range []string{"a", "b", "c"} {
		for _, workspace := range []string{"w1", "w2"} {
			admitted, err := r.Admit(Presented{Fingerprint: print(label), Workspace: workspace, Endpoint: "usage"})
			lines = append(lines, fmt.Sprintf("admit %s %s %+v %v", label, workspace, admitted, err))
		}
	}
	return strings.Join(lines, "\n")
}

func TestTheTrustJournalReplaysAndRefusesAReplayedPush(t *testing.T) {
	f, m := recorded(t, limits)
	a := f.connect("w1", "c1", print("a"))
	f.key("w1", "c1", "v1", "one", start.Add(-time.Hour), start.Add(24*time.Hour))
	f.key("w1", "c1", "v2", "two", start.Add(-time.Hour), start.Add(24*time.Hour))
	f.must(second(f.r.RetireKey("w1", "c1", "v2", ann)))
	f.connect("w2", "c2", print("b"))
	f.connect("w1", "c3", print("c"))
	f.must(second(f.r.RevokeConnection("w1", "c3", ann)))
	f.must(second(f.r.ProposeConnection("w2", Connection{ID: "c3", Fingerprints: []Fingerprint{print("d")}, Endpoints: []string{"usage"}}, ann)))
	f.must(second(f.r.ProposeDestination("w1", Destination{ID: "d1", URL: "https://erp.example.com/hook", Private: []netip.Prefix{}}, ann)))
	f.must(second(f.r.ApproveDestination("w1", "d1", bob)))
	pushed := sign(a, "one", "v1", start, "body", "e1", "e2")
	f.must(f.r.Verify(a, pushed))
	reason(t, "a refused push", f.r.Verify(a, sign(a, "two", "v2", start, "body", "e3")), ReasonUnknownKey)
	before := trustPicture(f.r)
	again := setupWith(t, limits)
	*again.now = *f.now
	if err := again.r.Restore(m.ops, nil); err != nil {
		t.Fatal(err)
	}
	if after := trustPicture(again.r); after != before {
		t.Errorf("the restored trust registry differs:\n%s\n---\n%s", before, after)
	}
	reason(t, "the same push after the restart", again.r.Verify(a, pushed), ReasonAlreadyAccepted)
	reason(t, "an overlapping push after the restart", again.r.Verify(a, sign(a, "one", "v1", start, "other", "e2", "e4")), ReasonDuplicate)
	again.must(again.r.Verify(a, sign(a, "one", "v1", start, "fresh", "e5")))
	again.advance(limits.Skew + time.Minute)
	reason(t, "a stale push after the restart", again.r.Verify(a, sign(a, "one", "v1", start, "body", "e1", "e2")), ReasonStale)
	kinds := map[string]bool{}
	for _, op := range m.ops {
		kinds[op.Kind] = true
	}
	for _, kind := range []string{OpProposeConnection, OpApproveConnection, OpRevokeConnection, OpAddKey, OpApproveKey, OpRetireKey, OpProposeDestination, OpApproveDestination, OpAccepted} {
		if !kinds[kind] {
			t.Errorf("no %s record", kind)
		}
	}
	for _, op := range m.ops {
		if op.Kind == OpAccepted && (len(op.EventIDs) != 2 || op.Digest == nil || op.Connection != nil || op.Key != nil) {
			t.Errorf("an accepted push recorded more than its ids and digest: %+v", op)
		}
	}
}

func TestTrustRestoreUnderChangedLimitsAndFailures(t *testing.T) {
	f, m := recorded(t, limits)
	f.connect("w1", "c1", print("a"))
	f.key("w1", "c1", "v1", "one", start.Add(-time.Hour), start.Add(24*time.Hour))
	smaller := limits
	smaller.Skew, smaller.KeyLife, smaller.Keys = time.Second, time.Hour, 1
	again := setupWith(t, smaller)
	*again.now = *f.now
	more := &tape{ops: append([]Op(nil), m.ops...)}
	if err := again.r.Restore(more.ops, more); err != nil {
		t.Fatalf("a restore under smaller limits: %v", err)
	}
	if last := more.ops[len(more.ops)-1]; last.Kind != OpSettings || *last.Limits != smaller {
		t.Errorf("the new limits were not recorded: %+v", last)
	}
	expect(t, "a key beyond the smaller life", second(again.r.AddKey("w1", "c1", Key{Version: "v9", Public: public("nine"), NotBefore: start, NotAfter: start.Add(2 * time.Hour)}, ann)), ErrRejected)
	if err := again.r.Restore(nil, nil); !errors.Is(err, ErrConflict) {
		t.Errorf("a restore into a registry in use: %v", err)
	}
	for name, change := range map[string]func([]Op) []Op{
		"a record back in time": func(ops []Op) []Op { ops[len(ops)-1].At = start.Add(-time.Hour); return ops },
		"an unknown kind":       func(ops []Op) []Op { return append(ops, Op{Kind: "erase", At: ops[len(ops)-1].At}) },
		"a lost record":         func(ops []Op) []Op { return append(ops[:1:1], ops[2:]...) },
		"limits that are not valid": func(ops []Op) []Op {
			bad := limits
			bad.Skew = 0
			return append([]Op{{Kind: OpSettings, At: start, Limits: &bad}}, ops...)
		},
		"an acceptance with no digest": func(ops []Op) []Op {
			return append(ops, Op{Kind: OpAccepted, At: ops[len(ops)-1].At, Workspace: "w1", ID: "c1", EventIDs: []string{"x"}})
		},
	} {
		r := setupWith(t, limits)
		changed := change(append([]Op(nil), m.ops...))
		if err := r.r.Restore(changed, nil); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, err := r.r.Admit(Presented{Fingerprint: print("a"), Workspace: "w1", Endpoint: "usage"}); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a registry whose restore failed still admits: %v", name, err)
		}
	}
	m.fail = true
	if _, err := f.r.ProposeConnection("w1", Connection{ID: "c2", Fingerprints: []Fingerprint{print("b")}, Endpoints: []string{"usage"}}, ann); !errors.Is(err, ErrJournal) {
		t.Errorf("a proposal that could not be recorded: %v", err)
	}
	m.fail = false
	if err := f.r.Verify(Admission{Workspace: "w1", Connection: "c1", Revision: 1}, sign(Admission{Workspace: "w1", Connection: "c1"}, "one", "v1", start, "b", "e1")); !errors.Is(err, ErrJournal) {
		t.Errorf("the registry kept working after a lost record: %v", err)
	}
	if f.r.Active("w1") {
		t.Errorf("a failed registry reports an active connection")
	}
}

func TestPendingProposers(t *testing.T) {
	f := setup(t)
	f.must(second(f.r.ProposeConnection("w1", Connection{ID: "c1", Fingerprints: []Fingerprint{print("a")}, Endpoints: []string{"usage"}}, ann)))
	f.connect("w1", "c2", print("b"))
	f.must(second(f.r.AddKey("w1", "c2", Key{Version: "v1", Public: public("one"), NotBefore: start, NotAfter: start.Add(time.Hour)}, cat)))
	if got := f.r.PendingProposers("w1"); strings.Join(got, ",") != "ann,cat" {
		t.Errorf("pending proposers %v", got)
	}
	if got := f.r.PendingProposers("w2"); len(got) != 0 {
		t.Errorf("another workspace %v", got)
	}
}
