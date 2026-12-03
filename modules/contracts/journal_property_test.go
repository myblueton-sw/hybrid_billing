package contracts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type write struct {
	workspace, contract string
	apply               func(r *Registry) (Outcome, error)
}

func randomWrite(t testing.TB, random *rand.Rand, r *Registry, serial *int) (string, write) {
	workspace := []string{"w1", "w2", "w3"}[random.Intn(3)]
	id := []string{"c1", "c2"}[random.Intn(2)]
	current, _ := r.Sequence(workspace, id)
	*serial++
	name := fmt.Sprintf("x%d", *serial)
	made := write{workspace: workspace, contract: id}
	pick := func(from, days int) Day {
		return toDay(t, calendar(2026, 6, 1).AddDate(0, 0, from+random.Intn(days)))
	}
	switch choice := random.Intn(14); {
	case choice < 5:
		held, _ := r.Lifecycle(workspace, id, current)
		withdrawals, events := []string(nil), []Event(nil)
		for _, event := range held {
			if random.Intn(6) == 0 {
				withdrawals = append(withdrawals, event.ID)
			}
		}
		for count := random.Intn(3); count > 0 || len(held) == 0 && len(events) == 0; count-- {
			*serial++
			event := Event{ID: fmt.Sprintf("e%d", *serial), Kind: []Kind{Start, Change, Renew, Suspend, Resume, End, End}[random.Intn(7)], From: pick(0, 120)}
			if len(held) == 0 && len(events) == 0 {
				event.Kind = Start
			}
			if event.Kind == Start || event.Kind == Change {
				event.Revision = uint64(1 + random.Intn(3))
			}
			if (event.Kind == Start || event.Kind == Change || event.Kind == Renew) && random.Intn(3) == 0 {
				event.TermEnd, _ = event.From.Add(1 + random.Intn(90))
			}
			events = append(events, event)
		}
		cancel := CancelReason("")
		if random.Intn(3) == 0 {
			cancel = []CancelReason{RecordedInError, ContractContinues}[random.Intn(2)]
		}
		var policy *Policy
		if current == 0 {
			first := policyWith(func(p *Policy) {
				p.GraceDays, p.Cycle, p.Suspended = random.Intn(3)*random.Intn(40), []Cycle{Monthly, Quarterly}[random.Intn(2)], []SuspendedRule{BillSuspended, SkipSuspended}[random.Intn(2)]
			})
			policy = &first
		}
		made.apply = func(r *Registry) (Outcome, error) {
			return r.Amend(workspace, id, current, name, withdrawals, events, cancel, policy)
		}
		return "batch", made
	case choice < 6:
		reason := []GapReason{SourceUnavailable, AccessWithdrawnEmergency, ProviderRefused, NotAttempted, LateSourceReceived}[random.Intn(5)]
		made.apply = func(r *Registry) (Outcome, error) {
			return r.RecordEvidence(workspace, id, current, name, Evidence{Kind: Missing, Reason: reason, OwnerID: "owner-7", FollowUp: "task-9"})
		}
		return "missing", made
	case choice < 8:
		resolves := []string(nil)
		view, _ := r.Settlement(workspace, id, current)
		for _, kept := range view.Evidence {
			if kept.Evidence.Kind == Missing && !kept.Resolved && random.Intn(4) != 0 {
				resolves = append(resolves, kept.Write)
			}
		}
		until := pick(0, 150)
		made.apply = func(r *Registry) (Outcome, error) {
			return r.RecordEvidence(workspace, id, current, name, Evidence{Kind: Secured, Reference: "evidence-1", CoveredUntil: until, Resolves: resolves})
		}
		return "secured", made
	case choice < 10:
		asOf := pick(0, 200)
		made.apply = func(r *Registry) (Outcome, error) { return r.Settle(workspace, id, current, name, asOf) }
		return "settle", made
	case choice < 11:
		reason := []ReopenReason{LateSource, LateCredit, Correcting}[random.Intn(3)]
		made.apply = func(r *Registry) (Outcome, error) { return r.Reopen(workspace, id, current, name, reason) }
		return "reopen", made
	case choice < 13:
		from := toDay(t, calendar(2026, 6+random.Intn(6), 1))
		policy := policyWith(func(p *Policy) {
			p.From, p.GraceDays, p.Cycle = from, random.Intn(30), []Cycle{Monthly, Quarterly}[random.Intn(2)]
			p.Suspended, p.Remainder = []SuspendedRule{BillSuspended, SkipSuspended}[random.Intn(2)], []Remainder{CreditOnApproval, NoRefund}[random.Intn(2)]
		})
		today := pick(-10, 40)
		made.apply = func(r *Registry) (Outcome, error) { return r.SetPolicy(workspace, id, current, name, policy, today) }
		return "policy", made
	}
	today := pick(-20, 60)
	made.apply = func(r *Registry) (Outcome, error) { return r.Void(workspace, id, current, name, today) }
	return "void", made
}

