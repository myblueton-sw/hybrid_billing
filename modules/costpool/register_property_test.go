package costpool

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"testing"
	"time"
)

type modelHolding struct {
	limit    string
	method   Kind
	approved map[int64]string
	pending  int
	author   string
	staged   map[int64]string
	used     map[int64]bool
	number   int
	accepted int
}

func rat(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func keepsUsed(used map[int64]bool, approved, made map[int64]string) bool {
	for from := range used {
		if amount, kept := made[from]; !kept || amount != approved[from] {
			return false
		}
	}
	return true
}

func TestRandomRegisterHistoriesKeepTheCapAndOneBacking(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 200; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		h := newHarness(t, func(l *Limits) { l.Versions, l.Revisions, l.Entries, l.Page = 60, 60, 4, 12 })
		pick := func(options ...string) string { return options[rnd.Intn(len(options))] }
		model := map[string]*modelHolding{}
		for _, made := range []struct {
			id     string
			method Kind
		}{{"s1", Depreciation}, {"s2", Lease}} {
			limit := pick("800", "1000")
			model[made.id] = &modelHolding{limit: limit, method: made.method, approved: map[int64]string{}, used: map[int64]bool{}}
		}
		versions := 0
		for step := 0; step < 60; step++ {
			id := pick("s1", "s2")
			held := model[id]
			switch rnd.Intn(3) {
			case 0:
				entries := []Entry{}
				staged := map[int64]string{}
				sum := new(big.Rat)
				for _, monthNumber := range []int{9, 10, 11, 12} {
					if rnd.Intn(4) == 0 {
						continue
					}
					amount := pick("100", "300", "400", "500")
					entries = append(entries, entryOf(monthNumber, amount))
					from, _ := month(monthNumber)
					staged[from.Unix()] = amount
					sum.Add(sum, rat(amount))
				}
				if len(entries) == 0 {
					continue
				}
				author := pick("a1", "a2")
				record := recordOf(id, Server, held.method, held.limit, entries...)
				number, err := h.r.RegisterAsset("ws1", record, author)
				repeat := 0
				if held.pending != 0 && fmt.Sprint(staged) == fmt.Sprint(held.staged) {
					repeat = held.pending
				} else if held.accepted != 0 && fmt.Sprint(staged) == fmt.Sprint(held.approved) {
					repeat = held.accepted
				}
				switch {
				case sum.Cmp(rat(held.limit)) > 0:
					wantErr(t, err, ErrInvalid, "entries over the cap")
					reached["register/over_cap"]++
				case repeat != 0:
					if err != nil || number != repeat {
						t.Fatalf("seed %d: a repeat: %v", seed, err)
					}
					reached["register/repeat"]++
				case !keepsUsed(held.used, held.approved, staged):
					wantErr(t, err, ErrEntryInUse, "a used entry changed")
					reached["register/entry_in_use"]++
				default:
					if err != nil || number != held.number+1 {
						t.Fatalf("seed %d: register %d %v", seed, number, err)
					}
					held.number, held.pending, held.author, held.staged = number, number, author, staged
					reached["register/ok"]++
				}
			case 1:
				if held.pending == 0 {
					continue
				}
				approver := pick("a1", "a2")
				state, err := h.r.ApproveAsset("ws1", id, held.pending, approver)
				switch {
				case approver == held.author:
					wantErr(t, err, ErrSelfApproval, "the author approving")
					reached["approve/self"]++
				case !keepsUsed(held.used, held.approved, held.staged):
					wantErr(t, err, ErrEntryInUse, "approving over a used entry")
					reached["approve/entry_in_use"]++
				default:
					if err != nil || state != Approved {
						t.Fatalf("seed %d: approve %v %v", seed, state, err)
					}
					held.approved, held.accepted, held.pending = held.staged, held.pending, 0
					reached["approve/ok"]++
				}
			default:
				versions++
				monthNumber := 10 + rnd.Intn(2)
				supersedes := 0
				if rnd.Intn(2) == 0 {
					for number := 1; number < versions; number++ {
						view, _ := h.r.Version("ws1", "dc-1", number)
						if verdict, _ := h.r.Standing("ws1", "dc-1", number); verdict.Result == Current && view.Spec.PeriodStart.Equal(header(1, monthNumber, 0).PeriodStart) {
							supersedes = number
						}
					}
				}
				h.open(header(versions, monthNumber, supersedes))
				from, _ := month(monthNumber)
				cited := 0
				copied := map[string]int{}
				for _, asset := range []string{"s1", "s2"} {
					if rnd.Intn(3) == 0 {
						continue
					}
					if _, err := h.r.PutAsset("ws1", "dc-1", versions, Asset{ID: asset}, "operator-1"); err != nil {
						wantErr(t, err, ErrRejected, "an asset not approved")
						continue
					}
					copied[asset] = model[asset].accepted
					if _, err := h.r.PutComponent("ws1", "dc-1", versions, scheduled("m-"+asset, model[asset].method, asset, monthNumber), "operator-1"); err != nil {
						if _, exists := model[asset].approved[from.Unix()]; exists {
							t.Fatalf("seed %d: an approved entry refused: %v", seed, err)
						}
						wantErr(t, err, ErrRejected, "an entry not approved")
						continue
					}
					cited++
				}
				h.put(versions, cost("fee", Facility, "100"))
				h.basis(versions, shares("1"))
				if rnd.Intn(4) == 0 {
					for _, id := range []string{"s1", "s2"} {
						if model[id].pending != 0 && model[id].author != "a2" && keepsUsed(model[id].used, model[id].approved, model[id].staged) {
							if _, err := h.r.ApproveAsset("ws1", id, model[id].pending, "a2"); err != nil {
								t.Fatal(err)
							}
							model[id].approved, model[id].accepted, model[id].pending = model[id].staged, model[id].pending, 0
						}
					}
				}
				page, err := h.r.Components("ws1", "dc-1", versions, "", 12)
				if err != nil {
					t.Fatal(err)
				}
				stale := false
				for asset, number := range copied {
					if model[asset].accepted != number {
						stale = true
						reached["record/stale_copy"]++
					}
				}
				for _, made := range page {
					if !made.Entry.IsZero() && model[made.Asset].approved[made.Entry.Unix()] != made.Amount {
						stale = true
					}
				}
				_, err = h.r.RecordApproval("ws1", "dc-1", versions, approved)
				if stale {
					wantErr(t, err, ErrRejected, "a stale entry")
					reached["record/stale"]++
				}
				if err == nil {
					for _, made := range page {
						if !made.Entry.IsZero() {
							model[made.Asset].used[made.Entry.Unix()] = true
						}
					}
					reached["record/ok"]++
					if supersedes != 0 && cited > 0 {
						reached["record/takeover"]++
					}
				} else {
					wantErr(t, err, ErrRejected, "a refused approval")
					reached["record/rejected"]++
				}
			}
			h.clock.advance(time.Second)
			if err := h.r.audited(); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			checkBacking(t, h, versions)
		}
	}
	for key, least := range map[string]int{"register/ok": 300, "register/over_cap": 100, "register/entry_in_use": 50, "register/repeat": 1, "approve/ok": 200, "approve/self": 100,
		"approve/entry_in_use": 20, "record/ok": 300, "record/rejected": 100, "record/stale": 10, "record/stale_copy": 10, "record/takeover": 50} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], least)
		}
	}
	keys := make([]string, 0, len(reached))
	for key := range reached {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if t.Failed() {
		t.Log(keys, reached)
	}
}

