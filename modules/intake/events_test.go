package intake

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

func event(id, supersedes, amount string) EventRow {
	row := EventRow{EventID: id, Supersedes: supersedes, Kind: "interval", Amount: amount, Currency: "USD", Digest: digestOf("event", id, amount)}
	if supersedes != "" {
		row.Reason = "correction"
	}
	return row
}

func TestCorrectionChainsFoldToTheirCurrentMember(t *testing.T) {
	h := newHarness(t, nil)
	rows := []EventRow{event("e1", "", "1.50"), event("e2", "e1", "2"), event("e3", "e2", "3.00"), event("f1", "", "7"), event("g1", "", "-1")}
	version, err := h.r.FoldEvents(october, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := []Record{
		{Key: "e1", Digest: rows[2].Digest, Amount: "3", Currency: "USD", Locator: "event:e3"},
		{Key: "f1", Digest: rows[3].Digest, Amount: "7", Currency: "USD", Locator: "event:f1"},
		{Key: "g1", Digest: rows[4].Digest, Amount: "-1", Currency: "USD", Locator: "event:g1"},
	}
	chains := []EventChain{{Root: "e1", Current: "e3", Length: 3}, {Root: "f1", Current: "f1", Length: 1}, {Root: "g1", Current: "g1", Length: 1}}
	if !reflect.DeepEqual(version.Records, want) || !reflect.DeepEqual(version.Chains, chains) || version.Kind != "interval" || version.Subject != october || version.Digest == "" {
		t.Fatalf("%+v", version)
	}
	reordered := []EventRow{rows[2], rows[4], rows[0], rows[3], rows[1], rows[2]}
	again, err := h.r.FoldEvents(october, reordered)
	if err != nil || !reflect.DeepEqual(again, version) {
		t.Errorf("out of order with a duplicate: %+v %v", again, err)
	}
	s := original(t, "folded", "events", 1, version.Records)
	s.Kind = EventKeys
	h.seal(s, version.Records)
	h.publish(october, 0)
	if records := h.all(october, 1); len(records) != 3 || records[0].Locator != "event:e3" {
		t.Errorf("a folded version as intake records: %+v", records)
	}
}

func TestFoldRefusals(t *testing.T) {
	h := newHarness(t, nil)
	conflicting := event("e1", "", "2")
	conflicting.Digest = digestOf("other")
	mixed := event("f1", "", "1")
	mixed.Kind = "cumulative"
	cases := map[string]struct {
		rows   []EventRow
		reason string
		at     string
	}{
		"conflicting duplicate": {[]EventRow{event("e1", "", "1"), conflicting}, FoldConflicting, "e1"},
		"unknown predecessor":   {[]EventRow{event("e1", "", "1"), event("e2", "e9", "2")}, FoldUnknown, "e2"},
		"fork":                  {[]EventRow{event("e1", "", "1"), event("e2", "e1", "2"), event("e3", "e1", "3")}, FoldFork, "e3"},
		"cycle":                 {[]EventRow{event("e1", "", "1"), event("c1", "c2", "1"), event("c2", "c1", "2")}, FoldCycle, "c1"},
		"self":                  {[]EventRow{event("s1", "s1", "1")}, FoldCycle, "s1"},
		"mixed kinds":           {[]EventRow{event("e1", "", "1"), mixed}, FoldMixedKinds, "f1"},
	}
	for name, test := range cases {
		for round := 0; round < 3; round++ {
			rows := append([]EventRow(nil), test.rows...)
			rand.New(rand.NewSource(int64(round))).Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			_, err := h.r.FoldEvents(october, rows)
			var refusal FoldRefusal
			if !errors.As(err, &refusal) || refusal.Reason != test.reason || refusal.Event != test.at || !errors.Is(err, ErrRejected) {
				t.Errorf("%s round %d: %v", name, round, err)
			}
		}
	}
	for name, row := range map[string]EventRow{
		"id": func() EventRow { r := event("e1", "", "1"); r.EventID = "a b"; return r }(), "reason": func() EventRow { r := event("e1", "", "1"); r.Reason = "x"; return r }(),
		"no reason": func() EventRow { r := event("e2", "e1", "1"); r.Reason = ""; return r }(), "kind": func() EventRow { r := event("e1", "", "1"); r.Kind = ""; return r }(),
		"amount": event("e1", "", "1.2.3"), "currency": func() EventRow { r := event("e1", "", "1"); r.Currency = "usd"; return r }(),
		"digest": func() EventRow { r := event("e1", "", "1"); r.Digest = "x"; return r }(), "supersedes": func() EventRow { r := event("e2", "a b", "1"); return r }(),
	} {
		if _, err := h.r.FoldEvents(october, []EventRow{row}); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	many := make([]EventRow, maxFoldRows+1)
	for index := range many {
		many[index] = event(fmt.Sprintf("m%d", index), "", "1")
	}
	if _, err := h.r.FoldEvents(october, many); err != ErrInvalid {
		t.Error("too many rows were folded")
	}
	if _, err := h.r.FoldEvents(october, many[:maxFoldRows]); err != nil {
		t.Errorf("the most rows: %v", err)
	}
	if _, err := h.r.FoldEvents(october, nil); err != ErrInvalid {
		t.Error(err)
	}
	if _, err := h.r.FoldEvents(Subject{}, []EventRow{event("e1", "", "1")}); err != ErrInvalid {
		t.Error(err)
	}
	if _, err := (&Registry{}).FoldEvents(october, []EventRow{event("e1", "", "1")}); err != ErrInvalid {
		t.Error(err)
	}
}

func TestTheFoldDoesNotDependOnArrivalOrder(t *testing.T) {
	h := newHarness(t, nil)
	random := rand.New(rand.NewSource(1101))
	for round := 0; round < 200; round++ {
		var rows []EventRow
		for chain := 0; chain < 1+random.Intn(6); chain++ {
			previous := ""
			for link := 0; link < 1+random.Intn(5); link++ {
				id := fmt.Sprintf("c%d-%d", chain, link)
				rows = append(rows, event(id, previous, fmt.Sprint(random.Intn(100))))
				previous = id
			}
		}
		if random.Intn(3) == 0 {
			rows = append(rows, rows[random.Intn(len(rows))])
		}
		if random.Intn(4) == 0 && len(rows) > 1 {
			fork := rows[1+random.Intn(len(rows)-1)]
			if fork.Supersedes != "" {
				rows = append(rows, event("fork", fork.Supersedes, "1"))
			}
		}
		first, firstErr := h.r.FoldEvents(october, rows)
		for shuffle := 0; shuffle < 5; shuffle++ {
			again := append([]EventRow(nil), rows...)
			random.Shuffle(len(again), func(i, j int) { again[i], again[j] = again[j], again[i] })
			got, err := h.r.FoldEvents(october, again)
			if !reflect.DeepEqual(got, first) || fmt.Sprint(err) != fmt.Sprint(firstErr) {
				t.Fatalf("round %d: the fold depends on arrival order: %+v %v / %+v %v", round, first, firstErr, got, err)
			}
		}
		if firstErr == nil && len(first.Records) != len(first.Chains) {
			t.Fatalf("round %d: %+v", round, first)
		}
	}
}
