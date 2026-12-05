package commitment

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"strings"
	"testing"
	"time"
)

func rat(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func refNet(f Facts) *big.Rat {
	total := rat(f.Amortized)
	for _, a := range f.Adjustments {
		switch a.Kind {
		case AdjustRefund, AdjustExchangeOut:
			total.Add(total, rat(a.Amount))
		case AdjustExchangeIn:
			total.Sub(total, rat(a.Amount))
		}
	}
	return total
}

func refExceeded(st *stored, month string, rev *revision) bool {
	counted := refNet(rev.facts)
	for other, q := range st.periods {
		if other == month || other > st.endMonth() {
			continue
		}
		largest := refNet(q.highest().facts)
		for _, candidate := range q.revisions {
			if candidate == q.lastSealed() && largest.Cmp(refNet(candidate.facts)) < 0 {
				largest = refNet(candidate.facts)
			}
		}
		counted.Add(counted, largest)
	}
	return counted.Cmp(rat(st.c.Prepaid)) > 0
}

func refCurrent(q *period) *revision {
	for index := len(q.revisions) - 1; index >= 0; index-- {
		if q.revisions[index].state == StateSealed {
			return q.revisions[index]
		}
	}
	return q.revisions[len(q.revisions)-1]
}

func refBalance(st *stored, month string, own *revision) *big.Rat {
	balance := rat(st.c.Prepaid)
	for other, q := range st.periods {
		switch {
		case other == month && own != nil:
			balance.Sub(balance, refNet(own.facts))
		case other < month || (other == month && own == nil):
			balance.Sub(balance, refNet(refCurrent(q).facts))
		}
	}
	return balance
}

func earlierSealed(st *stored, month string) bool {
	for index := 0; monthOf(index) < month; index++ {
		q := st.periods[monthOf(index)]
		if q == nil || q.lastSealed() == nil {
			return false
		}
	}
	return true
}

func TestPrepaidJudgementsEqualTheReference(t *testing.T) {
	random := rand.New(rand.NewSource(2113))
	amounts := []string{"0", "12.5", "50", "100.25", "0.01"}
	met := map[string]int{}
	for round := 0; round < 400; round++ {
		limits := testLimits()
		limits.Revisions = 5
		r, _ := NewRegistry(testProfile(t), limits, func() time.Time { return start })
		record(t, r, commitmentOf("c1", PaymentAll, []string{"100", "300", "150.5"}[random.Intn(3)], RecoveryCharged))
		record(t, r, commitmentOf("c2", PaymentPartial, "100", RecoveryCharged))
		approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-04-15", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-04-15", State: TermExchanged, Exchange: "c2", Author: "alice"})
		s := r.workspaces["ws"]
		for step := 0; step < 25; step++ {
			id := []string{"c1", "c2"}[random.Intn(2)]
			month := monthOf(random.Intn(5))
			st := s.commitments[id]
			p := st.periods[month]
			if p == nil || random.Intn(2) == 0 {
				if st.outsideTerm(month) {
					continue
				}
				adjustments := []Adjustment{}
				if random.Intn(3) == 0 {
					adjustments = append(adjustments, refund(fmt.Sprintf("r%d-%d", round, step), amounts[random.Intn(len(amounts))]))
				}
				if random.Intn(3) == 0 {
					kind, counterpart := AdjustExchangeOut, "c2"
					if id == "c2" {
						kind, counterpart = AdjustExchangeIn, "c1"
					}
					adjustments = append(adjustments, swap(kind, fmt.Sprintf("x%d-%d", round, step), amounts[random.Intn(len(amounts))], counterpart))
				}
				f := monthly(id, fmt.Sprintf("s%d-%d", round, step), amounts[random.Intn(len(amounts))], "", adjustments...)
				if random.Intn(2) == 0 {
					expected := refBalance(st, month, &revision{facts: f})
					if random.Intn(3) == 0 {
						expected.Add(expected, rat("0.01"))
					}
					if expected.Sign() >= 0 {
						f.Remaining = expected.FloatString(2)
					}
				}
				number := 1
				if p != nil {
					number = len(p.revisions) + 1
				}
				if _, err := r.RecordPeriod("ws", id, month, number, f); err != nil && kind(err) != "limit" {
					t.Fatalf("round %d: %v", round, err)
				}
				continue
			}
			top := p.highest()
			if top.state != StateWritten {
				continue
			}
			wantExceeded := refExceeded(st, month, top)
			wantDiffers := top.facts.Remaining != "" && (!earlierSealed(st, month) || refBalance(st, month, top).Cmp(rat(top.facts.Remaining)) != 0)
			state := seal(t, r, id, month, top.number)
			if hasReason(state, ReasonPrepaidExceeded) != wantExceeded || hasReason(state, ReasonPrepaidBalanceDiffers) != wantDiffers {
				t.Fatalf("round %d %s %s: %v, want exceeded %v differs %v", round, id, month, state.Reasons, wantExceeded, wantDiffers)
			}
			met[fmt.Sprint(wantExceeded, wantDiffers)]++
			for _, check := range []string{"c1", "c2"} {
				view, err := r.PrepaidBalance("ws", check)
				if err != nil {
					t.Fatal(err)
				}
				owner := s.commitments[check]
				for _, row := range view.Months {
					if rat(row.Computed).Cmp(refBalance(owner, row.Month, nil)) != 0 {
						t.Fatalf("round %d %s %s: computed %s", round, check, row.Month, row.Computed)
					}
					rev := owner.periods[row.Month]
					if (row.StatedState == NotProvidedBySource) != (refCurrent(rev).facts.Remaining == "") || (row.StatedState == NotProvidedBySource && row.Stated != "") {
						t.Fatalf("round %d: stated %+v", round, row)
					}
				}
			}
		}
	}
	for _, outcome := range []string{"true false", "false true", "false false"} {
		if met[outcome] == 0 {
			t.Fatalf("outcome %s never reached: %v", outcome, met)
		}
	}
}

