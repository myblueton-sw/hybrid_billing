package costpool

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
)

func TestRandomUseHistories(t *testing.T) {
	taken, refusedInUse, guarded, released := 0, 0, 0, 0
	for seed := int64(0); seed < 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		h := newHarness(t, func(l *Limits) { l.Versions = 30 })
		pick := func(list ...string) string { return list[rnd.Intn(len(list))] }
		consumers := []Consumer{}
		for _, kind := range []UseKind{ChargeBasis, CostOfSale, PoolBalance} {
			for index := 0; index < 3; index++ {
				consumers = append(consumers, Consumer{Kind: kind, ID: fmt.Sprint(kind, index)})
			}
		}
		proposals := map[Consumer]string{}
		next := 1
		for step := 0; step < 40; step++ {
			usedBy := func(number int) bool {
				page, err := h.r.Uses("ws1", "dc-1", number)
				return err == nil && len(page) > 0
			}
			consumer := consumers[rnd.Intn(len(consumers))]
			for _, other := range consumers {
				if page, _, _ := h.r.UseOf("ws1", other); page != nil && rnd.Intn(3) == 0 {
					consumer = other
				}
			}
			for pending := range proposals {
				if rnd.Intn(2) == 0 {
					consumer = pending
				}
			}
			had, _, _ := h.r.UseOf("ws1", consumer)
			freed := false
			switch choice := rnd.Intn(10); {
			case choice < 2 && next <= 30:
				supersedes := 0
				monthNumber := 10 + rnd.Intn(2)
				from, to := month(monthNumber)
				if counted, err := h.r.Counting("ws1", "dc-1", from, to); err == nil && rnd.Intn(3) > 0 {
					supersedes = counted.Version
				}
				h.fill(header(next, monthNumber, supersedes), fmt.Sprint(100+rnd.Intn(900)))
				named := supersedes != 0 && usedBy(supersedes)
				_, err := h.r.RecordApproval("ws1", "dc-1", next, approved)
				if named && !errors.Is(err, ErrShareInUse) {
					t.Fatalf("seed %d: superseded a used version: %v", seed, err)
				}
				if named {
					guarded++
				}
				next++
			case choice < 3 && next > 1:
				number := 1 + rnd.Intn(next-1)
				inUse := usedBy(number)
				err := h.r.Withdraw("ws1", "dc-1", number, ByOperator, "operator-1")
				if inUse && !errors.Is(err, ErrShareInUse) {
					t.Fatalf("seed %d: withdrew a used version: %v", seed, err)
				}
				if inUse {
					guarded++
				}
			case choice < 5 && next > 1:
				var targets []string
				if consumer.Kind != PoolBalance {
					targets = []string{pick("t1", "t2", "t3", "t4")}
					if rnd.Intn(2) == 0 {
						targets = append(targets, pick("t1", "t2"))
					}
				}
				_, err := h.r.UseShares("ws1", "dc-1", 1+rnd.Intn(next-1), targets, consumer, "operator-1")
				if err == nil && had == nil {
					taken++
				}
				if errors.Is(err, ErrShareInUse) {
					refusedInUse++
				}
			case choice < 6:
				h.r.ReleaseShares("ws1", consumer, "server")
				delete(proposals, consumer)
				freed = true
			case choice < 8:
				actor := pick("a", "b")
				facts := Stranded{ConsumerMissing: rnd.Intn(8) > 0, ClaimsClear: rnd.Intn(8) > 0}
				if err := h.r.ProposeRelease("ws1", consumer, facts, actor); err == nil {
					if !facts.ConsumerMissing || !facts.ClaimsClear || had == nil {
						t.Fatalf("seed %d: proposed without grounds", seed)
					}
					proposals[consumer] = actor
				}
			default:
				actor := pick("a", "b")
				facts := Stranded{ConsumerMissing: rnd.Intn(8) > 0, ClaimsClear: rnd.Intn(8) > 0}
				release, err := h.r.ApproveRelease("ws1", consumer, facts, actor)
				if err == nil {
					if proposer, found := proposals[consumer]; !found || proposer == actor || release.Proposer != proposer || release.Approver != actor || !facts.ConsumerMissing || !facts.ClaimsClear {
						t.Fatalf("seed %d: released by %q after %q", seed, actor, proposals[consumer])
					}
					released++
					delete(proposals, consumer)
					freed = true
				}
			}
			if after, _, _ := h.r.UseOf("ws1", consumer); had != nil && after == nil && !freed {
				t.Fatalf("seed %d step %d: a use vanished without a release", seed, step)
			}
			if err := h.r.audited(); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			keys := map[string]Consumer{}
			for number := 1; number < next; number++ {
				page, _ := h.r.Uses("ws1", "dc-1", number)
				for _, use := range page {
					key := fmt.Sprint(use.Start.Unix(), use.End.Unix(), use.Target)
					if other, found := keys[key]; found {
						t.Fatalf("seed %d: %s used by %v and %v", seed, key, other, use.Consumer)
					}
					keys[key] = use.Consumer
					if view, _ := h.r.Version("ws1", "dc-1", number); view.State != ApprovalRecorded {
						t.Fatalf("seed %d: a use of a version in state %s", seed, view.State)
					}
					if standing, _ := h.r.Standing("ws1", "dc-1", number); standing.Result != Current {
						t.Fatalf("seed %d: a use of a version that is not current", seed)
					}
				}
			}
		}
	}
	if taken < 300 || refusedInUse < 50 || guarded < 200 || released < 30 {
		t.Fatalf("taken %d refused %d guarded %d released %d", taken, refusedInUse, guarded, released)
	}
}