func knowledge(t testing.TB, r *Registry, p decimal.Profile, workspace, id string) []string {
	t.Helper()
	answers := []string{}
	current, err := r.Sequence(workspace, id)
	if err != nil {
		return []string{err.Error()}
	}
	periods := []Interval{span(t, "2026-06-01", "2026-07-01"), span(t, "2026-07-01", "2026-10-01"), span(t, "2026-08-01", "2026-09-01"), span(t, "2026-10-01", "2027-01-01"), span(t, "2026-06-10", "2026-07-10")}
	probes := []Day{day(t, "2026-06-15"), day(t, "2026-08-01"), day(t, "2026-10-20")}
	amounts := prices(t, "1", "3000", "2", "4500", "3", "100")
	for at := uint64(0); at <= current+1; at++ {
		life, lifeErr := r.Lifecycle(workspace, id, at)
		view, viewErr := r.Settlement(workspace, id, at)
		policies, policiesErr := r.Policies(workspace, id, at)
		answers = append(answers, fmt.Sprintf("%d %+v %v %+v %v %+v %v", at, life, lifeErr, view, viewErr, policies, policiesErr))
		for _, probe := range probes {
			position, positionErr := r.StateOn(workspace, id, at, probe)
			answers = append(answers, fmt.Sprintf("%+v %v", position, positionErr))
		}
		for _, period := range periods {
			segments, segmentsErr := r.SegmentsAt(workspace, id, at, period)
			answers = append(answers, fmt.Sprintf("%s %v", shape(segments), segmentsErr), answer(r.ProrateAt(p, workspace, id, at, "base", period, amounts, 0, decimal.HalfEven)))
		}
	}
	for _, probe := range probes {
		position, sequence, err := r.CurrentPosition(workspace, id, probe)
		answers = append(answers, fmt.Sprintf("%+v %d %v", position, sequence, err))
	}
	records, err := r.Records(workspace, id)
	for _, record := range records {
		policy := record.Policy
		record.At, record.Policy = record.At.UTC(), nil
		answers = append(answers, fmt.Sprintf("%+v %+v", record, policy))
	}
	return append(answers, fmt.Sprint(err))
}