func usageScan(s *space) string {
	rows := map[string]bool{}
	for id, st := range s.commitments {
		for month, q := range st.periods {
			for _, rev := range q.revisions {
				if rev != q.highest() && rev != q.lastSealed() {
					continue
				}
				for _, line := range rev.facts.Lines {
					if line.Usage != "" {
						rows[fmt.Sprintf("usage|%s|%s|%s|%s", st.c.Provider, month, line.Usage, id+"/"+month)] = true
					}
				}
			}
		}
	}
	out := []string{}
	for row := range rows {
		out = append(out, row)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func usageRows(s *space) string {
	out := []string{}
	for _, row := range strings.Split(indexPrint(s), "\n") {
		if strings.HasPrefix(row, "usage|") {
			out = append(out, row)
		}
	}
	return strings.Join(out, "\n")
}

func TestTheUsageIndexEqualsTheScan(t *testing.T) {
	random := rand.New(rand.NewSource(2114))
	keys := []string{"u1", "u2", "u3", "u4"}
	for round := 0; round < 800; round++ {
		limits := testLimits()
		limits.Revisions = 6
		r, _ := NewRegistry(testProfile(t), limits, func() time.Time { return start })
		ids := []string{"c1", "c2", "c3"}
		for index, id := range ids {
			c := commitmentOf(id, PaymentNone, "0", RecoveryCharged)
			c.Provider = []string{"aws", "aws", "gcp"}[index]
			record(t, r, c)
		}
		for step := 0; step < 30; step++ {
			id, month := ids[random.Intn(len(ids))], monthOf(random.Intn(2))
			st := r.workspaces["ws"].commitments[id]
			if p := st.periods[month]; p != nil && random.Intn(2) == 0 {
				if top := p.highest(); top.state == StateWritten {
					seal(t, r, id, month, top.number)
				}
			} else {
				lines := []Line{}
				for count := 0; count < 1+random.Intn(3); count++ {
					line := lineFor(id, fmt.Sprintf("s%d-%d-%d", round, step, count))
					line.Usage = keys[random.Intn(len(keys))]
					lines = append(lines, line)
				}
				if random.Intn(4) == 0 {
					for index := range lines {
						lines[index].Usage = ""
					}
				}
				number := 1
				if p != nil {
					number = len(p.revisions) + 1
				}
				if _, err := r.RecordPeriod("ws", id, month, number, Facts{Recurring: fmt.Sprint(len(lines)), Amortized: "0", Lines: lines}); err != nil && kind(err) != "limit" {
					t.Fatal(err)
				}
			}
			if got, want := usageRows(r.workspaces["ws"]), usageScan(r.workspaces["ws"]); got != want {
				t.Fatalf("round %d step %d: index\n%s\nscan\n%s", round, step, got, want)
			}
		}
	}
}
