package claims

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

func propertyLimits() Limits {
	return Limits{Contracts: 4, Revisions: 3, Components: 4, Applications: 2000, Sources: 100, Reversals: 1000, Batch: 4, Holds: 1, Dismissals: 100}
}

func propertyRevision() Revision {
	return Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
		comp("usage", KindCSPUsage, true, RouteExternal, "main"),
		comp("fee", KindMSPService, true, RouteExternal, "fee-1"),
		comp("plain", KindMSPService, true, RoutePlatform, "p"),
		comp("open", KindMSPService, true, RouteUnknown, "o-1", "o-2"),
	}}
}

func externalWorld(t *testing.T) (*Registry, *testClock, *tape) {
	r, clock, recorder := journaled(t, propertyLimits())
	eligible(t, r, "c1", 1, propertyRevision())
	return r, clock, recorder
}

func randomApp(rng *rand.Rand, n int, reversals []string) Application {
	month := rng.Intn(6) + 1
	from := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	a := Application{ID: fmt.Sprintf("a%d", n), Start: from.Format(time.DateOnly), End: from.AddDate(0, rng.Intn(3)+1, 0).Format(time.DateOnly), Mode: ModeInterval,
		Quantity: "1", Amount: fmt.Sprint(rng.Intn(50)), Currency: "USD", Calculation: "calc-1", Lifetime: rng.Intn(7200) + 1}
	switch rng.Intn(4) {
	case 0, 1:
		a.Scope = Scope{Contract: "c1", Component: "usage", Instance: "main"}
		a.Start, a.End = "2026-03-01", "2026-04-01"
		a.Mode, a.Source = ModeSource, fmt.Sprintf("s%d", rng.Intn(5))
		a.CapQuantity, a.CapAmount = "100", "50"
		a.Quantity, a.Amount = fmt.Sprint(rng.Intn(61)), fmt.Sprintf("%d.5", rng.Intn(30))
		a.Fingerprint = fingerprint(fmt.Sprint(rng.Intn(3)))
		if len(reversals) > 0 && rng.Intn(4) == 0 {
			a.CorrectsKind, a.Corrects = CorrectsReversal, reversals[rng.Intn(len(reversals))]
		}
	case 2:
		a.Scope = Scope{Contract: "c1", Component: "fee", Instance: "fee-1"}
	default:
		a.Scope = Scope{Contract: "c1", Component: []string{"plain", "open", "open"}[rng.Intn(3)], Instance: "p"}
		if a.Scope.Component == "open" {
			a.Scope.Instance = []string{"o-1", "o-2"}[rng.Intn(2)]
		}
	}
	return a
}

func holdCount(r *Registry) (int, int) {
	total, seen := 0, 0
	for _, h := range r.workspaces["ws"].holds {
		total++
		seen += h.v.Count
	}
	return total, seen
}

func restatementInvariant(t *testing.T, r *Registry, step string) {
	s := r.workspaces["ws"]
	used := map[string][2]*big.Rat{}
	for _, app := range s.applications {
		if app.a.Mode != ModeSource || !r.active(app, r.now) {
			continue
		}
		total, ok := used[app.a.Source]
		if !ok {
			total = [2]*big.Rat{new(big.Rat), new(big.Rat)}
			used[app.a.Source] = total
		}
		total[0].Add(total[0], ratOf(app.a.Quantity))
		total[1].Add(total[1], ratOf(app.a.Amount))
	}
	for id, total := range used {
		if total[0].Cmp(ratOf("100")) > 0 || total[1].Cmp(ratOf("50")) > 0 {
			t.Fatalf("%s: source %s over-claimed across platform and external applications", step, id)
		}
	}
	live := []*application{}
	for _, app := range s.applications {
		if app.a.Mode == ModeSource && app.a.Fingerprint != "" && r.active(app, r.now) {
			live = append(live, app)
		}
	}
	for i, x := range live {
		for _, y := range live[i+1:] {
			if x.a.Fingerprint != y.a.Fingerprint || x.a.Source == y.a.Source || x.a.Scope != y.a.Scope {
				continue
			}
			d := s.dismissals[pairKey(x.a.Source, y.a.Source)]
			if (d == nil || d.v.State != DismissalEffective) && x.a.CorrectsKind != CorrectsReversal && y.a.CorrectsKind != CorrectsReversal {
				t.Fatalf("%s: %s and %s restate one usage", step, x.a.ID, y.a.ID)
			}
		}
	}
}

func TestExternalHoldAndRestatementProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(20261206))
	reached := map[string]int{}
	for round := 0; round < 120; round++ {
		r, clock, recorder := externalWorld(t)
		ids, externals, reversals := []string{}, []string{}, []string{}
		n := 0
		for step := 0; step < 80; step++ {
			label := fmt.Sprintf("round %d step %d", round, step)
			before := snapshot(r)
			switch choice := rng.Intn(14); {
			case choice < 3:
				n++
				a := randomApp(rng, n, nil)
				a.Lifetime, a.Fingerprint, a.CorrectsKind, a.Corrects = 0, "", "", ""
				if rng.Intn(3) == 0 {
					a.Fingerprint = fingerprint(fmt.Sprint(rng.Intn(3)))
				}
				reference := "erp-order-1"
				if rng.Intn(6) == 0 {
					reference = "erp-order-2"
				}
				term := Term{}
				if a.Mode == ModeInterval {
					a.Fingerprint = ""
					from, _ := time.Parse(time.DateOnly, a.Start)
					to, _ := time.Parse(time.DateOnly, a.End)
					term = Term{Start: from.AddDate(0, -rng.Intn(2), 0).Format(time.DateOnly), End: to.AddDate(0, rng.Intn(4), 0).Format(time.DateOnly)}
					if rng.Intn(10) == 0 {
						term.End = a.Start
					}
				}
				d, err := r.RecordExternal("ws", a, reference, term, "clerk-1")
				reached["record:"+kind(err)+":"+d.Reason]++
				if snapshot(r) == before && err == nil && d.Reason == "" && d.Application.State != StatePending {
					t.Fatalf("%s: record", label)
				}
				if err == nil && d.Reason == "" {
					externals = append(externals, a.ID)
				}
				for _, app := range r.workspaces["ws"].applications {
					if app.state == StatePending && r.active(app, r.now) {
						t.Fatalf("%s: a pending external application is active", label)
					}
				}
			case choice < 5 && len(externals) > 0:
				id := externals[rng.Intn(len(externals))]
				approver := []string{"lead-1", "clerk-1"}[rng.Intn(2)]
				d, err := r.ApproveExternal("ws", id, approver)
				reached["approve:"+kind(err)+":"+d.Reason]++
				if approver == "clerk-1" && err == nil && d.Application.ConfirmedBy == "clerk-1" {
					t.Fatalf("%s: self-approval", label)
				}
				if err == nil && d.Reason == "" {
					ids = append(ids, id)
				}
			case choice < 9:
				n++
				a := randomApp(rng, n, reversals)
				d, err := r.Reserve("ws", a, "runner-1")
				reached["reserve:"+kind(err)+":"+d.Reason]++
				if err == nil && d.Reason == "" && a.Scope.Component == "fee" && !opened(r, a) {
					t.Fatalf("%s: %s accepted outside every approved term", label, a.ID)
				}
				if err == nil && d.Reason == "" {
					ids = append(ids, a.ID)
				} else if snapshot(r) != before {
					t.Fatalf("%s: a refusal changed the registry", label)
				}
			case choice < 10:
				n++
				a := randomApp(rng, n, nil)
				total, seen := holdCount(r)
				refusal, err := r.Check("ws", []Application{a}, "runner-1", true)
				reached["check:"+kind(err)+":"+refusal.Reason]++
				if snapshot(r) != before {
					t.Fatalf("%s: Check with a hold changed applications or sources", label)
				}
				after, seenAfter := holdCount(r)
				if (refusal.Reason == ReasonRouteUnknown && err == nil) != (seenAfter == seen+1) || after < total {
					t.Fatalf("%s: hold count %d %d -> %d %d", label, total, seen, after, seenAfter)
				}
			case choice < 11 && len(ids) > 0:
				id := ids[rng.Intn(len(ids))]
				if rng.Intn(2) == 0 {
					_, _, err := r.Confirm("ws", []string{id}, "runner-1")
					reached["confirm:"+kind(err)]++
				} else {
					_, err := r.Release("ws", id, "runner-1")
					reached["release:"+kind(err)]++
				}
			case choice < 12 && len(ids) > 0:
				id := ids[rng.Intn(len(ids))]
				v, err := r.Application("ws", id)
				if err != nil || v.State != StateConfirmed || v.ReversedQuantity != "0" || v.ReversedAmount != "0" {
					continue
				}
				n++
				rid := fmt.Sprintf("r%d", n)
				if _, err := r.Reverse("ws", Reversal{ID: rid, Application: id, Quantity: v.Application.Quantity, Amount: v.Application.Amount}, "clerk-1"); err != nil {
					t.Fatalf("%s: reverse %v", label, err)
				}
				switch rng.Intn(4) {
				case 0:
					r.CancelReversal("ws", rid, "clerk-1")
				case 1, 2:
					r.ApproveReversal("ws", rid, "lead-1")
				}
				reversals = append(reversals, rid)
				reached["reversal"]++
			case choice < 13:
				x, y := fmt.Sprintf("s%d", rng.Intn(5)), fmt.Sprintf("s%d", rng.Intn(5))
				_, err := r.DismissRestatement("ws", x, y, "clerk-1")
				if rng.Intn(2) == 0 {
					_, err = r.ApproveDismissal("ws", x, y, []string{"lead-1", "clerk-1"}[rng.Intn(2)])
				}
				reached["dismiss:"+kind(err)]++
				if len(ids) > 0 && rng.Intn(2) == 0 {
					candidate := fmt.Sprintf("cand-%d", rng.Intn(3))
					r.RecordConflict("ws", candidate, []string{ids[rng.Intn(len(ids))]}, "confirm_rejected", "runner-1")
					r.ResolveConflict("ws", candidate, "clerk-1")
					_, err := r.ApproveResolution("ws", candidate, []string{"lead-1", "clerk-1"}[rng.Intn(2)])
					reached["conflict:"+kind(err)]++
				}
			default:
				clock.advance(time.Duration(rng.Intn(10800)) * time.Second)
				r.Application("ws", "probe")
			}
			batchInvariants(t, r, label)
			restatementInvariant(t, r, label)
		}
		replayCheck(t, rng, fmt.Sprintf("round %d", round), r, recorder.ops, propertyLimits(), clock.read(), reached)
	}
	for _, key := range []string{"record:ok:", "record:rejected:", "record:ok:already_claimed", "record:ok:capacity_exceeded", "approve:ok:", "approve:rejected:",
		"approve:ok:already_claimed", "reserve:ok:", "reserve:ok:routed_externally", "reserve:ok:usage_restated", "reserve:ok:capacity_exceeded",
		"reserve:ok:already_claimed", "reserve:ok:route_unknown", "check:ok:route_unknown", "check:limit:route_unknown", "confirm:ok", "reversal", "dismiss:ok",
		"dismiss:rejected", "conflict:ok", "conflict:rejected", "replay", "corrupt:duplicate", "corrupt:earlier", "corrupt:workspace", "corrupt:kind"} {
		if reached[key] < 5 {
			t.Errorf("%s reached %d times: %v", key, reached[key], reached)
		}
	}
}

func opened(r *Registry, a Application) bool {
	for _, other := range r.workspaces["ws"].applications {
		if other.a.Origin == OriginExternal && other.state == StateConfirmed && r.active(other, r.now) && other.a.Scope == a.Scope &&
			other.a.Term.Start <= a.Start && a.End <= other.a.Term.End {
			return true
		}
	}
	return false
}
