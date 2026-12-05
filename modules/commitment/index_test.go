package commitment

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
	"time"
)

func scanDuplicate(s *space, own *stored, month string, rev *revision) bool {
	sources := map[string]bool{}
	for _, line := range rev.facts.Lines {
		sources[line.Source] = true
	}
	for _, st := range s.commitments {
		if st.c.Provider != own.c.Provider || st.c.PayerAccount != own.c.PayerAccount {
			continue
		}
		for other, q := range st.periods {
			if st == own && other == month {
				continue
			}
			for _, candidate := range []*revision{q.highest(), q.lastSealed()} {
				if candidate == nil {
					continue
				}
				for _, line := range candidate.facts.Lines {
					if sources[line.Source] {
						return true
					}
				}
			}
		}
	}
	return false
}

func indexPrint(s *space) string {
	names := map[*period]string{}
	for id, st := range s.commitments {
		for month, p := range st.periods {
			names[p] = id + "/" + month
		}
	}
	rows := []string{}
	for key, holders := range s.sources {
		for p := range holders {
			rows = append(rows, fmt.Sprintf("%s|%s|%s|%s", key.provider, key.payer, key.source, names[p]))
		}
	}
	sort.Strings(rows)
	return strings.Join(rows, "\n")
}

func rebuiltPrint(s *space) string {
	fresh := &space{commitments: s.commitments, sources: map[sourceKey]map[*period]struct{}{}}
	saved := map[*period][]string{}
	for _, st := range s.commitments {
		for _, p := range st.periods {
			saved[p] = p.indexed
			p.indexed = nil
			fresh.reindex(st, p)
		}
	}
	out := indexPrint(fresh)
	for p, indexed := range saved {
		p.indexed = indexed
	}
	return out
}

func hasReason(state RevisionState, reason string) bool {
	for _, r := range state.Reasons {
		if r == reason {
			return true
		}
	}
	return false
}

func TestIndexedDuplicateEqualsTheScan(t *testing.T) {
	random := rand.New(rand.NewSource(2111))
	months := []string{"2026-01", "2026-02", "2026-03"}
	sources := []string{"s1", "s2", "s3", "s4", "s5"}
	met := map[string]int{}
	for round := 0; round < 1500; round++ {
		limits := testLimits()
		limits.Revisions = 6
		r, _ := NewRegistry(testProfile(t), limits, func() time.Time { return start })
		ids := []string{"c1", "c2", "c3", "c4"}
		for index, id := range ids {
			c := commitmentOf(id, PaymentNone, "0", RecoveryCharged)
			c.Provider = []string{"aws", "aws", "aws", "gcp"}[index]
			c.PayerAccount = []string{"payer-1", "payer-1", "payer-2", "payer-1"}[index]
			if _, err := r.RecordCommitment("ws", c); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.RecordCommitment("other", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
			t.Fatal(err)
		}
		r.RecordPeriod("other", "c1", "2026-01", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{used("s1", "acct-a", "1", "0", "1")}})
		for step := 0; step < 30; step++ {
			id, month := ids[random.Intn(len(ids))], months[random.Intn(len(months))]
			s := r.workspaces["ws"]
			st := s.commitments[id]
			if random.Intn(2) == 0 {
				lines := []Line{}
				picked := map[string]bool{}
				for count := 0; count < 1+random.Intn(3); count++ {
					source := sources[random.Intn(len(sources))]
					if picked[source] {
						continue
					}
					picked[source] = true
					line := used(source, "acct-a", "1", "0", "1")
					line.Commitment = id
					lines = append(lines, line)
				}
				next := 1
				if p := st.periods[month]; p != nil {
					next = len(p.revisions) + 1
				}
				recurring := fmt.Sprint(len(lines))
				if _, err := r.RecordPeriod("ws", id, month, next, Facts{Recurring: recurring, Amortized: "0", Lines: lines}); err != nil && kind(err) != "limit" {
					t.Fatalf("round %d: %v", round, err)
				}
			} else if p := st.periods[month]; p != nil {
				top := p.highest()
				if top.state == StateSealed || top.state == StateHeld {
					continue
				}
				want := scanDuplicate(s, st, month, top)
				state, err := r.Seal("ws", id, month, top.number)
				if err != nil {
					t.Fatalf("round %d seal: %v", round, err)
				}
				if hasReason(state, ReasonDuplicateSource) != want {
					t.Fatalf("round %d: indexed %v, scan %v", round, !want, want)
				}
				met[fmt.Sprint(want)]++
			}
			for key, holders := range r.workspaces["ws"].sources {
				if len(holders) == 0 {
					t.Fatalf("round %d: empty holder set kept for %v", round, key)
				}
			}
			if got, want := indexPrint(r.workspaces["ws"]), rebuiltPrint(r.workspaces["ws"]); got != want {
				t.Fatalf("round %d: index\n%s\nrebuilt\n%s", round, got, want)
			}
		}
	}
	if met["true"] == 0 || met["false"] == 0 {
		t.Fatalf("both outcomes must be reached: %v", met)
	}
}

func TestWorkspacesLimit(t *testing.T) {
	limits := testLimits()
	limits.Workspaces = 1
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Current("b", "c1", "2026-01"); kind(err) != "not_found" {
		t.Fatal("lookup in a missing workspace")
	}
	if _, err := r.RecordCommitment("a", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordCommitment("b", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); kind(err) != "limit" {
		t.Fatalf("second workspace: %v", err)
	}
	if _, err := r.RecordCommitment("a", commitmentOf("c2", PaymentNone, "0", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	if len(r.workspaces) != 1 {
		t.Fatalf("lookups created workspaces: %d", len(r.workspaces))
	}
	for name, change := range map[string]func(*Limits){"negative": func(l *Limits) { l.Workspaces = -1 }, "high": func(l *Limits) { l.Workspaces = 100001 }} {
		limits := testLimits()
		change(&limits)
		if _, err := NewRegistry(testProfile(t), limits, func() time.Time { return start }); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	limits = testLimits()
	limits.Workspaces = 100000
	if _, err := NewRegistry(testProfile(t), limits, func() time.Time { return start }); err != nil {
		t.Fatal(err)
	}
	made, _ := NewRegistry(testProfile(t), testLimits(), func() time.Time { return start })
	if made.limits.Workspaces != 1000 {
		t.Fatalf("zero means the default: %d", made.limits.Workspaces)
	}
}

func TestTheIndexHasNoFloatingPointOrComments(t *testing.T) {
	body := readSource("index.go")
	if body == "" {
		t.Fatal("index.go not read")
	}
	for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
		if strings.Contains(body, word) {
			t.Errorf("index.go contains %q", word)
		}
	}
}