func checkBacking(t *testing.T, h *harness, versions int) {
	t.Helper()
	backed := map[string]int{}
	borne := map[string]*big.Rat{}
	for number := 1; number <= versions; number++ {
		verdict, err := h.r.Standing("ws1", "dc-1", number)
		if err != nil {
			t.Fatal(err)
		}
		if verdict.Result != Current {
			continue
		}
		page, err := h.r.Components("ws1", "dc-1", number, "", 12)
		if err != nil {
			t.Fatal(err)
		}
		for _, made := range page {
			if made.Entry.IsZero() {
				continue
			}
			key := entryKey(made.Asset, made.Entry)
			if backed[key] != 0 {
				t.Fatalf("entry %s backs versions %d and %d", key, backed[key], number)
			}
			backed[key] = number
			if borne[made.Asset] == nil {
				borne[made.Asset] = new(big.Rat)
			}
			borne[made.Asset].Add(borne[made.Asset], rat(made.Amount))
		}
	}
	for id, sum := range borne {
		view, err := h.r.Registered("ws1", id)
		if err != nil {
			t.Fatal(err)
		}
		read, err := h.r.Revision("ws1", id, view.Approved)
		if err != nil {
			t.Fatal(err)
		}
		if sum.Cmp(rat(read.Record.Cap)) > 0 {
			t.Fatalf("asset %s bears %s over its cap %s", id, sum.RatString(), read.Record.Cap)
		}
	}
}