func TestARestoredRegistryAnswersAsTheLiveOne(t *testing.T) {
	random := rand.New(rand.NewSource(17922))
	p := profile(t)
	reached := map[string]int{}
	limits := Limits{Workspaces: 2, Contracts: 2, Writes: 24, Reserve: 3, Batch: 4}
	for round := 0; round < 300; round++ {
		now := time.Date(2026, 5, 20, 9, 0, 0, 0, time.FixedZone("plus", 9*3600))
		live, err := NewRegistry(limits, func() time.Time {
			now = now.Add(time.Duration(random.Intn(7200)) * time.Second)
			return now
		})
		if err != nil {
			t.Fatal(err)
		}
		journal := &tape{}
		if err := live.Restore(nil, journal); err != nil {
			t.Fatal(err)
		}
		written := []write{}
		serial := 0
		for step := 0; step < 90; step++ {
			before := len(journal.lines)
			kind, made := randomWrite(t, random, live, &serial)
			if len(written) > 0 && random.Intn(8) == 0 {
				kind, made = "repeat", written[random.Intn(len(written))]
			}
			outcome, err := made.apply(live)
			grew := len(journal.lines) - before
			switch {
			case err != nil:
				reached[kind+" refused"]++
				if grew != 0 {
					t.Fatalf("round %d: a refused %s was recorded: %v", round, kind, err)
				}
			case outcome.Replay:
				reached[kind+" repeated"]++
				if grew != 0 || kind != "repeat" {
					t.Fatalf("round %d: a repeated %s was recorded", round, kind)
				}
			default:
				reached[kind+" written"]++
				op := decodeOp(t, journal.lines[before])
				if grew != 1 || op.Workspace != made.workspace || op.Contract != made.contract || op.Record.Sequence != outcome.Sequence {
					t.Fatalf("round %d: a %s write recorded %d records", round, kind, grew)
				}
				written = append(written, made)
			}
		}
		ops := journal.ops(t)
		for index, op := range ops {
			again, err := json.Marshal(op)
			if err != nil || !bytes.Equal(again, journal.lines[index]) {
				t.Fatalf("round %d: record %d encodes as %s after decoding %s", round, index+1, again, journal.lines[index])
			}
		}
		more := &tape{}
		back, err := NewRegistry(limits, func() time.Time { return time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC) })
		if err != nil {
			t.Fatal(err)
		}
		if err := back.Restore(ops, more); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		for _, workspace := range []string{"w1", "w2", "w3"} {
			liveVersion, liveErr := live.QueryVersion(workspace)
			backVersion, backErr := back.QueryVersion(workspace)
			if liveVersion != backVersion || liveErr != backErr {
				t.Fatalf("round %d: the query version of %s is %d, restored %d", round, workspace, liveVersion, backVersion)
			}
			for _, id := range []string{"c1", "c2"} {
				want, got := knowledge(t, live, p, workspace, id), knowledge(t, back, p, workspace, id)
				if !reflect.DeepEqual(want, got) {
					for index := range want {
						if index < len(got) && want[index] != got[index] {
							t.Fatalf("round %d: %s/%s answers\n%s\nrestored\n%s", round, workspace, id, want[index], got[index])
						}
					}
					t.Fatalf("round %d: %s/%s answers %d lines, restored %d", round, workspace, id, len(want), len(got))
				}
			}
		}
		for _, made := range written {
			liveOutcome, liveErr := made.apply(live)
			backOutcome, backErr := made.apply(back)
			if liveErr != nil || backErr != nil || !liveOutcome.Replay || liveOutcome != backOutcome {
				t.Fatalf("round %d: a repeat answers %+v %v live and %+v %v restored", round, liveOutcome, liveErr, backOutcome, backErr)
			}
			reached["repeat after restore"]++
		}
		if len(more.lines) != 0 || len(journal.lines) != len(ops) {
			t.Fatalf("round %d: repeats after the restore were recorded", round)
		}
		for step := 0; step < 10; step++ {
			_, made := randomWrite(t, random, live, &serial)
			liveOutcome, liveErr := made.apply(live)
			backOutcome, backErr := made.apply(back)
			if liveOutcome != backOutcome || !errors.Is(liveErr, backErr) && !(liveErr == nil && backErr == nil) {
				t.Fatalf("round %d: a later write answers %+v %v live and %+v %v restored", round, liveOutcome, liveErr, backOutcome, backErr)
			}
			if liveErr == nil {
				reached["later write"]++
				liveRecord, backRecord := decodeOp(t, journal.lines[len(journal.lines)-1]).Record, decodeOp(t, more.lines[len(more.lines)-1]).Record
				liveRecord.At, backRecord.At = time.Time{}, time.Time{}
				if !reflect.DeepEqual(liveRecord, backRecord) {
					t.Fatalf("round %d: a later write records %+v live and %+v restored", round, liveRecord, backRecord)
				}
			}
		}
	}
	for _, name := range []string{"batch written", "batch refused", "missing written", "secured written", "secured refused", "settle written", "settle refused", "reopen written", "reopen refused",
		"policy written", "policy refused", "void written", "void refused", "repeat repeated", "repeat after restore", "later write"} {
		if reached[name] < 20 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func TestRecordsRoundTrip(t *testing.T) {
	random := rand.New(rand.NewSource(17923))
	kinds := []WriteKind{WriteBatch, WriteEvidence, WriteSettle, WriteReopen, WriteVoid, WritePolicy}
	someDay := func() Day {
		if random.Intn(3) == 0 {
			return Day{}
		}
		return Day{n: int32(1 + random.Int63n(lastDay))}
	}
	someIDs := func() []string {
		ids := []string(nil)
		for count := random.Intn(3); count > 0; count-- {
			ids = append(ids, fmt.Sprintf("id-%d", random.Intn(1000)))
		}
		return ids
	}
	for round := 0; round < 5000; round++ {
		record := Record{Sequence: uint64(random.Int63()), At: time.Unix(random.Int63n(1<<35), random.Int63n(1e9)).UTC(), Write: fmt.Sprintf("w-%d", round), Kind: kinds[random.Intn(len(kinds))],
			Withdrawals: someIDs(), Cancel: []CancelReason{"", RecordedInError, ContractContinues}[random.Intn(3)], AsOf: someDay(), Reopen: []ReopenReason{"", LateSource, LateCredit, Correcting}[random.Intn(4)],
			Today: someDay(), State: []SettlementState{NoSettlement, PendingFinal, Settled}[random.Intn(3)]}
		for count := random.Intn(3); count > 0; count-- {
			record.Events = append(record.Events, Event{ID: fmt.Sprintf("e%d", count), Kind: []Kind{Start, Change, Renew, Suspend, Resume, End}[random.Intn(6)], From: someDay(), Revision: uint64(random.Intn(3)), TermEnd: someDay()})
		}
		if random.Intn(2) == 0 {
			record.Evidence = Evidence{Kind: []EvidenceKind{Secured, Missing}[random.Intn(2)], Reference: fmt.Sprintf("r%d", random.Intn(3)), CoveredUntil: someDay(), Resolves: someIDs(), Reason: []GapReason{"", NotAttempted}[random.Intn(2)], OwnerID: "o", FollowUp: "f"}
		}
		switch random.Intn(3) {
		case 0:
			record.Policy = &Policy{}
		case 1:
			record.Policy = &Policy{From: someDay(), Days: ActualDays, Suspended: BillSuspended, Remainder: NoRefund, GraceDays: random.Intn(MaxGraceDays + 1), Cycle: Quarterly}
		}
		op := Op{Workspace: "w1", Contract: fmt.Sprintf("c%d", random.Intn(9)), Record: record}
		data, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		back := decodeOp(t, data)
		if !reflect.DeepEqual(back, op) {
			t.Fatalf("%+v encodes as %s and decodes as %+v", op, data, back)
		}
		again, _ := json.Marshal(back)
		if !bytes.Equal(again, data) {
			t.Fatalf("%s encodes again as %s", data, again)
		}
	}
}
